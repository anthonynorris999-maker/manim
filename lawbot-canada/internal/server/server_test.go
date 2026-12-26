package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"lawbot/internal/job"
	"lawbot/internal/server"
	"lawbot/internal/store"
	"lawbot/internal/testlaw"
)

type rig struct {
	*testing.T
	srv  *server.Server
	http *httptest.Server
	law  *store.Law
	mine *store.Mine
	jobs *job.Runner
	quit chan bool
}

var web = fstest.MapFS{
	"index.html":       {Data: []byte("<!doctype html><title>LawBot</title>")},
	"js/app.js":        {Data: []byte("export {}")},
	"app.webmanifest":  {Data: []byte("{}")},
	"fonts/text.woff2": {Data: []byte("x")},
}

func newRig(t *testing.T, withLaw bool) *rig {
	t.Helper()
	dir := t.TempDir()
	r := &rig{T: t, law: store.NewLaw(), jobs: job.NewRunner(), quit: make(chan bool, 1)}
	if withLaw {
		path := filepath.Join(dir, "lawbot.db")
		testlaw.Build(t, path, 3)
		if err := r.law.Open(path); err != nil {
			t.Fatal(err)
		}
	}
	var err error
	if r.mine, err = store.OpenMine(filepath.Join(dir, "mydata.db")); err != nil {
		t.Fatal(err)
	}
	r.srv = server.New(server.Config{Law: r.law, Mine: r.mine, Web: web, Version: "1.2.3", Jobs: r.jobs,
		Quit:     func() { r.quit <- true },
		Shortcut: func() error { return nil },
		Update: func(what string) error {
			return r.jobs.Start("Getting ready", func(ctx context.Context, report job.Report) (string, string, error) {
				report("Working", 50, what)
				<-ctx.Done()
				return "", "", ctx.Err()
			})
		}, Logf: t.Logf})
	r.http = httptest.NewServer(r.srv)
	t.Cleanup(func() {
		r.jobs.Stop()
		r.srv.CloseLive()
		r.http.Close()
		r.law.Close()
		r.mine.Close()
	})
	return r
}

func (r *rig) call(method, path, body string, head ...string) (int, string, http.Header) {
	r.Helper()
	req, err := http.NewRequest(method, r.http.URL+path, strings.NewReader(body))
	if err != nil {
		r.Fatal(err)
	}
	for i := 0; i+1 < len(head); i += 2 {
		if head[i] == "Host" {
			req.Host = head[i+1]
		} else {
			req.Header.Set(head[i], head[i+1])
		}
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		r.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		r.Fatal(err)
	}
	return res.StatusCode, string(b), res.Header
}

// want calls the API and checks the status and pieces of the answer.
func (r *rig) want(status int, method, path, body string, pieces ...string) string {
	r.Helper()
	code, got, h := r.call(method, path, body)
	if code != status {
		r.Errorf("%s %s: status %d, want %d: %.300s", method, path, code, status, got)
	}
	if !strings.HasPrefix(h.Get("Content-Type"), "application/json") || !json.Valid([]byte(got)) {
		r.Errorf("%s %s: not JSON: %.200s", method, path, got)
	}
	for _, p := range pieces {
		if !strings.Contains(got, p) {
			r.Errorf("%s %s: no %s in %.600s", method, path, p, got)
		}
	}
	return got
}

var reads = []string{"dashboard", "docs", "doc?id=act:C-46", "sections?doc=act:C-46", "resolve?doc=act:C-46&section=347", "history?doc=act:C-46",
	"search?q=vehicle", "suggest?q=veh", "ask?q=odometer", "terms?q=veh", "guide?topic=automotive", "questions?topic=automotive", "timeline", "provinces", "parliaments", "programs"}

