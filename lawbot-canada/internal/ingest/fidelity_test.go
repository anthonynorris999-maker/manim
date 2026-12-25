package ingest

import (
	"context"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode"
)

// The official files, when this machine has them. LAWS_XML overrides the path.
func dataset(t testing.TB) string {
	dir := os.Getenv("LAWS_XML")
	if dir == "" {
		dir = "/workspace/justicecanada/laws-lois-xml"
	}
	if _, err := os.Stat(dir + "/" + dirActs); err != nil {
		t.Skip("the official files are not on this machine")
	}
	return dir
}

var scanned = sync.OnceValues(func() (*catalog, []job) {
	dir := os.Getenv("LAWS_XML")
	if dir == "" {
		dir = "/workspace/justicecanada/laws-lois-xml"
	}
	cat, jobs, err := scan(context.Background(), DirSource(dir), os.DirFS("../../content"), &Report{}, &progress{})
	if err != nil {
		panic(err)
	}
	return cat, jobs
})

// official reads the words of a file straight from its tree, knowing nothing of
// how the importer renders them. Each rule here is a deliberate, documented
// difference between the file and what the app shows.
type official struct {
	kind       string
	text, hist strings.Builder
}

func (o *official) all(kids []*node) {
	for _, k := range kids {
		o.node(k)
	}
}

func (o *official) node(k *node) {
	switch k.name {
	case "":
		o.text.WriteString(k.text)
	case "PageBreak", "RunningHead", "Leader", "LeaderRightJustified", "Image", "Separator":
		// page furniture, and dots that lead the eye
	case "HistoricalNote":
		o.hist.WriteString(textOf(k))
	case "Heading", "GroupHeading", "ScheduleFormHeading":
		// The number and title come first, whatever else the heading holds.
		for pass := range 2 {
			for _, c := range k.kids {
				main := c.name == "Label" || c.name == "TitleText"
				switch {
				case main != (pass == 0):
				case c.name == "MarginalNote":
					o.hist.WriteString(textOf(c)) // the chapter number of the law being amended
				default:
					o.node(c)
				}
			}
		}
	case "MarginalNote":
		// Acts as passed print the source of older text in the margin.
		if o.kind == "enacted" && citeNote.MatchString(strings.Join(strings.Fields(textOf(k)), " ")) {
			o.hist.WriteString(textOf(k))
			return
		}
		o.all(k.kids)
	case "TableGroup", "ImageGroup":
		for pass := range 2 {
			for _, c := range k.kids {
				under := c.name == "Caption" && (c.get("position") == "under" || k.name == "ImageGroup" && c.get("position") != "over")
				if under == (pass == 1) {
					o.node(c)
				}
			}
		}
	case "Definition":
		o.definition(k)
	default:
		o.all(k.kids)
	}
}

// In Acts as passed, the margin repeats the English term (dropped) and gives
// the French one (shown after the definition).
func (o *official) definition(k *node) {
	var notes []*node
	for _, c := range k.kids {
		if c.name == "MarginalNote" {
			notes = append(notes, c)
		}
	}
	last := lastText(k)
	repeats := false
	if len(notes) > 0 && k.child("Text") != nil {
		n := normTerm(textOf(notes[0]))
		repeats = n != "" && strings.HasPrefix(normTerm(textOf(k.child("Text"))), n)
	}
	if !repeats {
		for _, n := range notes {
			o.node(n)
		}
		notes = nil
	}
	var walk func(*node)
	walk = func(n *node) {
		if n == last && len(notes) > 1 {
			o.all(n.kids)
			for _, m := range notes[1:] {
				o.all(m.kids)
			}
			return
		}
		if n != k && n.name == "MarginalNote" {
			o.node(n)
			return
		}
		inside := false
		n.walk(func(x *node) bool { inside = inside || x == last; return !inside })
		if n.name == "" || !inside {
			o.node(n)
			return
		}
		for _, c := range n.kids {
			if n == k && c.name == "MarginalNote" {
				continue
			}
			walk(c)
		}
	}
	walk(k)
}

