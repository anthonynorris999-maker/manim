package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	yes := func(a, b string) bool { return true }
	no := func(a, b string) bool { return false }
	app, user := t.TempDir(), filepath.Join(t.TempDir(), "LawBot Canada")

	p, err := Find(app, user, yes)
	if err != nil || p.Data != user || p.Law != filepath.Join(user, lawFile) || p.Special {
		t.Fatalf("empty app folder: %+v, %v", p, err)
	}
	write(t, filepath.Join(app, lawFile), "x")
	p, err = Find(app, user, yes)
	if err != nil || p.Data != app || p.Target != filepath.Join(app, lawFile) || !p.Special {
		t.Fatalf("library beside the app: %+v, %v", p, err)
	}
	// A folder that cannot be written to, such as a DVD: the notes and updates go
	// to the user's folder, the library is still read from where it is.
	writable = func(dir string) bool { return dir != app && Writable(dir) }
	defer func() { writable = Writable }()
	if p, _ = Find(app, user, no); p.Data != user || p.Law != filepath.Join(app, lawFile) || p.Target != filepath.Join(user, lawFile) {
		t.Fatalf("read-only app folder: %+v", p)
	}
	write(t, filepath.Join(user, lawFile), "newer")
	if p, _ = Find(app, user, no); p.Law != filepath.Join(user, lawFile) {
		t.Fatalf("the updated library should win: %+v", p)
	}
	portable := t.TempDir()
	write(t, filepath.Join(portable, portableFile), "")
	if p, _ = Find(portable, user, yes); p.Data != portable {
		t.Fatalf("portable: %+v", p)
	}
}

func TestInsideZip(t *testing.T) {
	dir := t.TempDir() // below the folder for temporary files, as Windows does it
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	if !InsideZip(dir) {
		t.Error("a lone program in the temporary folder was not recognised")
	}
	write(t, filepath.Join(dir, lawFile), "x")
	if InsideZip(dir) {
		t.Error("a complete folder was taken for a zip")
	}
}

func TestShortcutFile(t *testing.T) {
	got := string(shortcutFile(`C:\Program Files\LawBot #1\LawBot Canada.exe`))
	for _, want := range []string{"[InternetShortcut]\r\n", "URL=file:///C:/Program%20Files/LawBot%20%231/LawBot%20Canada.exe\r\n",
		"WorkingDirectory=C:\\Program Files\\LawBot #1\r\n", "IconFile=C:\\Program Files\\LawBot #1\\LawBot Canada.exe\r\nIconIndex=0"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	b := shortcutFile(`C:\Users\René #1\LawBot Canada.exe`)
	if !bytes.HasPrefix(b, []byte{0xff, 0xfe}) {
		t.Fatal("a path with accents must be written as UTF-16")
	}
	units := make([]uint16, len(b)/2-1)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2+2*i:])
	}
	if got := string(utf16.Decode(units)); !strings.Contains(got, "URL=file:///C:/Users/René%20%231/LawBot%20Canada.exe\r\n") {
		t.Errorf("shortcut %q", got)
	}
}

func TestRunningAndQuit(t *testing.T) {
	var gone atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gone.Load() {
			http.Error(w, "", 500)
			return
		}
		if r.URL.Path == "/api/quit" {
			gone.Store(true)
		}
		w.Write([]byte(`{"app":"x","version":"9"}`))
	}))
	defer s.Close()
	ctx := context.Background()
	if v, ok := ping(ctx, "x", s.URL); !ok || v != "9" {
		t.Fatal("not recognised")
	}
	if _, ok := ping(ctx, "y", s.URL); ok {
		t.Fatal("a stranger was taken for the app")
	}
	if !AskToQuit(ctx, "x", s.URL) {
		t.Fatal("did not quit")
	}
}

func TestLifetime(t *testing.T) {
	t.Parallel()
	var open atomic.Int32
	var busy atomic.Bool
	var closed atomic.Int64
	l := Lifetime{Live: func() (int, time.Time) {
		if c := closed.Load(); c > 0 {
			return int(open.Load()), time.Unix(0, c)
		}
		return int(open.Load()), time.Time{}
	}, Busy: busy.Load, AfterLast: 80 * time.Millisecond, First: 5 * time.Second}
	over := make(chan bool)
	stays := func(what string) {
		t.Helper()
		select {
		case <-over:
			t.Fatal("closed too early: " + what)
		case <-time.After(300 * time.Millisecond):
		}
	}
	open.Store(1)
	go func() { l.Wait(context.Background()); close(over) }()
	stays("a window is open")
	busy.Store(true)
	open.Store(0)
	closed.Store(time.Now().UnixNano())
	stays("an update is running")
	busy.Store(false)
	select {
	case <-over:
	case <-time.After(3 * time.Second):
		t.Fatal("did not close")
	}
}

func TestLogRotates(t *testing.T) {
	dir := t.TempDir()
	l, closeLog := NewLog(dir)
	line := strings.Repeat("x", 1000)
	for range 1200 {
		l.Print(line)
	}
	closeLog()
	for _, n := range []string{"lawbot.log", "lawbot.log.old"} {
		if st, err := os.Stat(filepath.Join(dir, n)); err != nil || st.Size() > maxLog {
			t.Errorf("%s: %v", n, err)
		}
	}
}
