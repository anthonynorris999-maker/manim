package store

import (
	"container/list"
	"database/sql"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// How a search works.
//
//  1. parse.go turns the text into units and spots a law or section it names.
//  2. The section asked for comes first ("criminal code 320.14").
//  3. Then sections of a named law that hold the other words ("competition act
//     misleading advertising"), then every section that holds all words.
//  4. When that finds little: legal synonyms, then sections with most of the words.
//
// Sections that everyday words stand for (pointers.go), or that the matching
// researched question cites, are put above 3 and 4.
//
// Each match gets FTS5's bm25 score with the section title far above the body,
// then boosts for the document. The complete ranked list is kept in memory for
// a while, so paging and filter chips do not search again.

const (
	titleWeight = 9.0
	bodyWeight  = 1.0
	// Ranking costs about 1.5 microseconds a row. Past this many matches (only
	// words like "act" or "the") just the title matches are ranked.
	maxRanked   = 40_000
	fewResults  = 8
	maxLoose    = 200    // how many "most of the words" matches are worth showing
	maxScan     = 12_000 // sections read for one word of a loose search
	longSection = 0.55   // secNorm of a section about four times the average length
	tierExact   = 100_000
	tierScoped  = 10_000
	tierAll     = 1_000
	tierSynonym = 100
	snippetSize = 220
)

// SearchParams is one search request. Empty filters mean no filter.
type SearchParams struct {
	Q        string
	Kinds    []string
	Topics   []string
	Statuses []string
	Doc      string
	Page     int
	Per      int
}

// SearchResult is what /api/search returns.
type SearchResult struct {
	Total     int                       `json:"total"`
	TookMs    int64                     `json:"tookMs"`
	Titles    []DocCard                 `json:"titles"`
	Items     []Hit                     `json:"items"`
	Facets    map[string]map[string]int `json:"facets"`
	Corrected string                    `json:"corrected,omitempty"` // the spelling searched for instead
	Notice    *Notice                   `json:"notice,omitempty"`    // when the matter is mostly provincial
}

type scored struct {
	id    int32
	score float32
}

// ranking is the full, unfiltered answer to a query, best first.
type ranking struct {
	q    *query
	rows []scored
}

// ---- cache ----

type resultCache struct {
	mu    sync.Mutex
	byKey map[string]*list.Element
	order *list.List
}

type cacheEntry struct {
	key string
	val *ranking
}

const cacheSize = 24

func newResultCache() *resultCache {
	return &resultCache{byKey: map[string]*list.Element{}, order: list.New()}
}

func (c *resultCache) get(key string) *ranking {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.byKey[key]; e != nil {
		c.order.MoveToFront(e)
		return e.Value.(*cacheEntry).val
	}
	return nil
}

func (c *resultCache) put(key string, v *ranking) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.byKey[key]; e != nil {
		e.Value.(*cacheEntry).val = v
		c.order.MoveToFront(e)
		return
	}
	c.byKey[key] = c.order.PushFront(&cacheEntry{key, v})
	if c.order.Len() > cacheSize {
		last := c.order.Back()
		c.order.Remove(last)
		delete(c.byKey, last.Value.(*cacheEntry).key)
	}
}

// ---- search ----