// letters keeps what both sides must agree on: every character except white
// space, full stops, brackets, rules and footnote stars, which the layout adds
// or drops.
func letters(s string) string {
	s = strings.ReplaceAll(s, noPicture, "")
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', '.', '_', '(', ')', ';', ',', '÷', '\u202f', '\u0305', '*', '\u00a0':
			return -1
		}
		if r >= 0x2000 && r <= 0x200a {
			return -1
		}
		return r
	}, s)
}

func rendered(d *doc) (text, hist string) {
	var b, h strings.Builder
	b.WriteString(plainText(d.official))
	for i := range d.rows {
		rw := &d.rows[i]
		title := rw.title
		switch {
		case rw.kind == "preamble" && title == "Preamble", rw.kind == "enacts" && (title == "Enacting clause" || title == "Order"),
			rw.kind == "note" && (title == "Note" || title == "Repealed" || title == "Recommendation"), rw.anchor == "order":
			title = "" // our own words, naming a part that has no title
		}
		if rw.kind == "section" {
			b.WriteString(title + rw.label + rw.plain)
		} else {
			b.WriteString(rw.label + title + rw.plain)
		}
		h.WriteString(rw.history)
	}
	return b.String(), h.String()
}

func firstDiff(a, b string) string {
	x, y := []rune(a), []rune(b)
	i := 0
	for i < len(x) && i < len(y) && x[i] == y[i] {
		i++
	}
	cut := func(r []rune) string { return string(r[min(len(r), max(0, i-40)):min(len(r), i+60)]) }
	return "\n   file: " + cut(x) + "\n   ours: " + cut(y)
}

func checkDoc(t *testing.T, cat *catalog, j job) {
	data, err := j.file.read()
	if err != nil {
		t.Error(err)
		return
	}
	d, err := j.make(data)
	if err != nil {
		t.Error(j.file.name, err)
		return
	}
	root, _ := parseXML(data)
	o := &official{kind: d.kind}
	if r := root.child("Repealed"); r != nil {
		o.node(r)
	}
	if id := root.child("Identification"); id != nil {
		for _, c := range append(id.all("ReaderNote"), id.all("Note")...) {
			o.node(c)
		}
	}
	for _, k := range root.kids {
		switch k.name {
		case "Identification", "RecentAmendments", "Repealed":
		case "Introduction":
			// Parliament's summary is kept with the document, ahead of its text.
			for _, c := range k.all("Summary") {
				var s official
				s.node(c)
				head := o.text.String()
				o.text.Reset()
				o.text.WriteString(s.text.String() + head)
			}
			for _, c := range k.kids {
				if c.name != "Summary" {
					o.node(c)
				}
			}
		default:
			o.node(k)
		}
	}
	text, hist := rendered(d)
	if a, b := letters(o.text.String()), letters(text); a != b {
		t.Errorf("%s: text differs%s", d.id, firstDiff(a, b))
	}
	if a, b := letters(o.hist.String()), letters(hist); a != b {
		t.Errorf("%s: history differs%s", d.id, firstDiff(a, b))
	}
	checkHTML(t, cat, d)
	checkWords(t, root, d)
}

// checkWords looks for words that the layout glued together: every word we show
// must appear in the file, read either with or without a break at each tag.
func checkWords(t *testing.T, root *node, d *doc) {
	var with, without strings.Builder
	root.walk(func(n *node) bool {
		if n.name == "" {
			with.WriteString(n.text)
			without.WriteString(n.text)
		} else {
			with.WriteByte(' ')
			if !inlineNames[n.name] {
				without.WriteByte(' ')
			}
		}
		return true
	})
	if root.first("math") != nil {
		return // the parts of a formula sit side by side on purpose
	}
	known := map[string]bool{}
	for _, s := range []string{with.String(), without.String()} {
		for _, w := range wordsOf(s) {
			known[w] = true
		}
	}
	for i := range d.rows {
		for _, w := range wordsOf(strings.ReplaceAll(d.rows[i].plain, noPicture, " ")) {
			if !known[w] && len(w) > 5 && !strings.ContainsAny(w, "0123456789") {
				t.Errorf("%s %s: glued word %q", d.id, d.rows[i].anchor, w)
				known[w] = true
			}
		}
	}
}

func wordsOf(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\u200b' && r != '\u0305'
	})
}

