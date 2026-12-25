package ingest

import (
	"regexp"
	"strconv"
	"strings"
)

// renderer turns XML into the small HTML vocabulary of docs/BLUEPRINT.md. It
// writes text in the order it finds it. The few deliberate exceptions, each
// covered by the fidelity test, are:
//
//   - historical notes go to the row's history column
//   - in Acts as passed, the marginal note beside a definition repeats the
//     term; the English one is dropped and the French one closes the definition,
//     which is how Justice Canada prints it
//   - a caption marked "under" follows its table or picture
//   - the reference star on a section number is dropped, because the footnote it
//     points at is printed inside the same section with its own star
type renderer struct {
	w     hw
	b     *builder
	hist  []string // historical notes found on the way
	level int      // depth of nested .pv blocks
	ind   int      // indentation of the provision we are in
	nif   int      // inside text that is not yet in force
	quote int      // inside quoted amendments: section numbers belong to another law
	ct    bool     // the next Text continues the one before a list
	link  bool     // inside <a>, which cannot nest
	inP   bool
	pAt   int                              // where the open paragraph starts
	tail  map[*node][]*node                // definition notes to add after this Text
	split func(r *renderer, cut bool) bool // where a long table may be cut
	skip  *node                            // a heading already used as a title
	want  bool                             // collect defined terms
	defs  []term
}

func (b *builder) renderer() *renderer { return &renderer{b: b, w: hw{begin: true}} }

// html returns what has been written and starts afresh.
func (r *renderer) html() string {
	s := string(r.w.b)
	r.w = hw{b: r.w.b[:0], begin: true}
	return s
}

// history returns the historical notes collected so far and starts afresh.
func (r *renderer) history() string {
	s := ""
	for _, h := range r.hist {
		s = joinNotes(s, h)
	}
	r.hist = nil
	return s
}

// plain renders inline nodes to plain text, for labels and titles.
func (r *renderer) plain(kids []*node) string {
	save, link, inP, hist := r.w, r.link, r.inP, r.hist
	r.w, r.link, r.inP = hw{begin: true}, true, false
	r.inline(kids)
	s := plainText(string(r.w.b))
	r.w, r.link, r.inP, r.hist = save, link, inP, hist
	return s
}

// Elements that live inside a line of text.
var inlineNames = map[string]bool{
	"": true, "XRefExternal": true, "XRefInternal": true, "XRefSection": true,
	"DefinedTermEn": true, "DefinedTermFr": true, "DefinitionRef": true,
	"DefinitionEnOnly": true, "DefinitionFrOnly": true, "Emphasis": true, "Language": true,
	"Sub": true, "Sup": true, "FootnoteRef": true, "Leader": true, "LeaderRightJustified": true,
	"FormBlank": true, "InlineFont": true, "Keep": true, "IBR": true, "Ins": true,
	"LineBreak": true, "PageBreak": true, "Repealed": true, "Fraction": true,
	"MSub": true, "MSup": true, "math": true, "Separator": true,
}

// ink reports whether nodes hold anything a reader would see.
func ink(kids []*node) bool {
	for _, k := range kids {
		switch k.name {
		case "":
			if k.text != " " && strings.Trim(k.text, " \t\r\n") != "" {
				return true
			}
		case "Leader", "LeaderRightJustified", "FormBlank", "ImageGroup":
			return true
		case "HistoricalNote", "PageBreak", "LineBreak", "RunningHead":
		default:
			if ink(k.kids) {
				return true
			}
		}
	}
	return false
}

func intoAttr(s string) string { return escAttr(squash(s)) }

// inline writes nodes that sit inside a line of text.
func (r *renderer) inline(kids []*node) {
	for i, k := range kids {
		switch k.name {
		case "":
			r.w.text(k.text)
		case "XRefExternal":
			r.xrefExternal(k, kids[i+1:])
		case "XRefInternal":
			r.xrefInternal(k)
		case "DefinedTermEn":
			r.tag("<dfn>", k, "</dfn>")
		case "DefinedTermFr":
			r.tag(`<i lang="fr">`, k, "</i>")
		case "DefinitionRef":
			r.tag("<i>", k, "</i>")
		case "Emphasis":
			r.emphasis(k)
		case "Language":
			if l := k.get("xml:lang"); l != "" && l != "en" {
				r.tag(`<i lang="`+intoAttr(l)+`">`, k, "</i>")
			} else {
				r.inline(k.kids)
			}
		case "Sup", "Superscript":
			r.tag("<sup>", k, "</sup>")
		case "Sub", "Subscript":
			r.tag("<sub>", k, "</sub>")
		case "FootnoteRef":
			// A narrow space keeps the mark from reading as part of the word.
			if r.w.joined && !r.w.space {
				r.w.b = append(r.w.b, "\u202f"...)
			}
			r.tag("<sup>", k, "</sup>")
		case "Repealed":
			if r.w.joined && !r.w.space {
				r.w.b = append(r.w.b, ' ')
			}
			r.tag(`<span class="rp">`, k, "</span>")
		case "Leader", "LeaderRightJustified":
			r.leader(k)
		case "FormBlank":
			if ink(k.kids) {
				r.inline(k.kids)
			} else {
				r.blank("________")
			}
		case "LineBreak":
			if !r.w.begin {
				r.w.open("<br>")
			}
		case "PageBreak", "RunningHead":
			// page furniture of the printed version
		case "Fraction":
			r.fraction(k.child("Numerator"), k.child("Denominator"))
		case "Formula", "FormulaText", "MathML", "math", "mrow", "mstyle", "mi", "mn", "mo", "mtext", "mspace",
			"mfrac", "msub", "msup", "munder", "mover", "munderover", "mfenced":
			r.math(k)
		case "ImageGroup":
			r.breakPara(k)
		case "HistoricalNote":
			r.histNote(k)
		case "InlineFont", "Keep", "IBR", "Ins", "XRefSection", "HistoricalNoteSubItem", "DefinitionEnOnly", "DefinitionFrOnly",
			"MSub", "MSup", "Base", "Separator", "Numerator", "Denominator":
			r.inline(k.kids)
		default:
			if !blockNames[k.name] {
				r.b.unknown(k.name, "inside text")
			}
			r.breakPara(k)
		}
	}
}

