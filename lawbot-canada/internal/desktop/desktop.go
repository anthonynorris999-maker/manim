// Package desktop makes the app behave like one: its own window, one copy at a
// time, a sensible place for its files, and a shortcut.
package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Title is the name people see.
const Title = "LawBot Canada"

// windowArgs opens a page in a window of its own, without tabs or address bar.
func windowArgs(url, profile string) []string {
	return []string{"--app=" + url, "--user-data-dir=" + profile, "--window-size=1440,920", "--no-first-run",
		"--no-default-browser-check", "--disable-features=Translate", "--hide-crash-restore-bubble"}
}

// OpenWindow shows url in an app window when a suitable browser is installed,
// and in the usual browser otherwise. profile is a folder for the window's own
// settings. The browser keeps running when this program ends.
func OpenWindow(url, profile string, logf func(string, ...any)) error {
	for _, exe := range browsers() {
		cmd := exec.Command(exe, windowArgs(url, profile)...)
		detach(cmd)
		if err := cmd.Start(); err != nil {
			logf("window: %s: %v", exe, err)
			continue
		}
		logf("window: opened with %s", exe)
		go cmd.Wait()
		return nil
	}
	logf("window: no Edge or Chrome found, using the default browser")
	return openDefault(url)
}

func existing(paths ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range paths {
		if p == "" || seen[strings.ToLower(p)] {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			seen[strings.ToLower(p)] = true
			out = append(out, p)
		}
	}
	return out
}

// ---- where things are ----

// Places says which folders and files to use.
type Places struct {
	App     string // folder of the program
	Data    string // personal data, log, settings of the window
	Law     string // library to open; may not exist yet
	Target  string // where an updated library is written
	Special bool   // Data is beside the program: a copy that is carried around
}

const (
	lawFile      = "lawbot.db"
	portableFile = "portable.txt"
)

// Find chooses the folders. userData is the folder the system sets aside for
// this app. newer reports whether library a is newer than b; both exist.
func Find(app, userData string, newer func(a, b string) bool) (Places, error) {
	p := Places{App: app, Data: userData}
	beside := filepath.Join(app, lawFile)
	hasLaw := isFile(beside)
	appWritable := false
	if hasLaw || isFile(filepath.Join(app, portableFile)) {
		appWritable = writable(app)
	}
	if appWritable {
		p.Data, p.Special = app, true
	}
	if err := os.MkdirAll(p.Data, 0o755); err != nil {
		return p, fmt.Errorf("LawBot cannot make its folder %s: %w", p.Data, err)
	}
	if !p.Special && !Writable(p.Data) {
		return p, fmt.Errorf("LawBot cannot write to its folder %s", p.Data)
	}
	p.Target = filepath.Join(p.Data, lawFile)
	p.Law = p.Target
	if !p.Special && hasLaw && (!isFile(p.Target) || newer(beside, p.Target)) {
		p.Law = beside
	}
	return p, nil
}

// InsideZip reports whether the program was started from inside a zip file.
// Windows then unpacks the program alone into its folder for temporary files,
// without the library beside it.
func InsideZip(app string) bool {
	in := func(dir string) bool {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		rel, err := filepath.Rel(dir, app)
		return dir != "" && err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return !isFile(filepath.Join(app, lawFile)) && (in(os.TempDir()) || strings.Contains(strings.ToLower(filepath.ToSlash(app)), ".zip/"))
}

// UnzipFirst is what to tell the person then.
const UnzipFirst = "LawBot was started from inside the zip file, where it cannot find the law.\n\n" +
	"1. Close this message.\n2. Right-click the zip file and choose \"Extract All\".\n" +
	"3. Open the new \"LawBot Canada\" folder and start LawBot Canada from there."

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && (filepath.Base(p) != lawFile || st.Size() > 0)
}

var writable = Writable // replaced in tests

// Writable reports whether files can be made in a folder, by making one.
func Writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".lawbot-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	return os.Remove(name) == nil
}

// AppDir is the folder the program was started from, symbolic links resolved.
func AppDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe), nil
}

// ---- one copy at a time ----

// Port is where the app listens when nothing else has it.
const Port = 47615

const portFile = "port.txt"

// Running looks for a copy of the app that is already at work on this data and
// returns its address and version.
func Running(ctx context.Context, app, data string) (base, version string, ok bool) {
	ports := []int{}
	if js, err := os.ReadFile(filepath.Join(data, portFile)); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(string(js))); err == nil && n > 0 && n < 65536 {
			ports = append(ports, n)
		}
	}
	if len(ports) == 0 || ports[0] != Port {
		ports = append(ports, Port)
	}
	for _, n := range ports {
		base := "http://127.0.0.1:" + strconv.Itoa(n)
		if v, ok := ping(ctx, app, base); ok {
			return base, v, true
		}
	}
	return "", "", false
}

// local never uses a proxy: these requests stay on this computer.
var local = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 1500 * time.Millisecond}

func ping(ctx context.Context, app, base string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/ping", nil)
	if err != nil {
		return "", false
	}
	res, err := local.Do(req)
	if err != nil {
		return "", false
	}
	defer res.Body.Close()
	var a struct{ App, Version string }
	if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&a) != nil || a.App != app {
		return "", false
	}
	return a.Version, true
}

// AskToQuit closes another copy and waits until it is gone.
func AskToQuit(ctx context.Context, app, base string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/quit", nil)
	if err != nil {
		return false
	}
	if res, err := local.Do(req); err != nil {
		return false
	} else if res.Body.Close(); res.StatusCode != http.StatusOK {
		return false
	}
	for range 50 {
		time.Sleep(100 * time.Millisecond)
		if _, ok := ping(ctx, app, base); !ok {
			return true
		}
	}
	return false
}

// SavePort remembers where this copy listens; ForgetPort takes that back.
func SavePort(data string, port int) error {
	return os.WriteFile(filepath.Join(data, portFile), []byte(strconv.Itoa(port)+"\n"), 0o644)
}

// ForgetPort removes what SavePort wrote.
func ForgetPort(data string) { os.Remove(filepath.Join(data, portFile)) }

// ---- how long to stay ----

// Lifetime decides when the app may close by itself.
type Lifetime struct {
	Live      func() (open int, since time.Time) // windows open, and when the last one closed
	Busy      func() bool                        // an update is at work
	AfterLast time.Duration                      // wait this long after the last window closed
	First     time.Duration                      // wait this long for the first window
}

// Wait returns when the app is no longer needed or ctx ends.
func (l Lifetime) Wait(ctx context.Context) {
	started := time.Now()
	tick := time.NewTicker(min(time.Second, l.AfterLast/4+time.Millisecond))
	defer tick.Stop()
	last := started
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		now := time.Now()
		// After the computer slept, give the windows time to connect again.
		// Round(0) compares wall clocks, which go on during sleep.
		if gap := now.Round(0).Sub(last.Round(0)); gap > 20*time.Second {
			started = now
		}
		last = now
		open, since := l.Live()
		if open > 0 || l.Busy() {
			if l.Busy() {
				started = now // the wait begins when the work is done
			}
			continue
		}
		if since.IsZero() {
			if now.Sub(started) > l.First {
				return
			}
			continue
		}
		if now.Sub(since) > l.AfterLast && now.Sub(started) > l.AfterLast {
			return
		}
	}
}