var allowed = regexp.MustCompile(`^(?:div class="(?:pv l[1-6]|bd|df|fm|fx|tw|am)"|div class="am" lang="[a-z-]+"|span class="(?:lb|rp|nif)"|p|p class="ct"|h5 class="mn"|h4 class="gh"|` +
	`dfn|i|i lang="[a-z-]+"|b|sup|sub|cite|br|ul class="ls"|li|dl class="fd"|dt|dd|aside class="fn"|figure class="im"|` +
	`table|thead|thead data-cont="1"|tbody|tr|t[dh](?: colspan="\d+")?(?: rowspan="\d+")?|a class="x" data-doc="[^"<>]+"(?: data-sec="[^"<>]+")?|a class="xi" data-sec="[^"<>]+")$`)

var linkTo = regexp.MustCompile(`data-doc="([^"]+)"(?: data-sec="([^"]+)")?`)

// checkHTML makes sure that the markup is well formed, uses only what the
// blueprint allows, and that every link leads somewhere.
func checkHTML(t *testing.T, cat *catalog, d *doc) {
	labels, anchors := map[string]bool{}, map[string]bool{}
	for i := range d.rows {
		rw := &d.rows[i]
		if rw.main {
			labels[rw.label] = true
		}
		if anchors[rw.anchor] || rw.anchor == "" {
			t.Errorf("%s: anchor %q is not unique", d.id, rw.anchor)
		}
		anchors[rw.anchor] = true
	}
	if h := cat.byID[d.id]; h != nil {
		for l := range h.labels {
			if !labels[l] {
				t.Errorf("%s: links may point at section %q, which has no row", d.id, l)
				break
			}
		}
	}
	for i := range d.rows {
		rw := &d.rows[i]
		if err := wellFormed(rw.html); err != "" {
			t.Errorf("%s %s: %s", d.id, rw.anchor, err)
			return
		}
		for _, m := range linkTo.FindAllStringSubmatch(rw.html, -1) {
			if h := cat.byID[m[1]]; h == nil || h.stub || m[2] != "" && !h.labels[m[2]] {
				t.Errorf("%s %s: dead link to %s %s", d.id, rw.anchor, m[1], m[2])
			}
		}
	}
}

var nested = regexp.MustCompile(`<p[^>]*>(?:[^<]|<(?:/?(?:a|b|i|sup|sub|cite|span|dfn)\b|br)[^>]*>)*<(?:div|p|h4|h5|ul|table|aside|figure)`)

func wellFormed(h string) string {
	var stack []string
	for s := h; ; {
		i := strings.IndexByte(s, '<')
		if i < 0 {
			break
		}
		e := strings.IndexByte(s[i:], '>')
		if e < 0 {
			return "a tag is never closed"
		}
		tag := s[i+1 : i+e]
		s = s[i+e+1:]
		if strings.HasPrefix(tag, "/") {
			if len(stack) == 0 || stack[len(stack)-1] != tag[1:] {
				return "mismatched <" + tag + "> after " + strings.Join(stack, " ")
			}
			stack = stack[:len(stack)-1]
			continue
		}
		if !allowed.MatchString(tag) {
			return "tag not in the blueprint: <" + tag + ">"
		}
		name, _, _ := strings.Cut(tag, " ")
		if name != "br" {
			stack = append(stack, name)
		}
	}
	if len(stack) > 0 {
		return "left open: " + strings.Join(stack, " ")
	}
	if m := nested.FindString(h); m != "" {
		return "a block inside a paragraph: " + m[max(0, len(m)-80):]
	}
	return ""
}

func TestNothingLost(t *testing.T) {
	dataset(t)
	t.Parallel()
	cat, jobs := scanned()
	count := map[string]int{}
	for _, j := range jobs {
		k, _, _ := strings.Cut(j.id, ":")
		count[k]++
	}
	// 975 files, six of which are placeholders for Acts that are not published.
	if count["act"] < 969 || count["reg"] < 4917 || count["enacted"] < 682 {
		t.Errorf("found %v, want at least 969 Acts, 4917 regulations and 682 Acts as passed", count)
	}
	if err := parallel(context.Background(), len(jobs), func(i int) error { checkDoc(t, cat, jobs[i]); return nil }); err != nil {
		t.Error(err)
	}
}
