package bills

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"lawbot/internal/ingest"
)

// parliament stands in for www.parl.ca.
type parliament struct {
	current string            // session served when none is asked for
	lists   map[string]string // session -> JSON
	bills   map[string]string // 44-1/c-18 -> JSON; anything else is 404
	// before may answer a request itself; n counts requests for that address.
	before func(w http.ResponseWriter, r *http.Request, n int) bool

	mu   sync.Mutex
	seen map[string]int
}

func (p *parliament) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	if p.seen == nil {
		p.seen = map[string]int{}
	}
	p.seen[r.URL.RequestURI()]++
	n := p.seen[r.URL.RequestURI()]
	p.mu.Unlock()
	if p.before != nil && p.before(w, r, n) {
		return
	}
	body, ok := "", false
	if r.URL.Path == "/legisinfo/en/bills/json" {
		s := r.URL.Query().Get("parlsession")
		if s == "" {
			s = p.current
		}
		body, ok = p.lists[s]
	} else {
		k := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/legisinfo/en/bill/"), "/json")
		body, ok = p.bills[k]
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	zw := gzip.NewWriter(w)
	io.WriteString(zw, body)
	zw.Close()
}

func (p *parliament) asked(part string) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for u, c := range p.seen {
		if strings.Contains(u, part) {
			n += c
		}
	}
	return n
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// start serves p over real HTTP and returns a run that reaches it and does not wait.
func start(t *testing.T, p *parliament) *run {
	t.Helper()
	srv := httptest.NewServer(p)
	t.Cleanup(srv.Close)
	to, _ := url.Parse(srv.URL)
	r := newRun(&http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.Scheme != "https" || req.URL.Host != "www.parl.ca" {
			t.Errorf("asked %s, want only https://www.parl.ca", req.URL)
		}
		c := req.Clone(req.Context())
		c.URL.Scheme, c.URL.Host = to.Scheme, to.Host
		res, err := srv.Client().Transport.RoundTrip(c)
		if res != nil {
			res.Request = req
		}
		return res, err
	})}, nil)
	r.web.gap, r.web.backoff, r.web.longest = 0, 0, 0
	return r
}

// paced returns a run that asks p directly and keeps its real pace. Inside a
// synctest bubble that costs no time, and requests start in a fixed order.
func paced(p *parliament) *run {
	return newRun(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		p.ServeHTTP(rec, r)
		res := rec.Result()
		res.Request = r
		return res, nil
	})}, nil)
}

