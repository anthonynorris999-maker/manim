package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"lawbot/internal/job"
	"lawbot/internal/store"
)

// The endpoints for what the person keeps, and those that run the app.

// ident is an id that may arrive as a number or as text.
type ident int64

func (i *ident) UnmarshalJSON(js []byte) error {
	js = bytes.Trim(js, `"`)
	if len(js) == 0 || string(js) == "null" {
		*i = 0
		return nil
	}
	n, err := strconv.ParseInt(string(js), 10, 64)
	*i = ident(n)
	return err
}

func idOf(q url.Values, key string) (int64, error) {
	n, err := strconv.ParseInt(q.Get(key), 10, 64)
	if err != nil {
		return 0, bad("LawBot does not know which item you mean.")
	}
	return n, nil
}

type savedBody struct {
	Target string `json:"target"`
	Title  string `json:"title"`
	Sub    string `json:"sub"`
}

func (b savedBody) saved() store.Saved {
	return store.Saved{Target: b.Target, Title: b.Title, Sub: b.Sub}
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	me, err := s.Mine.Me()
	if err != nil {
		return err
	}
	return ok(w, me)
}

func (s *Server) putStar(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		savedBody
		On bool `json:"on"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	return done(w, s.Mine.SetStar(b.saved(), b.On))
}

func (s *Server) putSeen(w http.ResponseWriter, r *http.Request) error {
	var b savedBody
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	return done(w, s.Mine.SetSeen(b.saved()))
}

func (s *Server) putNote(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		savedBody
		Body string `json:"body"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	return done(w, s.Mine.SetNote(store.Note{Target: b.Target, Title: b.Title, Sub: b.Sub, Body: b.Body}))
}

func (s *Server) getFolder(w http.ResponseWriter, r *http.Request) error {
	id, err := idOf(r.URL.Query(), "id")
	if err != nil {
		return err
	}
	f, err := s.Mine.Folder(id)
	if err != nil {
		return err
	}
	return ok(w, f)
}

func (s *Server) saveFolder(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		ID    ident  `json:"id"`
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	var f *store.Folder
	var err error
	if r.Method == http.MethodPost {
		f, err = s.Mine.AddFolder(b.Name, b.Color)
	} else {
		f, err = s.Mine.UpdateFolder(int64(b.ID), b.Name, b.Color)
	}
	if err != nil {
		return err
	}
	return ok(w, f)
}

func (s *Server) deleteFolder(w http.ResponseWriter, r *http.Request) error {
	id, err := idOf(r.URL.Query(), "id")
	if err != nil {
		return err
	}
	return done(w, s.Mine.DeleteFolder(id))
}

func (s *Server) putFile(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		savedBody
		Folder ident `json:"folder"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	return done(w, s.Mine.File(int64(b.Folder), b.saved()))
}

func (s *Server) deleteFile(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	id, err := idOf(q, "folder")
	if err != nil {
		return err
	}
	return done(w, s.Mine.Unfile(id, q.Get("target")))
}

func (s *Server) putEdit(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Target string          `json:"target"`
		Field  string          `json:"field"`
		Value  json.RawMessage `json:"value"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	return done(w, s.Mine.SetEdit(b.Target, b.Field, b.Value))
}

func (s *Server) deleteEdit(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	return done(w, s.Mine.DeleteEdit(q.Get("target"), q.Get("field")))
}

func (s *Server) saveEntry(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		ID    ident  `json:"id"`
		Type  string `json:"type"`
		Topic string `json:"topic"`
		Title string `json:"title"`
		Body  string `json:"body"`
		Link  string `json:"link"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	if r.Method == http.MethodPost {
		b.ID = 0
	} else if b.ID == 0 {
		return bad("LawBot does not know which item you mean.")
	}
	e, err := s.Mine.SaveEntry(store.Entry{ID: int64(b.ID), Type: b.Type, Topic: b.Topic, Title: b.Title, Body: b.Body, Link: b.Link})
	if err != nil {
		return err
	}
	return ok(w, e)
}

func (s *Server) deleteEntry(w http.ResponseWriter, r *http.Request) error {
	id, err := idOf(r.URL.Query(), "id")
	if err != nil {
		return err
	}
	return done(w, s.Mine.DeleteEntry(id))
}

func (s *Server) putSetting(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		Key   string          `json:"key"`
		Value json.RawMessage `json:"value"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	return done(w, s.Mine.SetSetting(b.Key, b.Value))
}

