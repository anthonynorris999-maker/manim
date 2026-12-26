package ingest

import (
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// catalog knows every document we hold before any of them is rendered, so that
// a reference in one law can be turned into a link to another.
type catalog struct {
	byID   map[string]*docHead
	titles map[string][]*docHead // by normalised title
	annual map[string]string     // "2018-27" -> enacted:2018-c27
	acts   map[string][]*docHead // "2018-27" -> consolidated Acts that chapter created
	look   *lookup
	tops   *tops
	// enabledBy lists, by source id of a regulation, the Acts lookup.xml puts it under.
	enabledBy map[string][]string
}

// docHead is what the first quick pass learns about one consolidated text.
type docHead struct {
	id, kind string
	title    string
	long     string
	year     int
	chapter  string // annual chapter as "2018-27", when there is one
	repealed bool
	stub     bool            // a placeholder page, not a law
	labels   map[string]bool // section numbers of the main text
	limsID   string
}

func newCatalog() *catalog {
	return &catalog{
		byID: map[string]*docHead{}, titles: map[string][]*docHead{},
		annual: map[string]string{}, enabledBy: map[string][]string{}, acts: map[string][]*docHead{},
	}
}

func (c *catalog) add(h *docHead) {
	c.byID[h.id] = h
	for i, t := range []string{h.title, h.long} {
		if k := normTitle(t); k != "" && (i == 0 || k != normTitle(h.title)) {
			c.titles[k] = append(c.titles[k], h)
		}
	}
	if h.chapter != "" {
		c.acts[h.chapter] = append(c.acts[h.chapter], h)
	}
}

func (c *catalog) hasSection(id, label string) bool {
	h := c.byID[id]
	return h != nil && h.labels[label]
}

var foldAccents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "û", "u", "ù", "u", "ü", "u", "ú", "u",
	"ÿ", "y", "ñ", "n", "œ", "oe", "æ", "ae", "\u200b", "", "\u00ad", "")

// normTitle reduces a title to lower-case words, so that punctuation, dashes
// and accents do not get in the way of a match.
func normTitle(s string) string {
	s = foldAccents.Replace(strings.ToLower(s))
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else {
			space = true
		}
	}
	return b.String()
}

// Words right after a title that show it is a province's law, not Canada's:
// "Income Tax Act, R.S.B.C. 1996, c. 215", "Interpretation Act of Alberta".
var provincial = regexp.MustCompile(`^[\s,(]*(?:` +
	`(?:R\.\s?S\.|S\.)\s?(?:A|B\.\s?C|M|N\.?\s?B|N\.?\s?L|N\.?\s?S|N\.?\s?W\.?\s?T|N|O|P\.?\s?E\.?\s?I|Q|S|Y)\.` +
	`|(?:RS|S)(?:A|BC|M|NB|NL|NS|NWT|O|PEI|Q|S|Y)\s\d` +
	`|C\.\s?C\.\s?S\.\s?M|C\.\s?Q\.\s?L\.\s?R|CQLR|CCSM` +
	`|(?:of|for)\s+(?:the\s+)?(?:Province|province|Alberta|British Columbia|Manitoba|New Brunswick|Newfoundland|Nova Scotia|Ontario|Prince Edward|Quebec|Québec|Saskatchewan|Yukon|Northwest|Nunavut)` +
	`|(?:Alberta|British Columbia|Manitoba|New Brunswick|Newfoundland|Nova Scotia|Ontario|Prince Edward|Quebec|Québec|Saskatchewan)\b)`)

// resolve finds the document a reference points at, or "" when we do not hold
// it or cannot be sure which one is meant.
func (c *catalog) resolve(d *doc, typ, link, title, after string) string {
	if link != "" {
		return c.byLink(link)
	}
	want := ""
	switch typ {
	case "act":
		want = "act"
	case "regulation":
		want = "reg"
	default:
		return ""
	}
	if provincial.MatchString(after) {
		return ""
	}
	return c.byTitle(want, title, d.kind == "enacted", d.year)
}

// byTitle looks a title up. For an Act as passed, only laws that already
// existed that year count, and two laws of the same name are told apart by
// their dates.
func (c *catalog) byTitle(kind, title string, passed bool, year int) string {
	var hits []*docHead
	for _, h := range c.titles[normTitle(title)] {
		if h.kind == kind && !h.stub {
			hits = append(hits, h)
		}
	}
	if !passed {
		if len(hits) == 1 {
			return hits[0].id
		}
		return ""
	}
	var best *docHead
	for _, h := range hits {
		if h.year > year {
			continue
		}
		if best == nil || h.year > best.year {
			best = h
		}
	}
	if best == nil || (len(hits) > 1 && best.year == year) {
		return ""
	}
	return best.id
}

