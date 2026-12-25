package ingest

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

type memSource map[string]string

func (m memSource) Walk(prefix string, fn func(string, func() (io.ReadCloser, error)) error) error {
	for n, s := range m {
		if n == prefix || strings.HasPrefix(n, prefix+"/") {
			if err := fn(n, func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(s)), nil }); err != nil {
				return err
			}
		}
	}
	return nil
}

const lims = ` xmlns:lims="http://justice.gc.ca/lims" `

// A tiny country: one Act, one regulation, one Act as passed.
var tiny = memSource{
	"eng/acts/W-1.xml": `<Statute` + lims + `lims:id="1" lims:lastAmendedDate="2020-05-01" lims:current-date="2025-01-02" in-force="yes"><Identification>
<LongTitle>An Act respecting widgets</LongTitle><ShortTitle status="official">Widget Act</ShortTitle><Chapter><ConsolidatedNumber>W-1</ConsolidatedNumber>
<AnnualStatuteId><AnnualStatuteNumber>9</AnnualStatuteNumber><YYYY>1990</YYYY></AnnualStatuteId></Chapter></Identification>
<Body><Heading level="1"><Label>PART I</Label><TitleText>General</TitleText></Heading>
<Section><MarginalNote>Purpose</MarginalNote><Label><FootnoteRef idref="f1">*</FootnoteRef>1</Label><Text>The purpose of this Act is to make widgets &lt;safe&gt; &amp; sound.</Text><Footnote id="f1"><Label>*</Label><Text>[Note: in force.]</Text></Footnote></Section>
<Section><MarginalNote>Definitions</MarginalNote><Label>2</Label><Text>In this Act,</Text><Definition><Text><DefinedTermEn>recall</DefinedTermEn>` + "\u2002" + `means</Text><Paragraph><Label>(a)</Label><Text>a recall; or</Text></Paragraph><Paragraph><Label>(b)</Label><Text>any action.` + "\u2002" + `(<DefinedTermFr>rappel</DefinedTermFr>)</Text></Paragraph></Definition><HistoricalNote><HistoricalNoteSubItem>1990, c. 9, s. 2</HistoricalNoteSubItem><HistoricalNoteSubItem>2020, c. 3, s. 4</HistoricalNoteSubItem></HistoricalNote></Section>
<Section><Label>3</Label><Text><Repealed>[Repealed, 2020, c. 3, s. 5]</Repealed></Text></Section></Body>
<Schedule><ScheduleFormHeading><Label>SCHEDULE</Label><OriginatingRef>(Section 2)</OriginatingRef><TitleText>Rates</TitleText></ScheduleFormHeading>
<TableGroup><table><tgroup cols="2"><colspec colname="a"/><colspec colname="b"/><thead><row><entry namest="a" nameend="b">Both</entry></row></thead><tbody><row><entry morerows="1">x</entry><entry>1</entry></row><row><entry>2</entry></row></tbody></tgroup></table></TableGroup></Schedule>
<RecentAmendments><Amendment><AmendmentCitation link="2020_3">2020, c. 3</AmendmentCitation><AmendmentDate>2020-05-01</AmendmentDate></Amendment></RecentAmendments></Statute>`,
	"eng/regulations/SOR-2001-7.xml": `<Regulation` + lims + `lims:id="2"><Identification><InstrumentNumber>SOR/2001-7</InstrumentNumber><RegistrationDate><Date><YYYY>2001</YYYY><MM>2</MM><DD>3</DD></Date></RegistrationDate>
<EnablingAuthority><XRefExternal reference-type="act" link="W-1">WIDGET ACT</XRefExternal></EnablingAuthority><LongTitle>Widget Regulations</LongTitle></Identification>
<Body><Section><Label>1</Label><Text>See section 2 of the <XRefExternal reference-type="act" link="W-1">Widget Act</XRefExternal> and section <XRefInternal>1</XRefInternal>.</Text></Section></Body></Regulation>`,
	"annual-statutes-lois-annuelles/en/2020/2020-c03_E .XML": `<Bill bill-origin="commons" bill-type="govt-public"><Identification><BillNumber>C-5</BillNumber><Parliament><Session>1</Session><Number>43</Number></Parliament>
<LongTitle>An Act to amend the Widget Act</LongTitle><ShortTitle status="unofficial">An Act to amend the Widget Act</ShortTitle><BillHistory><Stages stage="assented-to"><Date><YYYY>2020</YYYY><MM>4</MM><DD>1</DD></Date></Stages></BillHistory>
<Chapter><AnnualStatuteId><AnnualStatuteNumber>3</AnnualStatuteNumber><YYYY>2020</YYYY></AnnualStatuteId></Chapter></Identification>
<Introduction><Summary><TitleText>SUMMARY</TitleText><Provision><Text>This enactment changes widgets.</Text></Provision></Summary><Enacts><Provision><Text>Her Majesty enacts:</Text></Provision></Enacts></Introduction>
<Body><Section type="amending"><Label>4.</Label><Text>Section 2 of the <XRefExternal reference-type="act">Widget Act</XRefExternal> is replaced by the following:</Text><AmendedText><Section><MarginalNote>Definitions</MarginalNote><Label>2.</Label><Text>New text.</Text></Section></AmendedText></Section></Body></Bill>`,
	"lookup/lookup.xml": `<Database><Statutes><Statute id="1e"><ChapterNumber>W-1</ChapterNumber><Language>en</Language><LastConsolidationDate>20261208</LastConsolidationDate></Statute></Statutes></Database>`,
}