func (s *Server) backup(w http.ResponseWriter, r *http.Request) error {
	js, err := s.Mine.Backup()
	if err != nil {
		return err
	}
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="lawbot-backup-`+time.Now().Format("2006-01-02")+`.json"`)
	h.Set("Content-Length", strconv.Itoa(len(js)))
	w.Write(js)
	return nil
}

func (s *Server) restore(w http.ResponseWriter, r *http.Request) error {
	var js []byte
	if err := readBody(w, r, maxRestore, &js); err != nil {
		return err
	}
	return done(w, s.Mine.Restore(js))
}

func (s *Server) update(w http.ResponseWriter, r *http.Request) error {
	var b struct {
		What string `json:"what"`
	}
	if err := readBody(w, r, maxBody, &b); err != nil {
		return err
	}
	switch b.What {
	case "laws", "bills", "all":
	default:
		return bad("Choose what to update: the laws, the bills or everything.")
	}
	if s.Update == nil {
		return problem{http.StatusNotImplemented, "This copy of LawBot cannot update itself."}
	}
	err := s.Update(b.What)
	if errors.Is(err, job.ErrBusy) {
		return problem{http.StatusConflict, err.Error()}
	} else if err != nil {
		return err
	}
	return send(w, http.StatusAccepted, s.Jobs.Now())
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) error { return ok(w, s.Jobs.Now()) }

func (s *Server) shortcut(w http.ResponseWriter, r *http.Request) error {
	if s.Shortcut == nil {
		return problem{http.StatusNotImplemented, "A shortcut can only be made on Windows."}
	}
	if err := s.Shortcut(); err != nil {
		s.Logf("shortcut: %v", err)
		return problem{http.StatusInternalServerError, "The shortcut could not be made: " + err.Error()}
	}
	return done(w, nil)
}

func (s *Server) quit(w http.ResponseWriter, r *http.Request) error {
	if s.Quit == nil {
		return problem{http.StatusNotImplemented, "This copy of LawBot is closed from where it was started."}
	}
	if err := done(w, nil); err != nil {
		return err
	}
	http.NewResponseController(w).Flush()
	time.AfterFunc(150*time.Millisecond, s.Quit)
	return nil
}

const keepAlive = 15 * time.Second

// liveStream keeps the app running while a window is open and reports updates.
func (s *Server) liveStream(w http.ResponseWriter, r *http.Request) error {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	if r.Method == http.MethodHead {
		return nil
	}
	s.liveMu.Lock()
	s.live++
	s.liveMu.Unlock()
	defer func() {
		s.liveMu.Lock()
		s.live--
		s.lastSeen = time.Now()
		s.liveMu.Unlock()
	}()
	jobs, end := s.Jobs.Watch()
	defer end()
	out := http.NewResponseController(w)
	tick := time.NewTicker(keepAlive)
	defer tick.Stop()
	fmt.Fprint(w, "retry: 1500\n\n")
	for {
		var err error
		select {
		case <-r.Context().Done():
			return nil
		case <-s.stop:
			return nil
		case j := <-jobs:
			js, _ := json.Marshal(j)
			_, err = fmt.Fprintf(w, "data: %s\n\n", js)
		case <-tick.C:
			_, err = fmt.Fprint(w, ": still here\n\n")
		}
		if err == nil {
			err = out.Flush()
		}
		if err != nil {
			return nil // the window is gone
		}
	}
}