// Search answers /api/search.
func (r *Reader) Search(p SearchParams) (*SearchResult, error) {
	start := time.Now()
	res := &SearchResult{Titles: []DocCard{}, Items: []Hit{}, Facets: map[string]map[string]int{"kind": {}, "topic": {}}}
	p.Page, p.Per = clampPage(p.Page, p.Per, 20, 100)
	scope := hiddenDoc
	if p.Doc != "" {
		i, ok := r.idx.byID[p.Doc]
		if !ok {
			return nil, ErrNotFound
		}
		scope = i
	}
	rk, err := r.rank(p.Q, scope)
	if err != nil {
		return nil, err
	}
	res.Corrected = rk.q.fixed
	want := newDocFilter(p.Kinds, p.Topics, p.Statuses)
	skip, page := (p.Page-1)*p.Per, make([]scored, 0, p.Per)
	kindN, topicN := map[string]int{}, map[string]int{}
	for _, s := range rk.rows {
		d := &r.idx.docs[r.idx.secDoc[s.id]]
		k, t, st := want.kind(d), want.topic(d), want.status(d)
		if t && st {
			kindN[d.card.Kind]++
		}
		if k && st {
			for _, tp := range d.card.Topics {
				topicN[tp]++
			}
		}
		if k && t && st {
			if res.Total >= skip && len(page) < p.Per {
				page = append(page, s)
			}
			res.Total++
		}
	}
	res.Facets["kind"], res.Facets["topic"] = kindN, topicN
	if res.Items, err = r.hits(page, rk.q); err != nil {
		return nil, err
	}
	if p.Page == 1 && scope == hiddenDoc {
		res.Notice = rk.q.notice()
		for _, i := range r.idx.titles(rk.q, 6, func(d *doc) bool { return want.kind(d) && want.topic(d) && want.status(d) }) {
			res.Titles = append(res.Titles, r.idx.docs[i].card)
		}
	}
	res.TookMs = time.Since(start).Milliseconds()
	return res, nil
}

func clampPage(page, per, def, most int) (int, int) {
	if per <= 0 {
		per = def
	}
	return min(max(page, 1), 1_000_000), min(per, most)
}

// docFilter tests a document against comma separated filters.
type docFilter struct{ kinds, topics, statuses map[string]bool }

func newDocFilter(kinds, topics, statuses []string) docFilter {
	set := func(l []string) map[string]bool {
		var m map[string]bool
		for _, s := range l {
			if s = strings.TrimSpace(s); s != "" {
				if m == nil {
					m = map[string]bool{}
				}
				m[s] = true
			}
		}
		return m
	}
	return docFilter{set(kinds), set(topics), set(statuses)}
}

func (f docFilter) kind(d *doc) bool   { return f.kinds == nil || f.kinds[d.card.Kind] }
func (f docFilter) status(d *doc) bool { return f.statuses == nil || f.statuses[d.card.Status] }
func (f docFilter) topic(d *doc) bool {
	if f.topics == nil {
		return true
	}
	for _, t := range d.card.Topics {
		if f.topics[t] {
			return true
		}
	}
	return false
}

// rank returns every match for a query, best first, from memory when it can.
func (r *Reader) rank(raw string, scope int32) (*ranking, error) {
	q := r.idx.parse(raw)
	key := q.raw + "\x00" + strconv.Itoa(int(scope))
	if v := r.cache.get(key); v != nil {
		return v, nil
	}
	rk, err := r.rankNew(q, scope)
	if err != nil {
		return nil, err
	}
	r.cache.put(key, rk)
	return rk, nil
}

type collector struct {
	r     *Reader
	best  map[int32]float32
	boost []float32 // per document, 0 = not computed
	q     *query
	scope int32
}

func (r *Reader) rankNew(q *query, scope int32) (*ranking, error) {
	c := &collector{r: r, best: map[int32]float32{}, boost: make([]float32, len(r.idx.docs)), q: q, scope: scope}
	out := &ranking{q: q}
	if len(q.units) == 0 {
		return out, nil
	}
	if err := c.reference(); err != nil {
		return nil, err
	}
	if err := c.scoped(); err != nil {
		return nil, err
	}
	if scope == hiddenDoc && q.docs != nil && q.section == "" &&
		len(q.content(func(u *unit) bool { return q.inDoc(u) || u.stop })) == 0 {
		if q.billish {
			// The text of a bill is that of the Act it became. The letters
			// "C" and "5" themselves are in thousands of sections.
			for _, d := range q.docs {
				if act, ok := r.idx.became[d]; ok {
					c.opening(act)
					break
				}
			}
			out.rows = c.sorted()
			return out, nil
		}
		c.opening(q.docs[0])
	}
	all := q.content(nil)
	n, err := c.match(ftsJoin(all, " AND ", false), tierAll, 0, 0)
	if err != nil {
		return nil, err
	}
	if n < fewResults {
		if err := c.loosen(all, n); err != nil {
			return nil, err
		}
	}
	out.rows = c.sorted()
	return out, nil
}

