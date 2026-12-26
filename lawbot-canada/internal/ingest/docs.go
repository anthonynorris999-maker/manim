package ingest

import (
	"regexp"
	"strconv"
	"strings"

	"lawbot/internal/store"
)

const siteLaws = "https://laws-lois.justice.gc.ca/eng/"

var (
	startsLaw = regexp.MustCompile(`(?i)^(?:\(1\) )?(?:the provisions of )?(?:this|these) (?:act|regulations?|order|rules?)\b.{0,80}\bcomes? into force`)
	assented  = regexp.MustCompile(`assented to (\d{1,2})(?:st|nd|rd|th)? ([A-Z][a-z]+),? (\d{4})`)
	suppNum   = regexp.MustCompile(`^(\d+) \((\d)\w+ Supp\.\)`)
	plainNum  = regexp.MustCompile(`^(\d+)`)
	monthName = []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}
)

// noteDate reads "assented to 28th August, 1987" in the note that Justice
// Canada prints on Acts of the 1985 supplements.
func noteDate(ident *node) string {
	n := ident.child("ReaderNote")
	if n == nil {
		return ""
	}
	s := ""
	n.walk(func(k *node) bool { s += k.text; return true })
	m := assented.FindStringSubmatch(squash(s))
	if m == nil {
		return ""
	}
	for i, name := range monthName {
		if name == m[2] {
			y, _ := strconv.Atoi(m[3])
			d, _ := strconv.Atoi(m[1])
			return ymd(y, i+1, d)
		}
	}
	return ""
}

func textOf(n *node) string {
	s := ""
	if n != nil {
		n.walk(func(k *node) bool { s += k.text; return true })
	}
	return squash(s)
}

// actYear returns the year an Act was first passed, as far as its
// identification says, and the key of its chapter: "1991-47", or "supp-3-29"
// for chapter 29 of the third supplement to the 1985 revision.
func actYear(ident *node) (int, string) {
	a := ident.at("Chapter", "AnnualStatuteId")
	if a == nil {
		return 1985, ""
	}
	y := firstYear(textOf(a.child("YYYY")))
	num := textOf(a.child("AnnualStatuteNumber"))
	if a.get("revised-statute") == "yes" {
		if d := noteDate(ident); d != "" {
			y = firstYear(d)
		}
		if m := suppNum.FindStringSubmatch(num); m != nil {
			return y, "supp-" + m[2] + "-" + m[1]
		}
		return y, ""
	}
	if m := plainNum.FindStringSubmatch(num); m != nil && y > 0 {
		return y, strconv.Itoa(y) + "-" + m[1]
	}
	return y, ""
}

func stageDate(ident *node, stage string) string {
	if h := ident.child("BillHistory"); h != nil {
		for _, s := range h.all("Stages") {
			if s.get("stage") == stage {
				return isoDate(s.child("Date"))
			}
		}
	}
	return ""
}

func billType(root *node) string {
	switch root.get("bill-type") {
	case "govt-public":
		return "Government"
	case "private-public":
		if root.get("bill-origin") == "senate" {
			return "Senate public"
		}
		return "Private member's"
	case "private":
		return "Private"
	}
	return ""
}

func atoi(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }

// parliament fills in the bill an Act came from.
func (d *doc) parliament(root, ident *node) {
	d.bill = strings.ReplaceAll(textOf(ident.child("BillNumber")), "\u2013", "-") // some Acts write C–5
	if p := ident.child("Parliament"); p != nil {
		d.parl, d.sess = atoi(textOf(p.child("Number"))), atoi(textOf(p.child("Session")))
	}
	if d.bill != "" {
		d.origin, d.billType = root.get("bill-origin"), billType(root)
	}
}

