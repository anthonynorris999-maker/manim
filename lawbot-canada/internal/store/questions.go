package store

import (
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"strings"
)

// Question is a pre-answered question: researched, or the person's own.
type Question struct {
	ID    string     `json:"id"`
	Topic string     `json:"topic"`
	Group string     `json:"group"`
	Q     string     `json:"q"`
	A     string     `json:"a"`
	More  string     `json:"more"`
	Where string     `json:"where,omitempty"`
	Tags  []string   `json:"tags"`
	Cites []Cite     `json:"cites"`
	Mine  bool       `json:"mine,omitempty"`
	Entry int64      `json:"entry,omitempty"`
	Link  string     `json:"link,omitempty"`
	User  *UserLayer `json:"user"`
}

// ownGroup is the group the person's own questions are listed under.
const ownGroup = "My questions"

type questionEntry struct {
	Question
	inQ, inTags, inA map[string]bool
	qLen             int
}

func newQuestionEntry(q Question) questionEntry {
	e := questionEntry{Question: q}
	if e.Tags == nil {
		e.Tags = []string{}
	}
	if e.Cites == nil {
		e.Cites = []Cite{}
	}
	set := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, t := range Tokenize(s) {
			m[t.Stem] = true
			if f := family(t.Word); f[0] == '~' { // stem or everyday family, see pointers.go
				m[f] = true
			}
		}
		return m
	}
	e.inQ, e.inTags, e.inA = set(q.Q), set(strings.Join(q.Tags, " ")+" "+q.Group), set(q.A)
	for _, t := range Tokenize(q.Q) {
		if !isSmall(t.Word) {
			e.qLen++
		}
	}
	return e
}

func (x *lawIndex) loadQuestions(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, topic, json FROM questions ORDER BY topic, ord, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, topic, js string
		if err := rows.Scan(&id, &topic, &js); err != nil {
			return err
		}
		var q Question
		if json.Unmarshal([]byte(js), &q) != nil {
			continue
		}
		q.ID, q.Topic, q.User, q.Mine = id, topic, nil, false
		x.questions = append(x.questions, newQuestionEntry(q))
	}
	return rows.Err()
}

// QuestionList is what /api/questions returns.
type QuestionList struct {
	Total  int             `json:"total"`
	Groups []QuestionGroup `json:"groups"`
	Items  []Question      `json:"items"`
}

// QuestionGroup counts the questions of a group.
type QuestionGroup struct {
	Group string `json:"group"`
	N     int    `json:"n"`
}

// Questions answers /api/questions. mine holds the person's own questions.
func (r *Reader) Questions(topic, group, raw string, page, per int, mine []Question) *QuestionList {
	page, per = clampPage(page, per, 50, 1000)
	out := &QuestionList{Groups: []QuestionGroup{}, Items: []Question{}}
	pool := r.questionPool(mine, topic)
	var order []int
	if strings.TrimSpace(raw) != "" {
		for _, s := range scoreQuestions(r.idx.parse(raw), pool, nil, true) {
			order = append(order, s.i)
		}
	} else {
		for i := range pool {
			order = append(order, i)
		}
	}
	at := map[string]int{}
	var kept []int
	for _, i := range order {
		g := pool[i].Group
		n, ok := at[g]
		if !ok {
			n = len(out.Groups)
			at[g] = n
			out.Groups = append(out.Groups, QuestionGroup{Group: g})
		}
		out.Groups[n].N++
		if group == "" || g == group {
			kept = append(kept, i)
		}
	}
	out.Total = len(kept)
	for _, i := range kept[min((page-1)*per, len(kept)):min(page*per, len(kept))] {
		out.Items = append(out.Items, pool[i].Question)
	}
	return out
}

// questionPool lists researched questions and the person's own, optionally of one topic.
func (r *Reader) questionPool(mine []Question, topic string) []*questionEntry {
	pool := make([]*questionEntry, 0, len(r.idx.questions)+len(mine))
	for i := range r.idx.questions {
		if e := &r.idx.questions[i]; topic == "" || e.Topic == topic {
			pool = append(pool, e)
		}
	}
	for _, q := range mine {
		if topic == "" || q.Topic == topic {
			e := newQuestionEntry(q)
			pool = append(pool, &e)
		}
	}
	return pool
}