func TestReadEndpoints(t *testing.T) {
	t.Parallel()
	r := newRig(t, true)
	r.want(200, "GET", "/api/ping", "", `"app":"lawbot-canada"`, `"version":"1.2.3"`)
	r.want(200, "GET", "/api/status", "", `"ready":true`, `"act":7`, `"bill":2`, `"questions":1`, testlaw.Commit, `"state":"idle"`)
	r.want(200, "GET", "/api/dashboard", "", `"topics":[`, `"shelf":[`, `"byDecade":[`, `"recent":[`, `"billsLatest":[`)
	r.want(200, "GET", "/api/docs?kind=act&per=2&sort=title", "", `"total":7`, `"per":2`, `"letters":{`)
	r.want(200, "GET", "/api/docs?topic=automotive&tier=core", "", `"total":1`, `"why":"Recalls."`, `"aka":["MVSA"]`)
	r.want(200, "GET", "/api/docs?q=zzzz", "", `"total":0`, `"items":[]`)
	r.want(200, "GET", "/api/doc?id=act:M-10.01", "", `"plain":"Sets safety rules`, `"toc":[`, `"user":{`, `"regs":[{"id":"reg:SOR-2001-102"`, `"id":"enacted:2024-c10"`, `"enacts":[]`)
	r.want(200, "GET", "/api/doc?id=bill:44-1-C-27", "", `"billNumber":"C-27"`)
	r.want(200, "GET", "/api/sections?doc=act:C-46&from=1&n=2", "", `"total":`, `"label":"320.14"`, `&lt;or&gt;`)
	r.want(200, "GET", "/api/resolve?doc=act:C-46&section=320.14(1)", "", `"anchor":"s-320.14"`)
	r.want(200, "GET", "/api/search?q=odometer", "", `"total":1`, `<mark>`, `"facets":{`, `"kind":{"act":1}`)
	r.want(200, "GET", "/api/suggest?q=mot", "", `"id":"act:M-10.01"`, `"terms":[`)
	r.want(200, "GET", "/api/ask?q=can+someone+roll+back+an+odometer", "", `"id":"auto-1"`, `"user":{`, `"id":"act:W-6"`)
	r.want(200, "GET", "/api/guide?topic=automotive", "", `"title":"Automotive"`, `"docs":{"core":1`, `"questions":1`, `"user":{}`)
	r.want(200, "GET", "/api/guide?topic=insurance", "", `"docs":{"core":0`)
	r.want(200, "GET", "/api/questions?topic=automotive", "", `"groups":[{"group":"Buying","n":1}]`)
	r.want(200, "GET", "/api/timeline", "", `"events":[]`)
	r.want(200, "GET", "/api/parliaments", "", `[]`)
	r.want(200, "GET", "/api/programs", "", `{}`)
	for _, p := range reads {
		if got := r.want(200, "GET", "/api/"+p, ""); strings.Contains(got, ":null") {
			// bill, by and doc may be null by contract; lists may not.
			for _, bad := range []string{`"items":null`, `"toc":null`, `"titles":null`, `"terms":null`, `"questions":null`, `"regs":null`, `"docs":null`, `"tags":null`, `"cites":null`} {
				if strings.Contains(got, bad) {
					r.Errorf("%s: %s", p, bad)
				}
			}
		}
	}
}

func TestMistakesAreAnsweredPlainly(t *testing.T) {
	t.Parallel()
	r := newRig(t, true)
	for path, code := range map[string]int{"doc?id=act:nope": 404, "doc": 400, "sections?doc=x": 404, "resolve?doc=act:C-46&section=9999": 404,
		"guide?topic=x": 404, "folder?id=7": 404, "folder?id=x": 400, "nothing": 404, "search?q=a&doc=nope": 404} {
		r.want(code, "GET", "/api/"+path, "", `"error":"`)
	}
	r.want(200, "GET", "/api/docs?page=-4&per=banana", "")
	r.want(200, "GET", "/api/sections?doc=act:C-46&from=-5&n=999999", "")
	r.want(200, "GET", "/api/sections?doc=act:C-46&from=999999", "", `"items":[]`)
	r.want(405, "POST", "/api/search", "{}", `"error":"`)
	r.want(405, "GET", "/api/star", "", `"error":"`)
	r.want(400, "PUT", "/api/star", "{", `"error":"`)
	r.want(400, "PUT", "/api/star", `{"on":true}`, `"error":"`)
	r.want(400, "POST", "/api/folder", `{"name":" "}`, `"error":"`)
	r.want(400, "POST", "/api/update", `{"what":"x"}`, `"error":"`)
	r.want(400, "POST", "/api/restore", `[]`, `"error":"`)
	r.want(413, "PUT", "/api/note", `{"target":"a","body":"`+strings.Repeat("x", 5<<20)+`"}`, `"error":"`)
}

