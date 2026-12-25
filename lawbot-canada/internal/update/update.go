// Package update downloads the official law and bills, builds a new library
// beside the one in use, checks it, and only then puts it in place. Whatever
// goes wrong on the way, the library in use is not touched.
package update

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lawbot/internal/bills"
	"lawbot/internal/ingest"
	"lawbot/internal/job"
	"lawbot/internal/store"
)

const (
	commitURL = "https://api.github.com/repos/justicecanada/laws-lois-xml/commits/main"
	zipURL    = "https://github.com/justicecanada/laws-lois-xml/archive/refs/heads/main.zip"
	userAgent = "LawBotCanada"

	// BillsFile keeps the bills between updates, so that only what changed has
	// to be asked for again.
	BillsFile = "bills.json"

	workPrefix  = ".update-"
	needSpace   = 1500 << 20 // room for the download and a second library
	needForBill = 700 << 20
	usualZip    = 140e6
)

// Updater does the work behind the update buttons.
type Updater struct {
	Law     *store.Law
	Jobs    *job.Runner
	DataDir string       // bills.json is kept here
	AppDir  string       // may hold the bills.json that came with the app
	Target  string       // where the library belongs
	Content func() fs.FS // the researched content
	Logf    func(format string, args ...any)

	// For tests.
	Client             *http.Client
	CommitURL, ZipURL  string
	RefreshBills       func(ctx context.Context, c *http.Client, have []ingest.Bill, p func(done, total int, detail string)) ([]ingest.Bill, error)
	MinActs            int
	StallAfter, Settle time.Duration

	billsNext bool // fetch the bills as a job of their own when this one is done
}

func (u *Updater) defaults() {
	if u.Client == nil {
		t := http.DefaultTransport.(*http.Transport).Clone() // uses HTTPS_PROXY when set
		t.ResponseHeaderTimeout = 90 * time.Second
		u.Client = &http.Client{Transport: t}
	}
	if u.CommitURL == "" {
		u.CommitURL = commitURL
	}
	if u.ZipURL == "" {
		u.ZipURL = zipURL
	}
	if u.RefreshBills == nil {
		u.RefreshBills = bills.Refresh
	}
	if u.MinActs == 0 {
		u.MinActs = 800
	}
	if u.StallAfter == 0 {
		u.StallAfter = 60 * time.Second
	}
	if u.Settle == 0 {
		u.Settle = 3 * time.Second
	}
	if u.Logf == nil {
		u.Logf = func(string, ...any) {}
	}
}

// Start begins an update of "laws", "bills" or "all" and returns at once.
//
// Fetching every bill for the first time takes a long while, because Parliament
// is asked about each of them. So without saved bills the laws come first, and
// the bills follow as a second job while the person can already read.
func (u *Updater) Start(what string) error {
	return u.Jobs.Start("Getting ready", func(ctx context.Context, report job.Report) (string, string, error) {
		u.defaults()
		u.billsNext = false
		u.Logf("update of %s started", what)
		detail, version, err := u.run(ctx, what, report)
		if err != nil {
			u.Logf("update of %s failed: %v", what, err)
			return "", "", errors.New(Plain(err))
		}
		u.Logf("update of %s finished: %s", what, detail)
		if u.billsNext {
			time.AfterFunc(u.Settle, func() { // long enough for the window to notice the first job
				if err := u.Start("bills"); err != nil {
					u.Logf("bills after the laws: %v", err)
				}
			})
		}
		return detail, version, nil
	})
}

// CleanUp removes what an interrupted update left behind.
func CleanUp(dir string) {
	left, _ := filepath.Glob(filepath.Join(dir, workPrefix+"*"))
	for _, p := range left {
		os.RemoveAll(p)
	}
}

type current struct {
	ready  bool
	commit string
	counts map[string]int
	path   string
}

func (u *Updater) current(ctx context.Context) current {
	c := current{counts: map[string]int{}, path: u.Law.Path()}
	u.Law.View(ctx, func(r *store.Reader) error {
		s := r.Status()
		c.ready, c.commit, c.counts = true, s.SourceCommit, s.Counts
		return nil
	})
	return c
}