func (r *renderer) tag(open string, k *node, end string) {
	if !ink(k.kids) {
		r.inline(k.kids) // keep the white space, drop the empty tag
		return
	}
	r.w.in(open)
	r.inline(k.kids)
	r.w.out(end)
}

func (r *renderer) emphasis(k *node) {
	switch k.get("style") {
	case "italic", "underline":
		r.tag("<i>", k, "</i>")
	case "bold":
		r.tag("<b>", k, "</b>")
	case "overbar":
		// In formulas a bar over a letter changes its meaning, so it is kept
		// with the combining overline. On whole words it is only decoration.
		if s := r.plain(k.kids); len([]rune(s)) == 1 {
			r.w.text(s + "\u0305")
			return
		}
		r.inline(k.kids)
	default:
		r.inline(k.kids)
	}
}

// blank stands for a line to fill in on a form.
func (r *renderer) blank(s string) {
	r.w.space = true
	r.w.text(s)
	r.w.space = true
}

func (r *renderer) leader(k *node) {
	switch k.get("leader") {
	case "solid", "dash":
		r.blank("________")
	case "dot":
		r.blank("........")
	default:
		r.w.space = true
	}
}

func (r *renderer) fraction(num, den *node) {
	part := func(n *node) {
		if n == nil {
			return
		}
		s := r.plain(n.kids)
		if strings.Contains(s, " ") {
			r.w.text("(")
			r.inline(n.kids)
			r.w.space = false
			r.w.text(")")
			return
		}
		r.inline(n.kids)
	}
	part(num)
	r.w.text(" ÷ ")
	part(den)
}

// math writes the handful of MathML formulas as a line of text.
func (r *renderer) math(k *node) {
	var parts []*node
	for _, c := range k.kids {
		if c.name != "" {
			parts = append(parts, c)
		}
	}
	at := func(i int) *node {
		if i < len(parts) {
			return parts[i]
		}
		return nil
	}
	put := func(open string, n *node, end string) {
		if n != nil {
			r.w.in(open)
			r.math(n)
			r.w.out(end)
		}
	}
	switch k.name {
	case "mfrac":
		wrap := func(n *node) {
			if n == nil {
				return
			}
			many := strings.ContainsAny(r.plainMath(n), " –+−×")
			if many {
				r.w.text("(")
			}
			r.math(n)
			if many {
				r.w.space = false
				r.w.text(")")
			}
		}
		wrap(at(0))
		r.w.text(" ÷ ")
		wrap(at(1))
	case "msub", "munder":
		if n := at(0); n != nil {
			r.math(n)
		}
		put("<sub>", at(1), "</sub>")
	case "msup", "mover":
		if n := at(0); n != nil {
			r.math(n)
		}
		put("<sup>", at(1), "</sup>")
	case "munderover":
		if n := at(0); n != nil {
			r.math(n)
		}
		put("<sub>", at(1), "</sub>")
		put("<sup>", at(2), "</sup>")
	case "mfenced":
		r.w.text("(")
		for i, n := range parts {
			if i > 0 {
				r.w.text(", ")
			}
			r.math(n)
		}
		r.w.space = false
		r.w.text(")")
	case "mspace":
		r.w.space = true
	case "mo":
		s := squash(r.plain(k.kids))
		if strings.ContainsAny(s, "–+−×÷=<>≤≥") {
			r.w.text(" " + s + " ")
		} else {
			r.w.text(s)
		}
	default:
		for _, c := range k.kids {
			if c.name == "" {
				r.w.text(c.text)
			} else if strings.HasPrefix(c.name, "m") {
				r.math(c)
			} else {
				r.inline([]*node{c})
			}
		}
	}
}

