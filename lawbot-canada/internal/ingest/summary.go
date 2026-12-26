package ingest

import (
	"regexp"
	"strconv"
	"strings"

	"lawbot/internal/store"
)

type written struct {
	Plain  string   `json:"plain"`
	Who    string   `json:"who"`
	Points []string `json:"points"`
}

// summarize picks the best summary we have: one written by hand, then
// Parliament's own, then one assembled from the text. It never adds a fact
// that is not in the files.
func (d *doc) summarize(cat *catalog, w *written) {
	switch {
	case w != nil && strings.TrimSpace(w.Plain) != "":
		d.summary = &store.Summary{Source: "written", Plain: w.Plain, Who: w.Who, Points: w.Points}
	case d.official != "":
		d.summary = &store.Summary{Source: "official", Plain: officialText(d.official)}
	case d.summary == nil:
		d.summary = d.auto(cat)
	}
	d.summary.Jumps = d.jumps()
	d.preview = d.makePreview()
}

// clipSentence shortens text to about n characters, ending on a sentence when
// it can. The result is never longer than 240 characters.
func clipSentence(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	best := 0
	for i := 0; i < len(r)-1 && i < 240; i++ {
		if (r[i] == '.' || r[i] == '?' || r[i] == '!') && r[i+1] == ' ' && i > 40 && !abbreviation.MatchString(string(r[max(0, i-6):i+1])) {
			if i >= n && best > 0 {
				break
			}
			best = i + 1
		}
	}
	if best > 0 {
		return string(r[:best])
	}
	return clip(s, 240)
}

// Full stops that do not end a sentence: "s. 4", "R.S.", "St. John's".
var abbreviation = regexp.MustCompile(`(?:^|[^\p{L}])(?:ss?|c|p|no|nos|par|art|St|Mr|Mrs|Dr|vs?|\p{Lu})\.$`)

var opening = regexp.MustCompile(`^\(\d+(?:\.\d+)?\)\s*`)

// lead is the start of a section as it can be quoted: without the number of
// its first subsection.
func lead(rw *row, n int) string { return clipSentence(opening.ReplaceAllString(rw.plain, ""), n) }

func (d *doc) makePreview() string {
	if d.summary != nil && d.summary.Source != "auto" {
		return clipSentence(d.summary.Plain, 220)
	}
	if p := d.purpose(); p != nil {
		return lead(p, 220)
	}
	if d.long != "" && normTitle(d.long) != normTitle(d.title) {
		return clip(d.long, 240)
	}
	if d.summary != nil {
		return clipSentence(d.summary.Plain, 220)
	}
	return ""
}

var blockEnd = regexp.MustCompile(`</(?:p|div|li|h4|h5)>`)

// officialText turns Parliament's summary into plain paragraphs. A very long
// one is cut at the end of a paragraph; the full text stays in the document.
func officialText(h string) string {
	var out []string
	n := 0
	label := ""
	for _, part := range blockEnd.Split(strings.ReplaceAll(h, "</span>", "</span> "), -1) {
		s := plainText(part)
		if s == "" || strings.EqualFold(s, "summary") {
			continue
		}
		s = strings.TrimSpace(label + " " + s)
		if n+len(s) > 1800 && n > 0 {
			out = append(out, "…")
			break
		}
		n += len(s)
		out = append(out, s)
	}
	return strings.Join(out, "\n\n")
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + one + "s"
}

