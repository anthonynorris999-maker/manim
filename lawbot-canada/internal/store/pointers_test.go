package store

import (
	"context"
	"os"
	"strings"
	"testing"
)

func fullLibrary(t *testing.T) *Law {
	t.Helper()
	path := os.Getenv("LAWBOT_TEST_DB")
	if path == "" {
		t.Skip("LAWBOT_TEST_DB is not set")
	}
	l := NewLaw()
	if err := l.Open(path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

// The list is written by hand: catch the slips that would pass silently.
func TestPointerListIsWellFormed(t *testing.T) {
	seen := map[string]int{}
	for i, line := range strings.Split(pointerLines, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		left, right, ok := strings.Cut(line, " = ")
		if !ok || strings.TrimSpace(right) == "" || strings.Contains(right, "=") {
			t.Errorf("line %d is not \"phrases = sections\": %q", i+1, line)
			continue
		}
		for _, to := range strings.Fields(right) {
			if id, _, ok := strings.Cut(to, ":"); !ok || id == "" {
				t.Errorf("line %d: %q is not document:section", i+1, to)
			}
		}
		for _, phrase := range strings.Split(left, ",") {
			phrase = strings.TrimSpace(phrase)
			if strings.HasPrefix(phrase, "-") {
				continue
			}
			if at := seen[phrase]; at > 0 {
				t.Errorf("line %d: %q is on line %d too", i+1, phrase, at)
			}
			seen[phrase] = i + 1
			if words := foldWords(phrase); len(words) == 0 || len(words) == 1 && isSmall(words[0]) {
				t.Errorf("line %d: %q would match nearly everything or nothing", i+1, phrase)
			}
		}
	}
}

// Every section that everyday words point to is in the library and in force.
// In use a missing one is passed over without a word, so only this test tells.
func TestPointersPointSomewhere(t *testing.T) {
	l := fullLibrary(t)
	err := l.View(context.Background(), func(r *Reader) error {
		told := map[[2]string]bool{}
		for _, line := range pointerTo {
			for _, to := range line.to {
				if _, ok := r.idx.byID[to[0]]; !ok && strings.HasPrefix(to[0], "act:CONST-") {
					continue // libraries built before the constitution was added
				}
				if !told[to] && !r.has(to[0], to[1]) {
					told[to] = true
					t.Errorf("%s section %q is missing or repealed", to[0], to[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Which sections the everyday words of a query stand for, and above all when
// they stand for none: a word such as "patent" must not take over a longer
// query about something else.
func TestPointed(t *testing.T) {
	x := &lawIndex{}
	for _, c := range []struct{ q, want string }{
		{"theft over 5000", "act:C-46 334"},
		{"theft over $5,000", "act:C-46 334"},
		{"someone stole my wallet", "act:C-46 334"},
		{"my ex won't stop texting me", "act:C-46 264"},
		{"pot", "act:C-24.5 8"},
		{"maid", "act:C-46 241.2"},
		{"how long is a parental leave", "act:L-2 206.1"},
		{"can a debt collector call me at work", "act:B-1.01 627.37"},
		// The Canada Labour Code is the wrong answer in a province.
		{"minimum wage", "act:L-2 178"},
		{"minimum wage in ontario", ""},
		{"drug abuse", ""},
		{"patent agent", "act:C-33.7 26"},
		{"patent agent regulations fees", "act:C-33.7 26"},
		{"custody of documents", ""},
		{"maid service", ""},
		{"pot of gold", ""},
		{"strike a clause from the contract", ""},
		{"probate a will", ""},
		{"breach of probation", "act:C-46 733.1"},
		{"vehicle", ""},
		{"", ""},
	} {
		got := ""
		if to := x.parse(c.q).pointed(nil); len(to) > 0 {
			got = to[0][0] + " " + to[0][1]
		}
		if got != c.want {
			t.Errorf("%q points to %q, want %q", c.q, got, c.want)
		}
	}
}