// buildLaw makes a consolidated Act or regulation.
func buildLaw(cat *catalog, h *docHead, data []byte) (*doc, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	d := &doc{id: h.id, kind: h.kind, title: h.title, long: h.long, year: h.year, chapter: h.chapter, limsID: h.limsID, jurisdiction: "ca", extra: map[string]any{}}
	b := newBuilder(cat, d)
	ident := root.child("Identification")
	name := h.id[4:]
	d.amended, d.current = isoOnly(root.get("lims:lastAmendedDate")), isoOnly(root.get("lims:current-date"))
	listed := cat.look != nil && cat.look.listed[h.limsID]
	if listed && cat.look.newest > d.current {
		d.current = cat.look.newest
	}
	if h.kind == "act" {
		d.url = siteLaws + "acts/" + name + "/"
		d.parliament(root, ident)
		d.enacted = first(stageDate(ident, "assented-to"), noteDate(ident))
		a := ident.at("Chapter", "AnnualStatuteId")
		switch {
		case a == nil:
			d.citation = "R.S.C. 1985, c. " + name
		default:
			num := strings.Trim(textOf(a.child("AnnualStatuteNumber")), " ,;.")
			y := textOf(a.child("YYYY"))
			if a.get("revised-statute") == "yes" {
				d.citation = "R.S.C. " + y + ", c. " + num
			} else {
				d.citation = "S.C. " + y + ", c. " + num
			}
		}
		if e := cat.tops.find(name, chapterKey(ident)); e != nil {
			d.minister, d.notes = e.minister, e.notes
		}
	} else {
		d.url = siteLaws + "regulations/" + name + "/"
		d.citation = strings.NewReplacer("–", "-", "\u2011", "-").Replace(textOf(ident.child("InstrumentNumber")))
		if firstYear(clipBytes(d.citation, 4)) > 0 {
			d.citation = "S.C. " + d.citation
		}
		d.enacted = isoDate(ident.at("RegistrationDate", "Date"))
		b.enabling(ident)
	}
	b.build(root)
	d.finish()

	secs, off, live, start := 0, 0, 0, 0
	for i := range d.rows {
		if rw := &d.rows[i]; rw.main && rw.kind == "section" {
			secs++
			if rw.flag == "not_in_force" {
				off++
			} else if rw.flag == "" && startsLaw.MatchString(clipBytes(rw.plain, 600)) {
				start++ // the section that says when the rest begins is always in force
			}
			if rw.flag != "repealed" {
				live++
			}
		}
	}
	switch {
	case root.child("Repealed") != nil:
		d.status = "repealed"
		d.sections = secs
	case off > 0 && off+start == live:
		d.status, d.note = "not_in_force", "Not yet in force"
		d.sections = live
	default:
		d.status = "in_force"
		d.sections = live
		if off > 0 {
			d.note = "Partly in force: " + strconv.Itoa(off) + " of " + strconv.Itoa(live) + " sections are not yet in force"
		}
	}
	if f, ok := constitution[h.id]; ok {
		d.citation, d.url, d.note = f.citation, constitutionURL, constitutionNote
		d.year = firstYear(d.enacted)
	}
	if h.kind == "act" {
		d.decade = d.firstDecade(ident)
	}
	return d, nil
}

func chapterKey(ident *node) string {
	a := ident.at("Chapter", "AnnualStatuteId")
	if a == nil {
		return ""
	}
	return textOf(a.child("YYYY")) + ", c. " + textOf(a.child("AnnualStatuteNumber"))
}

// enabling reads which Acts a regulation is made under.
func (b *builder) enabling(ident *node) {
	d := b.d
	seen := map[string]bool{}
	var names []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			d.enabling = append(d.enabling, id)
		}
	}
	if e := ident.child("EnablingAuthority"); e != nil {
		for _, x := range e.kids {
			if x.name == "" {
				continue
			}
			s := b.sec.plain(x.kids)
			if s != "" {
				names = append(names, s)
			}
			if x.name == "XRefExternal" {
				add(b.cat.resolve(d, x.get("reference-type"), x.get("link"), s, ""))
			}
		}
	}
	for _, id := range b.cat.enabledBy[d.limsID] {
		add(id)
	}
	if len(names) > 0 {
		d.extra["enabling"] = names
	}
	if m := ident.child("RegulationMakerOrder"); m != nil {
		d.extra["order"] = strings.TrimSpace(textOf(m.child("RegulationMaker")) + " " + textOf(m.child("OrderNumber")))
		if s := isoDate(m.child("Date")); s != "" {
			d.extra["orderDate"] = s
		}
	}
}

