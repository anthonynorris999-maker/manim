// LawBot Canada: Canadian federal law, searchable on your own computer.
package main

import (
	"archive/zip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"lawbot/internal/bills"
	"lawbot/internal/desktop"
	"lawbot/internal/ingest"
	"lawbot/internal/job"
	"lawbot/internal/server"
	"lawbot/internal/store"
	"lawbot/internal/update"
)

// version is set by scripts/build.sh.
var version = "dev"

const usage = `LawBot Canada

  lawbot                  open the app
  lawbot export           write the pages to a "web" folder beside the app, to change them
  lawbot serve [options]  run without a window (--port --db --data --dev)
  lawbot build [options]  build a law database (--src --out --content --bills)
  lawbot version          show the version
`

func main() {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if cmd == "" {
		if err := runApp(); err != nil {
			text := err.Error()
			if text != desktop.UnzipFirst {
				text = "LawBot could not start.\n\n" + text
			}
			desktop.Alert(text)
			os.Exit(1)
		}
		return
	}
	desktop.AttachConsole()
	var err error
	switch args := os.Args[2:]; strings.TrimLeft(cmd, "-/") {
	case "serve":
		err = serve(args)
	case "build":
		err = build(args)
	case "export":
		err = export()
	case "version":
		fmt.Println("LawBot Canada", version)
	case "help", "h", "?":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// app is one running copy.
type app struct {
	places desktop.Places
	law    *store.Law
	mine   *store.Mine
	jobs   *job.Runner
	srv    *server.Server
	logf   func(string, ...any)
	quit   context.CancelFunc
}

func start(p desktop.Places, web fs.FS, content func() fs.FS, dev bool, logf func(string, ...any), quit context.CancelFunc) (*app, error) {
	a := &app{places: p, law: store.NewLaw(), jobs: job.NewRunner(), logf: logf, quit: quit}
	a.jobs.Log = logf
	var err error
	if a.mine, err = store.OpenMine(filepath.Join(p.Data, "mydata.db")); err != nil {
		return nil, fmt.Errorf("Your notes could not be opened: %w", err)
	}
	up := &update.Updater{Law: a.law, Jobs: a.jobs, DataDir: p.Data, AppDir: p.App, Target: p.Target, Content: content, Logf: logf}
	a.srv = server.New(server.Config{Law: a.law, Mine: a.mine, Web: web, Dev: dev, Version: version, Jobs: a.jobs,
		Update: up.Start, Shortcut: desktop.Shortcut, Quit: quit, Logf: logf})
	return a, nil
}

// openLaw opens the library, or another copy of it when the first is damaged.
// Without one the app starts on the page that downloads it.
func (a *app) openLaw() {
	for _, path := range []string{a.places.Law, a.places.Target, filepath.Join(a.places.App, "lawbot.db")} {
		begin := time.Now()
		err := a.law.Open(path)
		if err == nil {
			a.logf("library %s opened in %d ms", path, time.Since(begin).Milliseconds())
			return
		}
		if !errors.Is(err, store.ErrNoLaw) {
			a.logf("library %s: %v", path, err)
		}
	}
	a.logf("no library yet")
}

// run answers requests until ctx ends, then closes everything in order.
func (a *app) run(ctx context.Context, l net.Listener) error {
	hs := &http.Server{Handler: a.srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		ErrorLog: log.New(logWriter{a.logf}, "", 0)}
	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(l) }()
	var err error
	select {
	case <-ctx.Done():
	case err = <-failed:
	}
	a.jobs.Stop()
	a.srv.CloseLive()
	bye, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	hs.Shutdown(bye)
	hs.Close()
	a.law.Close()
	if e := a.mine.Close(); e != nil {
		a.logf("closing notes: %v", e)
	}
	return err
}

type logWriter struct{ logf func(string, ...any) }

func (w logWriter) Write(p []byte) (int, error) {
	w.logf("http: %s", strings.TrimSpace(string(p)))
	return len(p), nil
}

func newerLibrary(a, b string) bool {
	x, err := store.Inspect(a)
	if err != nil || x.SchemaVersion != store.SchemaVersion {
		return false
	}
	y, err := store.Inspect(b)
	return err != nil || y.SchemaVersion != store.SchemaVersion || x.BuiltAt > y.BuiltAt
}

// ---- the app with its window ----

func runApp() error {
	appDir, err := desktop.AppDir()
	if err != nil {
		return err
	}
	userDir, err := desktop.UserData()
	if err != nil {
		return err
	}
	places, err := desktop.Find(appDir, userDir, newerLibrary)
	if err != nil {
		return err
	}
	if _, err := os.Stat(places.Law); err != nil && desktop.InsideZip(appDir) {
		return errors.New(desktop.UnzipFirst)
	}
	logger, closeLog := desktop.NewLog(places.Data)
	defer closeLog()
	logger.Printf("LawBot %s started in %s, data in %s", version, places.App, places.Data)

	ctx, quit := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer quit()
	window := func(base string) error {
		return desktop.OpenWindow(base+"/", filepath.Join(places.Data, "window"), logger.Printf)
	}

	if base, v, ok := desktop.Running(ctx, server.AppName, places.Data); ok {
		if v == version || !desktop.AskToQuit(ctx, server.AppName, base) {
			logger.Printf("already running at %s", base)
			return window(base)
		}
	}
	l, err := net.Listen("tcp", addr(desktop.Port))
	if err != nil {
		// Either a copy that is still starting up, or a stranger on our port.
		for range 6 {
			if base, _, ok := desktop.Running(ctx, server.AppName, places.Data); ok {
				return window(base)
			}
			time.Sleep(300 * time.Millisecond)
		}
		if l, err = net.Listen("tcp", addr(0)); err != nil {
			return fmt.Errorf("Windows did not let LawBot open its local connection: %w", err)
		}
	}
	defer l.Close()
	update.CleanUp(places.Data)

	web := fs.FS(builtInDir("web"))
	if own := filepath.Join(places.App, "web"); isDir(own) {
		logger.Printf("using the pages in %s", own)
		web = layered{os.DirFS(own), web}
	}
	content := func() fs.FS {
		if own := filepath.Join(places.App, "content"); isDir(own) {
			return os.DirFS(own)
		}
		return builtInDir("content")
	}
	a, err := start(places, web, content, false, logger.Printf, quit)
	if err != nil {
		return err
	}
	a.keepNotes(userDir)

	port := l.Addr().(*net.TCPAddr).Port
	desktop.SavePort(places.Data, port)
	defer desktop.ForgetPort(places.Data)
	// The window needs a moment to appear. The library opens meanwhile, and the
	// page's first request waits until it is there.
	if err := window("http://" + addr(port)); err != nil {
		a.mine.Close()
		return fmt.Errorf("no browser could be opened. LawBot needs Microsoft Edge, Chrome or another browser: %w", err)
	}
	a.openLaw()
	go func() {
		desktop.Lifetime{Live: a.srv.Live, Busy: a.jobs.Running, AfterLast: 45 * time.Second, First: 3 * time.Minute}.Wait(ctx)
		quit()
	}()
	err = a.run(ctx, l)
	logger.Printf("closed")
	return err
}

// keepNotes makes the daily copy of the notes and, when this is a new folder,
// brings the notes along from the folder used last.
func (a *app) keepNotes(userDir string) {
	memo := filepath.Join(userDir, "last-folder.txt")
	portable := false
	if _, err := os.Stat(filepath.Join(a.places.App, "portable.txt")); err == nil {
		portable = true // a copy on a stick leaves nothing behind and takes nothing along
	}
	if !portable {
		if last, err := os.ReadFile(memo); err == nil {
			dir := strings.TrimSpace(string(last))
			from := filepath.Join(dir, "mydata.db")
			if _, err := os.Stat(from); err == nil && dir != a.places.Data && a.mine.Empty() {
				if err := a.mine.Adopt(from); err != nil {
					a.logf("notes from %s: %v", dir, err)
				} else {
					a.logf("notes brought along from %s", dir)
				}
			}
		}
		if err := os.MkdirAll(userDir, 0o755); err == nil {
			os.WriteFile(memo, []byte(a.places.Data+"\n"), 0o644)
		}
	}
	if err := a.mine.DailyCopy(); err != nil {
		a.logf("daily copy of the notes: %v", err)
	}
}

func addr(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// layered looks in own first and in base for what own does not have.
type layered struct{ own, base fs.FS }

func (l layered) Open(name string) (fs.File, error) {
	f, err := l.own.Open(name)
	if err != nil {
		return l.base.Open(name)
	}
	return f, nil
}

// ---- commands ----

func serve(args []string) error {
	f := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := f.Int("port", desktop.Port, "port on this computer")
	dbPath := f.String("db", "lawbot.db", "law database")
	data := f.String("data", "", "folder for personal data (default: beside the database)")
	dev := f.Bool("dev", false, "read web and content from the current folder and cache nothing")
	if err := f.Parse(args); err != nil {
		return err
	}
	db, err := filepath.Abs(*dbPath)
	if err != nil {
		return err
	}
	places := desktop.Places{App: filepath.Dir(db), Data: *data, Law: db, Target: db}
	if places.Data == "" {
		places.Data = filepath.Dir(db)
	}
	if err := os.MkdirAll(places.Data, 0o755); err != nil {
		return err
	}
	web, content := builtInDir("web"), builtInDir("content")
	if *dev {
		web, content = os.DirFS("web"), os.DirFS("content")
	}
	ctx, quit := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer quit()
	l, err := net.Listen("tcp", addr(*port))
	if err != nil {
		return err
	}
	a, err := start(places, web, func() fs.FS { return content }, *dev, log.Printf, quit)
	if err != nil {
		return err
	}
	a.openLaw()
	fmt.Printf("LawBot is on http://%s\n", l.Addr())
	return a.run(ctx, l)
}

func build(args []string) error {
	f := flag.NewFlagSet("build", flag.ContinueOnError)
	src := f.String("src", "", "folder or zip with the official files")
	out := f.String("out", "lawbot.db", "database to write")
	content := f.String("content", "", "folder with the researched content (default: the built-in one)")
	billsFile := f.String("bills", "", "file with bills")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *src == "" {
		return errors.New("say where the official files are: --src FOLDER or --src FILE.zip")
	}
	opt := ingest.Options{Out: *out, Content: builtInDir("content"), Progress: func(step string, pct float64, detail string) {
		fmt.Printf("%5.1f%%  %s  %.70s\n", pct, step, detail)
	}}
	if *content != "" {
		opt.Content = os.DirFS(*content)
	}
	if *billsFile != "" {
		var err error
		if opt.Bills, err = bills.Load(*billsFile); err != nil {
			return err
		}
	}
	source := ingest.DirSource(*src)
	if !isDir(*src) {
		z, closeZip, err := ingest.ZipSource(*src)
		if err != nil {
			return err
		}
		defer closeZip()
		source = z
		if r, err := zip.OpenReader(*src); err == nil {
			opt.SourceCommit = strings.TrimSpace(r.Comment)
			r.Close()
		}
	} else {
		opt.SourceCommit = gitCommit(*src)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep, err := ingest.Build(ctx, source, opt)
	if err != nil {
		return err
	}
	fmt.Println(rep.Counts)
	for _, p := range rep.Problems {
		fmt.Println("problem:", p)
	}
	return nil
}

// gitCommit reads which commit is checked out in a folder, "" when unknown.
func gitCommit(dir string) string {
	head, err := os.ReadFile(filepath.Join(dir, ".git", "HEAD"))
	if err != nil {
		return ""
	}
	h := strings.TrimSpace(string(head))
	if ref, ok := strings.CutPrefix(h, "ref: "); ok {
		b, err := os.ReadFile(filepath.Join(dir, ".git", filepath.FromSlash(ref)))
		if err != nil {
			packed, _ := os.ReadFile(filepath.Join(dir, ".git", "packed-refs"))
			for _, line := range strings.Split(string(packed), "\n") {
				if sha, ok := strings.CutSuffix(strings.TrimSpace(line), " "+ref); ok {
					return sha
				}
			}
			return ""
		}
		h = strings.TrimSpace(string(b))
	}
	return h
}

// export writes the pages beside the program. Files that are already there may
// hold changes, so they are left alone.
func export() error {
	dir, err := desktop.AppDir()
	if err != nil {
		return err
	}
	to := filepath.Join(dir, "web")
	wrote, kept := 0, 0
	web := builtInDir("web")
	err = fs.WalkDir(web, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(to, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := fs.ReadFile(web, name)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			kept++
			return nil
		} else if err != nil {
			return err
		}
		wrote++
		if _, err := f.Write(b); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	})
	if err != nil {
		return fmt.Errorf("could not write the pages to %s: %w", to, err)
	}
	fmt.Printf("Wrote %d files to %s\n", wrote, to)
	if kept > 0 {
		fmt.Printf("Left %d files as they were. Delete the folder and export again for a fresh copy.\n", kept)
	}
	fmt.Println("Close LawBot and open it again to use them.")
	return nil
}