func file(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// usual is a Parliament whose every known session holds something.
func usual(t *testing.T) *parliament {
	p := &parliament{current: "45-1", lists: map[string]string{}, bills: map[string]string{
		"44-1/c-18":  file(t, "bill-44-1-c-18.json"),
		"44-1/c-10":  file(t, "bill-44-1-c-10.json"),
		"45-1/c-34":  file(t, "bill-45-1-c-34.json"),
		"40-3/c-265": file(t, "bill-40-3-c-265.json"),
	}}
	for _, s := range knownSessions {
		p.lists[s.String()] = list(s, "C-2")
	}
	for _, s := range []string{"45-1", "44-1", "40-3", "37-1", "36-1"} {
		p.lists[s] = file(t, "list-"+s+".json")
	}
	return p
}

// list makes a plain session list.
func list(s session, numbers ...string) string {
	var out []string
	for _, n := range numbers {
		out = append(out, fmt.Sprintf(`{"NumberCode":%q,"ParliamentNumber":%d,"SessionNumber":%d,"IsSessionOngoing":true,"LongTitleEn":"An Act","StatusNameEn":"At second reading in the Senate"}`, n, s.parl, s.num))
	}
	return "[" + strings.Join(out, ",") + "]"
}

func byID(list []ingest.Bill) map[string]ingest.Bill {
	m := map[string]ingest.Bill{}
	for _, b := range list {
		m[b.ID] = b
	}
	return m
}

func TestEverySession(t *testing.T) {
	t.Parallel()
	p := usual(t)
	got, err := start(t, p).refresh(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m := byID(got)
	if len(got) != 15+6+7+1+1+1 || len(m) != len(got) {
		t.Errorf("%d bills, %d ids", len(got), len(m))
	}
	for _, want := range []struct{ id, status, stage, assent, chapter, sponsor, text string }{
		{"bill:44-1-C-18", "law", "Royal assent received", "2023-06-22", "S.C. 2023, c. 23", "Pablo Rodriguez", "https://www.parl.ca/DocumentViewer/en/44-1/bill/C-18/royal-assent"},
		{"bill:44-1-C-10", "law", "Royal assent received", "2022-03-04", "S.C. 2022, c. 2", "Jean-Yves Duclos", "https://www.parl.ca/DocumentViewer/en/44-1/bill/C-10/royal-assent"},
		{"bill:45-1-C-3", "law", "Royal assent received", "2025-11-20", "", "", "https://www.parl.ca/DocumentViewer/en/45-1/bill/C-3/royal-assent"},
		{"bill:45-1-C-15", "law", "Royal assent received", "2026-03-26", "", "", "https://www.parl.ca/DocumentViewer/en/45-1/bill/C-15/royal-assent"},
		{"bill:36-1-C-2", "law", "Royal assent received", "1997-12-18", "", "", "https://www.parl.ca/DocumentViewer/en/36-1/bill/C-2/royal-assent"},
		{"bill:37-1-C-15A", "law", "Royal assent received", "2002-06-04", "", "", "https://www.parl.ca/DocumentViewer/en/37-1/bill/C-15A/royal-assent"},
		{"bill:45-1-C-34", "active", "At consideration in committee in the House of Commons", "", "", "Marc Miller", "https://www.parl.ca/DocumentViewer/en/45-1/bill/C-34/first-reading"},
		{"bill:44-1-C-7", "died", "At second reading in the House of Commons when the session ended", "", "", "", "https://www.parl.ca/DocumentViewer/en/44-1/bill/C-7/first-reading"},
		{"bill:44-1-C-223", "defeated", "Bill defeated", "", "", "", "https://www.parl.ca/DocumentViewer/en/44-1/bill/C-223/first-reading"},
		{"bill:44-1-C-243", "died", "Bill not proceeded with", "", "", "", "https://www.parl.ca/DocumentViewer/en/44-1/bill/C-243/first-reading"},
		{"bill:44-1-C-1", "died", proFormaText, "", "", "", ""},
		{"bill:45-1-C-1", "active", proFormaText, "", "", "", ""},
		{"bill:45-1-S-1", "active", proFormaText, "", "", "", ""},
	} {
		b := m[want.id]
		if b.Status != want.status || b.StageText != want.stage || b.AssentOn != want.assent || b.Chapter != want.chapter || b.Sponsor != want.sponsor || b.TextURL != want.text {
			t.Errorf("%s:\n got %+v\nwant %+v", want.id, b, want)
		}
	}
	if b := m["bill:45-1-C-15"]; b.Title != "Budget 2025 Implementation Act, No. 1" {
		t.Errorf("the short title comes first, got %q", b.Title)
	}
	if b := m["bill:40-3-C-265"]; b.IntroducedOn != "2010-03-03" || b.Status != "died" {
		t.Errorf("a bill brought back from the session before: %+v", b)
	}
	if b := m["bill:45-1-S-243"]; b.Origin != "senate" || b.Type != "Senate public" || b.Stages[0].Chamber != "Senate" || b.IntroducedOn != "2025-12-09" {
		t.Errorf("Senate bill: %+v", b)
	}
	want := ingest.Bill{
		ID: "bill:45-1-C-34", Number: "C-34", Parliament: 45, Session: 1,
		Title: "Safe Social Media Act", ShortTitle: "Safe Social Media Act",
		LongTitle: "An Act to enact the Digital Safety Act and the Digital Safety Commission of Canada Act and to make consequential amendments to other Acts",
		Status:    "active", StageText: "At consideration in committee in the House of Commons",
		Origin: "commons", Type: "Government", Sponsor: "Marc Miller",
		IntroducedOn: "2026-06-10", LatestOn: "2026-10-29",
		URL:     "https://www.parl.ca/legisinfo/en/bill/45-1/c-34",
		TextURL: "https://www.parl.ca/DocumentViewer/en/45-1/bill/C-34/first-reading",
		Stages: []ingest.BillStage{ // the steps not reached are left out
			{Name: "First reading", Chamber: "House of Commons", Date: "2026-06-10", State: "Completed"},
			{Name: "Second reading", Chamber: "House of Commons", Date: "2026-10-29", State: "Completed"},
			{Name: "Consideration in committee", Chamber: "House of Commons", State: "In progress"},
		},
	}
	if !reflect.DeepEqual(m[want.ID], want) {
		t.Errorf("\n got %+v\nwant %+v", m[want.ID], want)
	}
	for i := 1; i < len(got); i++ {
		a, b := got[i-1], got[i]
		if (session{b.Parliament, b.Session}).before(session{a.Parliament, a.Session}) {
			t.Errorf("%s comes before %s", a.ID, b.ID)
		}
	}
	if n := p.asked("bills/json"); n != 1+19+2 {
		t.Errorf("%d list requests, want one for each session and two to look for newer ones", n)
	}
}

func TestOrderAndDuplicates(t *testing.T) {
	t.Parallel()
	p := usual(t)
	p.lists["37-1"] = list(session{37, 1}, "S-2", "C-15B", "C-100", "C-15", "C–15a", "C-9", "C-9")
	got, err := start(t, p).refresh(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var in []string
	for _, b := range got {
		if b.Parliament == 37 && b.Session == 1 {
			in = append(in, b.Number)
		}
	}
	if s := strings.Join(in, " "); s != "C-9 C-15 C-15A C-15B C-100 S-2" {
		t.Error(s)
	}
}

func TestNewerSessions(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		extra []session
		cur   string
		none  func(w http.ResponseWriter, p *parliament) // answer for a session that does not exist
	}{
		{"next session", []session{{45, 2}, {45, 3}}, "45-3", nil},
		{"next Parliament", []session{{46, 1}}, "46-1", nil},
		{"two Parliaments on", []session{{45, 2}, {46, 1}, {47, 1}}, "47-1", nil},
		{"current list not updated yet", []session{{46, 1}}, "45-1", nil},
		{"empty list for no session", []session{{45, 2}}, "45-2", func(w http.ResponseWriter, _ *parliament) { io.WriteString(w, "[]") }},
		{"web page for no session", []session{{45, 2}}, "45-2", func(w http.ResponseWriter, _ *parliament) { io.WriteString(w, "<!DOCTYPE html><p>Not found") }},
		{"server error for no session", []session{{45, 2}}, "45-2", func(w http.ResponseWriter, _ *parliament) { w.WriteHeader(500) }},
		{"current session for no session", []session{{45, 2}}, "45-2", func(w http.ResponseWriter, p *parliament) { io.WriteString(w, p.lists[p.current]) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := usual(t)
			p.current = c.cur
			for _, s := range c.extra {
				p.lists[s.String()] = list(s, "C-2")
			}
			p.before = func(w http.ResponseWriter, r *http.Request, _ int) bool {
				s := r.URL.Query().Get("parlsession")
				if s == "" || p.lists[s] != "" || c.none == nil {
					return false
				}
				c.none(w, p)
				return true
			}
			got, err := start(t, p).refresh(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			m := byID(got)
			last := c.extra[len(c.extra)-1]
			for _, s := range c.extra {
				want := "died"
				if s == last {
					want = "active"
				}
				if b := m["bill:"+s.String()+"-C-2"]; b.Status != want {
					t.Errorf("%s: status %q, want %q", s, b.Status, want)
				}
			}
			if b := m["bill:45-1-C-34"]; b.Status != "died" {
				t.Errorf("C-34 is %q although its session is over", b.Status)
			}
		})
	}
}

// The session can be over without a new one having begun.
func TestSessionClosed(t *testing.T) {
	t.Parallel()
	p := usual(t)
	p.lists["45-1"] = strings.ReplaceAll(p.lists["45-1"], `"IsSessionOngoing": true`, `"IsSessionOngoing": false`)
	got, err := start(t, p).refresh(t.Context(), nil)
	if b := byID(got)["bill:45-1-S-243"]; err != nil || b.Status != "died" {
		t.Errorf("%v %+v", err, b)
	}
}

func TestFailures(t *testing.T) {
	t.Parallel()
	asks := func(r *http.Request, s string) bool { return r.URL.Query().Get("parlsession") == s }
	for _, c := range []struct {
		name   string
		before func(w http.ResponseWriter, r *http.Request, n int) bool
		lost   int // the session, 100*Parliament+session, expected to be missing
	}{
		{"busy twice, then fine", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if n <= 2 {
				w.WriteHeader([]int{429, 503}[n-1])
			}
			return n <= 2
		}, 0},
		{"list cut off once", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if asks(r, "44-1") && n == 1 {
				io.WriteString(w, `[{"NumberCode":"C-1",`)
				return true
			}
			return false
		}, 0},
		{"one session always fails", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if asks(r, "37-1") {
				w.WriteHeader(500)
				return true
			}
			return false
		}, 3701},
		{"one session refused", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if asks(r, "37-1") {
				w.WriteHeader(403)
				return true
			}
			return false
		}, 3701},
		{"one session empty", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if asks(r, "37-1") {
				io.WriteString(w, "[]")
				return true
			}
			return false
		}, 3701},
		{"current list fails, session list works", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if strings.HasSuffix(r.URL.RequestURI(), "/bills/json") {
				w.WriteHeader(500)
				return true
			}
			return false
		}, 0},
		{"sent to another website", func(w http.ResponseWriter, r *http.Request, n int) bool {
			if asks(r, "37-1") {
				http.Redirect(w, r, "https://example.com/", http.StatusFound)
				return true
			}
			return false
		}, 3701},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := usual(t)
			p.before = c.before
			got, err := start(t, p).refresh(t.Context(), nil)
			m := byID(got)
			if m["bill:44-1-C-18"].Chapter == "" || m["bill:35-1-C-2"].ID == "" || m["bill:45-1-C-3"].ID == "" {
				t.Error("bills are missing")
			}
			if c.lost == 0 {
				if err != nil {
					t.Error(err)
				}
				return
			}
			var partial *PartialError
			if !errors.As(err, &partial) || len(partial.Sessions) != 1 || partial.Sessions[0].Parliament*100+partial.Sessions[0].Session != c.lost {
				t.Fatalf("got %v", err)
			}
			if !strings.Contains(err.Error(), "37th Parliament, 1st session") {
				t.Error(err)
			}
			if _, ok := m["bill:37-1-C-15A"]; ok {
				t.Error("a bill from nowhere")
			}
		})
	}
}

