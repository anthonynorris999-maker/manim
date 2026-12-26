// Package testlaw makes a small country's worth of law for tests, in the format
// the Department of Justice publishes, and builds a library from it.
package testlaw

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"lawbot/internal/ingest"
)

// Commit is the source commit noted in every zip.
const Commit = "0123456789abcdef0123456789abcdef01234567"

type section struct{ label, title, text string }

func act(id, short, long string, year, chapter int, secs ...section) string {
	var b bytes.Buffer
	fmt.Fprintf(&b, `<Statute xmlns:lims="http://justice.gc.ca/lims" lims:lastAmendedDate="2024-05-01" lims:current-date="2026-12-08" in-force="yes"><Identification>
<LongTitle>%s</LongTitle><ShortTitle status="official">%s</ShortTitle><Chapter><ConsolidatedNumber>%s</ConsolidatedNumber>
<AnnualStatuteId><AnnualStatuteNumber>%d</AnnualStatuteNumber><YYYY>%d</YYYY></AnnualStatuteId></Chapter></Identification>
<Body><Heading level="1"><Label>PART I</Label><TitleText>General</TitleText></Heading>`, html.EscapeString(long), html.EscapeString(short), id, chapter, year)
	for _, s := range secs {
		fmt.Fprintf(&b, `<Section><MarginalNote>%s</MarginalNote><Label>%s</Label><Text>%s</Text></Section>`,
			html.EscapeString(s.title), s.label, html.EscapeString(s.text))
	}
	b.WriteString(`</Body></Statute>`)
	return b.String()
}

// Files returns the official files. extra adds that many plain Acts.
func Files(extra int) map[string]string {
	m := map[string]string{
		"eng/acts/C-46.xml": act("C-46", "Criminal Code", "An Act respecting the Criminal Law", 1953, 51,
			section{"1", "Short title", "This Act may be cited as the Criminal Code."},
			section{"320.14", "Operation while impaired", "Everyone commits an offence who operates a conveyance while the person’s ability to operate it is impaired to any degree by alcohol or a drug <or> both."},
			section{"333.1", "Motor vehicle theft", "Everyone who commits theft is, if the property stolen is a motor vehicle, guilty of an offence."},
			section{"347", "Criminal interest rate", "Everyone who enters into an agreement to receive interest at a criminal rate is guilty of an offence."}),
		"eng/acts/M-10.01.xml": act("M-10.01", "Motor Vehicle Safety Act", "An Act to regulate the manufacture and importation of motor vehicles", 1993, 16,
			section{"1", "Short title", "This Act may be cited as the Motor Vehicle Safety Act."},
			section{"2", "Definitions", "In this Act, vehicle means any vehicle that is capable of being driven or drawn on roads."},
			section{"10", "Notice of defect", "A company that becomes aware of a defect in a vehicle shall give notice of the defect to all owners."}),
		"eng/acts/W-6.xml": act("W-6", "Weights and Measures Act", "An Act respecting weights and measures", 1971, 36,
			section{"27", "Alteration of odometers", "No person shall alter an odometer so that the total distance shown is other than the distance travelled."}),
		"eng/acts/P-8.6.xml": act("P-8.6", "Personal Information Protection and Electronic Documents Act", "An Act to support electronic commerce", 2000, 5,
			section{"1", "Short title", "This Act may be cited as the Personal Information Protection and Electronic Documents Act."},
			section{"5", "Compliance with obligations", "Every organization shall comply with the obligations set out in the Schedule."}),
		"eng/regulations/SOR-2001-102.xml": `<Regulation xmlns:lims="http://justice.gc.ca/lims"><Identification><InstrumentNumber>SOR/2001-102</InstrumentNumber>
<EnablingAuthority><XRefExternal reference-type="act" link="M-10.01">MOTOR VEHICLE SAFETY ACT</XRefExternal></EnablingAuthority><LongTitle>Vehicle Recall Regulations</LongTitle></Identification>
<Body><Section><Label>1</Label><Text>A recall notice must name the vehicle identification number.</Text></Section></Body></Regulation>`,
		"annual-statutes-lois-annuelles/en/2024/2024-c10_E.xml": `<Bill bill-origin="commons" bill-type="govt-public"><Identification><BillNumber>C-27</BillNumber><Parliament><Session>1</Session><Number>44</Number></Parliament>
<LongTitle>An Act to amend the Motor Vehicle Safety Act</LongTitle><BillHistory><Stages stage="assented-to"><Date><YYYY>2024</YYYY><MM>4</MM><DD>1</DD></Date></Stages></BillHistory>
<Chapter><AnnualStatuteId><AnnualStatuteNumber>10</AnnualStatuteNumber><YYYY>2024</YYYY></AnnualStatuteId></Chapter></Identification>
<Body><Section type="amending"><Label>1.</Label><Text>Section 10 of the <XRefExternal reference-type="act">Motor Vehicle Safety Act</XRefExternal> is amended.</Text></Section></Body></Bill>`,
	}
	for i := range extra {
		id := fmt.Sprintf("X-%d", i+1)
		m["eng/acts/"+id+".xml"] = act(id, fmt.Sprintf("Harbour Number %d Act", i+1), "An Act respecting a harbour", 1950, i+1,
			section{"1", "Purpose", "The purpose of this Act is to keep the harbour open to ships in winter."})
	}
	return m
}