func listWords(s []string) string {
	switch len(s) {
	case 0:
		return ""
	case 1:
		return s[0]
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}

func oneLine(s string) string { return strings.ReplaceAll(s, "\n", " ") }

func (d *doc) auto(cat *catalog) *store.Summary {
	var s []string
	what := map[string]string{"act": "Act", "reg": "regulation", "enacted": "Act", "prov": "law"}[d.kind]
	scheds, related := 0, 0
	var heads []string
	seen := map[string]bool{}
	for i := range d.rows {
		rw := &d.rows[i]
		if rw.kind == "schedule" && rw.level == 0 && rw.flag != "repealed" {
			scheds++
		}
		if rw.kind == "related" {
			related++
		}
	}
	for lv := 1; lv <= 4 && len(heads) < 2; lv++ {
		heads = heads[:0]
		clear(seen)
		for i := range d.rows {
			rw := &d.rows[i]
			if rw.kind != "heading" || rw.level != lv || rw.flag != "" || rw.title == "" || dullHead.MatchString(rw.title) || strings.HasPrefix(rw.anchor, "sch-") {
				continue
			}
			t := sentenceCase(oneLine(rw.title))
			if rw.label != "" {
				t = sentenceCase(oneLine(rw.label)) + ": " + t
			}
			if !seen[t] {
				seen[t] = true
				heads = append(heads, t)
			}
		}
	}
	switch d.kind {
	case "reg":
		var names []string
		for _, id := range d.enabling {
			if h := cat.byID[id]; h != nil {
				names = append(names, "the "+strings.TrimPrefix(h.title, "The "))
			}
		}
		t := "A federal regulation"
		if len(names) > 0 {
			t = "A regulation under " + listWords(names)
		}
		if day := longDate(d.enacted); day != "" {
			t += ", registered on " + day
		}
		s = append(s, t+".")
	case "prov":
		s = append(s, "A provincial law.")
	default:
		t := "An Act of Parliament"
		if day := longDate(d.enacted); day != "" {
			t += " that received royal assent on " + day
		}
		s = append(s, t+".")
	}
	if d.status == "repealed" {
		t := "This " + what + " is no longer in force."
		if d.note != "" {
			t += " The official note reads: " + strings.TrimSuffix(d.note, ".") + "."
		}
		s = append(s, t)
	}
	if d.status == "not_in_force" {
		s = append(s, "It is not yet in force.")
	}
	if d.kind != "reg" && d.long != "" && normTitle(d.long) != normTitle(d.title) {
		s = append(s, "Its full title is \u201c"+strings.TrimSuffix(d.long, ".")+"\u201d.")
	}
	size, has := "", "It has "
	if d.status == "repealed" {
		has = "The text kept here has "
	}
	if d.sections > 0 {
		size = has + plural(d.sections, "section")
		if scheds > 0 {
			size += " and " + plural(scheds, "schedule")
		}
	} else if scheds > 0 {
		size = has + plural(scheds, "schedule")
	}
	if size != "" {
		s = append(s, size+".")
	}
	plain := strings.Join(s, " ")
	if p := d.purpose(); p != nil {
		plain += "\n\nIts purpose section (section " + p.label + ") begins: \u201c" + lead(p, 300) + "\u201d"
	}
	out := &store.Summary{Source: "auto", Plain: plain}
	if len(heads) > 1 {
		for i, h := range heads {
			if i == 7 {
				out.Points = append(out.Points, "and "+plural(len(heads)-7, "more heading"))
				break
			}
			out.Points = append(out.Points, h)
		}
	}
	return out
}

// Headings that say nothing about what a law covers.
var dullHead = regexp.MustCompile(`(?i)^(?:short title|title|alternative title|interpretation|definitions?|definitions and interpretation|application|general|coming into force|commencement|repeals?|transitional.*|consequential.*|related.*|coordinating.*|schedules?|(?:repeals? )?and coming into force|repeals? and coming into force)$`)

var hasLower = regexp.MustCompile(`[a-z]`)

// sentenceCase calms headings printed in capitals.
func sentenceCase(s string) string {
	if hasLower.MatchString(s) || len(s) < 4 {
		return s
	}
	w := strings.Fields(strings.ToLower(s))
	for i, x := range w {
		if strings.Trim(x, "ivxl.") == "" || len(x) == 1 && x != "a" {
			w[i] = strings.ToUpper(x) // Roman numerals and letters
		}
	}
	r := []rune(strings.Join(w, " "))
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

// The shortcuts a reader looks for first, with the marginal notes that show
// them: a note that is exactly that, one that starts with it, one that has it.
var jumpKinds = []struct {
	label              string
	exact, start, some *regexp.Regexp
}{
	{"Purpose", purposeNote, regexp.MustCompile(`(?i)^purposes? `), nil},
	{"Who it applies to", regexp.MustCompile(`(?i)^(?:application|scope|persons? to whom .* appl.*|application of (?:this )?(?:act|regulations?|part))$`), regexp.MustCompile(`(?i)^(?:application|non-application|scope)\b`), nil},
	{"Definitions", regexp.MustCompile(`(?i)^(?:definitions?|interpretation|definitions and interpretation)$`), regexp.MustCompile(`(?i)^definitions?\b`), nil},
	{"Prohibitions", regexp.MustCompile(`(?i)^(?:(?:general )?prohibitions?)$`), regexp.MustCompile(`(?i)^(?:prohibit(?:ions?|ed))\b`), regexp.MustCompile(`(?i)\bprohibit(?:ions?|ed)\b`)},
	{"Duties", regexp.MustCompile(`(?i)^(?:dut(?:y|ies)|obligations?|general dut(?:y|ies)|requirements?)$`), regexp.MustCompile(`(?i)^(?:dut(?:y|ies)|obligations?)\b`), regexp.MustCompile(`(?i)\b(?:dut(?:y|ies)|obligations?) (?:of|to|on)\b`)},
	{"Offences and penalties", regexp.MustCompile(`(?i)^(?:offences?(?: and (?:punishments?|penalt(?:y|ies)))?|penalt(?:y|ies)|punishments?|contraventions?)$`), regexp.MustCompile(`(?i)^(?:offences?|penalt(?:y|ies)|punishments?|contravention)\b`), regexp.MustCompile(`(?i)\b(?:offences?|penalt(?:y|ies)|punishment)\b`)},
	{"Regulations", regexp.MustCompile(`(?i)^(?:regulations?|power to make regulations|regulations .*governor in council.*)$`), regexp.MustCompile(`(?i)^regulations?\b`), nil},
	{"Coming into force", regexp.MustCompile(`(?i)^(?:coming into force|commencement|order in council)$`), regexp.MustCompile(`(?i)^coming into force (?:[—–-]|.*\b(?:act|regulations?|sections?|part|provisions?|amendments?)\b)`), nil},
}

// jumps finds the sections behind the shortcuts.
func (d *doc) jumps() []store.Jump {
	var out []store.Jump
	for _, k := range jumpKinds {
		best, bestRow := 0, -1
		head, nth := "", 0
		for i := range d.rows {
			rw := &d.rows[i]
			if rw.kind == "heading" {
				head = oneLine(rw.title)
				continue
			}
			if rw.kind != "section" || !rw.main || rw.label == "" {
				continue
			}
			// Far into a long law, "Purpose" or "Application" is about one Part.
			if nth++; nth > 12 && (k.label == "Purpose" || k.label == "Who it applies to") {
				break
			}
			names := [2]string{oneLine(rw.title), head}
			head = "" // a heading speaks only for the section right after it
			if rw.flag != "" && d.status != "repealed" && d.status != "not_in_force" {
				continue
			}
			for j, t := range names {
				score := 0
				switch {
				case t == "" || k.label == "Regulations" && d.kind == "reg":
				case k.exact.MatchString(t):
					score = 6
				case k.start.MatchString(t):
					score = 4
				case k.some != nil && k.some.MatchString(t):
					score = 2
				}
				if score > 0 {
					score -= j
				}
				if score > best {
					best, bestRow = score, i
				}
			}
		}
		if bestRow >= 0 {
			rw := &d.rows[bestRow]
			out = append(out, store.Jump{Label: k.label, Section: rw.label, Title: oneLine(rw.title), Anchor: rw.anchor})
		}
	}
	return out
}