// sorted returns what was found, best first.
func (c *collector) sorted() []scored {
	rows := make([]scored, 0, len(c.best))
	for id, s := range c.best {
		rows = append(rows, scored{id, s})
	}
	sort.Slice(rows, func(a, b int) bool {
		if rows[a].score != rows[b].score {
			return rows[a].score > rows[b].score
		}
		return rows[a].id < rows[b].id
	})
	return rows
}

// add keeps the best score seen for a section.
func (c *collector) add(id int64, score float64) {
	if id < 0 || id >= int64(len(c.r.idx.secDoc)) {
		return
	}
	d := c.r.idx.secDoc[id]
	if d == hiddenDoc || c.scope != hiddenDoc && d != c.scope {
		return
	}
	if s, ok := c.best[int32(id)]; !ok || float32(score) > s {
		c.best[int32(id)] = float32(score)
	}
}

// weight is how much a match in this section counts, compared with an ordinary
// section of an Act in force.
func (c *collector) weight(id int64) float64 {
	x := c.r.idx
	d := x.secDoc[id]
	if d == hiddenDoc {
		return 0
	}
	if c.boost[d] == 0 {
		c.boost[d] = float32(c.docWeight(&x.docs[d]))
	}
	w := float64(c.boost[d])
	switch x.secKind[id] {
	case secHeading:
		w *= 0.35
	case secSchedule:
		w *= 0.7
	case secPreamble:
		w *= 0.8
	case secRelated, secOther:
		w *= 0.3
	}
	switch x.secFlag[id] {
	case flagRepealed:
		w *= 0.25
	case flagNotInForce:
		w *= 0.8
	}
	return w
}

func (c *collector) docWeight(d *doc) float64 {
	w := 1.0
	switch d.card.Kind {
	case KindReg, KindProv:
		w = 0.85
	case KindEnacted:
		w = 0.4
	case KindBill:
		w = 0.5
	}
	switch d.card.Status {
	case "repealed":
		w *= 0.4
	case "not_in_force":
		w *= 0.7
	}
	if d.core {
		w *= 1.2
	} else if len(d.topics) > 0 {
		w *= 1.08
	}
	if cov := titleCoverage(c.q, d); cov > 0 {
		w *= 1 + 0.9*cov
	}
	return w
}

// titleCoverage is the share of the query's meaningful words found in the title.
func titleCoverage(q *query, d *doc) float64 {
	units, hit := q.content(nil), 0
	for _, u := range units {
		if u.inStems(d.stems) || inAka(u, d) {
			hit++
		}
	}
	return float64(hit) / float64(len(units))
}

func inAka(u *unit, d *doc) bool {
	for _, a := range d.card.Aka {
		if Fold(a) == strings.Join(u.words, " ") {
			return true
		}
	}
	return false
}

// inStems reports whether the unit occurs in a stemmed text.
func (u *unit) inStems(stems []string) bool {
	if hasRun(stems, u.stems) {
		return true
	}
	for _, s := range u.same {
		if hasRun(stems, stemAll(s)) {
			return true
		}
	}
	for _, m := range u.more {
		if hasRun(stems, []string{Stem(m)}) {
			return true
		}
	}
	if u.prefix && len(u.words) == 1 {
		for _, s := range stems {
			if strings.HasPrefix(s, u.stems[0]) {
				return true
			}
		}
	}
	return false
}

func stemAll(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = Stem(w)
	}
	return out
}