func (u *Updater) run(ctx context.Context, what string, report job.Report) (detail, version string, err error) {
	now := u.current(ctx)
	if !now.ready {
		what = "all" // bills alone would leave a library without laws
	}
	dir := filepath.Dir(u.Target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	CleanUp(dir)
	work, err := os.MkdirTemp(dir, workPrefix)
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)

	var list []ingest.Bill
	var said []string
	doLaws, doBills := what != "bills", what != "laws"
	if doLaws && doBills && now.counts[store.KindBill] == 0 {
		if saved, _ := u.savedBills(); len(saved) == 0 {
			doBills, u.billsNext = false, true
			said = append(said, "The list of bills is on its way and will follow by itself.")
		}
	}
	lawsFrom := 0.0

	if doBills {
		lawsFrom = 20
		to := 20.0
		if !doLaws {
			to = 80
		}
		var note string
		list, note, err = u.refreshBills(ctx, job.Within(report, 0, to))
		switch {
		case err != nil && (!doLaws || ctx.Err() != nil):
			return "", "", err
		case err != nil:
			// The law itself matters more than the bills: go on with those we have.
			u.Logf("bills: %v", err)
			said = append(said, "The bills could not be updated this time. "+Plain(err))
			doBills = false
		case note != "":
			said = append(said, note)
		}
	}

	if doLaws {
		part := job.Within(report, lawsFrom, 100)
		commit, err := u.latestCommit(ctx)
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		if err != nil {
			u.Logf("newest version: %v", err) // the download itself tells us too
		}
		if !now.ready || commit == "" || commit != now.commit {
			if list == nil {
				list, err = u.savedBills()
				if list == nil && now.counts[store.KindBill] > 0 {
					// Building without them would throw the bills away.
					u.Logf("no saved bills (%v), fetching them", err)
					if list, _, err = u.refreshBills(ctx, job.Within(part, 0, 15)); err != nil {
						return "", "", fmt.Errorf("the list of bills is needed for this update: %w", err)
					}
					part = job.Within(part, 15, 100)
				}
			}
			return u.laws(ctx, work, now, commit, list, said, part)
		}
		said = append([]string{"The laws were already up to date."}, said...)
	}
	if doBills {
		if err := u.addBills(ctx, work, now, list, job.Within(report, 80, 100)); err != nil {
			return "", "", err
		}
		said = append(said, "The bills are up to date.")
	}
	return strings.Join(said, " "), now.commit, nil
}

// laws downloads, builds, checks and swaps.
func (u *Updater) laws(ctx context.Context, work string, now current, commit string, list []ingest.Bill, said []string, report job.Report) (string, string, error) {
	if err := roomFor(work, needSpace); err != nil {
		return "", "", err
	}
	file := filepath.Join(work, "laws.zip")
	if err := u.download(ctx, file, job.Within(report, 0, 35)); err != nil {
		return "", "", err
	}
	report("Opening the download", 35, "")
	src, closeZip, err := ingest.ZipSource(file)
	if err != nil {
		return "", "", errDamaged
	}
	defer closeZip()
	if c := zipCommit(file); c != "" {
		commit = c
	}
	next := filepath.Join(work, "lawbot.db")
	building := job.Within(report, 35, 95)
	if _, err := ingest.Build(ctx, src, ingest.Options{Out: next, Content: u.Content(), SourceCommit: commit, Bills: list,
		Progress: func(step string, pct float64, detail string) { building(step, pct, detail) }}); err != nil {
		return "", "", fmt.Errorf("build: %w", err)
	}
	closeZip()
	os.Remove(file)
	if err := u.putInPlace(ctx, next, now, job.Within(report, 95, 100)); err != nil {
		return "", "", err
	}
	said = append([]string{"The laws are up to date."}, said...)
	return strings.Join(said, " "), commit, nil
}

// addBills updates the bills on a copy of the library.
func (u *Updater) addBills(ctx context.Context, work string, now current, list []ingest.Bill, report job.Report) error {
	if err := roomFor(work, needForBill); err != nil {
		return err
	}
	next := filepath.Join(work, "lawbot.db")
	report("Adding the bills to the library", 0, "")
	if err := copyFile(ctx, now.path, next); err != nil {
		return err
	}
	if err := ingest.MergeBills(ctx, next, list, job.Within(report, 20, 80)); err != nil {
		return fmt.Errorf("add bills: %w", err)
	}
	return u.putInPlace(ctx, next, now, job.Within(report, 80, 100))
}

func (u *Updater) putInPlace(ctx context.Context, next string, now current, report job.Report) error {
	report("Checking the new library", 0, "")
	if err := u.check(ctx, next, now); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	report("Putting it in place", 80, "")
	return u.Law.Replace(next, u.Target)
}

// check makes sure that a new library is whole before it replaces a good one.
func (u *Updater) check(ctx context.Context, path string, now current) error {
	db, err := sql.Open("sqlite", store.FileURI(path, "mode=ro"))
	if err != nil {
		return err
	}
	var verdict string
	err = db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&verdict)
	db.Close()
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}
	if verdict != "ok" {
		return fmt.Errorf("%w: %s", errIncomplete, verdict)
	}
	law := store.NewLaw()
	if err := law.Open(path); err != nil {
		return fmt.Errorf("%w: %v", errIncomplete, err)
	}
	defer law.Close()
	return law.View(ctx, func(r *store.Reader) error {
		got := r.Status().Counts
		if got[store.KindAct] < u.MinActs {
			return fmt.Errorf("%w: only %d Acts", errIncomplete, got[store.KindAct])
		}
		// Laws come and go a few at a time. A library that is suddenly much
		// smaller means that something was left out.
		for _, k := range []string{store.KindAct, store.KindReg, store.KindEnacted, store.KindBill, "sections"} {
			if had := now.counts[k]; float64(got[k]) < 0.95*float64(had)-5 {
				return fmt.Errorf("%w: %d of %d %s", errIncomplete, got[k], had, k)
			}
		}
		res, err := r.Search(store.SearchParams{Q: "act"})
		if err != nil {
			return fmt.Errorf("%w: %v", errIncomplete, err)
		}
		if res.Total == 0 {
			return fmt.Errorf("%w: search finds nothing", errIncomplete)
		}
		return nil
	})
}

