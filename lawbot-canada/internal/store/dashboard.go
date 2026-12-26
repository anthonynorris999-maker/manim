package store

import (
	"database/sql"
	"encoding/json"
	"sort"
	"strings"
)

// Dashboard is what /api/dashboard returns. The importer precomputes the heavy
// parts under content key "stats"; whatever is missing there is computed here.
type Dashboard struct {
	Counts         map[string]map[string]int `json:"counts"`
	Topics         []TopicCount              `json:"topics"`
	PassedPerYear  json.RawMessage           `json:"passedPerYear"`
	AmendedPerYear json.RawMessage           `json:"amendedPerYear"`
	Recent         json.RawMessage           `json:"recent"`
	Oldest         json.RawMessage           `json:"oldest"`
	Longest        json.RawMessage           `json:"longest"`
	MostAmended    json.RawMessage           `json:"mostAmended"`
	BillsLatest    json.RawMessage           `json:"billsLatest"`
	BillsByStage   json.RawMessage           `json:"billsByStage"`
	ByDecade       json.RawMessage           `json:"byDecade"`
	Shelf          json.RawMessage           `json:"shelf"`
}

// TopicCount sums up one researched topic.
type TopicCount struct {
	Topic     string `json:"topic"`
	Docs      int    `json:"docs"`
	Questions int    `json:"questions"`
}

// TopicNames lists the researched topics in the order the interface shows them.
var TopicNames = []string{"automotive", "insurance", "business"}

type (
	yearCount  = map[string]int
	shelfEntry struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Words int    `json:"words"`
		Year  int    `json:"year"`
		Topic string `json:"topic"`
	}
	docWords struct {
		Doc   DocRef `json:"doc"`
		Words int    `json:"words"`
	}
	docYear struct {
		Doc  DocRef `json:"doc"`
		Year int    `json:"year"`
	}
	docN struct {
		Doc DocRef `json:"doc"`
		N   int    `json:"n"`
	}
	stageN struct {
		Stage string `json:"stage"`
		N     int    `json:"n"`
	}
	recentChange struct {
		Doc      DocRef  `json:"doc"`
		Date     string  `json:"date"`
		Citation string  `json:"citation"`
		By       *DocRef `json:"by"`
	}
)

// Dashboard answers /api/dashboard. own counts the person's questions by topic.
func (r *Reader) Dashboard(own map[string]int) (*Dashboard, error) {
	r.dash.Lock()
	defer r.dash.Unlock()
	if r.dash.v == nil {
		v, err := r.buildDashboard()
		if err != nil {
			return nil, err
		}
		r.dash.v = v
	}
	d := *r.dash.v
	d.Topics = append([]TopicCount(nil), d.Topics...)
	for i := range d.Topics {
		d.Topics[i].Questions += own[d.Topics[i].Topic]
	}
	return &d, nil
}

func (r *Reader) buildDashboard() (*Dashboard, error) {
	x := r.idx
	d := &Dashboard{Counts: map[string]map[string]int{
		KindAct:     {"total": 0, "in_force": 0, "repealed": 0},
		KindReg:     {"total": 0, "in_force": 0, "repealed": 0},
		KindEnacted: {"total": 0},
		KindBill:    {"total": 0, "law": 0, "active": 0, "died": 0},
		KindProv:    {"total": 0, "in_force": 0, "repealed": 0},
	}}
	docsIn, asked := map[string]int{}, map[string]int{}
	for i := range x.docs {
		doc := &x.docs[i]
		if m := d.Counts[doc.card.Kind]; m != nil {
			m["total"]++
			if doc.card.Kind != KindEnacted {
				m[doc.card.Status]++
			}
		}
		for _, t := range doc.topics {
			docsIn[t.Topic]++
		}
	}
	for i := range x.questions {
		asked[x.questions[i].Topic]++
	}
	for _, t := range TopicNames {
		d.Topics = append(d.Topics, TopicCount{t, docsIn[t], asked[t]})
	}

	stats := map[string]json.RawMessage{}
	if js, err := r.Content("stats"); err != nil {
		return nil, err
	} else if js != nil {
		json.Unmarshal(js, &stats)
	}
	for _, p := range []struct {
		key  string
		into *json.RawMessage
		make func() (any, error)
	}{
		{"passedPerYear", &d.PassedPerYear, r.passedPerYear},
		{"amendedPerYear", &d.AmendedPerYear, r.amendedPerYear},
		{"recent", &d.Recent, r.recentChanges},
		{"oldest", &d.Oldest, r.oldest},
		{"longest", &d.Longest, r.longest},
		{"mostAmended", &d.MostAmended, r.mostAmended},
		{"billsLatest", &d.BillsLatest, r.billsLatest},
		{"billsByStage", &d.BillsByStage, r.billsByStage},
		{"byDecade", &d.ByDecade, r.byDecade},
		{"shelf", &d.Shelf, r.shelf},
	} {
		if js := stats[p.key]; len(js) > 0 && string(js) != "null" {
			*p.into = js
			continue
		}
		v, err := p.make()
		if err != nil {
			return nil, err
		}
		js, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		*p.into = js
	}
	return d, nil
}

// each calls f for documents of a kind and status ("" = any), in title order.
func (x *lawIndex) each(kind, status string, f func(*doc)) {
	for _, i := range x.order {
		if d := &x.docs[i]; d.card.Kind == kind && (status == "" || d.card.Status == status) {
			f(d)
		}
	}
}

