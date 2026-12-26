package update

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"lawbot/internal/bills"
	"lawbot/internal/ingest"
	"lawbot/internal/job"
	"lawbot/internal/store"
	"lawbot/internal/testlaw"
)

type site struct {
	commit atomic.Value
	zip    atomic.Value
	fail   atomic.Int32 // answer this many downloads with half a file
	status atomic.Int32
	hits   atomic.Int32
}

func setup(t *testing.T) (*Updater, *site) {
	t.Helper()
	s := &site{}
	s.commit.Store("new")
	s.zip.Store(testlaw.Zip(testlaw.Files(0)))
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != "LawBotCanada" {
			t.Errorf("User-Agent %q", ua)
		}
		if c := s.status.Load(); c != 0 {
			w.WriteHeader(int(c))
			return
		}
		if r.URL.Path == "/commit" {
			json.NewEncoder(w).Encode(map[string]string{"sha": s.commit.Load().(string)})
			return
		}
		s.hits.Add(1)
		b := s.zip.Load().([]byte)
		if s.fail.Add(-1) >= 0 {
			b = b[:len(b)/2]
		}
		w.WriteHeader(200)
		w.(http.Flusher).Flush() // no Content-Length, like GitHub
		w.Write(b)
	}))
	t.Cleanup(web.Close)
	dir := t.TempDir()
	u := &Updater{Law: store.NewLaw(), Jobs: job.NewRunner(), DataDir: dir, Target: filepath.Join(dir, "lawbot.db"),
		Content: func() fs.FS { return testlaw.Content }, Logf: t.Logf,
		CommitURL: web.URL + "/commit", ZipURL: web.URL + "/zip", MinActs: 3, Settle: time.Millisecond,
		RefreshBills: func(_ context.Context, _ *http.Client, have []ingest.Bill, p func(int, int, string)) ([]ingest.Bill, error) {
			p(1, 2, "C-2")
			return testlaw.Bills(), nil
		}}
	t.Cleanup(u.Law.Close)
	t.Cleanup(u.Jobs.Stop)
	return u, s
}

func run(t *testing.T, u *Updater, what string) job.Job {
	t.Helper()
	if err := u.Start(what); err != nil {
		t.Fatal(err)
	}
	c, end := u.Jobs.Watch()
	defer end()
	last := -1.0
	for {
		select {
		case j := <-c:
			if j.State == job.Running && j.Pct < last {
				t.Errorf("the bar went back from %v to %v", last, j.Pct)
			}
			last = j.Pct
			if j.State == job.Done || j.State == job.Failed {
				if left, _ := filepath.Glob(filepath.Join(u.DataDir, ".*")); len(left) > 0 {
					t.Errorf("left behind: %v", left)
				}
				return j
			}
		case <-time.After(20 * time.Second):
			t.Fatal("no end")
		}
	}
}

func count(u *Updater, kind string) (n int) {
	u.Law.View(context.Background(), func(r *store.Reader) error { n = r.Status().Counts[kind]; return nil })
	return n
}