func (r *renderer) plainMath(n *node) string {
	save := r.w
	r.w = hw{begin: true}
	r.math(n)
	s := plainText(string(r.w.b))
	r.w = save
	return s
}

// ---- references ----

// "section 10(1) of the", "subsections 5(1) and (2) of", ... just before a title.
var sectionBefore = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:sub)?(?:section|paragraph|clause)s?\s+(\d+(?:\.\d+)*)(?:\([0-9a-z.]+\))*` +
	`(?:(?:\s*,\s*|\s+(?:and|or|to)\s+|\s*,\s+(?:and|or)\s+)(?:\d+(?:\.\d+)*)?(?:\([0-9a-z.]+\))*)*\s+of\s+(?:the\s+)?$`)

var supTag = regexp.MustCompile(`\x{202f}?<sup>[^<]*</sup>`)

// lookback is the plain text just written, used to find the section that a
// title belongs to.
func (r *renderer) lookback() string {
	s := string(r.w.b[max(0, len(r.w.b)-320):])
	if i := strings.IndexByte(s, '>'); i >= 0 {
		if j := strings.IndexByte(s, '<'); j < 0 || i < j {
			s = s[i+1:]
		}
	}
	if i := strings.LastIndex(s, "<p"); i >= 0 {
		s = s[i:]
	}
	return plainText(supTag.ReplaceAllString(s, "")) + " "
}

func (r *renderer) xrefExternal(k *node, next []*node) {
	if r.link {
		r.inline(k.kids)
		return
	}
	typ := k.get("reference-type")
	if typ == "canada-gazette" || k.get("link") == "gazette" {
		r.tag("<cite>", k, "</cite>")
		return
	}
	title := r.plain(k.kids)
	after := ""
	for _, n := range next {
		if n.name != "" {
			break
		}
		after += n.text
	}
	id := r.b.local[normTitle(title)]
	if id == "" {
		id = r.b.cat.resolve(r.b.d, typ, k.get("link"), title, after)
	}
	if id == "" || id == r.b.d.id {
		r.tag("<cite>", k, "</cite>")
		return
	}
	open := `<a class="x" data-doc="` + escAttr(id) + `"`
	if m := sectionBefore.FindStringSubmatch(r.lookback()); m != nil && r.b.cat.hasSection(id, m[1]) {
		open += ` data-sec="` + m[1] + `"`
	}
	r.link = true
	r.tag(open+">", k, "</a>")
	r.link = false
}

func (r *renderer) xrefInternal(k *node) {
	if r.link || r.quote > 0 {
		r.inline(k.kids)
		return
	}
	s := strings.TrimSuffix(r.plain(k.kids), ".")
	if !r.b.labels[s] {
		r.inline(k.kids)
		return
	}
	r.link = true
	r.tag(`<a class="xi" data-sec="`+escAttr(s)+`">`, k, "</a>")
	r.link = false
}

// ---- paragraphs ----

func (r *renderer) openP(cls string) {
	r.pAt = len(r.w.b)
	if cls != "" {
		r.w.open(`<p class="` + cls + `">`)
	} else {
		r.w.open("<p>")
	}
	if r.nif > 0 {
		r.w.out(`<span class="nif">`)
	}
	r.inP, r.w.ink = true, false
}

func (r *renderer) closeP() {
	r.inP = false
	if !r.w.ink {
		r.w.b = r.w.b[:r.pAt] // nothing was written
		r.w.begin, r.w.space, r.w.joined = true, false, false
		return
	}
	// a line break at the very end of a paragraph shows nothing
	for strings.HasSuffix(string(r.w.b[max(0, len(r.w.b)-4):]), "<br>") {
		r.w.b = r.w.b[:len(r.w.b)-4]
	}
	if r.nif > 0 {
		r.w.out("</span>")
	}
	r.w.close("</p>")
}

func (r *renderer) para(kids []*node, cls string) {
	r.openP(cls)
	r.inline(kids)
	r.closeP()
}

// breakPara writes a block that sits in the middle of a paragraph.
func (r *renderer) breakPara(k *node) {
	if !r.inP {
		r.flow([]*node{k})
		return
	}
	r.closeP()
	r.flow([]*node{k})
	r.openP("ct")
}

// text writes a <Text> element.
func (r *renderer) text(k *node) {
	cls := ""
	if r.ct {
		cls = "ct"
	}
	r.openP(cls)
	r.inline(k.kids)
	r.otherTerm(k)
	r.closeP()
}

// otherTerm closes a definition with the term in the other language.
func (r *renderer) otherTerm(k *node) {
	notes := r.tail[k]
	if len(notes) == 0 {
		return
	}
	delete(r.tail, k)
	for _, m := range notes {
		r.w.space = true
		r.w.text("(")
		r.inline(m.kids)
		r.w.space = false
		r.w.text(")")
	}
}

// tight writes the content of a list item or cell without a paragraph when it
// is a single run of text.
func (r *renderer) tight(kids []*node) {
	var only *node
	for _, k := range kids {
		if k.name == "" && !ink([]*node{k}) || k.name == "HistoricalNote" || k.name == "PageBreak" {
			continue
		}
		if only != nil || k.name != "Text" || hasBlock(k.kids) {
			r.flow(kids)
			return
		}
		only = k
	}
	if only == nil {
		r.flow(kids)
		return
	}
	for _, k := range kids {
		if k.name == "HistoricalNote" {
			r.histNote(k)
		}
	}
	if r.nif > 0 {
		r.w.in(`<span class="nif">`)
	}
	r.inline(only.kids)
	r.otherTerm(only)
	if r.nif > 0 {
		r.w.out("</span>")
	}
}

func hasBlock(kids []*node) bool {
	for _, k := range kids {
		if !inlineNames[k.name] || hasBlock(k.kids) && k.name != "Fraction" && k.name != "math" {
			switch k.name {
			case "Numerator", "Denominator", "Base", "Subscript", "Superscript", "HistoricalNote", "PageBreak":
				continue
			}
			return true
		}
	}
	return false
}

// ---- blocks ----

// Elements that make their own block or only group others.
var blockNames = map[string]bool{
	"Text": true, "MarginalNote": true, "Label": true, "Section": true, "Subsection": true, "Paragraph": true,
	"Subparagraph": true, "Clause": true, "Subclause": true, "Subsubclause": true, "Definition": true,
	"ContinuedSectionSubsection": true, "ContinuedParagraph": true, "ContinuedSubparagraph": true,
	"ContinuedClause": true, "ContinuedSubclause": true, "ContinuedDefinition": true, "ContinuedFormulaParagraph": true,
	"Provision": true, "List": true, "Item": true, "BilingualGroup": true, "BilingualItemEn": true, "BilingualItemFr": true,
	"FormulaGroup": true, "Formula": true, "FormulaText": true, "FormulaConnector": true, "FormulaDefinition": true,
	"FormulaParagraph": true, "FormulaTerm": true, "MathML": true, "TableGroup": true, "table": true, "ImageGroup": true,
	"Footnote": true, "HistoricalNote": true, "Heading": true, "GroupHeading": true, "ScheduleFormHeading": true,
	"ProvisionHeading": true, "AmendedText": true, "AmendedContent": true, "ReadAsText": true, "ReadAsContent": true,
	"QuotedText": true, "Citation": true, "Oath": true, "SignatureBlock": true, "SignatureLine": true, "SignatureName": true,
	"SignatureTitle": true, "Note": true, "Reserved": true, "OriginatingRef": true, "LongTitle": true, "TitleText": true,
	"AlternateText": true, "LongDescription": true, "Caption": true, "title": true, "RunningHead": true,
	"Body": true, "Group": true, "DocumentInternal": true, "ConventionAgreementTreaty": true, "RegulationPiece": true,
	"BillPiece": true, "BillInternal": true, "SectionPiece": true, "FormGroup": true, "Introduction": true, "Preamble": true,
	"Enacts": true, "Order": true, "RelatedOrNotInForce": true, "Schedule": true, "Recommendation": true, "Summary": true,
	"Group1-Part": true, "Group2-Division": true, "Group3-Subdivision": true, "Group4": true,
}

// flow writes a list of siblings: runs of text become paragraphs, blocks are
// written as they come.
func (r *renderer) flow(kids []*node) {
	for i := 0; i < len(kids); {
		k := kids[i]
		if inlineNames[k.name] {
			j := i + 1
			for j < len(kids) && inlineNames[kids[j].name] {
				j++
			}
			if ink(kids[i:j]) {
				r.para(kids[i:j], "")
			}
			i = j
			continue
		}
		i += r.block(kids[i:])
	}
}

// run returns the leading siblings for which ok holds, ignoring white space
// between them, and how many nodes that covers.
func run(kids []*node, ok func(*node) bool) (hits []*node, used int) {
	for i, k := range kids {
		if k.name == "" && !ink(kids[i:i+1]) {
			continue
		}
		if !ok(k) {
			break
		}
		hits, used = append(hits, k), i+1
	}
	return hits, used
}

// block writes kids[0], plus any following siblings that belong in the same
// list, and returns how many nodes it used.
func (r *renderer) block(kids []*node) int {
	k := kids[0]
	if k == r.skip {
		return 1
	}
	switch k.name {
	case "Text":
		r.text(k)
	case "Subsection":
		r.pv(k, 1)
	case "Paragraph":
		r.pv(k, 2)
	case "Subparagraph":
		r.pv(k, 3)
	case "Clause":
		r.pv(k, 4)
	case "Subclause":
		r.pv(k, 5)
	case "Subsubclause":
		r.pv(k, 6)
	case "FormulaParagraph":
		r.pv(k, r.level+1)
	case "Section":
		r.innerSection(k)
	case "Definition":
		r.definition(k)
	case "ContinuedSectionSubsection", "ContinuedParagraph", "ContinuedSubparagraph", "ContinuedClause",
		"ContinuedSubclause", "ContinuedDefinition", "ContinuedFormulaParagraph":
		save := r.ct
		r.ct = true
		r.flow(k.kids)
		r.ct = save
	case "MarginalNote":
		r.marginal(k)
	case "Label":
		if ink(k.kids) {
			r.openP("")
			r.w.in("<b>")
			r.inline(k.kids)
			r.w.out("</b>")
			r.closeP()
		}
	case "Provision":
		return r.provision(kids)
	case "List":
		r.list(k)
	case "Item":
		return r.items(kids)
	case "BilingualGroup":
		r.bilingual(k, false)
	case "FormulaGroup":
		r.w.open(`<div class="fm">`)
		r.flow(k.kids)
		r.w.close("</div>")
	case "Formula":
		r.formula(k)
	case "FormulaText", "MathML", "math":
		r.w.open(`<div class="fx">`)
		r.inline(k.kids)
		r.w.close("</div>")
	case "FormulaConnector", "Oath", "Note", "Reserved", "OriginatingRef", "AlternateText", "FormulaTerm":
		r.para(k.kids, "")
	case "FormulaDefinition":
		return r.formulaDefs(kids)
	case "TableGroup":
		r.tableGroup(k)
	case "table":
		r.table(k, nil)
	case "ImageGroup":
		r.image(k)
	case "Footnote":
		r.footnote(k)
	case "HistoricalNote":
		r.histNote(k)
	case "Heading", "GroupHeading", "ScheduleFormHeading":
		r.innerHeading(k)
	case "ProvisionHeading", "LongTitle", "TitleText", "Caption", "title":
		if ink(k.kids) {
			r.w.open(`<h4 class="gh">`)
			r.inline(k.kids)
			r.w.close("</h4>")
		}
	case "AmendedText", "AmendedContent", "ReadAsText", "ReadAsContent", "QuotedText", "Citation":
		lv, ind, ct := r.level, r.ind, r.ct
		r.level, r.ind, r.ct = 0, 0, false
		r.quote++
		if l := k.get("xml:lang"); l != "" && l != "en" {
			r.w.open(`<div class="am" lang="` + intoAttr(l) + `">`)
		} else {
			r.w.open(`<div class="am">`)
		}
		r.flow(k.kids)
		r.w.close("</div>")
		r.quote--
		r.level, r.ind, r.ct = lv, ind, ct
	case "SignatureBlock":
		r.signature(k.kids)
	case "SignatureLine", "SignatureName", "SignatureTitle":
		hits, used := run(kids, func(n *node) bool { return strings.HasPrefix(n.name, "Signature") && n.name != "SignatureBlock" })
		r.signature(hits)
		return used
	case "BilingualItemEn", "BilingualItemFr":
		r.para(k.kids, "")
	case "RunningHead", "PageBreak":
		// page furniture
	case "Body", "Group", "DocumentInternal", "ConventionAgreementTreaty", "RegulationPiece", "BillPiece",
		"BillInternal", "SectionPiece", "FormGroup", "Introduction", "Preamble", "Enacts", "Order",
		"RelatedOrNotInForce", "Schedule", "Recommendation", "Summary", "LongDescription",
		"Group1-Part", "Group2-Division", "Group3-Subdivision", "Group4":
		r.flow(k.kids)
	default:
		r.b.unknown(k.name, "as a block")
		r.flow(k.kids)
	}
	return 1
}

// notYet reports whether an element carries the mark for text not in force.
func notYet(k *node) bool {
	v := k.get("in-force")
	return v != "" && v != "yes"
}

// parts splits an element into the marginal notes that come before its number,
// the number, and the rest.
func parts(k *node) (notes []*node, label *node, rest []*node) {
	for i, c := range k.kids {
		switch {
		case c.name == "" && !ink(k.kids[i:i+1]):
			if label != nil {
				rest = append(rest, c)
			}
		case c.name == "MarginalNote" && len(rest) == 0 && label == nil:
			notes = append(notes, c)
		case c.name == "Label" && label == nil && len(rest) == 0:
			label = c
		default:
			rest = append(rest, c)
		}
	}
	return notes, label, rest
}

// pv writes a numbered provision: (1), (a), (i) and so on.
func (r *renderer) pv(k *node, lv int) {
	if notYet(k) {
		r.nif++
		defer func() { r.nif-- }()
	}
	notes, label, rest := parts(k)
	for _, m := range notes {
		r.marginal(m)
	}
	lv = min(max(lv, 1), 6)
	r.w.open(`<div class="pv l` + strconv.Itoa(lv) + `">`)
	r.label(label, false)
	r.w.open(`<div class="bd">`)
	save, ct := r.level, r.ct
	r.level, r.ct = lv, false
	r.flow(rest)
	r.level, r.ct = save, ct
	r.w.close("</div></div>")
}

func (r *renderer) label(l *node, strong bool) {
	if l == nil || !ink(l.kids) {
		return
	}
	r.w.open(`<span class="lb">`)
	if strong {
		r.w.out("<b>")
	}
	r.inline(l.kids)
	if strong {
		r.w.out("</b>")
	}
	r.w.close("</span>")
}

// innerSection writes a whole section that sits inside another text: a quoted
// amendment or a related provision.
func (r *renderer) innerSection(k *node) {
	if notYet(k) {
		r.nif++
		defer func() { r.nif-- }()
	}
	notes, label, rest := parts(k)
	for _, m := range notes {
		r.marginal(m)
	}
	if label == nil || !ink(label.kids) {
		r.flow(rest)
		return
	}
	r.w.open(`<div class="pv l1">`)
	r.label(label, true)
	r.w.open(`<div class="bd">`)
	save, ct := r.level, r.ct
	r.level, r.ct = 1, false
	r.flow(rest)
	r.level, r.ct = save, ct
	r.w.close("</div></div>")
}

// A marginal note that only says where a provision came from, as printed in
// the margin of older Acts: "1993, c. 15, s. 55", "R.S., c. 1 (5th Supp.)".
var citeNote = regexp.MustCompile(`^(?:R\.S\.|S\.C\.|L\.R\.|\d{4}(?:-\d{2,4})*, c\. ?\d|SOR/|SI/|C\.R\.C\.|Bill [CS]-\d|c\. \d)`)

// marginal writes a marginal note above the provision it belongs to.
func (r *renderer) marginal(m *node) {
	if kids := r.noteKids(m); len(kids) > 0 {
		r.w.open(`<h5 class="mn">`)
		r.inline(kids)
		r.w.close("</h5>")
	}
}

// noteKids returns the words of a marginal note. Whatever in it is only a
// source citation goes to the history instead.
func (r *renderer) noteKids(m *node) []*node {
	var kids []*node
	for _, c := range m.kids {
		if c.name == "HistoricalNote" {
			r.histNote(c)
			continue
		}
		kids = append(kids, c)
	}
	if !ink(kids) {
		return nil
	}
	if r.b.d.kind == "enacted" {
		if s := r.plain(kids); citeNote.MatchString(s) {
			r.hist = append(r.hist, s)
			return nil
		}
	}
	return kids
}

// histNote collects a historical note for the history column.
func (r *renderer) histNote(k *node) {
	var items []string
	for _, c := range k.kids {
		s := ""
		if c.name == "HistoricalNoteSubItem" || c.name == "" {
			if c.name == "" {
				s = r.plain([]*node{c})
			} else {
				s = r.plain(c.kids)
			}
		} else {
			s = r.plain([]*node{c})
		}
		if s != "" {
			items = append(items, s)
		}
	}
	if len(items) == 0 {
		return
	}
	if len(items) == len(k.all("HistoricalNoteSubItem")) {
		for i, s := range items {
			if i < len(items)-1 {
				items[i] = strings.TrimSuffix(s, ";")
			}
		}
		sep := "; "
		if k.get("format") == "paragraphs" { // the Constitution's notes are prose
			sep = "\n"
		}
		r.hist = append(r.hist, strings.Join(items, sep))
		return
	}
	r.hist = append(r.hist, r.plain(flatten(k.kids)))
}

// flatten lifts the text of note items so that mixed content keeps its order.
func flatten(kids []*node) []*node {
	var out []*node
	for _, c := range kids {
		if c.name == "HistoricalNoteSubItem" {
			out = append(out, c.kids...)
		} else {
			out = append(out, c)
		}
	}
	return out
}

func normTerm(s string) string {
	s = strings.NewReplacer("\u200b", "", "\u00ad", "", "“", "", "”", "", "«", "", "»", "", `"`, "", "\u00a0", " ").Replace(s)
	return strings.ToLower(squash(s))
}

