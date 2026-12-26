// Package server answers the interface: the JSON API described in
// docs/BLUEPRINT.md and the files of the interface itself. It only ever talks to
// this computer.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"lawbot/internal/job"
	"lawbot/internal/store"
)

// AppName is how one copy of the app recognises another.
const AppName = "lawbot-canada"

// Config holds everything the server works with.
type Config struct {
	Law     *store.Law
	Mine    *store.Mine
	Web     fs.FS // the interface
	Dev     bool  // tell the browser to keep nothing
	Version string
	Jobs    *job.Runner

	Update   func(what string) error // starts an update
	Shortcut func() error            // puts a shortcut on the desktop
	Quit     func()                  // closes the app
	Logf     func(format string, args ...any)
}

// Server is the HTTP handler of the app.
type Server struct {
	Config
	mux   map[string]map[string]handler
	files *files

	liveMu   sync.Mutex
	live     int
	lastSeen time.Time // when the last window closed
	stop     chan struct{}
	stopOnce sync.Once
}

type handler func(w http.ResponseWriter, r *http.Request) error

// problem is an error with a status and a sentence for the person.
type problem struct {
	status int
	text   string
}

func (p problem) Error() string { return p.text }

func bad(text string) error { return problem{http.StatusBadRequest, text} }

// New puts the server together.
func New(c Config) *Server {
	if c.Logf == nil {
		c.Logf = func(string, ...any) {}
	}
	if c.Jobs == nil {
		c.Jobs = job.NewRunner()
	}
	s := &Server{Config: c, files: newFiles(c.Web, c.Dev), stop: make(chan struct{})}
	s.mux = map[string]map[string]handler{
		"ping":        {"GET": s.ping},
		"status":      {"GET": s.status},
		"dashboard":   {"GET": s.dashboard},
		"docs":        {"GET": s.docs},
		"doc":         {"GET": s.doc},
		"sections":    {"GET": s.sections},
		"resolve":     {"GET": s.resolve},
		"history":     {"GET": s.history},
		"search":      {"GET": s.search},
		"suggest":     {"GET": s.suggest},
		"ask":         {"GET": s.ask},
		"terms":       {"GET": s.terms},
		"guide":       {"GET": s.guide},
		"questions":   {"GET": s.questions},
		"timeline":    {"GET": s.content("timeline", "{}")},
		"provinces":   {"GET": s.content("provinces", "[]")},
		"parliaments": {"GET": s.content("parliaments", "[]")},
		"programs":    {"GET": s.content("programs", "{}")},

		"me":      {"GET": s.me},
		"star":    {"PUT": s.putStar},
		"note":    {"PUT": s.putNote},
		"folder":  {"GET": s.getFolder, "POST": s.saveFolder, "PUT": s.saveFolder, "DELETE": s.deleteFolder},
		"file":    {"PUT": s.putFile, "DELETE": s.deleteFile},
		"edit":    {"PUT": s.putEdit, "DELETE": s.deleteEdit},
		"entry":   {"POST": s.saveEntry, "PUT": s.saveEntry, "DELETE": s.deleteEntry},
		"setting": {"PUT": s.putSetting},
		"seen":    {"PUT": s.putSeen},
		"backup":  {"GET": s.backup},
		"restore": {"POST": s.restore},

		"update":   {"POST": s.update},
		"job":      {"GET": s.job},
		"live":     {"GET": s.liveStream},
		"quit":     {"POST": s.quit},
		"shortcut": {"POST": s.shortcut},
	}
	return s
}

