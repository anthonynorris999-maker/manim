package bills

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"lawbot/internal/ingest"
)

const site = "https://www.parl.ca"

// Words for a stage we only know from a date in the session list. LEGISinfo's
// own words ("Completed", "In progress", "Not completed") appear once the
// bill's own record has been read, so these two also tell Refresh which bills
// still need reading, see detailed.
const (
	statePassed   = "Passed"
	stateReceived = "Received"
	stateDone     = "Completed"
)

// key says which bill: numbers start again in every session.
type key struct {
	ses session
	num number
}

func (k key) id() string { return "bill:" + k.ses.String() + "-" + k.num.String() }

func (k key) name() string { return "Bill " + k.num.String() + ", " + k.ses.name() }

// page is the bill's page on LEGISinfo. Seen: .../en/bill/44-1/c-18, and the
// same address in capitals.
func (k key) page() string {
	return site + "/legisinfo/en/bill/" + k.ses.String() + "/" + strings.ToLower(k.num.String())
}

// text is the page that shows one printed version of the bill. Seen:
// .../DocumentViewer/en/44-1/bill/C-18/royal-assent, and the other three
// versions named in versions below, back to the 35th Parliament.
func (k key) text(version string) string {
	return site + "/DocumentViewer/en/" + k.ses.String() + "/bill/" + k.num.String() + "/" + version
}

// convert turns a record into the importer's bill. ended says the session is
// over. read says LEGISinfo has told us all it has about this bill, not only its
// row in the session list.
func convert(k key, r record, ended, read bool) ingest.Bill {
	b := ingest.Bill{
		ID:         k.id(),
		Number:     k.num.String(),
		Parliament: k.ses.parl,
		Session:    k.ses.num,
		ShortTitle: r.text("ShortTitle"),
		LongTitle:  r.text("LongTitle", "Title"),
		Origin:     k.num.origin(),
		Type:       billType(r.text("BillDocumentTypeName", "BillType", "BillTypeName"), k),
		Sponsor:    sponsor(r),
		AssentOn:   r.date("ReceivedRoyalAssent", "RoyalAssent"),
		URL:        k.page(),
	}
	b.Title = cmp.Or(b.ShortTitle, b.LongTitle, "Bill "+b.Number)
	if y, c := r.int("StatuteYear"), r.int("StatuteChapter"); y > 0 && c > 0 {
		b.Chapter = fmt.Sprintf("S.C. %d, c. %d", y, c)
	}
	b.Stages = stages(k, r, b.AssentOn, read)
	b.IntroducedOn = r.date("Passed" + house(b.Origin) + "FirstReading")
	if b.IntroducedOn == "" && len(b.Stages) > 0 && strings.Contains(strings.ToLower(b.Stages[0].Name), "first reading") {
		b.IntroducedOn = b.Stages[0].Date
	}
	if b.IntroducedOn == "" { // seen in 1,098 bills: then it has no first reading of its own
		for _, st := range b.Stages {
			if strings.Contains(strings.ToLower(st.Name), "reinstated") {
				b.IntroducedOn = st.Date // the day it came back into this session
			}
		}
	}
	b.LatestOn = max(r.date("LatestBillEvent", "LatestActivity"), b.IntroducedOn, b.AssentOn)
	for _, s := range b.Stages {
		b.LatestOn = max(b.LatestOn, s.Date)
	}

	f := facts{
		text:     r.text("StatusName", "CurrentStatus", "Status"),
		event:    r.text("LatestBillEventTypeName", "LatestActivity"),
		proForma: proForma(k.num, r),
		ended:    ended,
		assented: b.AssentOn != "" || b.Chapter != "",
		reached:  reached(b.Stages),
	}
	if yes, _ := r.flag("ReceivedRoyalAssent"); yes {
		f.assented = true
	}
	f.dropped, _ = r.flag("IsDroppedFromSenateOrderPaper")
	if yes, _ := r.flag("DidReinstateInNextSession"); yes {
		f.next = "brought back in the next session"
		if n, ok := parseNumber(r.text("ReinstatedAsBillNumberCode")); ok {
			f.next += " as " + n.String()
		}
	}
	b.Status, b.StageText = f.judge()
	b.TextURL = textURL(k, r, b.Status, f.proForma, read)
	return b
}