// definition writes one defined term. Consolidated text already ends with the
// French term in brackets; Acts as passed carry it in the margin.
func (r *renderer) definition(k *node) {
	if notYet(k) {
		r.nif++
		defer func() { r.nif-- }()
	}
	var notes, rest []*node
	for _, c := range k.kids {
		if c.name == "MarginalNote" {
			notes = append(notes, c)
		} else {
			rest = append(rest, c)
		}
	}
	if len(notes) > 0 {
		if r.repeatsTerm(notes[0], k) {
			if last := lastText(k); last != nil && len(notes) > 1 {
				if r.tail == nil {
					r.tail = map[*node][]*node{}
				}
				r.tail[last] = notes[1:]
			}
		} else {
			for _, m := range notes {
				r.marginal(m)
			}
		}
	}
	start := len(r.w.b)
	r.w.open(`<div class="df">`)
	save, ct := r.level, r.ct
	r.level, r.ct = max(r.level, 1), false
	r.flow(rest)
	r.level, r.ct = save, ct
	r.w.close("</div>")
	if r.want && r.quote == 0 {
		r.defined(k, start)
	}
}

// defined records the terms a definition defines, with its plain text.
func (r *renderer) defined(k *node, start int) {
	t := k.child("Text")
	if t == nil {
		return
	}
	text := ""
	t.walk(func(n *node) bool {
		if n.name != "DefinedTermEn" {
			return true
		}
		if text == "" {
			text = plainText(string(r.w.b[start:]))
		}
		if s := r.plain(n.kids); s != "" && !strings.Contains(clipBytes(text, len(s)+60), "[Repealed") {
			r.defs = append(r.defs, term{term: s, text: text})
		}
		return false
	})
}

