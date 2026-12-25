package ingest

import (
	"regexp"
	"strconv"
	"strings"

	"lawbot/internal/store"
)

// doc is one document ready to be stored.
type doc struct {
	id, kind                    string
	title, long, sort, citation string
	status, note                string
	jurisdiction                string
	year                        int
	enacted, amended, current   string
	bill                        string
	parl, sess                  int
	origin, billType, sponsor   string
	minister                    string
	words, sections             int
	official, preview, url      string
	extra                       map[string]any
	rows                        []row
	terms                       []term
	recent                      []recentAmend
	notes                       []amendNote
	enabling                    []string          // Acts a regulation is made under
	amends                      map[string]string // document -> where it is amended
	enacts                      []string
	by                          []string // chapters named in the history notes
	limsID                      string
	chapter                     string // "2018-27"
	summary                     *store.Summary
	source                      string
	decade                      int // when first enacted, 0 when the files do not say
	problems                    []string
}

type row struct {
	kind                 string
	level                int
	label, title, anchor string
	html, history, flag  string
	plain                string
	main                 bool // a section of the main text, not of a schedule
}

type term struct{ term, label, text string }

type recentAmend struct{ citation, date, link string }

// builder turns one parsed file into a doc.
type builder struct {
	cat    *catalog
	d      *doc
	labels map[string]bool   // section numbers of the main text
	local  map[string]string // titles this Act pins to a chapter in its headings
	used   map[string]bool   // anchors taken
	odd    map[string]bool   // unknown elements already reported
	count  map[string]int    // running numbers for anchors
	sec    *renderer         // for sections, headings and other whole rows
	out    *renderer         // for loose blocks between them
	open   int               // row that loose blocks may still join, or -1
	skip   *node             // a heading already used as a schedule's title
}

func newBuilder(cat *catalog, d *doc) *builder {
	b := &builder{cat: cat, d: d, used: map[string]bool{}, odd: map[string]bool{}, count: map[string]int{}, open: -1}
	b.sec, b.out = b.renderer(), b.renderer()
	return b
}

func (b *builder) unknown(name, where string) {
	if b.odd == nil || b.odd[name] {
		return
	}
	b.odd[name] = true
	b.d.problems = append(b.d.problems, b.d.id+": unknown element <"+name+"> "+where+", shown as plain text")
}

func (b *builder) add(rw row) int {
	a := cleanAnchor(rw.anchor)
	for n, base := 2, a; b.used[a]; n++ {
		a = base + "-" + strconv.Itoa(n)
	}
	b.used[a] = true
	rw.anchor = a
	b.d.rows = append(b.d.rows, rw)
	return len(b.d.rows) - 1
}

func (b *builder) next(k string) string {
	b.count[k]++
	return k + strconv.Itoa(b.count[k])
}

func cleanAnchor(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-', r == '.':
			return r
		}
		return '_'
	}, s)
}

// scope says where in the document we are.
type scope struct {
	pre   string // anchor prefix: "" in the main text, "sch-2-" in a schedule
	depth int    // how deep in schedules, 0 for the main text
	group int    // how deep in Part and Division wrappers
}

// Sizes, in bytes of HTML, that decide when a schedule is cut into rows.
const (
	bigSchedule = 60 << 10
	chunkSize   = 40 << 10
)

// Elements that only group others.
var wrappers = map[string]bool{
	"RegulationPiece": true, "BillPiece": true, "BillInternal": true, "Body": true, "Group": true,
	"DocumentInternal": true, "ConventionAgreementTreaty": true, "SectionPiece": true, "FormGroup": true,
	"Group1-Part": true, "Group2-Division": true, "Group3-Subdivision": true, "Group4": true,
	"RelatedOrNotInForce": true,
}

// holdsSections reports whether numbered sections sit directly in the wrappers.
func holdsSections(kids []*node) bool {
	for _, k := range kids {
		if k.name == "Section" || wrappers[k.name] && holdsSections(k.kids) {
			return true
		}
	}
	return false
}

// weigh estimates how much HTML nodes will make.
func weigh(kids []*node) int {
	n := 0
	for _, k := range kids {
		if k.name == "" {
			n += len(k.text)
		} else {
			n += 16 + weigh(k.kids)
		}
	}
	return n
}

