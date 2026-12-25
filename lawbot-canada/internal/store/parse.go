package store

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file turns whatever a person types into something the index can answer:
// words, quoted phrases, citations ("C-46", "SOR/2001-102"), section numbers
// and the names of laws. Nothing typed ever reaches FTS5 as syntax: a query is
// rebuilt from letters and digits only.

const (
	maxQueryRunes = 400
	maxUnits      = 24
)

// unit is one thing to look for: a word, or several words that must be
// adjacent ("exact phrase", C-46, 320.14).
type unit struct {
	words  []string
	stems  []string
	same   [][]string // other spellings that mean exactly the same (licence, license)
	like   [][]string // what the law calls it (car: motor vehicle)
	more   []string   // completions of a word still being typed
	prefix bool       // search by prefix: no known word completes it
	quoted bool
	stop   bool
	number bool
	// negative marks the first half of "can't" and "won't".
	negative bool
	lo, hi   int // range in query.toks
}

// query is a parsed search.
type query struct {
	raw     string
	toks    []Token
	units   []unit
	typing  bool    // the last word may be unfinished
	docs    []int32 // documents named by citation or title, best first
	byName  bool    // docs came from a full title or common name
	docLo   int     // tokens that name the document
	docHi   int
	billish bool   // the word "bill" was typed before a number
	section string // section, part or schedule asked for
	secLo   int
	secHi   int
	fixed   string // corrected spelling, when one was used
}

var stopWords = wordSet(`a an and are as at be been being but by can could did do does doing for from had has have
	having he her him his how i if in into is it its me my of on or our she so such than that the their them then there
	these they this those to too us was we were what when where which who whom whose why will with would you your am
	about any there s t`)

// Words that shape a question without saying what it is about.
var askWords = wordSet(`allowed allow legal legally illegal illegally law laws canada canadian canadians need needed needs
	have must should shall may might ok okay please tell know want get got getting happen happens much many long
	someone somebody anyone person people thing things rule rules mean means meaning definition define does difference
	between really ever still also just explain find out show give let make sure way ways there here`)

// Words that carry no meaning in a full question ("what happens after I get
// fired"), though they may in a few bare words ("legal tender").
var talkWords = wordSet(`not no yes use used using go goes going gone went take takes taking took put puts keep keeps
	want wants wanted told said say says asked ask asks after before while because again other others another every
	everyone everybody everything over under still never always only even too very im ive id dont doesnt didnt isnt
	arent wasnt wont cant couldnt wouldnt shouldnt cannot supposed able back come comes coming gonna gotta kind sort
	am been without until since try trying tries help guy guys friend`)

// A query with one of these is somebody talking, not a list of terms.
var talkSigns = wordSet(`how what when where who why which can could do does did is are am was were should would will
	i im ive my me we our you your someone somebody dont doesnt didnt cant wont isnt he she his her they their`)

// Pairs whose first or second word looks like filler but is not.
var fixedPairs = wordSet(`legal_tender legal_aid legal_guardian canada_post canada_pension canada_day canada_council
	missing_person work_permit working_conditions young_person law_enforcement law_society money_back legal_holiday
	canadian_forces canadian_content canadian_citizen canadian_citizenship sick_person no_poach work_hours social_work
	common_law bank_canada canada_disability canada_child canada_student canada_workers refugee_law`)