func TestFirstRunThenUpdates(t *testing.T) {
	t.Parallel()
	u, s := setup(t)
	s.fail.Store(1) // the first try breaks off half way
	if j := run(t, u, "all"); j.State != job.Done || j.NewVersion != testlaw.Commit {
		t.Fatalf("%+v", j)
	}
	if count(u, "act") != 4 {
		t.Fatalf("%d Acts", count(u, "act"))
	}
	for i := 0; count(u, "bill") != 2 || u.Jobs.Running(); i++ { // they follow by themselves
		if i == 500 {
			t.Fatalf("the bills did not follow: %+v", u.Jobs.Now())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if s.hits.Load() != 2 {
		t.Fatalf("acts %d, bills %d, downloads %d", count(u, "act"), count(u, "bill"), s.hits.Load())
	}

	// Nothing new: nothing is downloaded.
	s.commit.Store(testlaw.Commit)
	if j := run(t, u, "laws"); j.State != job.Done || !strings.Contains(j.Detail, "already up to date") || s.hits.Load() != 2 {
		t.Fatalf("%+v, %d downloads", j, s.hits.Load())
	}

	// New law, saved bills stay.
	s.commit.Store("newer")
	s.zip.Store(testlaw.Zip(testlaw.Files(2)))
	u.RefreshBills = nil
	if j := run(t, u, "laws"); j.State != job.Done || count(u, "act") != 6 || count(u, "bill") != 2 {
		t.Fatalf("%+v, acts %d, bills %d", j, count(u, "act"), count(u, "bill"))
	}

	// Bills alone, with one more.
	u.RefreshBills = func(_ context.Context, _ *http.Client, have []ingest.Bill, _ func(int, int, string)) ([]ingest.Bill, error) {
		if len(have) != 2 {
			t.Errorf("%d saved bills", len(have))
		}
		more := append(have, ingest.Bill{ID: "bill:45-1-C-3", Number: "C-3", Title: "Lighthouse Act", Status: "active", Parliament: 45, Session: 1})
		return more, &bills.PartialError{Basic: 1}
	}
	if j := run(t, u, "bills"); j.State != job.Done || count(u, "bill") != 3 || count(u, "act") != 6 || !strings.Contains(j.Detail, "a few may be out of date") {
		t.Fatalf("%+v, bills %d", j, count(u, "bill"))
	}

	// Parliament does not answer: the laws are still updated.
	u.RefreshBills = func(context.Context, *http.Client, []ingest.Bill, func(int, int, string)) ([]ingest.Bill, error) {
		return nil, errNoBills
	}
	if j := run(t, u, "all"); j.State != job.Done || count(u, "bill") != 3 || !strings.Contains(j.Detail, "bills could not be updated") {
		t.Fatalf("%+v, bills %d", j, count(u, "bill"))
	}
	if j := run(t, u, "bills"); j.State != job.Failed || j.Error == "" {
		t.Fatalf("%+v", j)
	}
}

func TestTroubleLeavesTheLibraryAlone(t *testing.T) {
	t.Parallel()
	u, s := setup(t)
	if err := bills.Save(filepath.Join(u.DataDir, BillsFile), testlaw.Bills()); err != nil {
		t.Fatal(err)
	}
	if j := run(t, u, "all"); j.State != job.Done || count(u, "bill") != 2 {
		t.Fatalf("%+v", j)
	}
	s.commit.Store("other")
	small := testlaw.Files(0)
	delete(small, "eng/acts/C-46.xml")
	delete(small, "eng/acts/W-6.xml")
	for _, c := range []struct {
		name, says string
		set        func()
	}{
		{"half a file each time", "one piece", func() { s.fail.Store(3) }},
		{"not a zip", "one piece", func() { s.fail.Store(0); s.zip.Store([]byte("<html>sign in to the hotel network</html>")) }},
		{"laws missing", "failed its checks", func() { s.zip.Store(testlaw.Zip(small)) }},
		{"refused", "refused the request", func() { s.status.Store(429) }},
		{"broken site", "having trouble", func() { s.status.Store(503) }},
		{"offline", "could not reach", func() { s.status.Store(0); u.ZipURL = "http://127.0.0.1:1/zip" }},
	} {
		c.set()
		if j := run(t, u, "laws"); j.State != job.Failed || !strings.Contains(j.Error, c.says) {
			t.Errorf("%s: %+v", c.name, j)
		}
		if count(u, "act") != 4 {
			t.Fatalf("%s: the library changed", c.name)
		}
	}
}

func TestPlainNeverShowsInnards(t *testing.T) {
	t.Parallel()
	for _, err := range []error{errors.New("sql: goroutine 5 panic 0xdead"), context.Canceled, context.DeadlineExceeded, os.ErrPermission,
		&spaceError{1 << 30, 1 << 20}, &StatusError{"github.com", 407}, &StatusError{"github.com", 404}} {
		if s := Plain(err); s == "" || strings.Contains(s, "goroutine") || strings.Contains(s, "0x") || !strings.HasSuffix(s, ".") {
			t.Errorf("%v: %q", err, s)
		}
	}
}