var tinyContent = fstest.MapFS{
	"summaries/a.json":        {Data: []byte(`{"act:W-1":{"plain":"Keeps widgets safe. Everyone who makes them must follow it.","who":"Makers","points":["One."]}}`)},
	"topics/business.json":    {Data: []byte(`[{"doc":"act:W-1","tier":"core","group":"Things","why":"Because.","aka":["WA","Widget Act"]}]`)},
	"questions/business.json": {Data: []byte(`[{"id":"biz-1","topic":"business","q":"What is a widget?","a":"A thing.","cites":[{"doc":"act:W-1","section":"2(1)","label":"ok"},{"doc":"act:W-1","section":"99","label":"bad"},{"doc":"act:W-1","section":"3","label":"gone"}]}]`)},
	"guides/insurance.json":   {Data: []byte(`{"half":`)},
	"provinces-east.json":     {Data: []byte(`[{"code":"on"}]`)},
	"provinces-west.json":     {Data: []byte(`[{"code":"bc"}]`)},
	"timeline.json":           {Data: []byte(`{"intro":"x","events":[]}`)},
}

func buildTiny(t *testing.T, bills []Bill) (string, *Report) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "sub", "law.db")
	rep, err := Build(context.Background(), tiny, Options{Out: out, Content: tinyContent, SourceCommit: "abc", Bills: bills})
	if err != nil {
		t.Fatal(err)
	}
	return out, rep
}

func open(t *testing.T, file string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func one(t *testing.T, db *sql.DB, q string, args ...any) string {
	t.Helper()
	var s sql.NullString
	if err := db.QueryRow(q, args...).Scan(&s); err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("%s: %v", q, err)
	}
	return s.String
}

func expect(t *testing.T, db *sql.DB, want string, q string, args ...any) {
	t.Helper()
	if got := one(t, db, q, args...); got != want {
		t.Errorf("%s %v\n got %q\nwant %q", q, args, got, want)
	}
}