// Everything the interface needs comes from the app itself. Styles may be set on
// single elements, never as a block, and there are no inline scripts.
const contentPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; style-src-elem 'self'; " +
	"style-src-attr 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; object-src 'none'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if p := recover(); p != nil {
			if p == http.ErrAbortHandler {
				panic(p)
			}
			s.Logf("fault in %s %s: %v\n%s", r.Method, r.URL.Path, p, debug.Stack())
			sendError(w, http.StatusInternalServerError, "Something went wrong inside LawBot. Please try again.")
		}
	}()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", contentPolicy)
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")

	if !ownHost(r.Host) {
		sendError(w, http.StatusForbidden, "LawBot only answers on this computer.")
		return
	}
	name, api := strings.CutPrefix(r.URL.Path, "/api/")
	if !api {
		s.files.serve(w, r)
		return
	}
	if !ownPage(r) {
		sendError(w, http.StatusForbidden, "Another website tried to use LawBot. The request was refused.")
		return
	}
	h.Set("Cache-Control", "no-store")
	methods := s.mux[name]
	if methods == nil {
		sendError(w, http.StatusNotFound, "LawBot does not know that request.")
		return
	}
	method := r.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	fn := methods[method]
	if fn == nil {
		var allow []string
		for m := range methods {
			allow = append(allow, m)
		}
		sort.Strings(allow)
		h.Set("Allow", strings.Join(allow, ", "))
		sendError(w, http.StatusMethodNotAllowed, "LawBot cannot do that with this request.")
		return
	}
	if err := fn(w, r); err != nil {
		s.fail(w, r, err)
	}
}

// ownHost stops websites that point their own name at this computer.
func ownHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

// ownPage reports whether a request comes from our own interface, or from a
// program that is not a browser.
func ownPage(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	origin := r.Header.Get("Origin")
	return origin == "" || strings.EqualFold(origin, "http://"+r.Host)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var p problem
	var input store.ErrBadInput
	switch {
	case r.Context().Err() != nil:
		// The page moved on; nobody is waiting for an answer.
		w.WriteHeader(499)
	case errors.As(err, &p):
		sendError(w, p.status, p.text)
	case errors.As(err, &input):
		sendError(w, http.StatusBadRequest, string(input))
	case errors.Is(err, store.ErrNotFound):
		sendError(w, http.StatusNotFound, "LawBot could not find that. It may have been removed or renamed.")
	case errors.Is(err, store.ErrNoLaw):
		send(w, http.StatusServiceUnavailable, map[string]any{
			"error": "The law is not on this computer yet. Download it first.", "needsData": true})
	default:
		s.Logf("%s %s: %v", r.Method, r.URL, err)
		sendError(w, http.StatusInternalServerError, "LawBot could not read that just now. Please try again.")
	}
}

func sendError(w http.ResponseWriter, status int, text string) {
	send(w, status, map[string]string{"error": text})
}

func send(w http.ResponseWriter, status int, v any) error {
	var js bytes.Buffer
	enc := json.NewEncoder(&js)
	enc.SetEscapeHTML(false) // always sent as JSON, never as a page
	if err := enc.Encode(v); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(js.Bytes())
	return nil
}

func ok(w http.ResponseWriter, v any) error { return send(w, http.StatusOK, v) }

func done(w http.ResponseWriter, err error) error {
	if err != nil {
		return err
	}
	return ok(w, map[string]bool{"ok": true})
}

const (
	maxBody    = 4 << 20
	maxRestore = 256 << 20
)

// readBody reads the JSON a request carries.
func readBody(w http.ResponseWriter, r *http.Request, limit int64, v any) error {
	js, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var big *http.MaxBytesError
	if errors.As(err, &big) {
		return problem{http.StatusRequestEntityTooLarge, "That is too long to save."}
	}
	if err != nil {
		return bad("The request did not arrive completely. Please try again.")
	}
	if raw, ok := v.(*[]byte); ok {
		*raw = js
		return nil
	}
	if err := json.Unmarshal(js, v); err != nil {
		return bad("LawBot did not understand that request.")
	}
	return nil
}

// Live reports how many windows are open and, when there are none, since when.
// The time is zero if there never was one.
func (s *Server) Live() (n int, since time.Time) {
	s.liveMu.Lock()
	defer s.liveMu.Unlock()
	return s.live, s.lastSeen
}

// CloseLive ends the streams, so that the HTTP server can shut down.
func (s *Server) CloseLive() { s.stopOnce.Do(func() { close(s.stop) }) }

func (s *Server) ping(w http.ResponseWriter, r *http.Request) error {
	return ok(w, map[string]string{"app": AppName, "version": s.Version})
}

func (s *Server) view(r *http.Request, fn func(ctx context.Context, law *store.Reader) error) error {
	return s.Law.View(r.Context(), func(law *store.Reader) error { return fn(r.Context(), law) })
}