// house is how field names call a chamber: PassedHouseFirstReadingDateTime.
func house(origin string) string {
	if origin == "senate" {
		return "Senate"
	}
	return "House"
}

// chamber is the name shown to a reader.
func chamber(origin string) string {
	if origin == "senate" {
		return "Senate"
	}
	return "House of Commons"
}

// sponsor is the person who put the bill forward. Older records may name only
// the office, such as "Minister of Justice".
func sponsor(r record) string {
	name := strings.TrimSpace(r.text("SponsorPersonOfficialFirstName") + " " + r.text("SponsorPersonOfficialLastName"))
	return cmp.Or(name, r.text("SponsorPersonName", "SponsorName", "Sponsor", "SponsorAffiliationTitle", "SponsorAffiliationRoleName"))
}

// billType sorts a bill into the four types the library uses. Seen: "House
// Government Bill", "Senate Government Bill", "Private Member's Bill", "Senate
// Public Bill", "Senate Private Bill".
func billType(name string, k key) string {
	name = strings.ToLower(name)
	switch {
	case strings.Contains(name, "government"):
		return "Government"
	case strings.Contains(name, "private member"):
		return "Private member's"
	case strings.Contains(name, "public"):
		return "Senate public"
	case strings.Contains(name, "private"):
		return "Private"
	}
	// No type given. Since the 39th Parliament the number tells it (House of
	// Commons Procedure and Practice, chapter 16). Before that the Senate
	// numbered all its bills in one run, so nothing can be told from an S number.
	switch n := k.num.n; {
	case k.num.chamber == 'S' && k.ses.parl < 39:
		return ""
	case n <= 200:
		return "Government"
	case n > 1000:
		return "Private"
	case k.num.chamber == 'S':
		return "Senate public"
	}
	return "Private member's"
}

// stages lists the steps a bill has been through, starting in the chamber where
// it was introduced. Steps it never reached are left out: LEGISinfo lists them
// too, marked "Not reached" or "No activity".
func stages(k key, r record, assent string, read bool) []ingest.BillStage {
	order := []string{"commons", "senate"}
	if k.num.chamber == 'S' {
		slices.Reverse(order)
	}
	var out []ingest.BillStage
	add := func(s record, chamber, name string) {
		st := ingest.BillStage{
			Name:    cmp.Or(s.text("BillStageName", "StageName", "Name"), name),
			Chamber: chamber,
			Date:    s.date("StateAsOf", "AsOf", "State", "Completed"),
			State:   s.text("StateName", "StatusName"),
		}
		state := strings.ToLower(st.State)
		if st.Name == "" || state == "not reached" || state == "no activity" || state == "" && st.Date == "" {
			return
		}
		out = append(out, st)
	}
	own := r.sub("BillStages")
	for _, o := range order {
		list, _ := own.list(house(o) + "BillStages")
		for _, s := range list {
			add(s, chamber(o), "")
		}
	}
	royal, _ := own.list("RoyalAssent")
	for _, s := range royal {
		add(s, "", "Royal assent")
	}

	// Without a list of stages, the reading dates tell the main ones.
	passed, received := statePassed, stateReceived
	if read {
		passed, received = stateDone, stateDone
	}
	if len(out) == 0 {
		for _, o := range order {
			for _, n := range [...]string{"First", "Second", "Third"} {
				if d := r.date("Passed" + house(o) + n + "Reading"); d != "" {
					out = append(out, ingest.BillStage{Name: n + " reading", Chamber: chamber(o), Date: d, State: passed})
				}
			}
		}
		if name := r.text("LatestCompletedMajorStageName", "LatestCompletedMajorStage"); len(out) == 0 && name != "" && !strings.EqualFold(name, "Royal assent") {
			st := ingest.BillStage{Name: name, State: passed}
			switch r.int("LatestCompletedMajorStageChamberOrganizationId") { // 1 and 2 were seen
			case 1:
				st.Chamber = chamber("commons")
			case 2:
				st.Chamber = chamber("senate")
			}
			out = append(out, st)
		}
	}
	if assent != "" && !slices.ContainsFunc(out, isAssent) {
		out = append(out, ingest.BillStage{Name: "Royal assent", Date: assent, State: received})
	}
	return out
}

func isAssent(s ingest.BillStage) bool { return strings.EqualFold(s.Name, "Royal assent") }

