package store

// Reads behind the HTTP API, one function per endpoint. Lists of documents and
// terms come from the maps loaded at start (law.go), so SQL is only used for
// text and relations. All queries use the indexes in schema.go: no others needed.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Status is the data part of /api/status.
type Status struct {
	LawsCurrentTo  string         `json:"lawsCurrentTo"`
	BillsCurrentTo string         `json:"billsCurrentTo"`
	BuiltAt        string         `json:"builtAt"`
	SourceCommit   string         `json:"sourceCommit"`
	Counts         map[string]int `json:"counts"`
}

// EmptyStatus is what /api/status shows before there is a library.
func EmptyStatus() Status {
	return Status{Counts: map[string]int{"act": 0, "reg": 0, "enacted": 0, "bill": 0, "prov": 0, "sections": 0, "terms": 0, "questions": 0}}
}

// Status returns dates and totals.
func (r *Reader) Status() Status {
	x := r.idx
	s := EmptyStatus()
	s.LawsCurrentTo, s.BillsCurrentTo = x.meta["laws_current_to"], x.meta["bills_current_to"]
	s.BuiltAt, s.SourceCommit = x.meta["built_at"], x.meta["source_commit"]
	for i := range x.docs {
		s.Counts[x.docs[i].card.Kind]++
	}
	s.Counts["sections"], s.Counts["terms"], s.Counts["questions"] = x.nSec, len(x.terms), len(x.questions)
	return s
}

// ---- lists of documents ----

// DocsParams filters and sorts /api/docs.
type DocsParams struct {
	Kinds, Topics, Tiers, Statuses, Parls []string
	Letter, From, To, Q, Sort             string
	Page, Per                             int
}

// DocList is what /api/docs returns.
type DocList struct {
	Total   int            `json:"total"`
	Page    int            `json:"page"`
	Per     int            `json:"per"`
	Items   []DocCard      `json:"items"`
	Letters map[string]int `json:"letters"`
}

// Docs answers /api/docs.
func (r *Reader) Docs(p DocsParams) (*DocList, error) {
	x := r.idx
	p.Page, p.Per = clampPage(p.Page, p.Per, 60, 500)
	out := &DocList{Page: p.Page, Per: p.Per, Items: []DocCard{}, Letters: map[string]int{}}
	want := newDocFilter(p.Kinds, p.Topics, p.Statuses)
	tiers := newDocFilter(p.Tiers, nil, nil).kinds
	parls := newDocFilter(p.Parls, nil, nil).kinds
	letter := strings.ToUpper(strings.TrimSpace(p.Letter))
	var match map[int32]float64
	if strings.TrimSpace(p.Q) != "" {
		var err error
		if match, err = r.matchDocs(p.Q); err != nil {
			return nil, err
		}
	}
	var found []int32
	for _, i := range x.order {
		d := &x.docs[i]
		if !want.kind(d) || !want.status(d) || !want.topic(d) || !d.inTier(want.topics, tiers) || !d.inYears(p.From, p.To) {
			continue
		}
		if parls != nil && !parls[strconv.Itoa(d.card.Parliament)] &&
			!parls[strconv.Itoa(d.card.Parliament)+"-"+strconv.Itoa(d.card.Session)] {
			continue
		}
		if match != nil {
			if _, ok := match[i]; !ok {
				continue
			}
		}
		out.Letters[d.letter]++
		if letter != "" && d.letter != letter {
			continue
		}
		found = append(found, i)
	}
	x.sortDocs(found, p.Sort, match)
	out.Total = len(found)
	for _, i := range found[min((p.Page-1)*p.Per, len(found)):min(p.Page*p.Per, len(found))] {
		out.Items = append(out.Items, x.docs[i].cardIn(want.topics))
	}
	return out, nil
}

func (x *lawIndex) sortDocs(list []int32, by string, match map[int32]float64) {
	var less func(a, b *doc) bool
	switch by {
	case "newest":
		less = func(a, b *doc) bool { return a.when() > b.when() }
	case "oldest":
		less = func(a, b *doc) bool { return a.when() < b.when() && a.when() != "" || b.when() == "" && a.when() != "" }
	case "amended":
		less = func(a, b *doc) bool { return a.card.LastAmended > b.card.LastAmended }
	case "longest":
		less = func(a, b *doc) bool { return a.card.Words > b.card.Words }
	case "":
		if match != nil { // no order asked for: best match first
			sort.SliceStable(list, func(a, b int) bool { return match[list[a]] > match[list[b]] })
		}
		return
	default:
		return // x.order is already by title
	}
	sort.SliceStable(list, func(a, b int) bool { return less(&x.docs[list[a]], &x.docs[list[b]]) })
}