// buildEnacted makes an Act exactly as Parliament passed it.
func buildEnacted(cat *catalog, id string, data []byte) (*doc, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	d := &doc{id: id, kind: "enacted", jurisdiction: "ca", status: "passed", extra: map[string]any{}}
	b := newBuilder(cat, d)
	ident := root.child("Identification")
	d.long = b.sec.plain(kidsOf(ident.child("LongTitle")))
	d.title = first(b.sec.plain(kidsOf(ident.child("ShortTitle"))), d.long)
	d.parliament(root, ident)
	d.enacted = stageDate(ident, "assented-to")
	y, n, _ := strings.Cut(strings.TrimPrefix(id, "enacted:"), "-c")
	d.year, d.chapter = atoi(y), y+"-"+n
	d.citation = "S.C. " + y + ", c. " + n
	d.current = d.enacted
	d.url = siteLaws + "AnnualStatutes/" + y + "_" + n + "/"
	b.build(root)
	for i := range d.rows {
		if d.rows[i].main && d.rows[i].kind == "section" {
			d.sections++
		}
	}
	for _, h := range cat.acts[d.chapter] {
		d.enacts = append(d.enacts, h.id)
		delete(d.amends, h.id)
	}
	d.finish()
	return d, nil
}

// The year of an amending regulation: SOR/86-123, SOR/2004-36.
var sorYear = regexp.MustCompile(`S(?:OR|I)/(\d{4}|\d{2})-\d+[A-Z]?`)

// finish computes what depends on the finished rows.
func (d *doc) finish() {
	d.sort = sortTitle(d.title)
	chapters, years := map[string]bool{}, map[int]bool{}
	for i := range d.rows {
		rw := &d.rows[i]
		rw.plain = plainText(rw.html)
		if rw.kind == "related" {
			continue
		}
		d.words += countWords(rw.plain) + countWords(rw.title)
		if d.kind != "enacted" && rw.history != "" {
			for _, c := range chaptersIn(rw.history) {
				chapters[c] = true
			}
			for _, m := range sorYear.FindAllStringSubmatch(rw.history, -1) {
				if m[0] == d.citation {
					continue // the instrument that made it
				}
				y := atoi(m[1])
				if y < 100 {
					y += 1900
				}
				years[y] = true
			}
		}
	}
	for _, n := range d.notes {
		for _, c := range chaptersIn(n.note) {
			chapters[c] = true
		}
	}
	delete(chapters, d.chapter)
	for c := range chapters {
		d.by = append(d.by, c)
		years[firstYear(c)] = true
	}
	delete(years, 0)
	d.changed = keys(years)
}

var (
	purposeNote = regexp.MustCompile(`(?i)^(?:purposes?|objects?|objectives?|purposes? of (?:this )?(?:the )?(?:act|regulations?|order).*)$`)
)

// purpose returns the section that states what the law is for.
func (d *doc) purpose() *row {
	for i := range d.rows {
		rw := &d.rows[i]
		if rw.main && rw.flag == "" && rw.plain != "" && purposeNote.MatchString(rw.title) {
			return rw
		}
	}
	return nil
}

var (
	oldYear  = regexp.MustCompile(`^(19[0-8]\d)(?:-\d{2,4})*, c\. `)
	rev1970  = regexp.MustCompile(`^R\.S\.(?:, 19[0-7]\d)?, c\. `)
	noteSep  = regexp.MustCompile(`;\s*`)
	revision = regexp.MustCompile(`^R\.S\.C\. `)
)