func TestNothingUsable(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]func(w http.ResponseWriter, r *http.Request, n int) bool{
		"refused": func(w http.ResponseWriter, _ *http.Request, _ int) bool { w.WriteHeader(403); return true },
		"format changed beyond recognition": func(w http.ResponseWriter, r *http.Request, _ int) bool {
			io.WriteString(w, `[{"Foo":"bar"}]`)
			return true
		},
		"no connection": func(http.ResponseWriter, *http.Request, int) bool { panic(http.ErrAbortHandler) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := usual(t)
			p.before = answer
			got, err := start(t, p).refresh(t.Context(), nil)
			var partial *PartialError
			if err == nil || errors.As(err, &partial) || len(got) != 0 {
				t.Errorf("%d bills, error %v", len(got), err)
			}
		})
	}
}

func TestUnnumberedRecordIsReported(t *testing.T) {
	t.Parallel()
	p := usual(t)
	p.lists["37-1"] = `[{"LongTitleEn":"An Act without a number"},{"NumberCode":"C-7"}]`
	got, err := start(t, p).refresh(t.Context(), nil)
	var partial *PartialError
	if !errors.As(err, &partial) || partial.Unknown != 1 || byID(got)["bill:37-1-C-7"].ID == "" {
		t.Error(err)
	}
}