// body writes a run of siblings as rows: sections, headings and schedules each
// get their own, and whatever lies between them is gathered.
func (b *builder) body(kids []*node, sc scope) {
	for i := 0; i < len(kids); i++ {
		k := kids[i]
		if k == b.skip {
			continue
		}
		switch k.name {
		case "Section":
			b.flush(sc)
			b.section(k, sc)
		case "Heading", "GroupHeading":
			b.flush(sc)
			b.heading(k, sc)
		case "ScheduleFormHeading":
			b.flush(sc)
			b.heading(k, sc)
		case "Schedule":
			b.flush(sc)
			b.schedule(k, sc)
		case "Reserved":
			b.flush(sc)
			b.sec.inline(k.kids)
			txt := plainText(b.sec.html())
			b.add(row{kind: "note", title: txt, history: b.sec.history(), anchor: sc.pre + b.next("n-")})
		case "PageBreak", "RunningHead":
		case "FormGroup":
			if h := findHead(k.kids); h != nil && h.name == "ScheduleFormHeading" {
				b.flush(sc)
				b.schedule(k, sc)
				continue
			}
			b.body(k.kids, sc)
		case "Group1-Part", "Group2-Division", "Group3-Subdivision", "Group4":
			in := sc
			in.group++
			b.body(k.kids, in)
		case "TableGroup":
			b.out.split = func(r *renderer, cut bool) bool {
				if cut {
					b.flush(sc)
				}
				return len(r.w.b) > chunkSize
			}
			b.out.tableGroup(k)
			b.out.split = nil
			b.full(sc)
		case "List":
			for j := 0; j < len(k.kids); {
				if k.kids[j].name == "Item" {
					j += b.out.items(k.kids[j:])
				} else {
					b.out.flow(k.kids[j : j+1])
					j++
				}
				b.full(sc)
			}
		default:
			if wrappers[k.name] {
				b.body(k.kids, sc)
				continue
			}
			if inlineNames[k.name] {
				j := i + 1
				for j < len(kids) && inlineNames[kids[j].name] {
					j++
				}
				b.out.flow(kids[i:j])
				i = j - 1
				continue
			}
			i += b.out.block(kids[i:]) - 1
			b.full(sc)
		}
	}
}

func (b *builder) full(sc scope) {
	if len(b.out.w.b) > chunkSize {
		b.flush(sc)
	}
}

// flush stores the loose blocks gathered so far.
func (b *builder) flush(sc scope) {
	html, hist := b.out.html(), b.out.history()
	if html == "" && hist == "" {
		return
	}
	if b.open >= 0 && b.open == len(b.d.rows)-1 {
		rw := &b.d.rows[b.open]
		rw.html += html
		rw.history = joinNotes(rw.history, hist)
		b.open = -1
		return
	}
	kind := "section"
	if sc.depth > 0 {
		kind = "schedule"
	}
	b.add(row{kind: kind, level: sc.depth, html: html, history: hist, anchor: sc.pre + b.next("p-")})
}

func joinNotes(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "; " + b
}

// label returns a section number without the star that points at its footnote
// and without the full stop older Acts print after it.
func (b *builder) label(l *node) string {
	if l == nil {
		return ""
	}
	var kids []*node
	for _, k := range l.kids {
		if k.name != "FootnoteRef" {
			kids = append(kids, k)
		}
	}
	return strings.TrimSpace(strings.TrimSuffix(b.sec.plain(kids), "."))
}

// gone reports whether everything visible is a "[Repealed, ...]" note.
func gone(kids []*node) bool {
	any := false
	var check func([]*node) bool
	check = func(kids []*node) bool {
		for i, k := range kids {
			switch {
			case k.name == "Repealed":
				any = true
			case k.name == "Footnote" || k.name == "HistoricalNote" || k.name == "Label":
			case k.name == "":
				if ink(kids[i : i+1]) {
					return false
				}
			case !check(k.kids):
				return false
			}
		}
		return true
	}
	return check(kids) && any
}

var repealedOnly = regexp.MustCompile(`^\[\s?(?:Repeal|Revoked)[^\]]*\]\.?$`)

func (b *builder) section(k *node, sc scope) {
	r := b.sec
	notes, label, rest := parts(k)
	lab := b.label(label)
	var titles []string
	for _, m := range notes {
		if kids := r.noteKids(m); len(kids) > 0 {
			titles = append(titles, r.plain(kids))
		}
	}
	rw := row{kind: "section", level: sc.depth, label: lab, title: strings.Join(titles, "\n"), main: sc.depth == 0}
	// A numberless section that only wraps a schedule is that schedule.
	if lab == "" && len(titles) == 0 {
		only := true
		for i, c := range rest {
			if c.name != "Schedule" && ink(rest[i:i+1]) {
				only = false
			}
		}
		if only && len(rest) > 0 {
			b.body(rest, sc)
			return
		}
	}
	if notYet(k) {
		rw.flag = "not_in_force"
		r.nif = -1 << 20 // the whole section is marked, its parts need not be
	}
	r.defs, r.want = nil, b.d.kind != "enacted"
	r.flow(rest)
	r.nif, r.want = 0, false
	rw.html, rw.history = r.html(), r.history()
	if gone(rest) || repealedOnly.MatchString(clipBytes(plainText(clipBytes(rw.html, 600)), 400)) {
		rw.flag = "repealed"
	}
	for _, t := range r.defs {
		t.label = lab
		b.d.terms = append(b.d.terms, t)
	}
	switch {
	case lab != "":
		rw.anchor = sc.pre + "s-" + lab
	default:
		rw.anchor = sc.pre + b.next("s-u")
	}
	b.add(rw)
}