// when is a sortable date: the exact one when known, else the year.
func (d *doc) when() string {
	if d.card.EnactedOn != "" {
		return d.card.EnactedOn
	}
	if d.card.Year > 0 {
		return strconv.Itoa(d.card.Year)
	}
	return ""
}

func (d *doc) inYears(from, to string) bool {
	if from == "" && to == "" {
		return true
	}
	w := d.when()
	if w == "" {
		return false
	}
	return (from == "" || w >= from[:min(len(from), len(w))]) && (to == "" || w[:min(len(to), len(w))] <= to)
}

func (d *doc) inTier(topics, tiers map[string]bool) bool {
	if tiers == nil {
		return true
	}
	for _, t := range d.topics {
		if tiers[t.Tier] && (topics == nil || topics[t.Topic]) {
			return true
		}
	}
	return false
}

// cardIn returns the card with the reasons it belongs to the topic being listed.
func (d *doc) cardIn(topics map[string]bool) DocCard {
	c := d.card
	for _, t := range d.topics {
		if topics[t.Topic] {
			c.Tier, c.Group, c.Why = t.Tier, t.Group, t.Why
			break
		}
	}
	return c
}

// matchDocs finds documents by the words of their names and citations.
func (r *Reader) matchDocs(raw string) (map[int32]float64, error) {
	x := r.idx
	q := x.parse(raw)
	out := map[int32]float64{}
	if len(q.toks) == 0 {
		return out, nil
	}
	for n, i := range x.titles(q, len(x.docs), func(*doc) bool { return true }) {
		out[i] = 1000 + 1/float64(n+1)
	}
	// Long titles and sponsors, with the last word as a prefix.
	var expr strings.Builder
	for i, t := range q.toks[:min(len(q.toks), maxUnits)] {
		if i > 0 {
			expr.WriteString(" AND ")
		}
		ftsPhrase(&expr, []string{t.Word})
		if i == len(q.toks)-1 && q.typing && len(t.Word) > 1 {
			expr.WriteByte('*')
		}
	}
	err := r.eachRow(func(rows *sql.Rows) error {
		var rid int64
		var rank float64
		if err := rows.Scan(&rid, &rank); err != nil {
			return err
		}
		if i, ok := x.byRid[rid]; ok {
			if _, have := out[i]; !have {
				out[i] = -rank
			}
		}
		return nil
	}, `SELECT rowid, rank FROM docs_fts WHERE docs_fts MATCH ?`, expr.String())
	if err != nil {
		return nil, err
	}
	want := Fold(raw)
	if len(want) >= 3 {
		for i := range x.docs {
			if s := x.docs[i].card.Sponsor; s != "" && strings.Contains(Fold(s), want) {
				if _, have := out[int32(i)]; !have {
					out[int32(i)] = 0
				}
			}
		}
	}
	return out, nil
}

// ---- one document ----

// DocFull is a card plus what only the document page shows.
type DocFull struct {
	DocCard
	Minister        string          `json:"minister"`
	CurrentTo       string          `json:"currentTo"`
	SourceURL       string          `json:"sourceUrl"`
	OfficialSummary string          `json:"officialSummary"`
	Extra           json.RawMessage `json:"extra"`
}

// RecentAmendment is one line of a document's recent changes.
type RecentAmendment struct {
	Citation string  `json:"citation"`
	Date     string  `json:"date"`
	Doc      *DocRef `json:"doc"`
}

// DocPage is what /api/doc returns, except for the personal layer.
type DocPage struct {
	Doc       DocFull           `json:"doc"`
	Toc       []TocItem         `json:"toc"`
	Summary   Summary           `json:"summary"`
	Enabling  []DocRef          `json:"enabling"`
	Regs      []DocRef          `json:"regs"`
	AmendedBy []DocRef          `json:"amendedBy"`
	Amends    []DocRef          `json:"amends"`
	Enacts    []DocRef          `json:"enacts"`
	EnactedBy []DocRef          `json:"enactedBy"`
	Bill      *DocRef           `json:"bill"`
	Recent    []RecentAmendment `json:"recent"`
	Topics    []DocTopic        `json:"topics"`
	User      *UserLayer        `json:"user"`
}