// byLink maps the link attribute of the official files to a document id.
func (c *catalog) byLink(link string) string {
	link = strings.TrimSpace(link)
	for _, id := range []string{"act:" + link, "reg:" + link} {
		if h := c.byID[id]; h != nil && !h.stub {
			return id
		}
	}
	// A few links carry the French prefixes.
	fixed := link
	switch {
	case strings.HasPrefix(link, "DORS-"):
		fixed = "SOR-" + link[5:]
	case strings.HasPrefix(link, "TR-"):
		fixed = "SI-" + link[3:]
	case strings.HasPrefix(link, "C.R.C.,_ch._"):
		fixed = "C.R.C.,_c._" + link[len("C.R.C.,_ch._"):]
	}
	if fixed != link {
		return c.byLink(fixed)
	}
	return ""
}

// instrumentID turns a written instrument number ("SOR/2001-102, s. 4",
// "C.R.C., c. 1038") into the id we would use for it.
var (
	sorNumber = regexp.MustCompile(`^(SOR|SI|DORS|TR)[/-](\d{2,4})[-–](\d+[A-Za-z]?)`)
	crcNumber = regexp.MustCompile(`^C\.R\.C\., c(?:h)?\. (\d+)`)
)

func (c *catalog) byInstrument(s string) string {
	s = strings.TrimSpace(s)
	if m := sorNumber.FindStringSubmatch(s); m != nil {
		return c.byLink(m[1] + "-" + m[2] + "-" + m[3])
	}
	if m := crcNumber.FindStringSubmatch(s); m != nil {
		return c.byLink("C.R.C.,_c._" + m[1])
	}
	return ""
}

// ---- the quick first pass ----

const stubPhrase = "not included in the database of consolidated federal legislation"

// readHead learns the identity of a consolidated Act or regulation without
// parsing the whole file.
func readHead(id, kind string, data []byte) (*docHead, error) {
	root, err := parseHead(data)
	if err != nil {
		return nil, err
	}
	h := &docHead{id: id, kind: kind, limsID: root.get("lims:id"), labels: scanLabels(data)}
	ident := root.child("Identification")
	b := &builder{cat: newCatalog(), d: &doc{kind: kind}}
	r := b.renderer()
	h.long = r.plain(kidsOf(ident.child("LongTitle")))
	h.title = first(r.plain(kidsOf(ident.child("ShortTitle"))), h.long)
	h.repealed = root.child("Repealed") != nil
	if kind == "act" {
		h.year, h.chapter = actYear(ident)
		h.stub = len(data) < 64<<10 && bytes.Contains(data, []byte(stubPhrase))
	} else {
		h.year = firstYear(isoDate(ident.at("RegistrationDate", "Date")))
		if h.year == 0 && strings.Contains(id, "C.R.C.") {
			h.year = 1978 // the Consolidated Regulations of Canada, 1978
		}
	}
	return h, nil
}

func kidsOf(n *node) []*node {
	if n == nil {
		return nil
	}
	return n.kids
}

// parseHead parses a file only as far as the end of <Identification>, plus the
// root's <Repealed> when it follows.
func parseHead(data []byte) (*node, error) {
	end := []byte("</Identification>")
	i := bytes.Index(data, end)
	if i < 0 {
		return nil, errors.New("no <Identification>")
	}
	i += len(end)
	rest := bytes.TrimLeft(data[i:], " \t\r\n")
	if bytes.HasPrefix(rest, []byte("<Repealed")) {
		if j := bytes.Index(rest, []byte("</Repealed>")); j >= 0 {
			i = len(data) - len(rest) + j + len("</Repealed>")
		}
	}
	tag := ""
	for _, t := range []string{"Statute", "Regulation", "Bill"} {
		if j := bytes.Index(data[:min(i, 4096)], []byte("<"+t+" ")); j >= 0 {
			tag = t
			break
		}
	}
	if tag == "" {
		return nil, errors.New("unknown kind of document")
	}
	cut := make([]byte, 0, i+16)
	cut = append(append(cut, data[:i]...), "</"+tag+">"...)
	return parseXML(cut)
}