func TestDetailsStopWhenServerGoesQuiet(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := usual(t)
		var many []string
		for i := range 60 {
			many = append(many, fmt.Sprint("C-", i+201))
		}
		p.lists["43-1"] = list(session{43, 1}, many...)
		p.before = func(w http.ResponseWriter, r *http.Request, _ int) bool {
			if strings.Contains(r.URL.Path, "/bill/43-1/") {
				w.WriteHeader(500)
				return true
			}
			return false
		}
		got, err := paced(p).refresh(t.Context(), nil)
		var partial *PartialError
		if !errors.As(err, &partial) || partial.Basic < 60 {
			t.Fatal(err)
		}
		if n := p.asked("/bill/43-1/"); n > (giveUpAfter+parallel)*billTries {
			t.Errorf("%d requests to a server that no longer answers", n)
		}
		if m := byID(got); m["bill:43-1-C-260"].Status != "died" || m["bill:44-1-C-18"].Sponsor == "" {
			t.Error("what was read should be kept")
		}
	})
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		p := usual(t)
		first, err := paced(p).refresh(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		have := append([]ingest.Bill{
			{ID: "bill:44-1-C-777", Number: "C-777", Parliament: 44, Session: 1, Status: "active", StageText: "At third reading in the Senate"},
		}, first...)

		p2 := usual(t)
		p2.bills["45-1/c-1"] = list(session{45, 1}, "C-1") // so that the server is known to answer
		delete(p2.lists, "36-1")                           // cannot be read this time
		delete(p2.bills, "44-1/c-18")                      // not needed again
		p2.before = func(w http.ResponseWriter, r *http.Request, _ int) bool {
			if strings.Contains(r.URL.Path, "/bill/45-1/c-34/") {
				w.WriteHeader(500)
				return true
			}
			return false
		}
		p2.lists["45-1"] = strings.Replace(p2.lists["45-1"], "At consideration in committee in the House of Commons", "At report stage in the House of Commons", 2)
		got, err := paced(p2).refresh(t.Context(), have)
		var partial *PartialError
		if !errors.As(err, &partial) || len(partial.Sessions) != 1 {
			t.Fatal(err)
		}
		m, was := byID(got), byID(first)
		if !reflect.DeepEqual(m["bill:36-1-C-2"], was["bill:36-1-C-2"]) || !reflect.DeepEqual(m["bill:44-1-C-18"], was["bill:44-1-C-18"]) {
			t.Error("saved bills changed")
		}
		if b := m["bill:45-1-C-34"]; b.StageText != "At report stage in the House of Commons" || b.Sponsor != "Marc Miller" || len(b.Stages) != 3 {
			t.Errorf("new status with the old details expected: %+v", b)
		}
		if b := m["bill:44-1-C-777"]; b.Status != "died" || b.StageText != "At third reading in the Senate when the session ended" {
			t.Errorf("a saved bill that is no longer listed: %+v", b)
		}
		if n := p2.asked("/bill/44-1/c-18/"); n != 0 {
			t.Error("asked again about a law of an ended session")
		}
		if n := p2.asked("/bill/45-1/c-34/"); n != billTries {
			t.Errorf("%d tries for a bill that can change", n)
		}
	})
}