func (r *Reader) find(id string) (*doc, error) {
	i, ok := r.idx.byID[id]
	if !ok {
		return nil, ErrNotFound
	}
	return &r.idx.docs[i], nil
}

// Doc answers /api/doc.
func (r *Reader) Doc(id string) (*DocPage, error) {
	d, err := r.find(id)
	if err != nil {
		return nil, err
	}
	p := &DocPage{Toc: []TocItem{}, Enabling: []DocRef{}, Regs: []DocRef{}, AmendedBy: []DocRef{}, Amends: []DocRef{},
		Enacts: []DocRef{}, EnactedBy: []DocRef{}, Recent: []RecentAmendment{}, Topics: []DocTopic{}}
	p.Doc.DocCard = d.card
	p.Topics = append(p.Topics, d.topics...)
	var extra string
	err = r.db.QueryRowContext(r.ctx, `SELECT minister, current_to, source_url, official_summary, extra FROM docs WHERE rid = ?`, d.rid).
		Scan(&p.Doc.Minister, &p.Doc.CurrentTo, &p.Doc.SourceURL, &p.Doc.OfficialSummary, &extra)
	if err != nil {
		return nil, err
	}
	p.Doc.Extra = json.RawMessage("{}")
	if json.Valid([]byte(extra)) && strings.HasPrefix(strings.TrimSpace(extra), "{") {
		p.Doc.Extra = json.RawMessage(extra)
	}
	if err := r.eachRow(func(rows *sql.Rows) error {
		var t TocItem
		if err := rows.Scan(&t.Ord, &t.Kind, &t.Level, &t.Label, &t.Title, &t.Anchor); err != nil {
			return err
		}
		p.Toc = append(p.Toc, t)
		return nil
	}, `SELECT ord, kind, level, label, title, anchor FROM sections WHERE doc = ? ORDER BY ord`, d.rid); err != nil {
		return nil, err
	}
	if err := r.fillFlags(d, p.Toc); err != nil {
		return nil, err
	}
	if err := r.relations(d, p); err != nil {
		return nil, err
	}
	if err := r.eachRow(func(rows *sql.Rows) error {
		var a RecentAmendment
		var by sql.NullInt64
		if err := rows.Scan(&a.Citation, &a.Date, &by); err != nil {
			return err
		}
		a.Doc = r.refByRid(by)
		p.Recent = append(p.Recent, a)
		return nil
	}, `SELECT citation, date, by_doc FROM recent_amendments WHERE doc = ? ORDER BY date DESC, citation`, d.rid); err != nil {
		return nil, err
	}
	p.Summary, err = r.summary(d)
	return p, err
}

// fillFlags reads flags from the covering index: in the table they sit behind
// the section text, which can be large.
func (r *Reader) fillFlags(d *doc, toc []TocItem) error {
	i := 0
	return r.eachRow(func(rows *sql.Rows) error {
		var ord int
		var flag string
		if err := rows.Scan(&ord, &flag); err != nil {
			return err
		}
		for i < len(toc) && toc[i].Ord < ord {
			i++
		}
		if i < len(toc) && toc[i].Ord == ord {
			toc[i].Flag = flag
		}
		return nil
	}, `SELECT ord, flag FROM sections INDEXED BY sections_doc WHERE doc = ? ORDER BY ord`, d.rid)
}

func (r *Reader) refByRid(rid sql.NullInt64) *DocRef {
	if !rid.Valid {
		return nil
	}
	if i, ok := r.idx.byRid[rid.Int64]; ok {
		ref := r.idx.docs[i].ref()
		return &ref
	}
	return nil
}