// agrees compares the sections a question cites with those a query points at:
// 2 for a shared section, 1 for a shared law, -1 for neither, 0 when the
// question cites no law.
func (e *questionEntry) agrees(to [][2]string) int {
	cites, law := false, false
	for _, c := range e.Cites {
		label, _, _ := strings.Cut(c.Section, "(")
		cites = cites || c.Doc != ""
		for _, t := range to {
			if t[0] == c.Doc && t[1] == strings.TrimSpace(label) {
				return 2
			}
			law = law || t[0] == c.Doc
		}
	}
	switch {
	case law:
		return 1
	case cites:
		return -1
	}
	return 0
}

type questionScore struct {
	i     int
	score float64 // 1 = every word of the query is in the question itself
}

// How much a word counts that is not in the question itself but in its tags, or
// only in the answer. An answer mentions many things it is not about.
const (
	tagWeight    = 0.9
	answerWeight = 0.25
)

// scoreQuestions ranks questions for a query. With all, every meaningful word
// must occur somewhere in the question.
//
// Without all, only questions that seem to be the one asked are returned. to
// holds the sections the query points at: a question about the same section is
// likelier to be the one, and a question about other laws less likely.
func scoreQuestions(q *query, pool []*questionEntry, to [][2]string, all bool) []questionScore {
	units := q.content(nil)
	if len(units) == 0 || len(pool) == 0 {
		return nil
	}
	in := func(set map[string]bool, words []string) bool {
		for _, w := range words {
			if !set[Stem(w)] {
				return false
			}
		}
		return len(words) > 0
	}
	// has returns how well a unit is found in a set: 1 for the word, less for a synonym.
	has := func(set map[string]bool, u *unit) float64 {
		if in(set, u.words) {
			return 1
		}
		for _, a := range u.same {
			if in(set, a) {
				return 1
			}
		}
		for _, m := range u.more {
			if set[Stem(m)] {
				return 0.95
			}
		}
		if len(u.words) == 1 && !u.quoted {
			if f := family(u.words[0]); f[0] == '~' && set[f] {
				return 0.95
			}
		}
		for _, a := range u.like {
			if in(set, a) {
				return 0.7
			}
		}
		return 0
	}
	found := make([][]float64, len(pool))
	df := make([]float64, len(units))
	for i, e := range pool {
		found[i] = make([]float64, len(units))
		for j, u := range units {
			v := math.Max(has(e.inQ, u), math.Max(tagWeight*has(e.inTags, u), answerWeight*has(e.inA, u)))
			if found[i][j] = v; v > 0 {
				df[j]++
			}
		}
	}
	idf, sum, telling := make([]float64, len(units)), 0.0, 0
	for j := range units {
		idf[j] = math.Log(1 + float64(len(pool)+1)/(df[j]+0.5))
		sum += idf[j]
		if idf[j] > idf[telling] {
			telling = j
		}
	}
	var out []questionScore
	for i, e := range pool {
		s, hits, asked := 0.0, 0, 0
		for j, v := range found[i] {
			if v > 0 {
				hits++
				s += v * idf[j]
			}
			if v > answerWeight {
				asked++
			}
		}
		if hits == 0 || all && hits < len(units) {
			continue
		}
		agree := 0
		if !all && len(to) > 0 {
			agree = e.agrees(to)
		}
		if !all {
			// A question that lacks the most telling word of the query, or
			// shares just one word with it, is about something else, unless
			// that word is all there is and the question is filed under it.
			if agree < 2 && found[i][telling] <= answerWeight {
				continue
			}
			if agree < 2 && len(units) > 1 && asked < 2 && (idf[telling] < 0.6*sum || has(e.inTags, units[telling]) < 0.9) {
				continue
			}
			if len(units) == 1 && !e.Mine && (has(e.inQ, units[0]) < 0.9 || has(e.inTags, units[0]) < 0.9) {
				continue
			}
		}
		s /= sum
		// Prefer the question that asks this and nothing more.
		s *= 0.75 + 0.25*math.Min(1, float64(asked)/float64(min(max(e.qLen, 1), 4)))
		switch agree {
		case 2:
			s *= 1.35
		case -1:
			s *= 0.6
		}
		out = append(out, questionScore{i, s})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].score > out[b].score })
	return out
}