// scanLabels collects the section numbers of the main text by looking at the
// raw bytes. It only serves to check that a link leads somewhere.
func scanLabels(data []byte) map[string]bool {
	out := map[string]bool{}
	depth, quoted := 0, 0 // inside <Body>; inside text quoted from another law
	for at := 0; at < len(data); {
		i := bytes.IndexByte(data[at:], '<')
		if i < 0 {
			break
		}
		at += i + 1
		end := bytes.IndexAny(data[at:min(len(data), at+40)], " >/")
		if end == 0 && data[at] == '/' {
			end = 1 + bytes.IndexAny(data[at+1:min(len(data), at+41)], " >")
		}
		if end <= 0 {
			continue
		}
		switch string(data[at : at+end]) {
		case "Body":
			depth++
		case "/Body":
			if depth--; depth == 0 {
				return out // the main text is the first <Body>
			}
		case "Schedule":
			if depth == 0 {
				return out
			}
			quoted++
		case "AmendedText", "ReadAsText", "QuotedText", "AmendedContent", "ReadAsContent":
			quoted++
		case "/Schedule", "/AmendedText", "/ReadAsText", "/QuotedText", "/AmendedContent", "/ReadAsContent":
			quoted--
		case "Section":
			if depth != 1 || quoted > 0 {
				continue
			}
			p := bytes.Index(data[at:], []byte("<Label"))
			if p < 0 {
				return out
			}
			if q := bytes.Index(data[at:at+p], []byte("<Text")); q >= 0 {
				continue // no number of its own
			}
			p += at
			a := bytes.IndexByte(data[p:], '>')
			z := bytes.Index(data[p:], []byte("</Label>"))
			if a < 0 || z < a || z-a > 200 {
				continue
			}
			if k := labelText(data[p+a+1 : p+z]); k != "" {
				out[k] = true
			}
		}
	}
	return out
}

var (
	footRefTag = regexp.MustCompile(`<FootnoteRef[^>]*>[^<]*</FootnoteRef>`)
	anyTag     = regexp.MustCompile(`<[^>]*>`)
)

func labelText(s []byte) string {
	if bytes.IndexByte(s, '<') >= 0 {
		s = anyTag.ReplaceAll(footRefTag.ReplaceAll(s, nil), nil)
	}
	return strings.TrimSpace(strings.TrimSuffix(squash(string(s)), "."))
}

// ---- small shared helpers ----

// isoDate turns <Date><YYYY/><MM/><DD/></Date> into 2006-01-02.
func isoDate(d *node) string {
	if d == nil {
		return ""
	}
	num := func(name string) int {
		n := 0
		if k := d.child(name); k != nil {
			for _, t := range k.kids {
				for i := 0; i < len(t.text); i++ {
					if c := t.text[i]; c >= '0' && c <= '9' {
						n = n*10 + int(c-'0')
					}
				}
			}
		}
		return n
	}
	y, m, day := num("YYYY"), num("MM"), num("DD")
	if y < 1000 || y > 2999 {
		return ""
	}
	return ymd(y, m, day)
}

func ymd(y, m, d int) string {
	if m < 1 || m > 12 {
		m = 1
	}
	if d < 1 || d > 31 {
		d = 1
	}
	return pad(y, 4) + "-" + pad(m, 2) + "-" + pad(d, 2)
}

func pad(n, w int) string {
	s := strconv.Itoa(n)
	for len(s) < w {
		s = "0" + s
	}
	return s
}

// compactDate turns 20261208 into 2026-12-08.
func compactDate(s string) string {
	if len(s) != 8 {
		return ""
	}
	for i := 0; i < 8; i++ {
		if s[i] < '0' || s[i] > '9' {
			return ""
		}
	}
	return s[:4] + "-" + s[4:6] + "-" + s[6:]
}

var validISO = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

func isoOnly(s string) string {
	if m := validISO.FindString(s); m != "" && m[0] != '0' {
		return m
	}
	return ""
}

func firstYear(s string) int {
	for i := 0; i+4 <= len(s); i++ {
		if y, err := strconv.Atoi(s[i : i+4]); err == nil && y >= 1000 && y < 3000 {
			return y
		}
	}
	return 0
}

// sortTitle is the key for the A to Z list: lower case, no accents, without
// leading quotes or articles.
func sortTitle(s string) string {
	s = foldAccents.Replace(strings.ToLower(squash(s)))
	s = strings.TrimLeftFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, a := range []string{"the ", "an ", "a "} {
		if strings.HasPrefix(s, a) {
			s = s[len(a):]
			break
		}
	}
	if !utf8.ValidString(s) {
		return ""
	}
	return s
}