func TestBuildTiny(t *testing.T) {
	t.Parallel()
	out, rep := buildTiny(t, nil)
	db := open(t, out)
	expect(t, db, "S.C. 1990, c. 9", "SELECT citation FROM docs WHERE id='act:W-1'")
	expect(t, db, "2026-12-08", "SELECT current_to FROM docs WHERE id='act:W-1'")
	expect(t, db, "2026-12-08", "SELECT value FROM meta WHERE key='laws_current_to'")
	expect(t, db, "Keeps widgets safe. Everyone who makes them must follow it.", "SELECT preview FROM docs WHERE id='act:W-1'")
	expect(t, db, `{"aka":["WA"]}`, "SELECT extra FROM docs WHERE id='act:W-1'")
	expect(t, db, `<p>The purpose of this Act is to make widgets &lt;safe&gt; &amp; sound.</p><aside class="fn"><sup>*</sup> [Note: in force.]</aside>`, "SELECT html FROM sections WHERE anchor='s-1' AND doc=1")
	expect(t, db, "recall means (a) a recall; or (b) any action. (rappel)", "SELECT text FROM terms WHERE term='recall'")
	expect(t, db, "1990, c. 9, s. 2; 2020, c. 3, s. 4", "SELECT history FROM sections WHERE anchor='s-2' AND doc=1")
	expect(t, db, "repealed", "SELECT flag FROM sections WHERE anchor='s-3' AND doc=1")
	expect(t, db, `<p>(Section 2)</p><div class="tw"><table><thead><tr><th colspan="2">Both</th></tr></thead><tbody><tr><td rowspan="2">x</td><td>1</td></tr><tr><td>2</td></tr></tbody></table></div>`, "SELECT html FROM sections WHERE kind='schedule' AND doc=1")
	expect(t, db, `<p>See section 2 of the <a class="x" data-doc="act:W-1" data-sec="2">Widget Act</a> and section <a class="xi" data-sec="1">1</a>.</p>`, "SELECT html FROM sections WHERE anchor='s-1' AND doc=2")
	expect(t, db, "enacted:2020-c3", "SELECT id FROM docs WHERE kind='enacted'")
	expect(t, db, "s. 4", "SELECT note FROM relations WHERE src=3 AND dst=1 AND type='amends'")
	expect(t, db, "1", "SELECT count(*) FROM relations WHERE src=2 AND dst=1 AND type='made_under'")
	expect(t, db, "3", "SELECT by_doc FROM recent_amendments")
	expect(t, db, "official", "SELECT source FROM summaries WHERE doc=3")
	expect(t, db, `A regulation under the Widget Act, registered on 3 February 2001. It has 1 section.`, "SELECT json_extract(json,'$.plain') FROM summaries WHERE doc=2")
	expect(t, db, `[{"code":"on"},{"code":"bc"}]`, "SELECT json FROM content WHERE key='provinces'")
	expect(t, db, `{"intro":"x","events":[]}`, "SELECT json FROM content WHERE key='timeline'")
	expect(t, db, "1", "SELECT rowid FROM docs_fts WHERE docs_fts MATCH 'wa'")
	expect(t, db, "delete", "PRAGMA journal_mode")
	all := strings.Join(rep.Problems, "\n")
	for _, want := range []string{"no section 99", "section 3 is repealed", "guides/insurance.json", "topics/automotive.json: not there"} {
		if !strings.Contains(all, want) {
			t.Errorf("the report does not mention %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "no section 2") {
		t.Error("a good cite was reported")
	}
	if _, err := os.Stat(out + ".tmp"); err == nil {
		t.Error("the temporary file was left behind")
	}
}

func TestBuildCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	out := filepath.Join(t.TempDir(), "law.db")
	_, err := Build(ctx, tiny, Options{Out: out, Progress: func(string, float64, string) { cancel() }})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want cancelled", err)
	}
	if l, _ := filepath.Glob(out + "*"); len(l) > 0 {
		t.Errorf("left behind %v", l)
	}
}

var tinyBill = Bill{ID: "bill:43-1-C-5", Number: "C-5", LongTitle: "An Act to amend the Widget Act", Status: "law", StageText: "Royal assent received", Type: "Government",
	Origin: "commons", Sponsor: "A. Member", IntroducedOn: "2020-01-05", AssentOn: "2020-04-01", LatestOn: "2020-04-01", Parliament: 43, Session: 1}