// Zip packs the files the way GitHub does.
func Zip(files map[string]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	z.SetComment(Commit)
	for n, text := range files {
		w, _ := z.Create("laws-lois-xml-main/" + n)
		w.Write([]byte(text))
	}
	z.Close()
	return b.Bytes()
}

// Content is a little researched content.
var Content = fstest.MapFS{
	"summaries/a.json":          {Data: []byte(`{"act:M-10.01":{"plain":"Sets safety rules for vehicles.","who":"Car makers","points":["Recalls."]}}`)},
	"topics/automotive.json":    {Data: []byte(`[{"doc":"act:M-10.01","tier":"core","group":"Vehicle safety","why":"Recalls.","aka":["MVSA"]}]`)},
	"topics/business.json":      {Data: []byte(`[{"doc":"act:P-8.6","tier":"core","group":"Privacy","why":"Customer data.","aka":["PIPEDA"]}]`)},
	"questions/automotive.json": {Data: []byte(`[{"id":"auto-1","topic":"automotive","group":"Buying","q":"The seller rolled back the odometer. Is that a crime?","a":"Yes.","more":"It is.","tags":["odometer"],"cites":[{"doc":"act:W-6","section":"27","label":"s. 27"}]}]`)},
	"guides/automotive.json":    {Data: []byte(`{"topic":"automotive","title":"Automotive","sections":[{"id":"vehicle-safety","title":"Safety"}]}`)},
	"timeline.json":             {Data: []byte(`{"intro":"x","events":[]}`)},
}

// Build writes a library to path.
func Build(tb testing.TB, path string, extra int) {
	tb.Helper()
	dir := tb.TempDir()
	file := filepath.Join(dir, "laws.zip")
	if err := os.WriteFile(file, Zip(Files(extra)), 0o644); err != nil {
		tb.Fatal(err)
	}
	src, closeZip, err := ingest.ZipSource(file)
	if err != nil {
		tb.Fatal(err)
	}
	defer closeZip()
	if _, err := ingest.Build(context.Background(), src, ingest.Options{Out: path, Content: Content, SourceCommit: Commit, Bills: Bills()}); err != nil {
		tb.Fatal(err)
	}
}

// Bills returns two bills.
func Bills() []ingest.Bill {
	return []ingest.Bill{
		{ID: "bill:44-1-C-27", Number: "C-27", Title: "An Act to amend the Motor Vehicle Safety Act", Status: "law", StageText: "Royal assent", Type: "Government", Parliament: 44, Session: 1, Chapter: "2024-c10", IntroducedOn: "2023-01-01", AssentOn: "2024-04-01"},
		{ID: "bill:45-1-C-2", Number: "C-2", Title: "Harbour Lights Act", Status: "active", StageText: "Second reading", Type: "Private member's", Parliament: 45, Session: 1, IntroducedOn: "2025-06-01"},
	}
}