// sureQuestion is the score from which a researched question is taken to be
// the one asked, so that its citations answer the search as well.
const sureQuestion = 0.8

// claimQuestion is the score from which a question is worth showing as the
// answer. Showing none is better than showing the wrong one.
const claimQuestion = 0.64

// citedBy returns the sections that the question matching a search cites.
func (r *Reader) citedBy(q *query) (to [][2]string) {
	if len(q.content(nil)) < 2 {
		return nil
	}
	pool := r.questionPool(nil, "")
	for _, s := range scoreQuestions(q, pool, nil, false) {
		if s.score < sureQuestion {
			break
		}
		for _, cite := range pool[s.i].Cites {
			if cite.Doc != "" && cite.Section != "" && len(to) < 3 {
				label, _, _ := strings.Cut(cite.Section, "(")
				to = append(to, [2]string{cite.Doc, strings.TrimSpace(label)})
			}
		}
		break
	}
	return to
}

// ---- suggestions while typing ----

// SuggestQuestion is a question offered while typing.
type SuggestQuestion struct {
	ID    string `json:"id"`
	Topic string `json:"topic"`
	Q     string `json:"q"`
}

// SuggestTerm is a defined term and how many laws define it.
type SuggestTerm struct {
	Term  string `json:"term"`
	Count int    `json:"count"`
}

// Suggestions is what /api/suggest returns.
type Suggestions struct {
	Docs      []DocRef          `json:"docs"`
	Questions []SuggestQuestion `json:"questions"`
	Terms     []SuggestTerm     `json:"terms"`
}

const maxSuggest = 6

// Suggest answers /api/suggest from memory.
func (r *Reader) Suggest(raw string, mine []Question) *Suggestions {
	x := r.idx
	out := &Suggestions{Docs: []DocRef{}, Questions: []SuggestQuestion{}, Terms: []SuggestTerm{}}
	q := x.parse(raw)
	if len(q.toks) == 0 {
		return out
	}
	for _, i := range x.titles(q, maxSuggest, func(*doc) bool { return true }) {
		out.Docs = append(out.Docs, x.docs[i].ref())
	}
	if len([]rune(strings.TrimSpace(q.raw))) >= 3 {
		pool := r.questionPool(mine, "")
		for _, s := range scoreQuestions(q, pool, nil, true) {
			if len(out.Questions) == maxSuggest {
				break
			}
			e := pool[s.i]
			out.Questions = append(out.Questions, SuggestQuestion{e.ID, e.Topic, e.Q})
		}
	}
	want := Fold(q.raw)
	lo := sort.Search(len(x.terms), func(i int) bool { return x.terms[i].fold >= want })
	type group struct {
		SuggestTerm
		exact bool
	}
	var groups []group
	last := ""
	for i := lo; i < len(x.terms) && strings.HasPrefix(x.terms[i].fold, want); i++ {
		if t := &x.terms[i]; t.fold == last {
			groups[len(groups)-1].Count++
		} else {
			last = t.fold
			groups = append(groups, group{SuggestTerm{t.term, 1}, t.fold == want})
		}
	}
	sort.SliceStable(groups, func(a, b int) bool {
		if groups[a].exact != groups[b].exact {
			return groups[a].exact
		}
		return groups[a].Count > groups[b].Count
	})
	for _, g := range groups[:min(len(groups), maxSuggest)] {
		out.Terms = append(out.Terms, g.SuggestTerm)
	}
	return out
}

// ---- answering a question ----

// Answers is what /api/ask returns.
type Answers struct {
	Questions []Question `json:"questions"`
	Terms     []Term     `json:"terms"`
	Items     []Hit      `json:"items"`
}

const (
	askQuestions = 6
	askTerms     = 4
	askHits      = 12
)