func TestCancelKeepsWhatWasRead(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := start(t, usual(t))
	r.bar.fn = func(_, _ int, detail string) {
		if strings.HasPrefix(detail, "Bill C-34") {
			cancel()
		}
	}
	got, err := r.refresh(ctx, nil)
	if !errors.Is(err, context.Canceled) || byID(got)["bill:45-1-C-34"].Sponsor != "Marc Miller" || byID(got)["bill:35-1-C-2"].ID == "" {
		t.Errorf("%d bills, %v", len(got), err)
	}
}

// Fetch with its real pace, on a clock that costs no time.
func TestFetchIsPolite(t *testing.T) {
	t.Parallel()
	p := usual(t)
	var many []string
	for i := range 200 {
		many = append(many, fmt.Sprint("C-", i+201))
	}
	p.lists["43-2"] = list(session{43, 2}, many...)
	good := regexp.MustCompile(`^https://www\.parl\.ca/legisinfo/en/(bills/json(\?parlsession=\d+-\d)?|bill/\d+-\d/[cs]-\d+[a-z]?/json)$`)
	synctest.Test(t, func(t *testing.T) {
		var (
			mu           sync.Mutex
			busy, most   int
			last, quiet  time.Time
			total, calls int
		)
		p.before = func(w http.ResponseWriter, r *http.Request, n int) bool {
			if strings.HasSuffix(r.URL.String(), "parlsession=40-1") && n == 1 {
				w.Header().Set("Retry-After", "30")
				w.WriteHeader(429)
				return true
			}
			return false
		}
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if !good.MatchString(r.URL.String()) {
				t.Errorf("unexpected address %s", r.URL)
			}
			if r.Method != "GET" || r.UserAgent() != "LawBotCanada" || r.Header.Get("Accept-Encoding") != "gzip" {
				t.Errorf("%s %v", r.Method, r.Header)
			}
			mu.Lock()
			busy++
			total++
			most = max(most, busy)
			now := time.Now()
			if !last.IsZero() && now.Sub(last) < 150*time.Millisecond {
				t.Errorf("only %v between two requests", now.Sub(last))
			}
			if now.Sub(last) > 25*time.Second {
				quiet = now
			}
			last = now
			mu.Unlock()
			time.Sleep(700 * time.Millisecond)
			rec := httptest.NewRecorder()
			p.ServeHTTP(rec, r)
			mu.Lock()
			busy--
			mu.Unlock()
			res := rec.Result()
			res.Request = r
			return res, nil
		})}
		got, err := Fetch(t.Context(), client, func(done, total int, detail string) {
			calls++ // the race detector sees to it that calls do not overlap
			if done > total || detail == "" {
				t.Errorf("progress %d of %d %q", done, total, detail)
			}
		})
		if err != nil || len(got) < 200 {
			t.Errorf("%d bills, %v", len(got), err)
		}
		if most != parallel {
			t.Errorf("%d requests at once, want %d", most, parallel)
		}
		if quiet.IsZero() {
			t.Error("Retry-After was not honoured by all")
		}
		if calls < total/2 {
			t.Errorf("%d progress calls for %d requests", calls, total)
		}
	})
}

func TestSaveAndLoad(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "bills.json")
	want := []ingest.Bill{
		{ID: "bill:44-1-C-18", Title: "Aliments & drogues <1>", Parliament: 44, Stages: []ingest.BillStage{{Name: "First reading", State: "Completed"}}},
		{ID: "bill:44-1-C-19"},
	}
	if _, err := Load(path); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
	for range 2 { // the second time replaces the first
		if err := Save(path, want); err != nil {
			t.Fatal(err)
		}
	}
	if err := Save(path, nil); err == nil {
		t.Error("an empty list replaced good data")
	}
	got, err := Load(path)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v %v", got, err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*")); len(left) != 1 {
		t.Error("files left behind:", left)
	}
	os.WriteFile(path, []byte("{"), 0o600)
	if _, err := Load(path); err == nil {
		t.Error("a broken file was read")
	}
}