// repeatsTerm reports whether the definition's own text opens with the term in
// its marginal note.
func (r *renderer) repeatsTerm(note, def *node) bool {
	t := def.child("Text")
	if t == nil {
		return false
	}
	want := normTerm(r.plain(note.kids))
	return want != "" && strings.HasPrefix(normTerm(r.plain(t.kids)), want)
}

func lastText(k *node) *node {
	var last *node
	k.walk(func(n *node) bool {
		if n.name == "Text" {
			last = n
		}
		return n.name != "MarginalNote"
	})
	return last
}

var indentRef = regexp.MustCompile(`^indent-(\d)`)

func indentOf(k *node) int {
	if m := indentRef.FindStringSubmatch(k.get("format-ref")); m != nil {
		return int(m[1][0] - '0')
	}
	return -1
}

// provision writes the all-purpose <Provision>, and gathers a run of plain
// list items into one list.
func (r *renderer) provision(kids []*node) int {
	k := kids[0]
	plainItem := func(n *node) bool {
		if n.name != "Provision" || n.get("list-item") != "yes" || notYet(n) {
			return false
		}
		l := n.child("Label")
		return l == nil || !ink(l.kids)
	}
	if plainItem(k) {
		hits, used := run(kids, plainItem)
		r.w.open(`<ul class="ls">`)
		for _, n := range hits {
			r.w.open("<li>")
			r.tight(n.kids)
			r.w.close("</li>")
		}
		r.w.close("</ul>")
		return used
	}
	ind := indentOf(k)
	notes, label, rest := parts(k)
	if label != nil && ink(label.kids) {
		save := r.ind
		if ind >= 0 {
			r.ind = ind
		}
		r.pv(k, max(r.level, r.ind)+1)
		r.ind = save
		return 1
	}
	if notYet(k) {
		r.nif++
		defer func() { r.nif-- }()
	}
	for _, m := range notes {
		r.marginal(m)
	}
	if ind > r.ind && ink(rest) {
		lv := min(max(r.level, ind)+1, 6)
		save, si := r.level, r.ind
		r.level, r.ind = lv, ind
		r.w.open(`<div class="pv l` + strconv.Itoa(lv) + `"><div class="bd">`)
		r.flow(rest)
		r.w.close("</div></div>")
		r.level, r.ind = save, si
		return 1
	}
	r.flow(rest)
	return 1
}