// Ask answers /api/ask: a plain question becomes the nearest answered
// questions, the definitions of its words, and the sections that deal with it.
func (r *Reader) Ask(raw string, mine []Question) (*Answers, error) {
	x := r.idx
	out := &Answers{Questions: []Question{}, Terms: []Term{}, Items: []Hit{}}
	q := x.parseAsk(raw)
	if len(q.units) == 0 {
		return out, nil
	}
	pool := r.questionPool(mine, "")
	best := 0.0
	for _, s := range scoreQuestions(q, pool, q.pointed(r.has), false) {
		best = math.Max(best, s.score)
		if s.score < claimQuestion || len(out.Questions) == askQuestions {
			break
		}
		if s.score < best*0.8 && !pool[s.i].Mine {
			continue
		}
		out.Questions = append(out.Questions, pool[s.i].Question)
	}
	var err error
	if out.Terms, err = r.termRows(x.termsFor(q, askTerms)); err != nil {
		return nil, err
	}
	rk, err := r.rankAsk(raw, q)
	if err != nil {
		return nil, err
	}
	// At most three sections of one document, so one long law cannot fill the list.
	perDoc := map[int32]int{}
	var page []scored
	for _, s := range rk.rows {
		d := x.secDoc[s.id]
		if x.docs[d].card.Kind == KindEnacted || x.docs[d].card.Kind == KindBill || x.secKind[s.id] == secHeading {
			continue
		}
		if perDoc[d]++; perDoc[d] > 3 {
			continue
		}
		if page = append(page, s); len(page) == askHits {
			break
		}
	}
	out.Items, err = r.hits(page, rk.q)
	return out, err
}

func (r *Reader) rankAsk(raw string, q *query) (*ranking, error) {
	key := "ask\x00" + q.raw
	if v := r.cache.get(key); v != nil {
		return v, nil
	}
	rk, err := r.rankNew(q, hiddenDoc)
	if err != nil {
		return nil, err
	}
	r.cache.put(key, rk)
	return rk, nil
}

// parseAsk parses a question, treating words like "allowed" or "need" as filler.
func (x *lawIndex) parseAsk(raw string) *query {
	q := x.parse(raw)
	filler := 0
	for i := range q.units {
		u := &q.units[i]
		if !u.quoted && len(u.words) == 1 && askWords[u.words[0]] {
			u.stop = true
		}
		if u.stop {
			filler++
		}
	}
	if filler == len(q.units) { // nothing but filler: use what there is
		for i := range q.units {
			q.units[i].stop = stopWords[q.units[i].words[0]] && len(q.units) > 1
		}
	}
	return q
}

// termsFor finds definitions of the words in a query, longest terms first.
func (x *lawIndex) termsFor(q *query, limit int) []int32 {
	var out []int32
	used := map[string]bool{}
	n := len(q.toks)
	for size := min(n, 4); size > 0; size-- {
		for lo := 0; lo+size <= n && len(out) < limit; lo++ {
			if size == 1 && (stopWords[q.toks[lo].Word] || askWords[q.toks[lo].Word] || len(q.toks[lo].Word) < 4) {
				continue
			}
			if stopWords[q.toks[lo].Word] || stopWords[q.toks[lo+size-1].Word] {
				continue
			}
			words := make([]string, size)
			for i := range words {
				words[i] = q.toks[lo+i].Word
			}
			key := strings.Join(words, " ")
			tries := []string{key}
			if s, ok := strings.CutSuffix(key, "s"); ok {
				tries = append(tries, s)
			}
			for _, k := range tries {
				i := sort.Search(len(x.terms), func(i int) bool { return x.terms[i].fold >= k })
				if i >= len(x.terms) || x.terms[i].fold != k || used[k] {
					continue
				}
				used[k] = true
				// Of all laws that define it, take one that belongs to a topic, else the first.
				pick := i
				for j := i; j < len(x.terms) && x.terms[j].fold == k; j++ {
					if d := &x.docs[x.terms[j].doc]; d.core && d.card.Kind == KindAct {
						pick = j
						break
					}
				}
				out = append(out, int32(pick))
				break
			}
		}
	}
	return out[:min(len(out), limit)]
}
