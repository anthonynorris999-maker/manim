package bills

import (
	"cmp"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// How sure we are of the format
//
// All of it was seen on the real website on 25 December 2026, when every list and
// all 7,168 bills were downloaded, unless it says otherwise. testdata holds real
// answers, the lists cut down to a few rows.
//
// Seen in the session list and in a bill's own record:
//
//	NumberCode "C-18"            in the list NumberPrefix is null and Number is 0
//	ParliamentNumber, SessionNumber, IsSessionOngoing
//	LongTitleEn, ShortTitleEn, BillDocumentTypeNameEn "House Government Bill"
//	StatusId, StatusNameEn "Royal assent received"
//	Passed{House,Senate}{First,Second,Third}ReadingDateTime, ReceivedRoyalAssentDateTime
//	LatestCompletedMajorStageNameEn, LatestCompletedMajorStageChamberOrganizationId (1 House, 2 Senate)
//	LatestBillEventDateTime      in the list always "0001-01-01T00:00:00"
//	IsDroppedFromSenateOrderPaper
//
// Seen with a value only in a bill's own record (blank in the list):
//
//	SponsorPersonOfficialFirstName, SponsorPersonOfficialLastName, SponsorPersonName,
//	SponsorAffiliationTitleEn, StatuteYear 2023, StatuteChapter 23
//	BillStages {HouseBillStages[], SenateBillStages[], RoyalAssent}, each stage with
//	BillStageNameEn, ChamberOrganizationId, State, StateNameEn "Completed", StateAsOfDate
//	Publications[] {PublicationTypeNameEn "As passed by the House of Commons"}
//
// Also seen: a session that does not exist gives an empty list. A bill's own
// record is a list holding one object. The answers are not compressed. In the
// RoyalAssent stage State is 0 and there is no date, the date is on the bill.
// Bills of the 35th Parliament mostly name no sponsor.
//
// Reported by others, not seen:
//
//	The list took this shape around 13 August 2026. Before, it used names such as
//	BillNumberFormatted and CurrentStatusEn, and it carried the sponsor
//	(github.com/nolandruid/billwatch, pull request 38).
//	Dates in the list are shifted, see day
//	(github.com/cyanheads/canada-parliament-mcp-server, issues 15 and 28).
//	DidReinstateInNextSession, ReinstatedAsBillNumberCode (same project, issue 37).
//
// Assumed: the other older names tried below.

// record is one JSON object with its keys in lower case and its nulls left out.
type record map[string]any

// fold prepares decoded JSON: keys in lower case, so a change of capitals does
// no harm, and no nulls, so "not there" and "null" are the same thing.
func fold(v any) any {
	switch v := v.(type) {
	case map[string]any:
		r := make(record, len(v)/2)
		for k, x := range v {
			if x != nil {
				r[strings.ToLower(k)] = fold(x)
			}
		}
		return r
	case []any:
		for i, x := range v {
			v[i] = fold(x)
		}
		return v
	}
	return v
}

// rows finds the bill records in an answer: a plain list, a list inside an
// object, or a single record.
func rows(v any) []record {
	switch v := v.(type) {
	case []any:
		var out []record
		for _, x := range v {
			if r, ok := x.(record); ok {
				out = append(out, r)
			}
		}
		return out
	case record:
		if _, ok := v.number(); ok {
			return []record{v}
		}
		var longest []record
		for _, x := range v {
			if got := rows(x); len(got) > len(longest) {
				longest = got
			}
		}
		return longest
	}
	return nil
}

// merge lays a bill's own record on top of its row from the session list. A
// blank never hides a value.
func merge(row, own record) record {
	out := make(record, len(row)+len(own))
	for k, v := range row {
		out[k] = v
	}
	for k, v := range own {
		if _, had := out[k]; !had || !blank(v) {
			out[k] = v
		}
	}
	return out
}

func blank(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == "" || strings.HasPrefix(v, "0001-01-01")
	case []any:
		return len(v) == 0
	case record:
		return len(v) == 0
	}
	return false
}