func (r *renderer) list(k *node) {
	for i := 0; i < len(k.kids); {
		if k.kids[i].name == "Item" {
			i += r.items(k.kids[i:])
			continue
		}
		if ink(k.kids[i : i+1]) {
			r.flow(k.kids[i : i+1])
		}
		i++
	}
}

// items writes list items: numbered ones as provisions, the others as bullets.
func (r *renderer) items(kids []*node) int {
	unlabelled := func(n *node) bool {
		if n.name != "Item" {
			return false
		}
		l := n.child("Label")
		return l == nil || !ink(l.kids)
	}
	if !unlabelled(kids[0]) {
		r.pv(kids[0], r.level+1)
		return 1
	}
	hits, used := run(kids, unlabelled)
	r.w.open(`<ul class="ls">`)
	for _, n := range hits {
		r.w.open("<li>")
		r.tight(n.kids)
		r.w.close("</li>")
	}
	r.w.close("</ul>")
	return used
}

// bilingual writes names listed in both languages, English first.
func (r *renderer) bilingual(k *node, cell bool) {
	var items []*node
	for i, c := range k.kids {
		switch c.name {
		case "BilingualItemEn", "BilingualItemFr":
			items = append(items, c)
		default:
			if ink(k.kids[i : i+1]) {
				r.flow(k.kids[i : i+1])
			}
		}
	}
	list := !cell || len(items) > 2
	if list && len(items) > 0 {
		r.w.open(`<ul class="ls">`)
	}
	for i := 0; i < len(items); i++ {
		if list {
			r.w.open("<li>")
		}
		one := func(n *node) {
			if n.name == "BilingualItemFr" {
				r.tag(`<i lang="fr">`, n, "</i>")
			} else {
				r.inline(n.kids)
			}
		}
		one(items[i])
		if items[i].name == "BilingualItemEn" && i+1 < len(items) && items[i+1].name == "BilingualItemFr" {
			r.w.open("<br>")
			i++
			one(items[i])
		}
		if list {
			r.w.close("</li>")
		} else if i+1 < len(items) {
			r.w.open("<br>")
		}
	}
	if list && len(items) > 0 {
		r.w.close("</ul>")
	}
}

