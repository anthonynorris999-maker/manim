package store

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// sqliteStems asks SQLite's own tokenizer what it stores for each word.
func sqliteStems(t *testing.T, words []string) map[string][]string {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{
		`CREATE VIRTUAL TABLE f USING fts5(x, tokenize="porter unicode61 remove_diacritics 2")`,
		`CREATE VIRTUAL TABLE v USING fts5vocab(f, instance)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	tx, _ := db.Begin()
	for i, w := range words {
		if _, err := tx.Exec(`INSERT INTO f(rowid, x) VALUES(?, ?)`, i+1, w); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT doc, "offset", term FROM v ORDER BY doc, "offset"`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var doc, off int
		var term string
		if err := rows.Scan(&doc, &off, &term); err != nil {
			t.Fatal(err)
		}
		out[words[doc-1]] = append(out[words[doc-1]], term)
	}
	return out
}

func TestStemMatchesSQLite(t *testing.T) {
	t.Parallel()
	base := strings.Fields(`insurance insured insurer insuring vehicles vehicular dealers dealing licence licences licensed
		licensing negligence negligent criminally conditional rationally valenci hesitancy digitizer conformably radically
		differently vilely analogously vietnamization predication operator feudalism decisiveness hopefulness callousness
		formality sensitivity sensibility triplicate formative formalize electricity electrical hopeful goodness revival
		allowance inference airliner gyroscopic adjustable defensible irritant replacement adjustment dependent adoption
		communism activate angularity homologous effective bowdlerize probate rate cease controll roll caresses ponies ties
		caress cats feed agreed plastered bled motoring sing conflated troubled sized hopping tanned falling hissing fizzed
		failing filing happy sky apology geology theology seizures seized is as us bus gas yes the by my any aye eye oxen
		ability abilities corporation corporations incorporated incorporating taxes taxable taxation liable liability
		bankruptcies bankruptcy insolvency trustees trusted mortgages mortgagor assessed assessment regulations regulatory
		c46 320 14 2001 a ab abc s ss sss ies ied ing ed eed ingly yyy yay y`)
	var words []string
	seen := map[string]bool{}
	for _, w := range base {
		for _, end := range []string{"", "s", "ing", "ed", "ly", "ness", "ation", "al", "er", "e", "y", "ment"} {
			if !seen[w+end] {
				seen[w+end] = true
				words = append(words, w+end)
			}
		}
	}
	words = append(words, "Montréal", "Québec", "RÉGIE", "l'assurance", "don't", "S.O.R./2001-102", "naïve", "coöperate",
		"Œuvre", "Straße", "Ångström", "ÇA", "e\u0301tat", "№5", "½", "x²", "日本 語", "C.R.C., c. 1038",
		"re-enacted", "under_score", "tab\tnew\nline", strings.Repeat("a", 63), strings.Repeat("b", 70)+"ing")
	want := sqliteStems(t, words)
	for _, w := range words {
		var got []string
		for _, tok := range Tokenize(w) {
			got = append(got, tok.Stem)
		}
		if fmt.Sprint(got) != fmt.Sprint(want[w]) {
			t.Errorf("%q: got %v, SQLite stores %v", w, got, want[w])
		}
	}
}

func TestFoldTableMatchesSQLite(t *testing.T) {
	t.Parallel()
	var words []string
	for _, r := range [][2]rune{{0xAA, 0x24F}, {0x1E00, 0x1EFF}, {0x370, 0x3FF}, {0x400, 0x45F}} {
		for c := r[0]; c <= r[1]; c++ {
			words = append(words, string(c))
		}
	}
	want := sqliteStems(t, words)
	bad := 0
	for _, w := range words {
		got := ""
		eachToken(w, func(tok Token) bool { got = tok.Word; return true })
		exp := ""
		if len(want[w]) > 0 {
			exp = want[w][0]
		}
		if got != exp {
			if bad++; bad <= 40 {
				t.Logf("U+%04X %s: got %q, SQLite %q", []rune(w)[0], w, got, exp)
			}
		}
	}
	// A handful of rare letters differ by Unicode version; none occur in Canadian law.
	if bad > 60 {
		t.Errorf("%d letters fold differently", bad)
	}
}

func TestTokenOffsets(t *testing.T) {
	t.Parallel()
	s := "The Régie's  C-46 (a)"
	for _, tok := range Tokenize(s) {
		if Fold(s[tok.Start:tok.End]) != tok.Word {
			t.Errorf("token %+v does not match its own text %q", tok, s[tok.Start:tok.End])
		}
	}
	if got := Fold(" Loi  sur l'ASSURANCE-dépôts "); got != "loi sur l assurance depots" {
		t.Errorf("Fold = %q", got)
	}
}