// ---- bills ----

func (u *Updater) savedBills() ([]ingest.Bill, error) {
	var first error
	for _, dir := range []string{u.DataDir, u.AppDir} {
		if dir == "" {
			continue
		}
		list, err := bills.Load(filepath.Join(dir, BillsFile))
		if err == nil && len(list) > 0 {
			return list, nil
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
			first = err
		}
	}
	return nil, first
}

// refreshBills returns every bill, up to date, and a note when some are not.
func (u *Updater) refreshBills(ctx context.Context, report job.Report) ([]ingest.Bill, string, error) {
	report("Asking Parliament about bills", 0, "")
	have, err := u.savedBills()
	if err != nil {
		u.Logf("saved bills cannot be read and are fetched again: %v", err)
	}
	list, err := u.RefreshBills(ctx, u.Client, have, func(done, total int, detail string) {
		pct := 0.0
		if total > 0 {
			pct = 100 * float64(done) / float64(total)
		}
		report("Getting the bills", pct, detail)
	})
	var partial *bills.PartialError
	note := ""
	if errors.As(err, &partial) {
		u.Logf("bills: %v", err)
		note, err = "LEGISinfo did not answer for every bill, so a few may be out of date.", nil
	}
	if len(list) > 0 && len(list) >= len(have) {
		// Kept even when the rest of the update fails or was stopped.
		if err := bills.Save(filepath.Join(u.DataDir, BillsFile), list); err != nil {
			u.Logf("save bills: %v", err)
		}
	}
	if err != nil {
		return nil, "", err
	}
	if len(list) == 0 {
		return nil, "", errNoBills
	}
	return list, note, nil
}

// ---- downloads ----

func (u *Updater) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := u.Client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, &StatusError{Site: req.URL.Hostname(), Code: res.StatusCode}
	}
	return res, nil
}

func (u *Updater) latestCommit(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := u.get(ctx, u.CommitURL)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var c struct {
		SHA string `json:"sha"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&c); err != nil {
		return "", err
	}
	return c.SHA, nil
}

// zipCommit reads the commit that GitHub notes in every archive it makes.
func zipCommit(name string) string {
	z, err := zip.OpenReader(name)
	if err != nil {
		return ""
	}
	defer z.Close()
	if c := strings.TrimSpace(z.Comment); len(c) == 40 && strings.Trim(c, "0123456789abcdef") == "" {
		return c
	}
	return ""
}

const tries = 3

func (u *Updater) download(ctx context.Context, to string, report job.Report) error {
	var err error
	for i := 1; i <= tries; i++ {
		if err = u.downloadOnce(ctx, to, report); err == nil {
			return nil
		}
		u.Logf("download, try %d: %v", i, err)
		var status *StatusError
		if ctx.Err() != nil || errors.As(err, &status) && status.Code < 500 || isDiskFull(err) || errors.Is(err, fs.ErrPermission) {
			break
		}
		if i < tries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(i) * u.Settle):
			}
		}
	}
	return err
}

func (u *Updater) downloadOnce(ctx context.Context, to string, report job.Report) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	report("Downloading the law", 0, "Connecting to GitHub")
	res, err := u.get(ctx, u.ZipURL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	f, err := os.Create(to)
	if err != nil {
		return err
	}
	defer f.Close()

	// A connection that goes silent is dropped instead of waited for.
	stall := time.AfterFunc(u.StallAfter, func() { cancel(errStalled) })
	defer stall.Stop()
	size := float64(res.ContentLength)
	if size <= 0 {
		size = usualZip // GitHub does not say
	}
	buf := make([]byte, 256<<10)
	var n int64
	last := time.Time{}
	for {
		k, err := res.Body.Read(buf)
		if k > 0 {
			stall.Reset(u.StallAfter)
			if _, err := f.Write(buf[:k]); err != nil {
				return err
			}
			n += int64(k)
			if time.Since(last) > 150*time.Millisecond {
				last = time.Now()
				report("Downloading the law", min(99, 100*float64(n)/size), job.MB(n)+" of about "+job.MB(int64(max(size, float64(n)))))
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			return err
		}
	}
	if res.ContentLength > 0 && n != res.ContentLength {
		return io.ErrUnexpectedEOF
	}
	if err := f.Close(); err != nil {
		return err
	}
	z, err := zip.OpenReader(to)
	if err != nil {
		return errDamaged
	}
	return z.Close()
}

func copyFile(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 4<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := in.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
		}
		if err == io.EOF {
			return out.Close()
		}
		if err != nil {
			return err
		}
	}
}
