package ingest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// The Constitution that ships with the app is read like any other Act.
func TestConstitution(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "law.db")
	if _, err := Build(context.Background(), tiny, Options{Out: out, Content: os.DirFS("../../content")}); err != nil {
		t.Fatal(err)
	}
	db := open(t, out)
	doc := func(id string) string { return "(SELECT rid FROM docs WHERE id='" + id + "')" }
	then, now := doc("act:CONST-1867"), doc("act:CONST-1982")
	expect(t, db, "1867-03-29 1867 30 & 31 Vict., c. 3 (U.K.) in_force", "SELECT enacted_on||' '||year||' '||citation||' '||status FROM docs WHERE id='act:CONST-1867'")
	expect(t, db, "1982-03-29 1982", "SELECT enacted_on||' '||year FROM docs WHERE id='act:CONST-1982'")
	expect(t, db, "2026-12-08", "SELECT value FROM meta WHERE key='laws_current_to'")
	// 1 to 147 with ten added sections; 1 to 61 with 16.1, 35.1, 37.1 and 54.1
	expect(t, db, "147", "SELECT count(DISTINCT cast(label AS int)) FROM sections WHERE kind='section' AND label<>'' AND doc="+then)
	expect(t, db, "61 65", "SELECT count(DISTINCT cast(label AS int))||' '||count(*) FROM sections WHERE kind='section' AND label<>'' AND doc="+now)
	expect(t, db, "<p>Everyone has the right to life, liberty and security of the person and the right not to be deprived thereof except in accordance with the principles of fundamental justice.</p>", "SELECT html FROM sections WHERE label='7' AND doc="+now)
	expect(t, db, "1", "SELECT count(*) FROM sections WHERE label='51' AND html LIKE '%during the 43rd Parliament%' AND doc="+then)
	// All 110 official notes are there.
	expect(t, db, "", "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i<110) SELECT group_concat(i) FROM n WHERE NOT EXISTS (SELECT 1 FROM sections WHERE doc IN ("+then+","+now+") AND history LIKE '%('||i||') %')")
	expect(t, db, "1", "SELECT count(*) FROM docs_fts WHERE docs_fts MATCH 'charter' AND rowid="+now)
}