// text returns the first of the named fields that holds English text. For each
// name it tries the form with "En" first, which is how LEGISinfo writes it.
func (r record) text(names ...string) string {
	for _, n := range names {
		n = strings.ToLower(n)
		for _, k := range [...]string{n + "en", n} {
			switch v := r[k].(type) {
			case string:
				if s := clean(v); s != "" {
					return s
				}
			case record: // {"En": "...", "Fr": "..."}
				for _, k := range [...]string{"en", "english", "name", "text", "value"} {
					if s, ok := v[k].(string); ok && clean(s) != "" {
						return clean(s)
					}
				}
			}
		}
	}
	return ""
}

var tags = regexp.MustCompile(`</?[a-zA-Z][^<>]*>`)

// clean turns a value into one line of plain text.
func clean(s string) string {
	if strings.ContainsAny(s, "<&") {
		s = html.UnescapeString(tags.ReplaceAllString(s, " "))
	}
	return strings.Join(strings.Fields(s), " ")
}

func (r record) int(names ...string) int {
	for _, n := range names {
		var s string
		switch v := r[strings.ToLower(n)].(type) {
		case json.Number:
			s = v.String()
		case string:
			s = strings.TrimSpace(v)
		}
		if i, err := strconv.Atoi(s); err == nil && i != 0 {
			return i
		}
	}
	return 0
}

func (r record) flag(name string) (value, given bool) {
	switch v := r[strings.ToLower(name)].(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(strings.ToLower(strings.TrimSpace(v)))
		return b, err == nil
	}
	return false, false
}

func (r record) sub(name string) record {
	s, _ := r[strings.ToLower(name)].(record)
	return s
}

// list returns the records under a name, whether it holds one or many. The
// second result says whether the field was there at all.
func (r record) list(name string) ([]record, bool) {
	switch v := r[strings.ToLower(name)].(type) {
	case record:
		return []record{v}, true
	case []any:
		return rows(v), true
	}
	return nil, false
}

// date returns the first of the named fields that holds a real date.
func (r record) date(names ...string) string {
	for _, n := range names {
		n = strings.ToLower(n)
		for _, k := range [...]string{n + "datetime", n + "date", n} {
			if s, ok := r[k].(string); ok {
				if d := day(s); d != "" {
					return d
				}
			}
		}
	}
	return ""
}

// day gives the calendar day, as Parliament counts it, of a LEGISinfo time.
//
// The same moment is written in two ways. Bill C-15 of the 45th Parliament
// received royal assent on 26 March 2026 at 10:50 in Ottawa. The bill's own
// record says 2026-03-26T10:50:00, the clock on the wall with no offset. The
// session list says 2026-03-26T06:50:00-04:00: the wall clock was taken for
// universal time and then moved to Ottawa a second time. Many older dates are
// stored as midnight, so in the list they fall on the day before: C-2 of the
// first session of the 36th Parliament, assented to on 18 December 1997, is
// listed as 1997-12-17T19:00:00-05:00.
//
// So a time with an offset is first turned back to universal time, and a time
// without one is read as written. If LEGISinfo ever corrects its list, the only
// dates this could move are events after 19:00, and only for a bill whose own
// record could not be read.
func day(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < len(time.DateOnly) {
		return ""
	}
	t, err := time.Parse(time.DateOnly, s[:len(time.DateOnly)])
	if err != nil {
		return ""
	}
	if z, err := time.Parse(time.RFC3339, s); err == nil {
		t = z.UTC()
	}
	if t.Year() < 1867 || t.Year() > 2200 { // 0001-01-01 is how LEGISinfo writes "no date"
		return ""
	}
	return t.Format(time.DateOnly)
}

// session is one session of one Parliament: 44-1.
type session struct{ parl, num int }