func clipBytes(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// headParts splits a heading into its number, its words and everything else.
func (b *builder) headParts(k *node) (label, title string, after []*node, dead bool) {
	r := b.sec
	var titles []string
	alive := false
	for i, c := range k.kids {
		switch c.name {
		case "Label":
			label = b.label(c)
		case "TitleText":
			if ink(c.kids) {
				titles = append(titles, r.plain(c.kids))
				if gone(c.kids) {
					dead = true
				} else {
					alive = true
				}
			}
		case "Separator":
		case "HistoricalNote":
			r.histNote(c)
		case "MarginalNote":
			if kids := r.noteKids(c); len(kids) > 0 {
				r.hist = append(r.hist, r.plain(kids))
			}
		case "Note":
			if strings.HasPrefix(r.plain(c.kids), "[Repealed") {
				dead = true
			}
			after = append(after, c)
		default:
			if ink(k.kids[i : i+1]) {
				after = append(after, c)
			}
		}
	}
	return label, strings.Join(titles, "\n"), after, dead && !alive
}

func (b *builder) heading(k *node, sc scope) {
	label, title, after, dead := b.headParts(k)
	b.sec.flow(after)
	rw := row{kind: "heading", label: label, title: title, html: b.sec.html(), history: b.sec.history(), anchor: sc.pre + b.next("h-")}
	if rw.label == "" && rw.title == "" && rw.html == "" && rw.history == "" {
		return
	}
	rw.level, _ = strconv.Atoi(k.get("level"))
	if rw.level < 1 {
		rw.level = max(sc.group, 1)
	}
	rw.level = min(rw.level, 6)
	if dead {
		rw.flag = "repealed"
	}
	b.add(rw)
}

// findHead returns the heading a schedule or form opens with, if any.
func findHead(kids []*node) *node {
	for i, k := range kids {
		if !ink(kids[i : i+1]) {
			continue
		}
		if k.name == "ScheduleFormHeading" || k.name == "Heading" || k.name == "GroupHeading" {
			return k
		}
		if wrappers[k.name] {
			return findHead(k.kids)
		}
		return nil
	}
	return nil
}

func (b *builder) schedule(k *node, sc scope) {
	if id := k.get("id"); id == "NifProvs" || id == "RelatedProvs" {
		b.relatedProvs(k, id == "NifProvs")
		return
	}
	r := b.sec
	pre := sc.pre + b.next(sc.pre + "sch-")[len(sc.pre):]
	rw := row{kind: "schedule", level: sc.depth, anchor: pre}
	rest := k.kids
	var after []*node
	dead := false
	head := k.child("ScheduleFormHeading")
	if head == nil {
		head = findHead(k.kids)
	}
	if head != nil {
		rw.label, rw.title, after, dead = b.headParts(head)
		b.skip = head
	}
	if notYet(k) {
		rw.flag = "not_in_force"
	}
	r.flow(after)
	rw.html, rw.history = r.html(), r.history()
	in := scope{pre: pre + "-", depth: sc.depth + 1}
	idx := b.add(rw)
	if holdsSections(rest) || weigh(rest) > bigSchedule {
		b.open = idx
		b.body(rest, in)
		b.flush(in)
		b.open = -1
	} else {
		r.skip = head
		r.flow(rest)
		r.skip = nil
		b.d.rows[idx].html += r.html()
		b.d.rows[idx].history = joinNotes(b.d.rows[idx].history, r.history())
	}
	if len(b.d.rows)-1 == idx {
		p := &b.d.rows[idx]
		if dead && p.html == "" || gone(without(rest, head)) || repealedOnly.MatchString(clipBytes(plainText(clipBytes(p.html, 600)), 400)) {
			p.flag = "repealed"
		}
	}
}

func without(kids []*node, x *node) []*node {
	var out []*node
	for _, k := range kids {
		if k != x {
			out = append(out, k)
		}
	}
	return out
}

// relatedProvs writes the related provisions, or the amendments that are not
// yet in force, that Justice Canada prints after the law itself.
func (b *builder) relatedProvs(k *node, nif bool) {
	r := b.sec
	flag := ""
	if nif {
		flag = "not_in_force"
	}
	title := ""
	if h := k.child("ScheduleFormHeading"); h != nil {
		_, title, _, _ = b.headParts(h)
	}
	b.add(row{kind: "related", title: title, html: r.html(), history: r.history(), flag: flag, anchor: b.next("rel-")})
	cur := row{}
	r.quote++
	save := func() {
		cur.html, cur.history = r.html(), r.history()
		if cur.html != "" || cur.history != "" || cur.title != "" {
			cur.kind, cur.level, cur.flag, cur.anchor = "related", 1, flag, b.next("rel-")
			b.add(cur)
		}
		cur = row{}
	}
	var walk func([]*node)
	walk = func(kids []*node) {
		for i := 0; i < len(kids); {
			c := kids[i]
			switch {
			case c.name == "ScheduleFormHeading":
				i++
			case c.name == "Heading" && c.get("style") == "nifrp":
				save()
				var after []*node
				cur.label, cur.title, after, _ = b.headParts(c)
				r.flow(after)
				i++
			case c.name == "BillPiece" || c.name == "RegulationPiece" || c.name == "RelatedOrNotInForce":
				walk(c.kids)
				i++
			case c.name == "" && !ink(kids[i:i+1]):
				i++
			default:
				i += r.block(kids[i:])
			}
		}
	}
	walk(k.kids)
	save()
	r.quote--
}

// single writes a whole element as one row.
func (b *builder) single(k *node, rw row) {
	r := b.sec
	var titles []string
	var rest []*node
	for _, c := range k.kids {
		if c.name == "MarginalNote" && len(rest) == 0 {
			if kids := r.noteKids(c); len(kids) > 0 {
				titles = append(titles, r.plain(kids))
			}
			continue
		}
		if c.name == "" && !ink([]*node{c}) {
			continue
		}
		rest = append(rest, c)
	}
	if len(titles) > 0 {
		rw.title = strings.Join(titles, "\n")
	}
	r.flow(rest)
	rw.html, rw.history = r.html(), r.history()
	if rw.html == "" && rw.history == "" {
		return
	}
	b.add(rw)
}

func (b *builder) intro(k *node) {
	for i, c := range k.kids {
		switch c.name {
		case "Preamble":
			b.single(c, row{kind: "preamble", title: "Preamble", anchor: "preamble"})
		case "Enacts":
			b.single(c, row{kind: "enacts", title: "Enacting clause", anchor: "enacts"})
		case "Recommendation":
			b.single(c, row{kind: "note", title: "Recommendation", anchor: "recommendation"})
		case "Summary":
			b.sec.flow(c.kids)
			b.d.official = b.sec.html()
			b.sec.history()
		default:
			if ink(k.kids[i : i+1]) {
				b.unknown(c.name, "in the introduction")
				b.single(&node{kids: []*node{c}}, row{kind: "note", anchor: b.next("n-")})
			}
		}
	}
}

// build runs over the whole file.
func (b *builder) build(root *node) {
	d := b.d
	b.labels = map[string]bool{}
	b.collectLabels(root.kids)
	b.local = map[string]string{}
	if d.kind == "enacted" {
		b.pinTitles(root)
	}
	if rep := root.child("Repealed"); rep != nil {
		b.sec.flow([]*node{rep})
		html := b.sec.html()
		d.note = plainText(html)
		b.add(row{kind: "note", title: "Repealed", html: html, flag: "repealed", anchor: "repealed"})
	}
	if n := root.at("Identification", "ReaderNote"); n != nil {
		b.single(n, row{kind: "note", title: "Note", anchor: b.next("n-")})
	}
	if ident := root.child("Identification"); ident != nil {
		for _, n := range ident.all("Note") {
			b.single(n, row{kind: "note", title: "Note", anchor: b.next("n-")})
		}
	}
	hasBody := root.child("Body") != nil
	for i, k := range root.kids {
		switch k.name {
		case "Identification", "Repealed":
		case "Introduction":
			b.intro(k)
		case "Order":
			if hasBody {
				b.single(k, row{kind: "enacts", title: "Order", anchor: "order"})
			} else {
				b.single(k, row{kind: "section", title: "Order", anchor: "order", main: true})
			}
		case "Body":
			b.body(k.kids, scope{})
			b.flush(scope{})
		case "Schedule":
			b.schedule(k, scope{})
		case "RecentAmendments":
			for _, a := range k.all("Amendment") {
				c := a.child("AmendmentCitation")
				if c == nil {
					continue
				}
				d.recent = append(d.recent, recentAmend{b.sec.plain(c.kids), isoOnly(b.sec.plain(kidsOf(a.child("AmendmentDate")))), c.get("link")})
			}
		default:
			if ink(root.kids[i : i+1]) {
				if !blockNames[k.name] {
					b.unknown(k.name, "at the top level")
				}
				b.single(&node{kids: []*node{k}}, row{kind: "note", anchor: b.next("n-")})
			}
		}
	}
	if d.kind == "enacted" {
		b.findAmended(root)
	}
}

func (b *builder) collectLabels(kids []*node) {
	for _, k := range kids {
		switch {
		case k.name == "Section":
			if l := b.label(k.child("Label")); l != "" {
				b.labels[l] = true
			}
		case k.name == "Body" || strings.HasPrefix(k.name, "Group"):
			b.collectLabels(k.kids)
		}
	}
}

// ---- which laws an Act as passed changes ----

var (
	rsChapter  = regexp.MustCompile(`^R\.S\.(?:, 1985)?, c\. ?([A-Z]-[\d.]+)`)
	rsSupp     = regexp.MustCompile(`^R\.S\.(?:, 1985)?, c\. ?(\d+) \((\d)\w+ Supp\.\)`)
	scChapter  = regexp.MustCompile(`^(\d{4})(?:-\d{2,4})*, c\. ?(\d+)`)
	changeVerb = regexp.MustCompile(`\b(?:is|are) (?:amended|replaced|repealed|renumbered|struck|deleted|further amended)|\badding the following|\bcomes? into force`)
	amendVerb  = regexp.MustCompile(`\b(?:is|are) (?:further )?(?:amended|replaced|repealed|renumbered|struck|deleted)|\badding the following`)
)

// byCite finds the law printed in the margin beside a heading:
// "R.S., c. C-46", "1991, c. 47", "SOR/2001-102".
func (c *catalog) byCite(cite, title string) string {
	if m := rsChapter.FindStringSubmatch(cite); m != nil {
		return c.byLink(strings.TrimSuffix(m[1], "."))
	}
	var hits []*docHead
	if m := rsSupp.FindStringSubmatch(cite); m != nil {
		hits = c.acts["supp-"+m[2]+"-"+m[1]]
	} else if m := scChapter.FindStringSubmatch(cite); m != nil {
		hits = c.acts[m[1]+"-"+m[2]]
	} else {
		return c.byInstrument(cite)
	}
	want := normTitle(title)
	for _, h := range hits {
		if normTitle(h.title) == want || normTitle(h.long) == want {
			return h.id
		}
	}
	if len(hits) == 1 {
		return hits[0].id
	}
	return ""
}

// pinTitles reads the headings of an amending Act, which name each law beside
// its chapter number. That settles which of two laws of the same name is meant.
func (b *builder) pinTitles(root *node) {
	root.walk(func(n *node) bool {
		if n.name == "AmendedText" {
			return false
		}
		if n.name != "Heading" {
			return true
		}
		m, t := n.child("MarginalNote"), n.child("TitleText")
		if m == nil || t == nil {
			return false
		}
		title := b.sec.plain(t.kids)
		if id := b.cat.byCite(b.sec.plain(m.kids), title); id != "" {
			b.local[normTitle(title)] = id
		}
		return false
	})
}

// findAmended lists the laws whose text an amending section says it changes.
func (b *builder) findAmended(root *node) {
	b.d.amends = map[string]string{}
	var walk func([]*node)
	walk = func(kids []*node) {
		for _, k := range kids {
			if k.name != "Section" {
				if k.name == "Body" || wrappers[k.name] {
					walk(k.kids)
				}
				continue
			}
			lab := b.label(k.child("Label"))
			k.walk(func(n *node) bool {
				if n.name == "AmendedText" || n.name == "Definition" || n.name == "MarginalNote" {
					return false
				}
				if n.name != "Text" {
					return true
				}
				x := n.child("XRefExternal")
				if x == nil || !amendVerb.MatchString(b.sec.plain(n.kids)) {
					return false
				}
				id := b.resolve(x, "")
				if id != "" {
					if _, ok := b.d.amends[id]; !ok {
						b.d.amends[id] = "s. " + lab
					}
				}
				return false
			})
		}
	}
	walk(root.kids)
}

func (b *builder) resolve(x *node, after string) string {
	title := b.sec.plain(x.kids)
	if id := b.local[normTitle(title)]; id != "" {
		return id
	}
	return b.cat.resolve(b.d, x.get("reference-type"), x.get("link"), title, after)
}