func TestOnlyThisComputerAndOurOwnPage(t *testing.T) {
	t.Parallel()
	r := newRig(t, true)
	own := r.http.URL
	for _, c := range []struct {
		code int
		head []string
	}{
		{200, nil},
		{200, []string{"Origin", own, "Sec-Fetch-Site", "same-origin"}},
		{403, []string{"Origin", "http://evil.example"}},
		{403, []string{"Origin", "null"}},
		{403, []string{"Origin", "http://127.0.0.1:1"}},
		{403, []string{"Sec-Fetch-Site", "cross-site"}},
		{403, []string{"Host", "evil.example"}},
		{403, []string{"Host", "127.0.0.1.evil.example:80"}},
	} {
		if code, _, _ := r.call("PUT", "/api/star", `{"target":"act:C-46","on":true}`, c.head...); code != c.code {
			t.Errorf("%v: %d, want %d", c.head, code, c.code)
		}
	}
	if code, _, _ := r.call("GET", "/", "", "Host", "evil.example"); code != 403 {
		t.Errorf("page for a strange host: %d", code)
	}
}

func TestPersonalEndpoints(t *testing.T) {
	t.Parallel()
	r := newRig(t, true)
	const it = `"target":"act:M-10.01","title":"Motor Vehicle Safety Act","sub":"S.C. 1993, c. 16"`
	r.want(200, "GET", "/api/me", "", `"folders":[]`, `"filed":{}`, `"stars":[]`, `"notes":[]`, `"recent":[]`, `"entries":[]`, `"settings":{}`)
	r.want(200, "PUT", "/api/star", `{`+it+`,"on":true}`, `"ok":true`)
	r.want(200, "PUT", "/api/note", `{`+it+`,"body":"look here"}`)
	r.want(200, "POST", "/api/folder", `{"name":"Case A","color":"#a30"}`, `"id":1`, `"n":0`)
	r.want(200, "PUT", "/api/folder", `{"id":"1","name":"Case B","color":"#a30"}`, `"name":"Case B"`)
	r.want(200, "PUT", "/api/file", `{"folder":1,`+it+`}`)
	r.want(200, "PUT", "/api/edit", `{"target":"act:M-10.01","field":"summary.plain","value":"mine"}`)
	r.want(200, "PUT", "/api/edit", `{"target":"g:automotive/vehicle-safety","field":"body","value":"mine too"}`)
	r.want(200, "PUT", "/api/seen", `{`+it+`}`)
	r.want(200, "PUT", "/api/setting", `{"key":"look.theme","value":"dark"}`)
	r.want(200, "POST", "/api/entry", `{"type":"question","topic":"automotive","title":"My odometer?","body":"b","link":""}`, `"id":1`)
	r.want(200, "PUT", "/api/entry", `{"id":1,"type":"question","topic":"automotive","title":"My odometer story","body":"b","link":""}`, `odometer story`)

	r.want(200, "GET", "/api/doc?id=act:M-10.01", "", `"note":"look here"`, `"summary.plain":"mine"`, `"folders":[1]`, `"starred":true`)
	r.want(200, "GET", "/api/docs?kind=act", "", `"starred":true`)
	r.want(200, "GET", "/api/guide?topic=automotive", "", `"g:automotive/vehicle-safety":{`, `"questions":2`)
	r.want(200, "GET", "/api/questions?topic=automotive", "", `"id":"my-1"`, `"mine":true`, `"total":2`)
	r.want(200, "GET", "/api/ask?q=odometer", "", `"id":"my-1"`)
	r.want(200, "GET", "/api/folder?id=1", "", `"items":[{"target":"act:M-10.01"`)
	all := []string{`"Case B"`, `"look here"`, `"look.theme":"dark"`, `odometer story`, `"n":1`}
	r.want(200, "GET", "/api/me", "", append(all, `"filed":{"act:M-10.01":[1]}`)...)

	_, saved, h := r.call("GET", "/api/backup", "")
	if !strings.Contains(h.Get("Content-Disposition"), "attachment") {
		t.Error("the backup is not a download")
	}
	r.want(200, "DELETE", "/api/folder?id=1", "")
	r.want(200, "DELETE", "/api/entry?id=1", "")
	r.want(200, "DELETE", "/api/edit?target="+url.QueryEscape("act:M-10.01")+"&field=summary.plain", "")
	r.want(200, "PUT", "/api/note", `{`+it+`,"body":" "}`)
	r.want(200, "PUT", "/api/star", `{`+it+`,"on":false}`)
	r.want(200, "PUT", "/api/setting", `{"key":"look.theme","value":null}`)
	r.want(200, "GET", "/api/me", "", `"folders":[]`, `"stars":[]`, `"notes":[]`, `"entries":[]`, `"settings":{}`)
	r.want(200, "POST", "/api/restore", saved, `"ok":true`)
	r.want(200, "GET", "/api/me", "", all...)
}

