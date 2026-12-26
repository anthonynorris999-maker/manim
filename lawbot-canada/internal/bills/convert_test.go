package bills

import "testing"

func TestJudge(t *testing.T) {
	t.Parallel()
	const when = " when the session ended"
	for _, c := range []struct {
		text  string
		f     facts // the rest of what is known
		now   string
		after string // once the session is over
		stage string // the words then
	}{
		{"Royal assent received", facts{}, "law", "law", "Royal assent received"},
		{"Royal assent given", facts{}, "law", "law", "Royal assent received"},
		{"Awaiting royal assent", facts{}, "active", "died", "Awaiting royal assent" + when},
		{"Awaiting royal assent", facts{assented: true}, "law", "law", "Royal assent received"},
		{"Bill defeated", facts{}, "defeated", "defeated", "Bill defeated"},
		{"Bill not proceeded with", facts{}, "died", "died", "Bill not proceeded with"},
		{"Bill not proceeded with", facts{event: "Bill withdrawn"}, "withdrawn", "withdrawn", "Bill withdrawn"},
		{"At second reading in the Senate", facts{event: "Amendment withdrawn"}, "active", "died", "At second reading in the Senate" + when},
		{"Bill withdrawn", facts{}, "withdrawn", "withdrawn", "Bill withdrawn"},
		{"Outside the Order of Precedence", facts{}, "active", "died", "Outside the Order of Precedence" + when},
		{"At second reading in the House of Commons", facts{}, "active", "died", "At second reading in the House of Commons" + when},
		{"At consideration in committee in the Senate", facts{}, "active", "died", "At consideration in committee in the Senate" + when},
		{"At report stage in the House of Commons", facts{}, "active", "died", "At report stage in the House of Commons" + when},
		{"Referred to committee before second reading in the House of Commons", facts{}, "active", "died", "Referred to committee before second reading in the House of Commons" + when},
		{"Senate bill awaiting first reading in the House of Commons", facts{}, "active", "died", "Senate bill awaiting first reading in the House of Commons" + when},
		{"At second reading in the Senate", facts{dropped: true}, "died", "died", "Dropped from the Senate Order Paper"},
		{"At second reading in the Senate", facts{next: "brought back in the next session as S-2"}, "active", "died", "At second reading in the Senate" + when + ", brought back in the next session as S-2"},
		{"Introduced as pro forma bill", facts{proForma: true}, "active", "died", proFormaText},
		{"", facts{reached: "First reading completed in the Senate"}, "active", "died", "First reading completed in the Senate" + when},
		{"", facts{}, "active", "died", "Ended with the session"},
	} {
		f := c.f
		f.text = c.text
		if got, _ := f.judge(); got != c.now {
			t.Errorf("%q %+v: %q, want %q", c.text, c.f, got, c.now)
		}
		f.ended = true
		if got, stage := f.judge(); got != c.after || stage != c.stage {
			t.Errorf("%q %+v, session over: %q %q, want %q %q", c.text, c.f, got, stage, c.after, c.stage)
		}
	}
}

func TestDay(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"2026-03-26T10:50:00":       "2026-03-26", // own record
		"2026-03-26T06:50:00-04:00": "2026-03-26", // the same moment in the list
		"1997-12-18T00:00:00":       "1997-12-18",
		"1997-12-17T19:00:00-05:00": "1997-12-18",
		"2025-11-20T05:29:00-05:00": "2025-11-20",
		"2022-04-05T10:03:43.88":    "2022-04-05",
		"2022-12-15T18:30:00-05:00": "2022-12-15",
		"2023-06-22":                "2023-06-22",
		"2023-06-22T00:00:00Z":      "2023-06-22",
		"0001-01-01T00:00:00":       "",
		"0001-01-01T00:00:00-05:00": "",
		"9999-12-31T00:00:00":       "",
		"2023-13-40T00:00:00":       "",
		"":                          "",
		"Thursday, June 22, 2023":   "",
	} {
		if got := day(in); got != want {
			t.Errorf("day(%q) = %q, want %q", in, got, want)
		}
	}
}