func hasRun(in, run []string) bool {
	if len(run) == 0 {
		return false
	}
outer:
	for i := 0; i+len(run) <= len(in); i++ {
		for j := range run {
			if in[i+j] != run[j] {
				continue outer
			}
		}
		return true
	}
	return false
}

// match runs one FTS5 expression, optionally within a range of section ids,
// and adds every match at the given tier. It returns the number of matches.
func (c *collector) match(expr string, tier float64, lo, hi int64) (int, error) {
	if expr == "" {
		return 0, nil
	}
	if c.scope != hiddenDoc && hi == 0 {
		lo, hi = c.r.idx.sectionRange(c.scope)
		if hi == 0 {
			return 0, nil
		}
	}
	where, args := `sections_fts MATCH ?`, []any{expr}
	if hi > 0 {
		where += ` AND rowid BETWEEN ? AND ?`
		args = append(args, lo, hi)
	}
	var n int
	if err := c.r.db.QueryRowContext(c.r.ctx, `SELECT count(*) FROM sections_fts WHERE `+where, args...).Scan(&n); err != nil || n == 0 {
		return 0, err
	}
	ranked := func(expr string) error {
		args[0] = expr
		return c.r.eachRow(func(rows *sql.Rows) error {
			var id int64
			var rank float64
			if err := rows.Scan(&id, &rank); err != nil {
				return err
			}
			if id < int64(len(c.r.idx.secDoc)) {
				// bm25 is negative, better is lower. log keeps one stray long
				// match from outweighing the document boosts.
				c.add(id, tier+20*math.Log1p(-rank)*c.weight(id))
			}
			return nil
		}, `SELECT rowid, bm25(sections_fts, `+ftoa(titleWeight)+`, `+ftoa(bodyWeight)+`) FROM sections_fts WHERE `+where, args...)
	}
	if n <= maxRanked {
		return n, ranked(expr)
	}
	if err := ranked("{title} : (" + expr + ")"); err != nil {
		return n, err
	}
	args[0] = expr
	return n, c.r.eachRow(func(rows *sql.Rows) error {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if id < int64(len(c.r.idx.secDoc)) {
			c.add(id, tier+c.weight(id))
		}
		return nil
	}, `SELECT rowid FROM sections_fts WHERE `+where, args...)
}

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', 1, 64) }