// firstDecade works out when an Act was first passed. An Act of a revision
// says only when it was revised, but sections untouched since then still name
// the chapter that created them. If any names the 1970 revision, the Act is
// older than the files can tell, and the answer is 0.
func (d *doc) firstDecade(ident *node) int {
	if !revision.MatchString(d.citation) || d.enacted != "" {
		if d.enacted != "" {
			return firstYear(d.enacted) / 10 * 10
		}
		return d.year / 10 * 10
	}
	oldest := 0
	for i := range d.rows {
		rw := &d.rows[i]
		if rw.kind == "related" || rw.history == "" {
			continue
		}
		s := noteSep.Split(rw.history, 2)[0]
		if rev1970.MatchString(s) && !strings.HasPrefix(s, "R.S., 1985") {
			return 0
		}
		if m := oldYear.FindStringSubmatch(s); m != nil {
			if y := atoi(m[1]); y < 1985 && (oldest == 0 || y < oldest) {
				oldest = y
			}
		}
	}
	return oldest / 10 * 10
}

// ---- bills and provincial documents ----

func buildBill(b Bill) *doc {
	d := &doc{
		id: b.ID, kind: "bill", jurisdiction: "ca", title: first(b.ShortTitle, b.Title, b.LongTitle, b.Number), long: b.LongTitle,
		status: b.Status, note: b.StageText, bill: b.Number, parl: b.Parliament, sess: b.Session, origin: b.Origin, billType: b.Type,
		sponsor: b.Sponsor, enacted: b.AssentOn, amended: isoOnly(b.LatestOn), url: b.URL,
	}
	if d.id == "" {
		d.id = "bill:" + strconv.Itoa(b.Parliament) + "-" + strconv.Itoa(b.Session) + "-" + b.Number
	}
	d.year = firstYear(first(b.IntroducedOn, b.LatestOn))
	d.citation = "Bill " + b.Number + ", " + ordinal(b.Parliament) + " Parliament, " + ordinal(b.Session) + " Session"
	stages := b.Stages
	if stages == nil {
		stages = []BillStage{}
	}
	d.extra = map[string]any{"stages": stages, "textUrl": b.TextURL}
	if b.IntroducedOn != "" {
		d.extra["introducedOn"] = b.IntroducedOn
	}
	if b.Chapter != "" {
		d.extra["chapter"] = b.Chapter
	}
	d.sort = sortTitle(d.title)
	d.summary = billSummary(b)
	return d
}

// billSummary says where a bill stands, from its record alone.
func billSummary(b Bill) *store.Summary {
	s := "Bill " + b.Number + " was introduced in the " + ordinal(b.Session) + " Session of the " + ordinal(b.Parliament) + " Parliament"
	if day := longDate(b.IntroducedOn); day != "" {
		s += " on " + day
	}
	s += "."
	if b.LongTitle != "" {
		s += " Its full title is \u201c" + b.LongTitle + "\u201d."
	}
	if b.StageText != "" {
		s += " Latest stage: " + strings.TrimSuffix(b.StageText, ".") + "."
	}
	out := &store.Summary{Source: "auto", Plain: s}
	if b.Sponsor != "" {
		out.Points = append(out.Points, "Sponsor: "+b.Sponsor)
	}
	return out
}

func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

func longDate(iso string) string {
	if isoOnly(iso) == "" {
		return ""
	}
	m := atoi(iso[5:7])
	if m < 1 || m > 12 {
		return ""
	}
	return strconv.Itoa(atoi(iso[8:10])) + " " + monthName[m-1] + " " + iso[:4]
}

func buildProv(p ProvDoc) *doc {
	d := &doc{
		id: p.ID, kind: "prov", jurisdiction: p.Jurisdiction, title: p.Title, citation: p.Citation, url: p.URL,
		current: p.CurrentTo, status: first(p.Status, "in_force"), year: p.Year, extra: map[string]any{},
	}
	b := newBuilder(nil, d)
	for _, s := range p.Sections {
		a := "s-" + s.Label
		if s.Label == "" || s.Kind != "section" {
			a = b.next(clipBytes(s.Kind+"x", 1) + "-")
		}
		b.add(row{kind: s.Kind, level: s.Level, label: s.Label, title: s.Title, html: s.HTML, anchor: a, main: s.Kind == "section"})
		if s.Kind == "section" {
			d.sections++
		}
	}
	d.finish()
	return d
}
