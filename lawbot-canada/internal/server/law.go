package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"lawbot/internal/store"
)

// The endpoints that read the law.

func list(q url.Values, key string) []string {
	var out []string
	for _, v := range strings.Split(q.Get(key), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func number(q url.Values, key string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(q.Get(key)))
	if err != nil {
		return def
	}
	return n
}

func need(q url.Values, key, what string) (string, error) {
	v := strings.TrimSpace(q.Get(key))
	if v == "" {
		return "", bad("Say which " + what + " to open.")
	}
	return v, nil
}

func (s *Server) stars(cards []store.DocCard) error {
	if len(cards) == 0 {
		return nil
	}
	set, err := s.Mine.StarSet()
	if err != nil {
		return err
	}
	for i := range cards {
		cards[i].Starred = set[cards[i].ID]
	}
	return nil
}

// layered adds the personal layer to questions.
func (s *Server) layered(items []store.Question) error {
	if len(items) == 0 {
		return nil
	}
	all, err := s.Mine.Layers("q:")
	if err != nil {
		return err
	}
	for i := range items {
		if items[i].User = all["q:"+items[i].ID]; items[i].User == nil {
			items[i].User = &store.UserLayer{Edits: map[string]json.RawMessage{}, Folders: []int64{}}
		}
	}
	return nil
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) error {
	out := struct {
		Version string       `json:"version"`
		Ready   bool         `json:"ready"`
		Data    store.Status `json:"data"`
		Job     any          `json:"job"`
	}{Version: s.Version, Data: store.EmptyStatus(), Job: s.Jobs.Now()}
	s.view(r, func(_ context.Context, law *store.Reader) error {
		out.Ready, out.Data = true, law.Status()
		return nil
	})
	return ok(w, out)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request) error {
	mine, err := s.Mine.OwnQuestions()
	if err != nil {
		return err
	}
	own := map[string]int{}
	for _, q := range mine {
		own[q.Topic]++
	}
	var out *store.Dashboard
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out, err = law.Dashboard(own)
		return err
	}); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) docs(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	var out *store.DocList
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out, err = law.Docs(store.DocsParams{Kinds: list(q, "kind"), Topics: list(q, "topic"), Tiers: list(q, "tier"),
			Statuses: list(q, "status"), Parls: list(q, "parl"), Letter: q.Get("letter"), From: q.Get("from"), To: q.Get("to"),
			Q: q.Get("q"), Sort: q.Get("sort"), Page: number(q, "page", 1), Per: number(q, "per", 0)})
		return err
	}); err != nil {
		return err
	}
	if err := s.stars(out.Items); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) doc(w http.ResponseWriter, r *http.Request) error {
	id, err := need(r.URL.Query(), "id", "law")
	if err != nil {
		return err
	}
	var out *store.DocPage
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out, err = law.Doc(id)
		return err
	}); err != nil {
		return err
	}
	if out.User, err = s.Mine.Layer(out.Doc.ID); err != nil {
		return err
	}
	out.Doc.Starred = out.User.Starred
	return ok(w, out)
}

func (s *Server) sections(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	id, err := need(q, "doc", "law")
	if err != nil {
		return err
	}
	out := struct {
		Total int                `json:"total"`
		Items []store.SectionRow `json:"items"`
	}{}
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out.Total, out.Items, err = law.Sections(id, number(q, "from", 0), number(q, "n", 40))
		return err
	}); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	id, err := need(q, "doc", "law")
	if err != nil {
		return err
	}
	var out struct {
		Ord    int    `json:"ord"`
		Anchor string `json:"anchor"`
	}
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out.Ord, out.Anchor, err = law.Resolve(id, q.Get("section"))
		return err
	}); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) error {
	id, err := need(r.URL.Query(), "doc", "law")
	if err != nil {
		return err
	}
	var items []store.HistoryItem
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		items, err = law.History(id)
		return err
	}); err != nil {
		return err
	}
	return ok(w, map[string]any{"items": items})
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	var out *store.SearchResult
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out, err = law.Search(store.SearchParams{Q: q.Get("q"), Kinds: list(q, "kind"), Topics: list(q, "topic"),
			Statuses: list(q, "status"), Doc: strings.TrimSpace(q.Get("doc")), Page: number(q, "page", 1), Per: number(q, "per", 0)})
		return err
	}); err != nil {
		return err
	}
	if err := s.stars(out.Titles); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) suggest(w http.ResponseWriter, r *http.Request) error {
	mine, err := s.Mine.OwnQuestions()
	if err != nil {
		return err
	}
	var out *store.Suggestions
	if err := s.view(r, func(_ context.Context, law *store.Reader) error {
		out = law.Suggest(r.URL.Query().Get("q"), mine)
		return nil
	}); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request) error {
	mine, err := s.Mine.OwnQuestions()
	if err != nil {
		return err
	}
	var out *store.Answers
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out, err = law.Ask(r.URL.Query().Get("q"), mine)
		return err
	}); err != nil {
		return err
	}
	if err := s.layered(out.Questions); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) terms(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	out := struct {
		Total int          `json:"total"`
		Items []store.Term `json:"items"`
	}{}
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out.Total, out.Items, err = law.Terms(q.Get("q"), number(q, "page", 1), number(q, "per", 0))
		return err
	}); err != nil {
		return err
	}
	return ok(w, out)
}

func (s *Server) guide(w http.ResponseWriter, r *http.Request) error {
	topic, err := need(r.URL.Query(), "topic", "rundown")
	if err != nil {
		return err
	}
	known := false
	for _, t := range store.TopicNames {
		known = known || t == topic
	}
	if !known {
		return store.ErrNotFound
	}
	mine, err := s.Mine.OwnQuestions()
	if err != nil {
		return err
	}
	user, err := s.Mine.Layers("g:" + topic)
	if err != nil {
		return err
	}
	var out map[string]any
	if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
		out, err = law.Guide(topic)
		return err
	}); err != nil {
		return err
	}
	if n, isInt := out["questions"].(int); isInt {
		for _, q := range mine {
			if q.Topic == topic {
				n++
			}
		}
		out["questions"] = n
	}
	out["user"] = user
	return ok(w, out)
}

func (s *Server) questions(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	mine, err := s.Mine.OwnQuestions()
	if err != nil {
		return err
	}
	var out *store.QuestionList
	if err := s.view(r, func(_ context.Context, law *store.Reader) error {
		out = law.Questions(q.Get("topic"), q.Get("group"), q.Get("q"), number(q, "page", 1), number(q, "per", 0), mine)
		return nil
	}); err != nil {
		return err
	}
	if err := s.layered(out.Items); err != nil {
		return err
	}
	return ok(w, out)
}

// content passes a researched file on as it is.
func (s *Server) content(key, empty string) handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		var js json.RawMessage
		if err := s.view(r, func(_ context.Context, law *store.Reader) (err error) {
			js, err = law.Content(key)
			return err
		}); err != nil {
			return err
		}
		if len(js) == 0 {
			js = json.RawMessage(empty)
		}
		return ok(w, js)
	}
}