func (r *Reader) relations(d *doc, p *DocPage) error {
	type rel struct {
		doc  int32
		note string
	}
	out, in := map[string][]rel{}, map[string][]rel{}
	for _, side := range []struct {
		sql  string
		into map[string][]rel
	}{
		{`SELECT dst, type, note FROM relations WHERE src = ?`, out},
		{`SELECT src, type, note FROM relations WHERE dst = ?`, in},
	} {
		if err := r.eachRow(func(rows *sql.Rows) error {
			var rid int64
			var typ, note string
			if err := rows.Scan(&rid, &typ, &note); err != nil {
				return err
			}
			if i, ok := r.idx.byRid[rid]; ok && typ != "cites" {
				side.into[typ] = append(side.into[typ], rel{i, note})
			}
			return nil
		}, side.sql, d.rid); err != nil {
			return err
		}
	}
	x := r.idx
	refs := func(list []rel, newest bool) []DocRef {
		sort.SliceStable(list, func(a, b int) bool {
			da, db := &x.docs[list[a].doc], &x.docs[list[b].doc]
			if newest && da.when() != db.when() {
				return da.when() > db.when()
			}
			return da.sort < db.sort
		})
		out := make([]DocRef, 0, len(list))
		for _, l := range list {
			ref := x.docs[l.doc].ref()
			ref.Note = l.note
			out = append(out, ref)
		}
		return out
	}
	p.Enabling = refs(out["made_under"], false)
	p.Regs = refs(in["made_under"], false)
	p.AmendedBy = refs(in["amends"], true)
	p.Amends = refs(out["amends"], false)
	p.Enacts = refs(append(out["enacts"], out["same_bill"]...), false)
	p.EnactedBy = refs(in["enacts"], true)
	if bills := in["same_bill"]; len(bills) > 0 {
		ref := x.docs[bills[0].doc].ref()
		p.Bill = &ref
	} else if d.card.Kind == KindAct && len(in["enacts"]) > 0 {
		var rid sql.NullInt64
		err := r.db.QueryRowContext(r.ctx, `SELECT src FROM relations WHERE dst = ? AND type = 'same_bill' LIMIT 1`,
			x.docs[in["enacts"][0].doc].rid).Scan(&rid)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		p.Bill = r.refByRid(rid)
	}
	return nil
}

func (r *Reader) summary(d *doc) (Summary, error) {
	var source, js string
	err := r.db.QueryRowContext(r.ctx, `SELECT source, json FROM summaries WHERE doc = ?`, d.rid).Scan(&source, &js)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{Source: "auto", Plain: d.card.Preview}, nil
	}
	if err != nil {
		return Summary{}, err
	}
	var s Summary
	if err := json.Unmarshal([]byte(js), &s); err != nil {
		return Summary{Source: "auto", Plain: d.card.Preview}, nil
	}
	s.Source = source
	return s, nil
}

// Sections answers /api/sections.
func (r *Reader) Sections(id string, from, n int) (int, []SectionRow, error) {
	d, err := r.find(id)
	if err != nil {
		return 0, nil, err
	}
	if n <= 0 {
		n = 40
	}
	items := []SectionRow{}
	err = r.eachRow(func(rows *sql.Rows) error {
		var s SectionRow
		if err := rows.Scan(&s.Ord, &s.Kind, &s.Level, &s.Label, &s.Title, &s.Anchor, &s.Flag, &s.HTML, &s.History); err != nil {
			return err
		}
		items = append(items, s)
		return nil
	}, `SELECT ord, kind, level, label, title, anchor, flag, html, history FROM sections WHERE doc = ? AND ord >= ? ORDER BY ord LIMIT ?`,
		d.rid, max(from, 0), min(n, 400))
	return d.sections, items, err
}

type foundSection struct {
	id     int64
	ord    int
	anchor string
}

var bracketRe = regexp.MustCompile(`\s*\(.*$`)

// findSection finds a section by the way people write it: "10(1)(a)", "s. 10",
// "Schedule II", "Part 3".
func (r *Reader) findSection(d *doc, ref string) (foundSection, error) {
	ref = strings.Join(strings.Fields(ref), " ")
	if m := secWordRe.FindStringSubmatch(ref); m != nil {
		ref = m[2]
	}
	ref = strings.TrimRight(ref, ". ")
	base := strings.TrimRight(bracketRe.ReplaceAllString(ref, ""), ". ")
	tries := []string{ref}
	if base != ref && base != "" {
		tries = append(tries, base)
	}
	for _, label := range tries {
		for _, where := range []string{`label = ?`, `label = ? COLLATE NOCASE`, `anchor = ? COLLATE NOCASE`} {
			var s foundSection
			// Schedules can hold their own "section 3": the body comes first.
			err := r.db.QueryRowContext(r.ctx, `SELECT id, ord, anchor FROM sections WHERE doc = ? AND `+where+`
				ORDER BY CASE kind WHEN 'section' THEN 0 WHEN 'schedule' THEN 1 WHEN 'heading' THEN 2 ELSE 3 END,
				CASE WHEN anchor LIKE 'sch%' THEN 1 ELSE 0 END, ord LIMIT 1`, d.rid, label).Scan(&s.id, &s.ord, &s.anchor)
			if err == nil {
				return s, nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return s, err
			}
		}
	}
	return foundSection{}, ErrNotFound
}

