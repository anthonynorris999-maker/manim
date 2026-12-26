package ingest

import (
	"regexp"
	"strconv"
	"strings"
)

// lookup is the part of lookup.xml we use: which regulations belong to which
// Act, and how current the whole collection is.
type lookup struct {
	regsOf map[string][]string // Act file name -> source ids of its regulations
	newest string              // ISO date
	listed map[string]bool     // source ids of the laws kept up to date
}

func readLookup(data []byte) (*lookup, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	l := &lookup{regsOf: map[string][]string{}, listed: map[string]bool{}}
	txt := func(n *node, name string) string {
		c := n.child(name)
		if c == nil {
			return ""
		}
		s := ""
		for _, t := range c.kids {
			s += t.text
		}
		return strings.TrimSpace(s)
	}
	for _, group := range root.kids {
		for _, e := range group.kids {
			if e.name != "Statute" && e.name != "Regulation" || txt(e, "Language") != "en" {
				continue
			}
			l.newest = max(l.newest, compactDate(txt(e, "LastConsolidationDate")))
			l.listed[strings.TrimSuffix(e.get("id"), "e")] = true
			if e.name != "Statute" {
				continue
			}
			ch := txt(e, "ChapterNumber")
			if r := e.child("Relationships"); r != nil && ch != "" {
				for _, x := range r.all("Relationship") {
					l.regsOf[ch] = append(l.regsOf[ch], strings.TrimSuffix(x.get("rid"), "e"))
				}
			}
		}
	}
	return l, nil
}

// tops holds the Table of Public Statutes: the responsible Minister and the
// amendment history of every section, keyed by consolidated chapter.
type tops struct{ byKey map[string]*topsEntry }

type topsEntry struct {
	file     string
	chapter  string
	minister string
	notes    []amendNote
}

type amendNote struct{ label, note string }

// Labels for the parts of a TOPS entry that carry no label of their own.
var topsParts = map[string]string{
	"General": "General", "CIF": "Coming into force", "Transitional": "Transitional provisions",
	"CoordinatingAmendment": "Coordinating amendments", "ConditionalAmendment": "Conditional amendments",
	"Convention": "Convention", "Terminology": "Terminology", "TitleChanged": "Title",
	"ReviewReport": "Review and report", "Repeal": "Repeal", "Regulations": "Regulations",
	"Application": "Application", "ConsequentialAmendment": "Consequential amendments",
	"LongTitle": "Long title", "Preamble": "Preamble", "Heading": "Heading", "Schedule": "Schedule", "Section": "Section",
}

func readTOPS(name string, data []byte, r *renderer) ([]*topsEntry, error) {
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	var out []*topsEntry
	for _, st := range root.all("Statute") {
		e := &topsEntry{file: name, chapter: strings.TrimSpace(st.get("FlicsAlpha"))}
		if c := st.child("ChapterNumber"); c != nil && e.chapter == "" {
			e.chapter = r.plain(c.kids)
		}
		for _, k := range st.kids {
			switch k.name {
			case "", "Title", "ChapterNumber", "OtherLangTitle", "RunningHead", "PageBreak":
			case "Minister":
				e.minister = squash(r.plain(k.kids))
			default:
				label := ""
				var body []*node
				for _, c := range k.kids {
					if c.name == "Label" && label == "" {
						label = r.plain(c.kids)
					} else {
						body = append(body, c)
					}
				}
				note := r.block1(body)
				if note == "" {
					continue
				}
				if label == "" {
					label = topsParts[k.name]
				}
				if label == "" {
					label = k.name
				}
				e.notes = append(e.notes, amendNote{label, note})
			}
		}
		if e.chapter != "" {
			out = append(out, e)
		}
	}
	return out, nil
}

// block1 renders blocks to one line of plain text.
func (r *renderer) block1(kids []*node) string {
	save := r.w
	r.w = hw{begin: true}
	for _, k := range kids {
		switch k.name {
		case "Text", "Item", "List", "":
			r.w.space = true
			if k.name == "" {
				r.w.text(k.text)
			} else if k.name == "Text" {
				r.link = true
				r.inline(k.kids)
				r.link = false
			} else {
				r.w.text(r.block1(k.kids))
			}
			r.w.space = true
		case "Label":
			r.w.space = true
			r.w.text(r.plain(k.kids))
			r.w.space = true
		default:
			r.w.space = true
			r.w.text(r.plain(k.kids))
			r.w.space = true
		}
	}
	s := plainText(string(r.w.b))
	r.w = save
	return s
}

func (t *tops) find(actName, annual string) *topsEntry {
	if t == nil {
		return nil
	}
	if e := t.byKey[actName]; e != nil {
		return e
	}
	if annual != "" {
		return t.byKey[annual]
	}
	return nil
}

// ---- citations inside amendment notes ----

// yearChapter finds "2018, c. 12", then ", c. 27" for the same year, in the
// compact style of the Table of Public Statutes and of historical notes.
var yearChapter = regexp.MustCompile(`(?:\b(\d{4})(?:-\d{2,4})*,\s+)?\bc\.\s*([A-Z]?\d[\w.\-]*)`)

// chaptersIn lists the annual chapters named in a note, as "2018-12".
func chaptersIn(s string) []string {
	var out []string
	seen := map[string]bool{}
	year := ""
	last := 0
	for _, m := range yearChapter.FindAllStringSubmatchIndex(s, -1) {
		if m[2] >= 0 {
			year = s[m[2]:m[3]]
		} else if strings.Contains(s[last:m[0]], "R.S.") {
			year = "" // "R.S., c. 1 (5th Supp.)" is not an annual chapter
		}
		last = m[1]
		if year == "" {
			continue
		}
		n := strings.TrimRight(s[m[4]:m[5]], ".-")
		if _, err := strconv.Atoi(n); err != nil {
			continue
		}
		k := year + "-" + n
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}
