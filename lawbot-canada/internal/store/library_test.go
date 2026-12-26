package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"lawbot/internal/store"
	"lawbot/internal/testlaw"
)

func openTest(t *testing.T, extra int) (*store.Law, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lawbot.db")
	testlaw.Build(t, path, extra)
	l := store.NewLaw()
	if err := l.Open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l, path
}

func search(t *testing.T, l *store.Law, q string) *store.SearchResult {
	t.Helper()
	var out *store.SearchResult
	if err := l.View(context.Background(), func(r *store.Reader) (err error) {
		out, err = r.Search(store.SearchParams{Q: q})
		return err
	}); err != nil {
		t.Fatalf("search %q: %v", q, err)
	}
	return out
}

// Whatever is typed, search answers and never fails.
func TestAnythingCanBeTyped(t *testing.T) {
	t.Parallel()
	l, _ := openTest(t, 3)
	for _, q := range []string{"", " ", `"`, `""`, `"""`, "*", "(", ")", "NEAR", "NEAR(", "AND", "OR NOT", "-", ":", "title:x", "^", "a*b", `"open quote`,
		"🚗", "🚗 vehicle", "é", "\x00", "\xff\xfe", "'; DROP TABLE docs; --", "s.", "s. ()", "10(1)(a)(i)(A)", "%", "_", `\`, "+", "{title}", "C-", "-C", "SOR/", "§",
		strings.Repeat("vehicle ", 5000), strings.Repeat("x", 100000), strings.Repeat("(", 3000), strings.Repeat(`"a" `, 300), "l'assurance", "дом", "車", "\u202e"} {
		for _, h := range search(t, l, q).Items {
			if !utf8.ValidString(h.Snippet) || strings.Contains(strings.NewReplacer("<mark>", "", "</mark>", "").Replace(h.Snippet), "<") {
				t.Errorf("%.40q: unsafe snippet %q", q, h.Snippet)
			}
		}
		if err := l.View(context.Background(), func(r *store.Reader) error {
			r.Suggest(q, nil)
			if _, err := r.Ask(q, nil); err != nil {
				return err
			}
			if _, err := r.Docs(store.DocsParams{Q: q}); err != nil {
				return err
			}
			_, _, err := r.Terms(q, 1, 10)
			return err
		}); err != nil {
			t.Errorf("%.40q: %v", q, err)
		}
	}
}

func TestWhatPeopleType(t *testing.T) {
	t.Parallel()
	l, _ := openTest(t, 3)
	for _, c := range []struct{ q, doc, label string }{
		{"C-46", "act:C-46", "1"},
		{"criminal code 320.14", "act:C-46", "320.14"},
		{"320.14 criminal code", "act:C-46", "320.14"},
		{"Criminal Code, s. 347", "act:C-46", "347"},
		{"s. 10 motor vehicle safety act", "act:M-10.01", "10"},
		{"section 10(1) of the Motor Vehicle Safety Act", "act:M-10.01", "10"},
		{"MVSA 10", "act:M-10.01", "10"},
		{"drunk driving", "act:C-46", "320.14"},
		{"impaired", "act:C-46", "320.14"},
		{"odometers", "act:W-6", "27"},
		{"vehicel recall", "act:M-10.01", "10"},
		{"vehicle recall", "act:M-10.01", "10"},
		{"pipeda", "act:P-8.6", "1"},
		{"loan shark", "act:C-46", "347"},
	} {
		items := search(t, l, c.q).Items
		if len(items) == 0 {
			t.Errorf("%q: nothing found", c.q)
		} else if h := items[0]; h.Doc.ID != c.doc || h.Label != c.label {
			t.Errorf("%q: first is %s s. %s, want %s s. %s", c.q, h.Doc.ID, h.Label, c.doc, c.label)
		}
	}
	for _, c := range []struct{ q, doc string }{
		{"SOR/2001-102", "reg:SOR-2001-102"}, {"sor 2001 102", "reg:SOR-2001-102"}, {"Bill C-27", "bill:44-1-C-27"},
		{"motor vehicle safety", "act:M-10.01"}, {"2024, c. 10", "enacted:2024-c10"},
	} {
		titles := search(t, l, c.q).Titles
		if len(titles) == 0 || titles[0].ID != c.doc {
			t.Errorf("%q: titles %+v, want %s first", c.q, titles, c.doc)
		}
	}
	if s := search(t, l, "impaired").Items[0].Snippet; !strings.Contains(s, "<mark>impaired</mark>") || !strings.Contains(s, "&lt;or&gt;") {
		t.Errorf("snippet %q", s)
	}
}

func TestOpenRefusesOtherFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	l := store.NewLaw()
	if err := l.Open(filepath.Join(dir, "none.db")); !errors.Is(err, store.ErrNoLaw) {
		t.Errorf("missing file: %v", err)
	}
	junk := filepath.Join(dir, "junk.db")
	os.WriteFile(junk, []byte(strings.Repeat("not a database ", 1000)), 0o644)
	if err := l.Open(junk); err == nil {
		t.Error("junk was accepted")
	}
	if l.Ready() {
		t.Error("ready without a library")
	}
	if err := l.View(context.Background(), func(*store.Reader) error { return nil }); !errors.Is(err, store.ErrNoLaw) {
		t.Errorf("view: %v", err)
	}
}

// A new library goes in while people keep reading, and notes are untouched.
func TestReplaceUnderLoad(t *testing.T) {
	t.Parallel()
	l, path := openTest(t, 1)
	dir := filepath.Dir(path)
	mine, err := store.OpenMine(filepath.Join(dir, "mydata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer mine.Close()
	if err := mine.SetNote(store.Note{Target: "act:C-46", Title: "Criminal Code", Body: "keep me"}); err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	var reads atomic.Int64
	for i := range 8 {
		wg.Go(func() {
			for ctx.Err() == nil {
				err := l.View(context.Background(), func(r *store.Reader) error {
					q := []string{"vehicle", "harbour", "criminal code 320.14", "odometer"}[(i+int(reads.Load()))%4]
					if res, err := r.Search(store.SearchParams{Q: q}); err != nil || res.Total == 0 {
						t.Errorf("%s: %v", q, err)
					}
					_, err := r.Doc("act:C-46")
					return err
				})
				if err != nil {
					t.Error(err)
					return
				}
				reads.Add(1)
			}
		})
	}
	for n := range 4 {
		next := filepath.Join(dir, "next.db")
		testlaw.Build(t, next, 5+n)
		if err := l.Replace(next, path); err != nil {
			t.Fatal(err)
		}
		l.View(ctx, func(r *store.Reader) error {
			if got := r.Status().Counts["act"]; got != 4+5+n {
				t.Errorf("after swap %d: %d Acts", n, got)
			}
			return nil
		})
	}
	stop()
	wg.Wait()
	if reads.Load() == 0 {
		t.Error("nothing was read")
	}
	// A broken file must not replace a good one.
	bad := filepath.Join(dir, "bad.db")
	os.WriteFile(bad, []byte("rubbish"), 0o644)
	if err := l.Replace(bad, path); err == nil {
		t.Error("a broken library was accepted")
	}
	if search(t, l, "harbour").Total == 0 {
		t.Error("the good library is gone")
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*.old"))
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if u, err := mine.Layer("act:C-46"); err != nil || u.Note != "keep me" {
		t.Errorf("note after swaps: %+v, %v", u, err)
	}
}

func TestNotesSurvive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "mydata.db")
	m, err := store.OpenMine(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := m.AddFolder("My case", "#123456")
	if err != nil {
		t.Fatal(err)
	}
	e, err := m.SaveEntry(store.Entry{Type: "question", Topic: "automotive", Title: "Mine?", Body: "Yes"})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		m.File(f.ID, store.Saved{Target: "q:my-1", Title: "Mine?"}),
		m.SetStar(store.Saved{Target: "act:C-46", Title: "Criminal Code"}, true),
		m.SetNote(store.Note{Target: "q:my-1", Title: "Mine?", Body: "note <b>é 🚗"}),
		m.SetEdit("act:C-46", "summary.plain", []byte(`"my words"`)),
		m.SetSetting("look.theme", []byte(`"dark"`)),
		m.DailyCopy(),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if e.ID != 1 {
		t.Fatalf("entry id %d", e.ID)
	}
	saved, err := m.Backup()
	if err != nil {
		t.Fatal(err)
	}
	m.Close()

	check := func(m *store.Mine) {
		t.Helper()
		me, err := m.Me()
		if err != nil {
			t.Fatal(err)
		}
		if len(me.Folders) != 1 || me.Folders[0].N != 1 || len(me.Stars) != 1 || len(me.Notes) != 1 || len(me.Entries) != 1 || string(me.Settings["look.theme"]) != `"dark"` {
			t.Fatalf("lost something: %+v", me)
		}
		own, _ := m.OwnQuestions()
		if u, _ := m.Layer("q:" + own[0].ID); u.Note != "note <b>é 🚗" || len(u.Folders) != 1 {
			t.Fatalf("the note lost its question: %+v", u)
		}
	}
	m, err = store.OpenMine(path)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	check(m)

	// Restoring replaces what is there, after keeping a copy.
	m.SetStar(store.Saved{Target: "act:X"}, true)
	if err := m.Restore(saved); err != nil {
		t.Fatal(err)
	}
	check(m)
	if copies, _ := filepath.Glob(filepath.Join(dir, "backups", "before-restore-*")); len(copies) != 1 {
		t.Error("no copy was kept before restoring")
	}
	if err := m.Restore([]byte(`{"kind":"something else"}`)); err == nil {
		t.Error("a strange file was accepted")
	}
	check(m)

	other, err := store.OpenMine(filepath.Join(t.TempDir(), "mydata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := other.Adopt(path); err != nil {
		t.Fatal(err)
	}
	check(other)
}

func TestDamagedNotesDoNotStopTheApp(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mydata.db")
	os.WriteFile(path, []byte(strings.Repeat("garbage!", 2000)), 0o644)
	m, err := store.OpenMine(path)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.SetStar(store.Saved{Target: "act:C-46"}, true); err != nil {
		t.Fatal(err)
	}
	if me, _ := m.Me(); me.Notice == "" {
		t.Error("the person is not told")
	}
	if kept, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*")); len(kept) < 2 {
		t.Errorf("the damaged file was not kept: %v", kept)
	}
}

// With LAWBOT_TEST_DB set, ordinary requests must be quick on the full library.
func TestFullLibraryIsQuick(t *testing.T) {
	path := os.Getenv("LAWBOT_TEST_DB")
	if path == "" {
		t.Skip("LAWBOT_TEST_DB is not set")
	}
	l := store.NewLaw()
	if err := l.Open(path); err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, q := range []string{"vehicle", "insurance contract", "criminal code 320.14", "privacy", "bankruptcy trustee", "act", "tax", "drunk driving", "insurence"} {
		begin := time.Now()
		res := search(t, l, q)
		if d := time.Since(begin); d > 400*time.Millisecond || res.Total == 0 {
			t.Errorf("%q: %d results in %v", q, res.Total, d)
		}
	}
}