// A renamed, missing or oddly typed field must not lose the bill.
func TestOddRecords(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ json, id, title string }{
		"as today":            {`[{"NumberCode":"C-18","NumberPrefix":null,"Number":0,"ParliamentNumber":44,"SessionNumber":1,"LongTitleEn":"An Act"}]`, "bill:44-1-C-18", "An Act"},
		"before August 2026":  {`[{"BillNumberFormatted":"S-210","ParlSessionCode":"44-1","LongTitleEn":"An Act","ShortTitleEn":""}]`, "bill:44-1-S-210", "An Act"},
		"other capitals":      {`[{"numbercode":"c-18","parliamentnumber":"44","sessionnumber":"1","shorttitleen":"Act"}]`, "bill:44-1-C-18", "Act"},
		"prefix and number":   {`[{"NumberPrefix":"C","Number":18,"ParliamentNumber":44,"SessionNumber":1,"LongTitle":"An Act"}]`, "bill:44-1-C-18", "An Act"},
		"new name for number": {`[{"ReinstatedFromBillNumberCode":"C-3","LegislationNumber":"C-18","ParliamentNumber":44,"SessionNumber":1}]`, "bill:44-1-C-18", "Bill C-18"},
		"list in an object":   {`{"Count":2,"Items":[7,{"NumberCode":"C-18","ParliamentNumber":44,"SessionNumber":1,"ShortTitle":{"En":"Act","Fr":"Loi"}}]}`, "bill:44-1-C-18", "Act"},
		"one object":          {`{"NumberCode":"C-18","ParliamentNumber":44,"SessionNumber":1,"Similar":[{"NumberCode":"C-1"},{"NumberCode":"C-2"}]}`, "bill:44-1-C-18", "Bill C-18"},
		"untidy text":         {"\ufeff [{\"NumberCode\":\" C\u20110018 \",\"ParliamentNumber\":44,\"SessionNumber\":1,\"ShortTitleEn\":\" Food &amp;\\n <i>Drugs</i>  Act \"}]", "bill:44-1-C-18", "Food & Drugs Act"},
	} {
		v, err := decode([]byte(c.json))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		list := rows(v)
		if len(list) != 1 {
			t.Errorf("%s: %d records", name, len(list))
			continue
		}
		n, _ := list[0].number()
		s, _ := list[0].session()
		if b := convert(key{s, n}, list[0], false, false); b.ID != c.id || b.Title != c.title {
			t.Errorf("%s: %q %q, want %q %q", name, b.ID, b.Title, c.id, c.title)
		}
	}
}

func TestOldListShape(t *testing.T) {
	t.Parallel()
	v, err := decode([]byte(file(t, "list-before-august-2026.json")))
	if err != nil {
		t.Fatal(err)
	}
	r := rows(v)[0]
	n, _ := r.number()
	s, _ := r.session()
	b := convert(key{s, n}, r, true, false)
	if b.ID != "bill:44-1-C-1" || b.Type != "Government" || b.Sponsor != "Right Hon. Justin Trudeau" || b.IntroducedOn != "2021-11-23" || b.LatestOn != "2021-11-23" || b.StageText != proFormaText {
		t.Errorf("%+v", b)
	}
}

func TestType(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, number string
		parl         int
		want         string
	}{
		{"House Government Bill", "C-18", 44, "Government"},
		{"Senate Government Bill", "S-5", 44, "Government"},
		{"Private Member’s Bill", "C-288", 44, "Private member's"},
		{"Private Member's Bill", "C-288", 44, "Private member's"},
		{"Senate Public Bill", "S-210", 44, "Senate public"},
		{"Senate Private Bill", "S-1001", 44, "Private"},
		{"", "C-18", 44, "Government"},
		{"", "C-288", 36, "Private member's"},
		{"", "S-210", 44, "Senate public"},
		{"", "S-1001", 44, "Private"},
		{"", "S-10", 36, ""}, // the Senate numbered all its bills in one run then
	} {
		n, ok := parseNumber(c.number)
		if got := billType(c.name, key{session{c.parl, 1}, n}); !ok || got != c.want {
			t.Errorf("%q %s: %q, want %q", c.name, c.number, got, c.want)
		}
	}
}

// A bill C-1 with a real purpose must not be waved away as a formality.
func TestProForma(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		number, title, status string
		want                  bool
	}{
		{"C-1", "An Act respecting the administration of oaths of office", "", true},
		{"S-1", "An Act relating to Railways", "", true},
		{"C-1", "", "Introduced as pro forma bill", true},
		{"C-1", "An Act to amend the Income Tax Act", "At second reading in the House of Commons", false},
		{"C-201", "An Act relating to railways", "", false},
	} {
		n, _ := parseNumber(c.number)
		if got := proForma(n, record{"longtitleen": c.title, "statusnameen": c.status}); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

func TestWords(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]string{1: "1st", 2: "2nd", 3: "3rd", 11: "11th", 12: "12th", 40: "40th", 43: "43rd", 101: "101st", 111: "111th"} {
		if got := ordinal(n); got != want {
			t.Error(got, want)
		}
	}
	for n, want := range map[int]string{0: "0", 999: "999", 7150: "7,150", 1234567: "1,234,567"} {
		if got := thousands(n); got != want {
			t.Error(got, want)
		}
	}
}
