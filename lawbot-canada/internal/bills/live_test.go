package bills

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"lawbot/internal/ingest"
)

// shelf keeps every good answer on disk, so that running again downloads
// nothing twice. It ends the run if LEGISinfo refuses or asks to slow down.
type shelf struct {
	dir  string
	stop func(error)
	only []string // sessions whose bills are asked for one by one; none means all

	pace sync.Mutex
	next time.Time

	mu             sync.Mutex
	asked, reused  int
	received, wire int64
}

func (s *shelf) RoundTrip(r *http.Request) (*http.Response, error) {
	answer := func(code int, b []byte) *http.Response {
		return &http.Response{StatusCode: code, Proto: "HTTP/1.1", ProtoMajor: 1, Header: http.Header{"Content-Encoding": {"gzip"}}, Body: io.NopCloser(bytes.NewReader(b)), Request: r}
	}
	name := filepath.Join(s.dir, strings.NewReplacer("/", "_", "?", "_", "=", "_").Replace(strings.TrimPrefix(r.URL.RequestURI(), "/legisinfo/en/"))+".gz")
	if b, err := os.ReadFile(name); err == nil {
		s.mu.Lock()
		s.reused++
		s.mu.Unlock()
		return answer(200, b), nil
	}
	if part := strings.Split(r.URL.Path, "/"); len(s.only) > 0 && part[3] == "bill" && !slices.Contains(s.only, part[4]) {
		return answer(404, nil), nil // left out of this run, not asked for
	}
	s.pace.Lock() // only what really goes out has to wait its turn
	time.Sleep(time.Until(s.next))
	s.next = time.Now().Add(150 * time.Millisecond)
	s.pace.Unlock()
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.asked++
	s.mu.Unlock()
	if res.StatusCode == 403 || res.StatusCode == 429 {
		s.stop(fmt.Errorf("%s answered %s", r.URL, res.Status))
	}
	if res.StatusCode != 200 {
		s.log(r.URL.String() + " " + res.Status)
		return res, nil
	}
	b, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.wire += int64(len(b))
	s.mu.Unlock()
	if !strings.EqualFold(res.Header.Get("Content-Encoding"), "gzip") { // LEGISinfo does not compress
		var small bytes.Buffer
		zw := gzip.NewWriter(&small)
		zw.Write(b)
		zw.Close()
		b = small.Bytes()
	}
	if err := os.WriteFile(name+".part", b, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(name+".part", name); err != nil {
		return nil, err
	}
	s.log(r.URL.String() + " " + filepath.Base(name))
	return answer(200, b), nil
}

func (s *shelf) log(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(s.dir, "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintln(f, time.Now().UTC().Format(time.RFC3339), line)
		f.Close()
	}
}

// TestLive downloads from the real website. It runs only when LAWBOT_LIVE names
// a folder, where it keeps the answers and writes bills.json. LAWBOT_SESSIONS,
// such as "44-1 36-1", limits it to the bills of those sessions.
//
//	LAWBOT_LIVE=/some/folder go test -run TestLive -v -timeout 3h ./internal/bills/
func TestLive(t *testing.T) {
	dir := os.Getenv("LAWBOT_LIVE")
	if dir == "" {
		t.Skip("set LAWBOT_LIVE to a folder to download from the real website")
	}
	cache := filepath.Join(dir, "cache")
	if err := os.MkdirAll(cache, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	s := &shelf{dir: cache, stop: cancel, only: strings.Fields(os.Getenv("LAWBOT_SESSIONS"))}
	begin, last := time.Now(), time.Time{}
	r := newRun(&http.Client{Transport: s}, func(done, total int, detail string) {
		if time.Since(last) > 20*time.Second || done == total {
			last = time.Now()
			fmt.Printf("%6.0fs %d of %d %s\n", time.Since(begin).Seconds(), done, total, detail)
		}
	})
	r.web.gap = 0 // the shelf sees to it
	got, err := r.refresh(ctx, nil)
	fmt.Printf("%d bills, %d requests, %d from disk, %d bytes received, %s\n", len(got), s.asked, s.reused, s.wire, time.Since(begin).Round(time.Second))
	if cause := context.Cause(ctx); cause != nil {
		t.Error("stopped:", cause)
	}
	if err != nil {
		t.Error(err)
	}
	if len(got) > 0 {
		if err := Save(filepath.Join(dir, "bills.json"), got); err != nil {
			t.Error(err)
		}
	}
	per, total := map[string]map[string]int{}, map[string]int{}
	for _, b := range got {
		k := session{b.Parliament, b.Session}.String()
		if per[k] == nil {
			per[k] = map[string]int{}
		}
		per[k][b.Status]++
		total[k]++
	}
	for _, k := range knownSessions {
		fmt.Println(k, total[k.String()], per[k.String()])
	}
}

// TestLiveMerge adds the downloaded bills to the law database LAWBOT_MERGE names.
// Give it a copy.
func TestLiveMerge(t *testing.T) {
	db := os.Getenv("LAWBOT_MERGE")
	if db == "" {
		t.Skip("set LAWBOT_MERGE to a copy of a law database")
	}
	list, err := Load(filepath.Join(os.Getenv("LAWBOT_LIVE"), "bills.json"))
	if err != nil {
		t.Fatal(err)
	}
	begin := time.Now()
	if err := ingest.MergeBills(t.Context(), db, list, nil); err != nil {
		t.Fatal(err)
	}
	fmt.Println(len(list), "bills merged in", time.Since(begin).Round(time.Second))
}