func (r *renderer) formula(k *node) {
	for i, c := range k.kids {
		if c.name == "ImageGroup" {
			r.image(c)
		} else if ink(k.kids[i : i+1]) {
			r.w.open(`<div class="fx">`)
			if c.name == "MathML" || c.name == "math" {
				r.math(c)
			} else {
				r.inline(c.kids)
			}
			r.w.close("</div>")
		}
	}
}

// formulaDefs writes the "A is ..., B is ..." list under a formula.
func (r *renderer) formulaDefs(kids []*node) int {
	hits, used := run(kids, func(n *node) bool { return n.name == "FormulaDefinition" })
	r.w.open(`<dl class="fd">`)
	for _, n := range hits {
		var rest []*node
		r.w.open("<dt>")
		for _, c := range n.kids {
			if c.name == "FormulaTerm" && len(rest) == 0 {
				r.inline(c.kids)
			} else if c.name != "" || ink([]*node{c}) {
				rest = append(rest, c)
			}
		}
		r.w.close("</dt>")
		r.w.open("<dd>")
		save := r.level
		if notYet(n) {
			r.nif++
		}
		r.tight(rest)
		if notYet(n) {
			r.nif--
		}
		r.level = save
		r.w.close("</dd>")
	}
	r.w.close("</dl>")
	return used
}