func (s session) String() string { return fmt.Sprintf("%d-%d", s.parl, s.num) }

// name is the session in words: 44th Parliament, 1st session.
func (s session) name() string {
	return ordinal(s.parl) + " Parliament, " + ordinal(s.num) + " session"
}

func (s session) compare(t session) int {
	return cmp.Or(cmp.Compare(s.parl, t.parl), cmp.Compare(s.num, t.num))
}

func (s session) before(t session) bool { return s.compare(t) < 0 }

func ordinal(n int) string {
	end := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			end = "st"
		case 2:
			end = "nd"
		case 3:
			end = "rd"
		}
	}
	return strconv.Itoa(n) + end
}

var sessionCode = regexp.MustCompile(`^\s*(\d{1,3})\s*-\s*(\d{1,2})\s*$`)

// session is the session a record says it belongs to.
func (r record) session() (session, bool) {
	s := session{r.int("ParliamentNumber", "Parliament"), r.int("SessionNumber", "Session")}
	if s.parl > 0 && s.num > 0 {
		return s, true
	}
	for _, k := range [...]string{"parlsessioncode", "parliamentsessioncode", "parlsession", "sessioncode"} {
		if v, ok := r[k].(string); ok {
			if m := sessionCode.FindStringSubmatch(v); m != nil {
				s.parl, _ = strconv.Atoi(m[1])
				s.num, _ = strconv.Atoi(m[2])
				return s, s.parl > 0 && s.num > 0
			}
		}
	}
	return session{}, false
}

// number is a bill number taken apart. A bill split in two gets a letter: C-15A.
type number struct {
	chamber byte // C for the House of Commons, S for the Senate
	n       int
	letter  string
}

func (n number) String() string { return fmt.Sprintf("%c-%d%s", n.chamber, n.n, n.letter) }

func (n number) origin() string {
	if n.chamber == 'S' {
		return "senate"
	}
	return "commons"
}

func (n number) compare(m number) int {
	return cmp.Or(cmp.Compare(n.chamber, m.chamber), cmp.Compare(n.n, m.n), cmp.Compare(n.letter, m.letter))
}

var numberCode = regexp.MustCompile(`^([CS])-?0*([1-9]\d{0,4})-?([A-Z]?)$`)

func parseNumber(s string) (number, bool) {
	s = strings.Map(func(c rune) rune {
		switch {
		case unicode.IsSpace(c):
			return -1
		case unicode.Is(unicode.Pd, c) || c == '\u2212': // any kind of dash
			return '-'
		}
		return unicode.ToUpper(c)
	}, s)
	m := numberCode.FindStringSubmatch(s)
	if m == nil {
		return number{}, false
	}
	n, _ := strconv.Atoi(m[2])
	return number{m[1][0], n, m[3]}, true
}

// number is the bill number of a record. Losing it would lose the bill, so if
// none of the known names is there, any field about a number or code will do,
// as long as it is not about another bill.
func (r record) number() (number, bool) {
	for _, k := range [...]string{"numbercode", "billnumberformatted", "billnumbercode", "billnumber", "billcode"} {
		if s, ok := r[k].(string); ok {
			if n, ok := parseNumber(s); ok {
				return n, true
			}
		}
	}
	if p, i := r.text("NumberPrefix"), r.int("Number"); p != "" && i > 0 {
		if n, ok := parseNumber(p + "-" + strconv.Itoa(i) + r.text("NumberSuffix")); ok {
			return n, true
		}
	}
	var keys []string
	for k := range r {
		if (strings.Contains(k, "number") || strings.Contains(k, "code")) &&
			!strings.Contains(k, "reinstate") && !strings.Contains(k, "similar") && !strings.Contains(k, "related") {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
	})
	for _, k := range keys {
		if s, ok := r[k].(string); ok {
			if n, ok := parseNumber(s); ok {
				return n, true
			}
		}
	}
	return number{}, false
}