func TestBeforeThereIsALibrary(t *testing.T) {
	t.Parallel()
	r := newRig(t, false)
	r.want(200, "GET", "/api/status", "", `"ready":false`)
	for _, p := range reads {
		r.want(503, "GET", "/api/"+p, "", `"needsData":true`, `"error":"`)
	}
	r.want(200, "GET", "/api/me", "")
	r.want(200, "PUT", "/api/star", `{"target":"act:C-46","on":true}`)
}

func TestFiles(t *testing.T) {
	t.Parallel()
	r := newRig(t, false)
	for path, kind := range map[string]string{"/": "text/html; charset=utf-8", "/settings": "text/html; charset=utf-8", "/js/app.js": "text/javascript; charset=utf-8",
		"/app.webmanifest": "application/manifest+json", "/fonts/text.woff2": "font/woff2"} {
		code, _, h := r.call("GET", path, "")
		if code != 200 || h.Get("Content-Type") != kind || h.Get("Cache-Control") != "no-cache" || h.Get("ETag") == "" {
			t.Errorf("%s: %d %v", path, code, h)
		}
		if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self';") {
			t.Errorf("%s: policy %q", path, csp)
		}
		if code, _, _ := r.call("GET", path, "", "If-None-Match", h.Get("ETag")); code != 304 {
			t.Errorf("%s again: %d", path, code)
		}
	}
	for _, path := range []string{"/missing.js", "/../go.mod", "/js/..%2f..%2fmain.go", `/..\main.go`, "/js/%00.js"} {
		if code, _, _ := r.call("GET", path, ""); code != 404 {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestLiveUpdateAndQuit(t *testing.T) {
	t.Parallel()
	r := newRig(t, false)
	res, err := http.Get(r.http.URL + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(res.Body)
	next := func(want string) {
		t.Helper()
		for lines.Scan() {
			if l := lines.Text(); strings.HasPrefix(l, "data: ") && strings.Contains(l, want) {
				return
			}
		}
		t.Fatalf("stream ended without %s", want)
	}
	next(`"state":"idle"`)
	if n, _ := r.srv.Live(); n != 1 {
		t.Errorf("%d windows open", n)
	}
	r.want(202, "POST", "/api/update", `{"what":"laws"}`, `"state":"running"`)
	next(`"pct":50`)
	r.want(409, "POST", "/api/update", `{"what":"laws"}`, `already running`)
	r.want(200, "GET", "/api/job", "", `"detail":"laws"`)
	r.jobs.Stop()
	next(`"state":"error"`)
	res.Body.Close()
	for i := 0; ; i++ {
		if n, since := r.srv.Live(); n == 0 && !since.IsZero() {
			break
		}
		if i == 100 {
			t.Fatal("the closed window still counts")
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.want(200, "POST", "/api/shortcut", "{}", `"ok":true`)
	r.want(200, "POST", "/api/quit", "{}", `"ok":true`)
	select {
	case <-r.quit:
	case <-time.After(3 * time.Second):
		t.Error("did not quit")
	}
}

// With LAWBOT_TEST_DB set, every endpoint must answer from the full library.
func TestFullLibrary(t *testing.T) {
	path := os.Getenv("LAWBOT_TEST_DB")
	if path == "" {
		t.Skip("LAWBOT_TEST_DB is not set")
	}
	r := newRig(t, false)
	if err := r.law.Open(path); err != nil {
		t.Fatal(err)
	}
	for _, p := range reads {
		begin := time.Now()
		r.want(200, "GET", "/api/"+p, "")
		t.Logf("%-45s %v", p, time.Since(begin).Round(100*time.Microsecond))
	}
	r.want(200, "GET", "/api/resolve?doc=act:C-46&section=320.14(1)(a)", "", `"anchor":"s-320.14`)
	r.want(404, "GET", "/api/doc?id=act:Z-01", "")
}