// The record of a bill decides which Act it became, whatever the Act's own file says.
func TestBillsByChapter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	out, _ := buildTiny(t, nil)
	db := open(t, out)
	var chapter string
	if err := db.QueryRow("SELECT citation FROM docs WHERE id='enacted:2020-c3'").Scan(&chapter); err != nil {
		t.Fatal(err)
	}
	b := tinyBill
	b.ID, b.Session, b.Number, b.Chapter = "bill:43-2-C-77", 2, "C-77", chapter
	stray := tinyBill // the number in the Act's file, but no chapter
	stray.Chapter, stray.Status = "", "died"
	if err := MergeBills(ctx, out, []Bill{b, stray}, nil); err != nil {
		t.Fatal(err)
	}
	whole, _ := buildTiny(t, []Bill{b, stray})
	for _, file := range []string{out, whole} {
		db := open(t, file)
		expect(t, db, "2 C-77", "SELECT session||' '||bill_number FROM docs WHERE id='enacted:2020-c3'")
		expect(t, db, "1", "SELECT count(*) FROM relations WHERE type='same_bill'")
		expect(t, db, "1", "SELECT count(*) FROM relations r JOIN docs a ON a.rid=r.src JOIN docs b ON b.rid=r.dst WHERE r.type='same_bill' AND 'bill:43-2-C-77' IN (a.id,b.id)")
	}
}

func TestMergeBills(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	out, _ := buildTiny(t, nil)
	other := Bill{ID: "bill:45-1-S-2", Number: "S-2", LongTitle: "An Act about gadgets", Status: "active", StageText: "At second reading", IntroducedOn: "2026-02-01", LatestOn: "2026-11-20", Parliament: 45, Session: 1}
	if err := MergeBills(ctx, out, []Bill{tinyBill, other}, nil); err != nil {
		t.Fatal(err)
	}
	other.StageText, other.LongTitle, other.LatestOn = "At third reading", "An Act about gizmos", "2026-12-01"
	if err := MergeBills(ctx, out, []Bill{other}, nil); err != nil { // the first bill is not in this list, and stays
		t.Fatal(err)
	}
	db := open(t, out)
	expect(t, db, "2", "SELECT count(*) FROM docs WHERE kind='bill'")
	expect(t, db, "2026-12-01", "SELECT value FROM meta WHERE key='bills_current_to'")
	expect(t, db, "0", "SELECT count(*) FROM docs_fts WHERE docs_fts MATCH 'gadgets'")
	expect(t, db, "1", "SELECT count(*) FROM docs_fts WHERE docs_fts MATCH 'gizmos'")
	expect(t, db, "enacted:2020-c3", "SELECT d.id FROM relations r JOIN docs d ON d.rid=r.dst WHERE r.type='same_bill'")
	expect(t, db, "official", "SELECT source FROM summaries s JOIN docs d ON d.rid=s.doc WHERE d.id='bill:43-1-C-5'")
	expect(t, db, `{"active":1,"died":0,"law":1,"total":2}`, "SELECT json_extract(json,'$.counts.bill') FROM content WHERE key='stats'")
	expect(t, db, `[{"stage":"At third reading","n":1}]`, "SELECT json_extract(json,'$.billsByStage') FROM content WHERE key='stats'")
	expect(t, db, "1", "SELECT json_extract(json,'$.counts.act.total') FROM content WHERE key='stats'")
	expect(t, db, "delete", "PRAGMA journal_mode")
	expect(t, db, "ok", "PRAGMA integrity_check")

	// A bill whose id belongs to something else fails, and changes nothing.
	third := other
	third.ID, third.Number = "bill:45-1-S-3", "S-3"
	bad := other
	bad.ID = "act:W-1"
	if MergeBills(ctx, out, []Bill{third, bad}, nil) == nil {
		t.Error("a bill replaced an Act")
	}
	expect(t, db, "2", "SELECT count(*) FROM docs WHERE kind='bill'")

	// Building with the bills at hand gives the same result.
	whole, _ := buildTiny(t, []Bill{tinyBill})
	db = open(t, whole)
	expect(t, db, "official", "SELECT source FROM summaries s JOIN docs d ON d.rid=s.doc WHERE d.id='bill:43-1-C-5'")
	expect(t, db, "1", "SELECT count(*) FROM relations WHERE type='same_bill'")
}