// reached puts the last completed step into words, for a record that has no
// status text.
func reached(list []ingest.BillStage) string {
	for _, s := range slices.Backward(list) {
		if s.State != stateDone && s.State != statePassed {
			continue
		}
		if s.Chamber == "" {
			return s.Name + " completed"
		}
		return s.Name + " completed in the " + s.Chamber
	}
	return ""
}

// versions are the texts Parliament prints as a bill moves on, latest first,
// with the words LEGISinfo uses for them in Publications. Seen: "First Reading",
// "As amended by committee", "As passed by the House of Commons" and "Royal
// Assent". That "as amended" is found under second-reading and "as passed" under
// third-reading was seen for House bills, and is assumed for Senate bills.
var versions = []struct {
	page  string
	words []string
}{
	{"royal-assent", []string{"royal assent"}},
	{"third-reading", []string{"as passed by", "third reading"}},
	{"second-reading", []string{"as amended by", "second reading"}},
	{"first-reading", []string{"first reading"}},
}

// textURL points at the latest printed text we have reason to believe is there.
func textURL(k key, r record, status string, proForma, read bool) string {
	printed, known := r.list("Publications")
	for _, v := range versions {
		for _, p := range printed {
			name := strings.ToLower(p.text("PublicationTypeName", "PublicationType", "Name"))
			for _, w := range v.words {
				if strings.Contains(name, w) {
					return k.text(v.page)
				}
			}
		}
	}
	switch {
	case proForma, read && known && len(printed) == 0:
		return "" // nothing was printed
	case status == "law":
		return k.text("royal-assent")
	}
	return k.text("first-reading") // every printed bill has one
}

// proForma recognises the two bills that open a session. They are read once, to
// show that each chamber may deal with matters of its own choosing, and go no
// further. Seen: status "Introduced as pro forma bill" for C-1 and S-1. The
// titles cover records without that status.
func proForma(n number, r record) bool {
	if yes, _ := r.flag("IsProForma"); yes || strings.Contains(strings.ReplaceAll(strings.ToLower(r.text("StatusName", "CurrentStatus")), "-", " "), "pro forma") {
		return true
	}
	if n.n != 1 || n.letter != "" {
		return false
	}
	title := strings.ToLower(r.text("LongTitle"))
	return strings.Contains(title, "administration of oaths of office") || strings.Contains(title, "relating to railways")
}

// facts is what decides how a bill ended up.
type facts struct {
	text     string // LEGISinfo's status text
	event    string // the last thing that happened to the bill
	reached  string // the last step completed, when there is no status text
	next     string // how the bill went on in the next session, if it did
	assented bool
	dropped  bool // from the Senate Order Paper
	proForma bool
	ended    bool // the session is over
}

const proFormaText = "Pro forma bill, read once to open the session and not meant to become law"

// judge gives the status and the words that go with it.
//
// The status text alone is not enough. LEGISinfo leaves it as it was when a
// session ends: of the 412 bills of the first session of the 44th Parliament,
// 135 without royal assent still say "At second reading" or the like, and 136
// "Outside the Order of Precedence" (reported). A bill that had not received
// royal assent when its session ended died there.
func (f facts) judge() (status, stage string) {
	low := strings.ToLower(f.text)
	has := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(low, w) })
	}
	switch {
	case f.assented || has("royal assent") && !has("awaiting", "pending", "not ") || has("became law"):
		return "law", "Royal assent received"
	case has("defeated", "negatived"):
		status, stage = "defeated", f.text
	case has("withdrawn"):
		status, stage = "withdrawn", f.text
	case has("not proceeded with", "dropped", "discharged"):
		// LEGISinfo has no separate status for a bill its sponsor withdrew, as far
		// as could be seen. Only the last event can tell.
		if strings.Contains(strings.ToLower(f.event), "bill withdrawn") {
			return "withdrawn", "Bill withdrawn"
		}
		status, stage = "died", f.text
	case f.dropped:
		status, stage = "died", "Dropped from the Senate Order Paper"
	case f.ended:
		status, stage = "died", "Ended with the session"
		if last := cmp.Or(f.text, f.reached); last != "" {
			stage = last + " when the session ended"
		}
	default:
		status, stage = "active", cmp.Or(f.text, f.reached, "Stage not given")
	}
	if f.proForma {
		return status, proFormaText
	}
	if status == "died" && f.next != "" {
		stage += ", " + f.next
	}
	return status, stage
}