func (r *Reader) eachRow(f func(*sql.Rows) error, sqlText string, args ...any) error {
	rows, err := r.db.QueryContext(r.ctx, sqlText, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := f(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// sectionRange returns the lowest and highest section id of a document.
func (x *lawIndex) sectionRange(d int32) (lo, hi int64) {
	for id, dd := range x.secDoc {
		if dd == d {
			if lo == 0 {
				lo = int64(id)
			}
			hi = int64(id)
		}
	}
	return lo, hi
}

// reference puts the section that was asked for on top.
func (c *collector) reference() error {
	q := c.q
	if q.section == "" {
		return c.everyday()
	}
	docs := q.docs
	if c.scope != hiddenDoc {
		docs = []int32{c.scope}
	}
	if docs == nil {
		return c.anyDocSection()
	}
	for i, d := range docs {
		if i == 6 {
			break
		}
		s, err := c.r.findSection(&c.r.idx.docs[d], q.section)
		if err == ErrNotFound {
			continue
		} else if err != nil {
			return err
		}
		c.add(s.id, tierExact-float64(i))
	}
	return nil
}

// everyday puts the sections on top that everyday words stand for.
func (c *collector) everyday() error {
	x, q := c.r.idx, c.q
	if q.billish {
		return nil
	}
	// A law that is named limits the choice to that law. When nothing but the
	// name was typed, its first sections are what was asked for.
	named := map[string]bool{}
	for _, d := range q.docs {
		switch x.docs[d].card.Kind {
		case KindAct, KindReg:
			named[x.docs[d].card.ID] = true
		}
	}
	if len(named) > 0 && !q.namesLaw() {
		named = nil // "gst" or "cra": a subject as much as a law
	}
	if q.docs != nil && len(q.content(func(u *unit) bool { return q.inDoc(u) || u.stop })) == 0 {
		return nil
	}
	find := func(doc, label string) int64 {
		d, ok := x.byID[doc]
		if !ok || len(named) > 0 && !named[doc] || c.scope != hiddenDoc && c.scope != d {
			return -1
		}
		s, err := c.r.findSection(&x.docs[d], label)
		if err != nil || x.secFlag[s.id] != 0 {
			return -1 // not in this library
		}
		return s.id
	}
	to := q.pointed(func(doc, label string) bool { return find(doc, label) >= 0 })
	if len(to) == 0 {
		to = c.r.citedBy(q)
	}
	for i, p := range to {
		if id := find(p[0], p[1]); id >= 0 {
			c.add(id, tierExact-float64(i))
		}
	}
	return c.r.ctx.Err()
}

// has reports whether the library holds a section that is in force.
func (r *Reader) has(doc, label string) bool {
	d, ok := r.idx.byID[doc]
	if !ok {
		return false
	}
	s, err := r.findSection(&r.idx.docs[d], label)
	return err == nil && r.idx.secFlag[s.id] == 0
}

// opening lists the first sections of the law whose name was typed, for a name
// such as PIPEDA that its own text never uses.
func (c *collector) opening(d int32) {
	x := c.r.idx
	lo, hi := x.sectionRange(d)
	for id, n := lo, 0; id <= hi && hi > 0 && n < 5; id++ {
		if x.secDoc[id] == d && x.secKind[id] == secSection && x.secFlag[id] == 0 {
			c.add(id, tierExact-float64(n))
			n++
		}
	}
}

// anyDocSection handles "section 320.14" without a law: every document that has
// a section with that number, Acts first.
func (c *collector) anyDocSection() error {
	label, _, _ := strings.Cut(c.q.section, "(")
	label = strings.TrimSpace(label)
	if len(label) < 2 || isDigits(label) && len(label) < 3 {
		return nil // "section 5" alone exists everywhere
	}
	return c.r.eachRow(func(rows *sql.Rows) error {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if id < int64(len(c.r.idx.secDoc)) && c.r.idx.secDoc[id] != hiddenDoc {
			c.add(id, tierScoped+10*c.weight(id))
		}
		return nil
	}, `SELECT id FROM sections INDEXED BY sections_label WHERE label = ? LIMIT 300`, label)
}

// scoped searches inside the documents the query names, fully or in part, for
// the words that are not part of the name.
func (c *collector) scoped() error {
	q, x := c.q, c.r.idx
	if c.scope != hiddenDoc {
		return nil
	}
	if q.docs != nil {
		rest := q.content(func(u *unit) bool { return q.inDoc(u) || q.inSection(u) })
		if len(rest) == 0 || allStop(rest) {
			return nil
		}
		for i, d := range q.docs {
			if i == 3 {
				break
			}
			lo, hi := x.sectionRange(d)
			if hi == 0 {
				continue
			}
			n, err := c.match(ftsJoin(rest, " AND ", false), tierScoped-float64(i)*100, lo, hi)
			if err != nil {
				return err
			}
			if n == 0 {
				if _, err := c.match(ftsJoin(rest, " AND ", true), tierScoped-float64(i)*100-50, lo, hi); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// A partial name: "bankruptcy wage claims", "motor vehicle safety recall".
	units := q.content(nil)
	if len(units) < 2 {
		return nil
	}
	type cand struct {
		d   int32
		hit int
	}
	var cands []cand
	for i := range x.docs {
		d := &x.docs[i]
		if d.card.Kind != KindAct && d.card.Kind != KindReg && d.card.Kind != KindProv || d.card.Status == "repealed" {
			continue
		}
		hit := 0
		for _, u := range units {
			if u.inStems(d.stems) {
				hit++
			}
		}
		if hit > 0 && hit < len(units) && hit*2 >= len(units) {
			cands = append(cands, cand{int32(i), hit})
		}
	}
	sort.SliceStable(cands, func(a, b int) bool {
		if cands[a].hit != cands[b].hit {
			return cands[a].hit > cands[b].hit
		}
		da, db := &x.docs[cands[a].d], &x.docs[cands[b].d]
		if ra, rb := docRank(da)/1_000_000, docRank(db)/1_000_000; ra != rb {
			return ra < rb
		}
		return len(da.stems) < len(db.stems)
	})
	for i, cd := range cands {
		if i == 6 {
			break
		}
		d := &x.docs[cd.d]
		rest := q.content(func(u *unit) bool { return u.inStems(d.stems) })
		lo, hi := x.sectionRange(cd.d)
		if hi == 0 || len(rest) == 0 {
			continue
		}
		if _, err := c.match(ftsJoin(rest, " AND ", false), tierAll, lo, hi); err != nil {
			return err
		}
	}
	return nil
}

func allStop(units []*unit) bool {
	for _, u := range units {
		if !u.stop {
			return false
		}
	}
	return true
}

// loosen widens a search that found little.
func (c *collector) loosen(all []*unit, found int) error {
	// A word that occurs nowhere is probably misspelled.
	df := make([]int, len(all))
	fixedAny := false
	for i, u := range all {
		n, err := c.r.docFreq(ftsJoin([]*unit{u}, "", false))
		if err != nil {
			return err
		}
		if n == 0 && !u.quoted && !u.number && len(u.words) == 1 && !c.q.inDoc(u) {
			w, wn, err := c.r.respell(u.words[0])
			if err != nil {
				return err
			}
			if w != "" {
				u.words, u.stems = []string{w}, []string{Stem(w)}
				u.same, u.like, u.more, u.prefix = sameWords[w], likeWords[Stem(w)], nil, false
				n, fixedAny = wn, true
			}
		}
		df[i] = n
	}
	if fixedAny {
		parts := make([]string, len(c.q.units))
		for i := range c.q.units {
			parts[i] = strings.Join(c.q.units[i].words, " ")
		}
		c.q.fixed = strings.Join(parts, " ")
		if c.q.section == "" {
			if err := c.everyday(); err != nil {
				return err
			}
		}
		n, err := c.match(ftsJoin(all, " AND ", false), tierAll, 0, 0)
		if err != nil {
			return err
		}
		found = n
	}
	// "drug product recall process canada": the words that shape a question
	// need not be in the section.
	if found < fewResults {
		var core []*unit
		for _, u := range all {
			if u.quoted || len(u.words) != 1 || !askWords[u.words[0]] {
				core = append(core, u)
			}
		}
		if len(core) > 1 && len(core) < len(all) {
			n, err := c.match(ftsJoin(core, " AND ", false), tierSynonym, 0, 0)
			if err != nil {
				return err
			}
			found = max(found, n)
		}
	}
	hasLike := false
	for _, u := range all {
		hasLike = hasLike || len(u.like) > 0
	}
	if found < fewResults && hasLike {
		n, err := c.match(ftsJoin(all, " AND ", true), tierSynonym, 0, 0)
		if err != nil {
			return err
		}
		found = max(found, n)
	}
	if found >= fewResults || len(all) < 2 {
		return nil
	}
	return c.mostWords(all, df)
}

// docFreq counts the sections that match an expression.
func (r *Reader) docFreq(expr string) (n int, err error) {
	err = r.db.QueryRowContext(r.ctx, `SELECT count(*) FROM sections_fts WHERE sections_fts MATCH ?`, expr).Scan(&n)
	return n, err
}

// mostWords adds sections that hold most of the words, rare words counting
// more, words in the title more, and long sections less: an omnibus Act holds
// every word somewhere.
func (c *collector) mostWords(all []*unit, df []int) error {
	x := c.r.idx
	total := float64(max(x.nSec, 1))
	type part struct {
		u   *unit
		n   int
		idf float64
	}
	var parts []part
	sum := 0.0
	for i, u := range all {
		if df[i] > 0 {
			p := part{u, df[i], math.Log(1 + total/float64(df[i]))}
			parts = append(parts, p)
			sum += p.idf
		}
	}
	sort.SliceStable(parts, func(a, b int) bool { return parts[a].n < parts[b].n })
	type found struct{ sum, title float32 }
	cover := map[int32]found{}
	scan := func(expr string, idf float64, title bool) (n int, err error) {
		last := int32(-1)
		return n, c.r.eachRow(func(rows *sql.Rows) error {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return err
			}
			n++
			k := int32(id)
			if id >= int64(len(x.secDoc)) || x.secDoc[id] == hiddenDoc || k == last {
				return nil
			}
			last = k
			f := cover[k]
			if title {
				f.title += float32(idf)
			} else {
				f.sum += float32(idf)
			}
			cover[k] = f
			return nil
		}, `SELECT rowid FROM sections_fts WHERE sections_fts MATCH ? LIMIT `+strconv.Itoa(maxScan), expr)
	}
	// The rare words choose the sections; a common word only adds to them.
	var rare []*unit
	seen := 0
	for _, p := range parts {
		expr := ftsJoin([]*unit{p.u}, "", true)
		if len(rare) > 0 && seen+p.n > maxScan {
			expr = "(" + ftsJoin(rare, " OR ", true) + ") AND " + expr
		} else {
			rare = append(rare, p.u)
			seen += p.n
		}
		if _, err := scan(expr, p.idf, false); err != nil {
			return err
		}
		if _, err := scan("{title} : "+ftsJoin([]*unit{p.u}, "", true), p.idf, true); err != nil {
			return err
		}
	}
	loose := make([]scored, 0, len(cover))
	for id, f := range cover {
		if c.scope != hiddenDoc && x.secDoc[id] != c.scope || f.sum == 0 {
			continue
		}
		share := float64(f.sum) / sum
		score := share * share * (1 + 0.6*float64(f.title)/sum) * float64(x.secNorm[id]) * c.weight(int64(id))
		loose = append(loose, scored{id, float32(score * 45)})
	}
	sort.Slice(loose, func(a, b int) bool {
		if loose[a].score != loose[b].score {
			return loose[a].score > loose[b].score
		}
		return loose[a].id < loose[b].id
	})
	for i, s := range loose {
		if i == maxLoose {
			break
		}
		if have, ok := c.best[s.id]; ok {
			// A long section that happens to hold all the words is no better
			// than a short one about most of them.
			if have < tierScoped/2 && x.secNorm[s.id] < longSection {
				c.best[s.id] = min(s.score, tierSynonym-1)
			}
			continue
		}
		c.best[s.id] = min(s.score, tierSynonym-1)
	}
	return nil
}

// respell finds the known word closest to one that occurs nowhere.
func (r *Reader) respell(w string) (string, int, error) {
	n := utf8.RuneCountInString(w)
	if n < 4 || n > 24 {
		return "", 0, nil
	}
	limit := 1
	if n >= 7 {
		limit = 2
	}
	type cand struct {
		w string
		d int
	}
	var cands []cand
	for _, k := range r.idx.words {
		if diff := len(k) - len(w); diff > limit || diff < -limit {
			continue
		}
		if d := editDistance(w, k, limit); d <= limit {
			if k[0] != w[0] {
				d++ // people rarely miss the first letter
			}
			cands = append(cands, cand{k, d})
		}
	}
	sort.SliceStable(cands, func(a, b int) bool { return cands[a].d < cands[b].d })
	best, bestN, bestD := "", 0, 0
	for i, c := range cands {
		if i == 8 || best != "" && c.d > bestD {
			break
		}
		var b strings.Builder
		ftsPhrase(&b, []string{c.w})
		df, err := r.docFreq(b.String())
		if err != nil {
			return "", 0, err
		}
		if df > bestN {
			best, bestN, bestD = c.w, df, c.d
		}
	}
	return best, bestN, nil
}

// editDistance counts the edits (insert, delete, replace, swap neighbours)
// between two words, giving up past limit.
func editDistance(a, b string, limit int) int {
	la, lb := len(a), len(b)
	prev2, prev, cur := make([]int, lb+1), make([]int, lb+1), make([]int, lb+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		cur[0] = i
		low := i
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			v := min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				v = min(v, prev2[j-2]+1)
			}
			cur[j] = v
			low = min(low, v)
		}
		if low > limit {
			return limit + 1
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[lb]
}

// ---- documents by name ----

// titles returns the documents whose name fits the query, best first.
func (x *lawIndex) titles(q *query, limit int, keep func(*doc) bool) []int32 {
	var out []int32
	used := map[int32]bool{}
	take := func(i int32) {
		if !used[i] && len(out) < limit && keep(&x.docs[i]) {
			used[i] = true
			out = append(out, i)
		}
	}
	for _, i := range q.docs {
		take(i)
	}
	units := q.content(nil)
	if len(units) == 0 || len(out) >= limit {
		return out
	}
	type cand struct {
		i     int32
		score float64
	}
	var cands []cand
	typed := Fold(q.raw)
	for i := range x.docs {
		d := &x.docs[i]
		hit := 0
		for _, u := range units {
			if u.inStems(d.stems) || inAka(u, d) {
				hit++
			}
		}
		begins := strings.HasPrefix(d.fold, typed)
		if begins {
			hit = len(units)
		}
		if hit == 0 {
			continue
		}
		share := float64(hit) / float64(len(units))
		if share < 1 && (len(units) < 3 || share < 0.66) {
			continue
		}
		s := share * 100
		s += 60 * math.Min(1, float64(hit)/float64(max(len(d.stems), 1))) // short titles that say just this
		if begins || units[0].inStems(d.stems[:min(len(units[0].stems), len(d.stems))]) {
			s += 15
		}
		s -= float64(docRank(d)) / 1_000_000 * 12
		cands = append(cands, cand{int32(i), s})
	}
	sort.SliceStable(cands, func(a, b int) bool {
		if cands[a].score != cands[b].score {
			return cands[a].score > cands[b].score
		}
		return docRank(&x.docs[cands[a].i]) < docRank(&x.docs[cands[b].i])
	})
	for _, c := range cands {
		if len(out) >= limit {
			break
		}
		take(c.i)
	}
	return out
}

// ---- hits ----

func (r *Reader) hits(page []scored, q *query) ([]Hit, error) {
	out := make([]Hit, 0, len(page))
	if len(page) == 0 {
		return out, nil
	}
	st, err := r.db.PrepareContext(r.ctx, `SELECT ord, kind, label, title, anchor, html FROM sections WHERE id = ?`)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	hl := newHighlighter(q)
	for _, s := range page {
		d := &r.idx.docs[r.idx.secDoc[s.id]]
		h := Hit{Doc: d.ref()}
		var html string
		if err := st.QueryRowContext(r.ctx, s.id).Scan(&h.Ord, &h.Kind, &h.Label, &h.Title, &h.Anchor, &html); err != nil {
			return nil, err
		}
		if h.Kind == "heading" && html == "" {
			// A heading has no text of its own: show how its first section begins.
			err := r.db.QueryRowContext(r.ctx, `SELECT html FROM sections WHERE doc = ? AND ord > ? AND kind <> 'heading' ORDER BY ord LIMIT 1`,
				d.rid, h.Ord).Scan(&html)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
		}
		h.Snippet = hl.snippet(html, snippetSize)
		out = append(out, h)
	}
	return out, nil
}