var negations = wordSet(`can won don doesn didn isn aren wasn weren couldn wouldn shouldn hasn haven hadn ain mustn`)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// cleanQuery drops control characters, broken bytes and anything past a
// sensible length.
func cleanQuery(s string) string {
	s = strings.ToValidUTF8(s, " ")
	n := 0
	s = strings.Map(func(r rune) rune {
		if n++; n > maxQueryRunes {
			return -1
		}
		switch r {
		case '“', '”', '„', '«', '»', '″':
			return '"'
		case '’', '‘', '`', '´':
			return '\''
		case '–', '—', '‑', '−', '‐':
			return '-'
		}
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, s)
	return strings.TrimLeft(s, " ")
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func hasDigit(s string) bool { return strings.ContainsAny(s, "0123456789") }

var elisions = map[string]bool{"s": true, "t": true, "d": true, "ll": true, "re": true, "ve": true, "m": true}

// parse reads a query against the documents that exist.
func (x *lawIndex) parse(raw string) *query {
	q := &query{raw: cleanQuery(raw)}
	q.toks = Tokenize(q.raw)
	if len(q.toks) == 0 {
		return q
	}
	last := q.toks[len(q.toks)-1]
	q.typing = last.End == len(q.raw)
	q.findReference(x)
	q.makeUnits()
	q.dropTalk()
	q.expand(x)
	return q
}

// dropTalk marks the filler of a query that is written as a sentence.
func (q *query) dropTalk() {
	talking := false
	for _, t := range q.toks {
		talking = talking || talkSigns[t.Word]
	}
	if !talking {
		return
	}
	filler := func(i int) bool {
		u := &q.units[i]
		if u.quoted || u.stop || len(u.words) != 1 || !askWords[u.words[0]] && !talkWords[u.words[0]] {
			return false
		}
		pair := func(a, b int) bool {
			return a >= 0 && b < len(q.units) && len(q.units[a].words) == 1 && len(q.units[b].words) == 1 &&
				fixedPairs[q.units[a].words[0]+"_"+q.units[b].words[0]]
		}
		return !pair(i-1, i) && !pair(i, i+1)
	}
	var drop []int
	left := 0
	for i := range q.units {
		if filler(i) {
			drop = append(drop, i)
		} else if !q.units[i].stop {
			left++
		}
	}
	if left == 0 {
		return // nothing but filler: use what there is
	}
	for _, i := range drop {
		if q.docs == nil || !q.inDoc(&q.units[i]) {
			q.units[i].stop = true
		}
	}
}

// makeUnits groups the tokens into words and phrases.
func (q *query) makeUnits() {
	inQuote := quotedRanges(q.raw)
	for i := 0; i < len(q.toks) && len(q.units) < maxUnits; {
		t := q.toks[i]
		u := unit{lo: i, hi: i + 1}
		if end := quoteEnd(inQuote, t.Start); end > 0 {
			for u.hi < len(q.toks) && q.toks[u.hi].Start < end && u.hi-u.lo < 16 {
				u.hi++
			}
			u.quoted = true
		} else {
			if i+1 < len(q.toks) && len(t.Word) == 1 && !hasDigit(t.Word) && q.gap(i) == "'" {
				i++ // l'assurance: skip the article
				continue
			}
			for u.hi < len(q.toks) && u.hi-u.lo < 8 && q.joined(u.hi-1) {
				u.hi++
			}
		}
		i = u.hi
		if !u.quoted && i < len(q.toks) && q.gap(i-1) == "'" && elisions[q.toks[i].Word] {
			u.negative = q.toks[i].Word == "t" && negations[t.Word]
			i++ // dealer's: the "s" is not a word
		}
		for _, tok := range q.toks[u.lo:u.hi] {
			u.words = append(u.words, tok.Word)
			u.stems = append(u.stems, tok.Stem)
		}
		u.number = isDigits(strings.Join(u.words, ""))
		u.stop = !u.quoted && len(u.words) == 1 && (u.negative || stopWords[u.words[0]])
		q.units = append(q.units, u)
	}
	// Leave out a unit that repeats an earlier one.
	seen := map[string]bool{}
	kept := q.units[:0]
	for _, u := range q.units {
		if key := strings.Join(u.stems, " "); !seen[key] {
			seen[key] = true
			kept = append(kept, u)
		}
	}
	q.units = kept
}

// gap is the text between token i and the next one.
func (q *query) gap(i int) string { return q.raw[q.toks[i].End:q.toks[i+1].Start] }

// joined reports whether token i and the next were written as one: C-46, 320.14, 10(1).
func (q *query) joined(i int) bool {
	g := q.gap(i)
	if g == "" || strings.ContainsAny(g, " \"") {
		return false
	}
	a, b := q.toks[i].Word, q.toks[i+1].Word
	switch strings.Trim(g, "()") {
	case "-":
		return true
	case ".", "/", "", ":":
		return hasDigit(a) || hasDigit(b) || len(a) == 1 && len(b) == 1
	case "&":
		return len(a) <= 2 && len(b) <= 2
	}
	return false
}

func quotedRanges(s string) [][2]int {
	var out [][2]int
	open := -1
	for i := 0; i < len(s); i++ {
		if s[i] != '"' {
			continue
		}
		if open < 0 {
			open = i
		} else {
			if strings.TrimSpace(s[open+1:i]) != "" {
				out = append(out, [2]int{open, i})
			}
			open = -1
		}
	}
	return out
}

func quoteEnd(ranges [][2]int, at int) int {
	for _, r := range ranges {
		if r[0] < at && at < r[1] {
			return r[1]
		}
	}
	return 0
}

// expand adds other spellings, legal synonyms and completions.
func (q *query) expand(x *lawIndex) {
	for i := range q.units {
		u := &q.units[i]
		if u.quoted {
			continue
		}
		u.same = sameWords[strings.Join(u.words, " ")]
		u.like = append(u.like, likeWords[strings.Join(u.stems, " ")]...)
	}
	// Two words can have a synonym together: "drunk driving".
	for i := 0; i+1 < len(q.units); i++ {
		a, b := &q.units[i], &q.units[i+1]
		if a.quoted || b.quoted || len(a.words) != 1 || len(b.words) != 1 {
			continue
		}
		if alt := likeWords[a.stems[0]+" "+b.stems[0]]; alt != nil {
			a.like = append(a.like, alt...)
			b.like = append(b.like, alt...)
		}
	}
	if !q.typing || len(q.units) == 0 {
		return
	}
	u := &q.units[len(q.units)-1]
	w := u.words[len(u.words)-1]
	if u.quoted || len(u.words) != 1 || u.number || utf8.RuneCountInString(w) < 3 || u.hi != len(q.toks) {
		return
	}
	if len(u.same) > 0 || len(u.like) > 0 {
		return // a complete word we know
	}
	known := x.wordsWithPrefix(w, 60)
	if len(known) > 0 && known[0] == w {
		return
	}
	stems := map[string]bool{u.stems[0]: true}
	for _, k := range known {
		if s := Stem(k); !stems[s] {
			stems[s] = true
			u.more = append(u.more, k)
		}
	}
	u.prefix = len(known) == 0 && len(w) >= 4
}

// ---- FTS5 text ----

func ftsPhrase(b *strings.Builder, words []string) {
	b.WriteByte('"')
	for i, w := range words { // words hold letters and digits only
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(w)
	}
	b.WriteByte('"')
}

// fts writes the unit as an FTS5 expression. With loose, legal synonyms count too.
func (u *unit) fts(b *strings.Builder, loose bool) {
	alts := append([][]string{u.words}, u.same...)
	for _, m := range u.more {
		alts = append(alts, []string{m})
	}
	if loose {
		alts = append(alts, u.like...)
	}
	b.WriteByte('(')
	for i, a := range alts {
		if i > 0 {
			b.WriteString(" OR ")
		}
		ftsPhrase(b, a)
	}
	if u.prefix {
		b.WriteString(" OR ")
		ftsPhrase(b, u.words)
		b.WriteByte('*')
	}
	b.WriteByte(')')
}

func ftsJoin(units []*unit, op string, loose bool) string {
	var b strings.Builder
	for i, u := range units {
		if i > 0 {
			b.WriteString(op)
		}
		u.fts(&b, loose)
	}
	return b.String()
}

// content returns the units that carry meaning, or all of them when the query
// is made of small words only.
func (q *query) content(skip func(*unit) bool) []*unit {
	var out, all []*unit
	for i := range q.units {
		u := &q.units[i]
		if skip != nil && skip(u) {
			continue
		}
		all = append(all, u)
		if !u.stop {
			out = append(out, u)
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

// ---- citations, titles and section numbers ----

// normCite brings a citation to one form: "S.O.R./2001-102", "SOR 2001-102" and
// "DORS/2001-102" all become "sor 2001 102".
func normCite(words []string) []string {
	var parts []string
	for _, w := range words {
		start := 0
		for i := 1; i < len(w); i++ {
			if isDigitByte(w[i]) != isDigitByte(w[i-1]) {
				parts = append(parts, w[start:i])
				start = i
			}
		}
		parts = append(parts, w[start:])
	}
	var out []string
	for i := 0; i < len(parts); {
		if n, to := citeAbbrev(parts[i:]); n > 0 {
			out = append(out, to)
			i += n
			continue
		}
		out = append(out, parts[i])
		i++
	}
	return out
}

func isDigitByte(c byte) bool { return '0' <= c && c <= '9' }

func citeAbbrev(p []string) (int, string) {
	at := func(want ...string) bool {
		if len(p) < len(want) {
			return false
		}
		for i, w := range want {
			if p[i] != w {
				return false
			}
		}
		return true
	}
	next := func(i int) bool { return len(p) > i && isDigits(p[i]) }
	switch {
	case at("r", "s", "c"), at("l", "r", "c"):
		return 3, "rsc"
	case at("lrc"):
		return 1, "rsc"
	case at("s", "o", "r"):
		return 3, "sor"
	case at("dors"):
		return 1, "sor"
	case at("c", "r", "c"):
		return 3, "crc"
	case (at("s", "c") || at("l", "c")) && next(2):
		return 2, "sc"
	case at("lc") && next(1):
		return 1, "sc"
	case at("s", "i") && next(2):
		return 2, "si"
	case at("tr") && next(1):
		return 1, "si"
	case at("chapter"), at("chap"), at("ch"):
		return 1, "c"
	}
	return 0, ""
}

func foldWords(s string) []string { return strings.Fields(Fold(s)) }

// citeKeys lists the ways to cite a document, in normCite form.
func citeKeys(d *doc) []string {
	c := &d.card
	seen := map[string]bool{}
	var keys []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			keys = append(keys, s)
		}
	}
	norm := func(s string) string { return strings.Join(normCite(foldWords(s)), " ") }
	_, name, _ := strings.Cut(c.ID, ":")
	id, cite := norm(name), norm(c.Citation)
	add(id)
	if c.Citation != "" {
		add(cite)
	}
	switch c.Kind {
	case KindAct:
		add("rsc c " + id)
		add("rsc 1985 c " + id)
		if s, ok := strings.CutPrefix(cite, "sc "); ok {
			add(s) // 1991 c 47
		}
	case KindEnacted:
		add("sc " + id)
	case KindReg:
		if s, ok := strings.CutPrefix(id, "crc c "); ok {
			add("crc " + s)
		}
	case KindBill:
		num := norm(c.BillNumber)
		add(num)
		if s, ok := strings.CutSuffix(id, " "+num); ok && num != "" {
			add(num + " " + s) // c 27 44 1
		}
	}
	return keys
}

var (
	secWordRe = regexp.MustCompile(`(?i)(?:^|[\s,;(])((?:sub-?)?sections?|(?:sub-?)?paragraphs?|ss?|secs?|sect|paras?|arts?|articles?|rules?|§§?)(?:\.\s*|\s+|)(\d[0-9A-Za-z.]*(?:\s?\([0-9A-Za-z.]{1,7}\))*)`)
	partRe    = regexp.MustCompile(`(?i)(?:^|[\s,;(])(part|schedule|division|annex|appendix)\s+(\d+(?:\.\d+)?|[ivxlc]+|[a-h])(?:$|[\s,;)])`)
	numRe     = regexp.MustCompile(`^\d+[A-Za-z]?(?:\.\d+)*(?:\s?\([0-9A-Za-z.]{1,7}\))*$`)
)

// findReference looks for a law named by citation or title, and a section number.
func (q *query) findReference(x *lawIndex) {
	setSection := func(label string, from, to int) {
		q.section = strings.TrimRight(strings.TrimSpace(label), ".")
		q.secLo, q.secHi = q.tokenRange(from, to)
	}
	if m := secWordRe.FindStringSubmatchIndex(q.raw); m != nil {
		setSection(q.raw[m[4]:m[5]], m[2], m[5])
	} else if m := partRe.FindStringSubmatchIndex(q.raw); m != nil {
		setSection(q.raw[m[2]:m[5]], m[2], m[5])
	}
	free := func(i int) bool { return i < q.secLo || i >= q.secHi }

	x.findCite(q, free)
	if q.docs == nil {
		x.findTitle(q, free)
	}
	// "criminal code 320.14" and "320.14 criminal code"
	if q.docs != nil && q.section == "" {
		for _, r := range [][2]int{{q.docHi, len(q.toks)}, {0, q.docLo}} {
			if r[0] >= r[1] {
				continue
			}
			s := strings.TrimSpace(strings.Trim(q.raw[q.toks[r[0]].Start:q.end(r[1])], " ,;"))
			if numRe.MatchString(s) {
				setSection(s, q.toks[r[0]].Start, q.end(r[1]))
				break
			}
		}
	}
}

// end is the byte offset where token range [..hi) stops, with closing brackets.
func (q *query) end(hi int) int {
	e := q.toks[hi-1].End
	for e < len(q.raw) && q.raw[e] == ')' {
		e++
	}
	return e
}

func (q *query) tokenRange(from, to int) (lo, hi int) {
	lo = len(q.toks)
	for i, t := range q.toks {
		if t.Start >= from && t.End <= to {
			lo, hi = min(lo, i), i+1
		}
	}
	if hi == 0 {
		return 0, 0
	}
	return lo, hi
}

func (x *lawIndex) findCite(q *query, free func(int) bool) {
	n := len(q.toks)
	for size := min(n, 9); size > 0; size-- {
		for lo := 0; lo+size <= n; lo++ {
			ok, digits := true, false
			for i := lo; i < lo+size; i++ {
				ok = ok && free(i)
				digits = digits || hasDigit(q.toks[i].Word)
			}
			if !ok || !digits {
				continue
			}
			// A code in the middle of other words must be written as one (C-46, C46).
			if size <= 2 && size < n && strings.Contains(q.raw[q.toks[lo].Start:q.toks[lo+size-1].End], " ") {
				continue
			}
			if size == 1 && isDigits(q.toks[lo].Word) {
				continue
			}
			words := make([]string, size)
			for i := range words {
				words[i] = q.toks[lo+i].Word
			}
			list := x.byCite[strings.Join(normCite(words), " ")]
			if len(list) == 0 {
				continue
			}
			bill := lo > 0 && (q.toks[lo-1].Word == "bill" || q.toks[lo-1].Word == "bills")
			if bill {
				var bills []int32
				for _, i := range list {
					if x.docs[i].card.Kind == KindBill {
						bills = append(bills, i)
					}
				}
				if len(bills) == 0 {
					bill = false
				} else {
					list = bills
				}
			}
			q.docs, q.docLo, q.docHi, q.billish = list, lo, lo+size, bill
			if bill {
				q.docLo--
			}
			return
		}
	}
}

func (x *lawIndex) findTitle(q *query, free func(int) bool) {
	n := len(q.toks)
	for size := min(n, x.maxTitle); size > 0; size-- {
	next:
		for lo := 0; lo+size <= n; lo++ {
			var b strings.Builder
			for i := lo; i < lo+size; i++ {
				if !free(i) {
					continue next
				}
				if i > lo {
					b.WriteByte(' ')
				}
				b.WriteString(q.toks[i].Word)
			}
			if list := x.byTitle[b.String()]; len(list) > 0 {
				if size == 1 && stopWords[q.toks[lo].Word] {
					continue
				}
				q.docs, q.docLo, q.docHi, q.byName = list, lo, lo+size, true
				if lo > 0 && q.toks[lo-1].Word == "the" {
					q.docLo--
				}
				return
			}
		}
	}
}

// namesLaw reports whether the document was named as a law, with a citation or
// a word like "act", and not just by a common name such as "GST".
func (q *query) namesLaw() bool {
	if q.docs == nil {
		return false
	}
	if !q.byName {
		return true
	}
	for _, t := range q.toks[q.docLo:q.docHi] {
		switch t.Stem {
		case "act", "code", "regul", "order", "rule", "charter", "constitut":
			return true
		}
	}
	return false
}

// inDoc and inSection report whether a unit is part of the reference.
func (q *query) inDoc(u *unit) bool     { return q.docs != nil && u.lo >= q.docLo && u.hi <= q.docHi }
func (q *query) inSection(u *unit) bool { return q.section != "" && u.lo >= q.secLo && u.hi <= q.secHi }