func sortedYears(m map[int]int) []int {
	years := make([]int, 0, len(m))
	for y := range m {
		years = append(years, y)
	}
	sort.Ints(years)
	return years
}

func (r *Reader) passedPerYear() (any, error) {
	n := map[int]int{}
	r.idx.each(KindEnacted, "", func(d *doc) {
		if d.card.Year > 0 {
			n[d.card.Year]++
		}
	})
	out := []yearCount{}
	for _, y := range sortedYears(n) {
		out = append(out, yearCount{"year": y, "n": n[y]})
	}
	return out, nil
}

func (r *Reader) byDecade() (any, error) {
	n := map[int]int{}
	r.idx.each(KindAct, "in_force", func(d *doc) {
		if d.card.Year > 0 {
			n[d.card.Year/10*10]++
		}
	})
	out := []yearCount{}
	for _, y := range sortedYears(n) {
		out = append(out, yearCount{"decade": y, "n": n[y]})
	}
	return out, nil
}

func (r *Reader) amendedPerYear() (any, error) {
	acts, regs, years := map[int]int{}, map[int]int{}, map[int]int{}
	for i := range r.idx.docs {
		c := &r.idx.docs[i].card
		if len(c.LastAmended) < 4 {
			continue
		}
		y := 0
		for _, ch := range c.LastAmended[:4] {
			y = y*10 + int(ch-'0')
		}
		switch c.Kind {
		case KindAct:
			acts[y]++
		case KindReg:
			regs[y]++
		default:
			continue
		}
		years[y]++
	}
	out := []yearCount{}
	for _, y := range sortedYears(years) {
		out = append(out, yearCount{"year": y, "acts": acts[y], "regs": regs[y]})
	}
	return out, nil
}

func (r *Reader) shelf() (any, error) {
	out := []shelfEntry{}
	r.idx.each(KindAct, "in_force", func(d *doc) {
		topic := ""
		for _, t := range d.topics {
			if t.Tier == "core" {
				topic = t.Topic
				break
			}
		}
		out = append(out, shelfEntry{d.card.ID, d.card.Title, d.card.Words, d.card.Year, topic})
	})
	return out, nil
}

// top returns the first n Acts in force under an order.
func (r *Reader) top(n int, less func(a, b *doc) bool, ok func(*doc) bool) []*doc {
	var list []*doc
	r.idx.each(KindAct, "in_force", func(d *doc) {
		if ok(d) {
			list = append(list, d)
		}
	})
	sort.SliceStable(list, func(a, b int) bool { return less(list[a], list[b]) })
	return list[:min(n, len(list))]
}

func (r *Reader) oldest() (any, error) {
	out := []docYear{}
	for _, d := range r.top(8, func(a, b *doc) bool { return a.card.Year < b.card.Year }, func(d *doc) bool { return d.card.Year > 0 }) {
		out = append(out, docYear{d.ref(), d.card.Year})
	}
	return out, nil
}

func (r *Reader) longest() (any, error) {
	out := []docWords{}
	for _, d := range r.top(8, func(a, b *doc) bool { return a.card.Words > b.card.Words }, func(d *doc) bool { return true }) {
		out = append(out, docWords{d.ref(), d.card.Words})
	}
	return out, nil
}

func (r *Reader) mostAmended() (any, error) {
	out := []docN{}
	err := r.eachRow(func(rows *sql.Rows) error {
		var rid sql.NullInt64
		var n int
		if err := rows.Scan(&rid, &n); err != nil {
			return err
		}
		if ref := r.refByRid(rid); ref != nil && len(out) < 8 {
			out = append(out, docN{*ref, n})
		}
		return nil
	}, `SELECT dst, count(*) AS n FROM relations WHERE type = 'amends' GROUP BY dst ORDER BY n DESC LIMIT 20`)
	return out, err
}

func (r *Reader) recentChanges() (any, error) {
	out := []recentChange{}
	err := r.eachRow(func(rows *sql.Rows) error {
		var rid, by sql.NullInt64
		var c recentChange
		if err := rows.Scan(&rid, &c.Date, &c.Citation, &by); err != nil {
			return err
		}
		if ref := r.refByRid(rid); ref != nil && len(out) < 40 {
			c.Doc, c.By = *ref, r.refByRid(by)
			out = append(out, c)
		}
		return nil
	}, `SELECT doc, date, citation, by_doc FROM recent_amendments ORDER BY date DESC LIMIT 80`)
	return out, err
}

func (r *Reader) billsLatest() (any, error) {
	var list []*doc
	r.idx.each(KindBill, "", func(d *doc) { list = append(list, d) })
	sort.SliceStable(list, func(a, b int) bool { return list[a].when() > list[b].when() })
	out := []DocCard{}
	for _, d := range list[:min(10, len(list))] {
		out = append(out, d.card)
	}
	return out, nil
}

func (r *Reader) billsByStage() (any, error) {
	n := map[string]int{}
	r.idx.each(KindBill, "active", func(d *doc) {
		if s := strings.TrimSpace(d.card.StatusNote); s != "" {
			n[s]++
		}
	})
	out := []stageN{}
	for s, c := range n {
		out = append(out, stageN{s, c})
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].N != out[b].N {
			return out[a].N > out[b].N
		}
		return out[a].Stage < out[b].Stage
	})
	return out, nil
}