// Resolve answers /api/resolve.
func (r *Reader) Resolve(id, section string) (int, string, error) {
	d, err := r.find(id)
	if err != nil {
		return 0, "", err
	}
	if strings.TrimSpace(section) == "" {
		return 0, "", ErrNotFound
	}
	s, err := r.findSection(d, section)
	return s.ord, s.anchor, err
}

// HistoryItem is one line of a law's amendment table.
type HistoryItem struct {
	Label string `json:"label"`
	Note  string `json:"note"`
}

// History answers /api/history.
func (r *Reader) History(id string) ([]HistoryItem, error) {
	d, err := r.find(id)
	if err != nil {
		return nil, err
	}
	items := []HistoryItem{}
	err = r.eachRow(func(rows *sql.Rows) error {
		var h HistoryItem
		if err := rows.Scan(&h.Label, &h.Note); err != nil {
			return err
		}
		items = append(items, h)
		return nil
	}, `SELECT label, note FROM amendments WHERE doc = ? ORDER BY ord`, d.rid)
	return items, err
}

// ---- defined terms ----

// Term is a definition taken from the law.
type Term struct {
	Term  string `json:"term"`
	Text  string `json:"text"`
	Label string `json:"label"`
	Doc   DocRef `json:"doc"`
}

// Terms answers /api/terms.
func (r *Reader) Terms(raw string, page, per int) (int, []Term, error) {
	x := r.idx
	page, per = clampPage(page, per, 50, 500)
	want := Fold(cleanQuery(raw))
	var list []int32
	if want == "" {
		list = make([]int32, len(x.terms))
		for i := range list {
			list[i] = int32(i)
		}
	} else {
		lo := sort.Search(len(x.terms), func(i int) bool { return x.terms[i].fold >= want })
		hi := lo
		for hi < len(x.terms) && strings.HasPrefix(x.terms[hi].fold, want) {
			list = append(list, int32(hi)) // equal terms sort before longer ones
			hi++
		}
		for i := range x.terms {
			if (i < lo || i >= hi) && strings.Contains(x.terms[i].fold, " "+want) {
				list = append(list, int32(i))
			}
		}
	}
	items, err := r.termRows(list[min((page-1)*per, len(list)):min(page*per, len(list))])
	return len(list), items, err
}

func (r *Reader) termRows(list []int32) ([]Term, error) {
	items := make([]Term, 0, len(list))
	if len(list) == 0 {
		return items, nil
	}
	st, err := r.db.PrepareContext(r.ctx, `SELECT text FROM terms WHERE id = ?`)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	for _, i := range list {
		e := &r.idx.terms[i]
		t := Term{Term: e.term, Label: e.label, Doc: r.idx.docs[e.doc].ref()}
		if err := st.QueryRowContext(r.ctx, e.id).Scan(&t.Text); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, nil
}

// ---- researched content ----

// Content returns a content entry, or nil when there is none.
func (r *Reader) Content(key string) (json.RawMessage, error) {
	var js string
	err := r.db.QueryRowContext(r.ctx, `SELECT json FROM content WHERE key = ?`, key).Scan(&js)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(js), nil
}

// Guide answers /api/guide, except for the personal layer.
func (r *Reader) Guide(topic string) (map[string]any, error) {
	out := map[string]any{"topic": topic}
	js, err := r.Content("guide:" + topic)
	if err != nil {
		return nil, err
	}
	if js != nil {
		var m map[string]json.RawMessage
		if err := json.Unmarshal(js, &m); err != nil {
			return nil, err
		}
		for k, v := range m {
			out[k] = v
		}
	}
	tiers := map[string]int{"core": 0, "related": 0}
	for i := range r.idx.docs {
		for _, t := range r.idx.docs[i].topics {
			if t.Topic == topic {
				tiers[t.Tier]++
			}
		}
	}
	n := 0
	for i := range r.idx.questions {
		if r.idx.questions[i].Topic == topic {
			n++
		}
	}
	out["docs"], out["questions"] = tiers, n
	return out, nil
}