func (r *renderer) footnote(k *node) {
	_, label, rest := parts(k)
	r.w.open(`<aside class="fn">`)
	if label != nil && ink(label.kids) {
		r.w.in("<sup>")
		r.inline(label.kids)
		r.w.out("</sup>")
		r.w.space = true
		r.w.begin = false
	}
	for i, c := range rest {
		if c.name == "Text" && !hasBlock(c.kids) && (i == 0 || !ink(rest[:i])) {
			r.inline(c.kids)
			r.flow(rest[i+1:])
			break
		}
		if ink(rest[i : i+1]) {
			r.flow(rest[i:])
			break
		}
	}
	r.w.close("</aside>")
}

// innerHeading writes a heading that stays inside a section or schedule.
func (r *renderer) innerHeading(k *node) {
	var after []*node
	n := 0
	at := len(r.w.b)
	r.w.open(`<h4 class="gh">`)
	for i, c := range k.kids {
		switch c.name {
		case "Separator":
		case "Label", "TitleText":
			if !ink(c.kids) {
				continue
			}
			if n > 0 {
				r.w.open("<br>")
			}
			r.inline(c.kids)
			n++
		case "HistoricalNote":
			r.histNote(c)
		case "MarginalNote":
			if kids := r.noteKids(c); len(kids) > 0 {
				r.hist = append(r.hist, r.plain(kids))
			}
		default:
			if ink(k.kids[i : i+1]) {
				after = append(after, c)
			}
		}
	}
	if n == 0 {
		r.w.b = r.w.b[:at]
		r.w.begin, r.w.space = true, false
	} else {
		r.w.close("</h4>")
	}
	for _, c := range after {
		if c.name == "Note" {
			r.openP("")
			r.w.in(`<span class="rp">`)
			r.inline(c.kids)
			r.w.out("</span>")
			r.closeP()
			continue
		}
		r.flow([]*node{c})
	}
}

func (r *renderer) signature(kids []*node) {
	r.openP("")
	n := 0
	for i, c := range kids {
		if !ink(kids[i : i+1]) {
			continue
		}
		if n > 0 {
			r.w.open("<br>")
		}
		if c.name == "" {
			r.w.text(c.text)
		} else {
			r.inline(c.kids)
		}
		n++
	}
	r.closeP()
}

// noPicture is what stands in for a picture that has no description.
const noPicture = "[Image: see the official version]"

func (r *renderer) image(k *node) {
	r.w.open(`<figure class="im">`)
	text := false
	under := func(c *node) bool { return c.name == "Caption" && c.get("position") != "over" }
	for pass := 0; pass < 2; pass++ {
		for i, c := range k.kids {
			if under(c) != (pass == 1) || !ink(k.kids[i:i+1]) {
				continue
			}
			switch c.name {
			case "Image":
			case "AlternateText":
				text = true
				r.para(c.kids, "")
			case "LongDescription":
				text = true
				r.flow(c.kids)
			case "Caption", "title":
				r.openP("")
				r.w.in("<b>")
				r.inline(c.kids)
				r.w.out("</b>")
				r.closeP()
			default:
				r.flow(k.kids[i : i+1])
			}
		}
		if pass == 0 && !text {
			r.w.open("<p>")
			r.w.text(noPicture)
			r.w.close("</p>")
		}
	}
	r.w.close("</figure>")
}
