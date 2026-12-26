package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"lawbot/internal/store"

	_ "modernc.org/sqlite"
)

// adopt gives a bill that became law the summary Parliament printed on the Act.
func (d *doc) adopt(official string) {
	if official == "" {
		return
	}
	d.official = official
	d.summary = nil
}

// byChapter finds the bill behind each chapter of the annual statutes. The
// files of a few Acts name the wrong session, so Parliament's record of which
// bill became which chapter decides.
func byChapter(bills []Bill) map[string]Bill {
	out := map[string]Bill{}
	for _, b := range bills {
		if b.Chapter != "" {
			out[b.Chapter] = b
		}
	}
	return out
}

// correctActs gives each Act as passed the bill that Parliament's record names.
func correctActs(ctx context.Context, tx *sql.Tx, bills []Bill) error {
	became := byChapter(bills)
	rows, err := tx.QueryContext(ctx, "SELECT rid,title,long_title,citation,bill_number,coalesce(parliament,0),coalesce(session,0),extra FROM docs WHERE kind='enacted'")
	if err != nil {
		return err
	}
	type act struct {
		rid, parl, sess                      int
		title, long, citation, number, extra string
	}
	var wrong []act
	for rows.Next() {
		var a act
		if err := rows.Scan(&a.rid, &a.title, &a.long, &a.citation, &a.number, &a.parl, &a.sess, &a.extra); err != nil {
			rows.Close()
			return err
		}
		if b, ok := became[a.citation]; ok && (a.parl != b.Parliament || a.sess != b.Session || a.number != b.Number) {
			wrong = append(wrong, a)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, a := range wrong {
		b := became[a.citation]
		var x struct {
			Aka []string `json:"aka"`
		}
		json.Unmarshal([]byte(a.extra), &x)
		t, l, was := titleIndex(a.title, a.long, a.citation, a.number, x.Aka)
		_, _, now := titleIndex(a.title, a.long, a.citation, b.Number, x.Aka)
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{"UPDATE docs SET parliament=?, session=?, bill_number=? WHERE rid=?", []any{b.Parliament, b.Session, b.Number, a.rid}},
			{"DELETE FROM relations WHERE dst=? AND type='same_bill'", []any{a.rid}},
			{"INSERT INTO docs_fts(docs_fts,rowid,title,long_title,citation) VALUES('delete',?,?,?,?)", []any{a.rid, t, l, was}},
			{"INSERT INTO docs_fts(rowid,title,long_title,citation) VALUES(?,?,?,?)", []any{a.rid, t, l, now}},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
				return fmt.Errorf("correct %s: %w", a.citation, err)
			}
		}
	}
	return nil
}

// MergeBills adds bills to a finished law database, or refreshes them, and
// leaves everything else as it is. A bill already in the file that is not in
// the list stays. All of it happens in one transaction: if it fails or is
// cancelled, the file is unchanged.
func MergeBills(ctx context.Context, dbPath string, bills []Bill, progressFn func(step string, pct float64, detail string)) error {
	p := &progress{fn: progressFn}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var ver string
	if err := db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key='schema_version'").Scan(&ver); err != nil {
		return fmt.Errorf("read the law database: %w", err)
	}
	if ver != store.SchemaVersion {
		return fmt.Errorf("the law database has layout %s, this version needs %s", ver, store.SchemaVersion)
	}
	if _, err := db.ExecContext(ctx, "PRAGMA journal_mode=DELETE"); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := correctActs(ctx, tx, bills); err != nil {
		return err
	}
	type passed struct {
		rid      int
		official string
	}
	acts := map[string]passed{}
	rows, err := tx.QueryContext(ctx, "SELECT rid, parliament, session, bill_number, official_summary FROM docs WHERE kind='enacted' AND parliament IS NOT NULL")
	if err != nil {
		return err
	}
	for rows.Next() {
		var a passed
		var parl, sess int
		var num string
		if err := rows.Scan(&a.rid, &parl, &sess, &num, &a.official); err != nil {
			rows.Close()
			return err
		}
		acts[billKey(parl, sess, num)] = a
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var top int
	if err := tx.QueryRowContext(ctx, "SELECT coalesce(max(rid),0) FROM docs").Scan(&top); err != nil {
		return err
	}
	run := func(q string, args ...any) error {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("%w in %s", err, clip(squash(q), 60))
		}
		return nil
	}
	seen := map[string]bool{}
	for i, b := range bills {
		p.at("Adding bills", 90*float64(i)/float64(len(bills)), b.Number)
		d := buildBill(b)
		if seen[d.id] {
			continue
		}
		seen[d.id] = true
		act, isLaw := acts[billKey(d.parl, d.sess, d.bill)]
		d.adopt(act.official)
		d.summarizeBill(b)

		var rid int
		var title, long, citation, number, extra, kind string
		err := tx.QueryRowContext(ctx, "SELECT rid,title,long_title,citation,bill_number,extra,kind FROM docs WHERE id=?", d.id).Scan(&rid, &title, &long, &citation, &number, &extra, &kind)
		switch {
		case err == sql.ErrNoRows:
			top++
			rid = top
		case err != nil:
			return err
		case kind != "bill":
			return fmt.Errorf("%s is already used by another document", d.id)
		default:
			// Keep the short names, and a summary written by hand.
			var old struct {
				Aka []string `json:"aka"`
			}
			json.Unmarshal([]byte(extra), &old)
			if len(old.Aka) > 0 {
				d.extra["aka"] = old.Aka
			}
			var js string
			if tx.QueryRowContext(ctx, "SELECT json FROM summaries WHERE doc=? AND source='written'", rid).Scan(&js) == nil {
				var s store.Summary
				if json.Unmarshal([]byte(js), &s) == nil {
					d.summary = &s
					d.preview = d.makePreview()
				}
			}
			t, l, c := titleIndex(title, long, citation, number, old.Aka)
			if err := run("INSERT INTO docs_fts(docs_fts,rowid,title,long_title,citation) VALUES('delete',?,?,?,?)", rid, t, l, c); err != nil {
				return err
			}
			for _, q := range []string{"DELETE FROM summaries WHERE doc=?", "DELETE FROM relations WHERE src=? AND type='same_bill'", "DELETE FROM docs WHERE rid=?"} {
				if err := run(q, rid); err != nil {
					return err
				}
			}
		}
		if err := run(insDoc, d.values(rid)...); err != nil {
			return fmt.Errorf("%s: %w", d.id, err)
		}
		aka, _ := d.extra["aka"].([]string)
		t, l, c := titleIndex(d.title, d.long, d.citation, d.bill, aka)
		if err := run("INSERT INTO docs_fts(rowid,title,long_title,citation) VALUES(?,?,?,?)", rid, t, l, c); err != nil {
			return err
		}
		if err := run("INSERT INTO summaries(doc,source,json) VALUES(?,?,?)", rid, d.summary.Source, js(d.summary)); err != nil {
			return err
		}
		if isLaw {
			if err := run("INSERT OR IGNORE INTO relations(src,dst,type,note) VALUES(?,?,'same_bill','')", rid, act.rid); err != nil {
				return err
			}
		}
	}
	p.at("Counting", 92, "")
	if err := refreshBillStats(ctx, tx); err != nil {
		return err
	}
	if err := run("INSERT OR REPLACE INTO meta(key,value) SELECT 'bills_current_to', coalesce(max(last_amended),'') FROM docs WHERE kind='bill'"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "ANALYZE"); err != nil {
		return err
	}
	p.at("Done", 100, "")
	return db.Close()
}

func (d *doc) summarizeBill(b Bill) {
	if d.summary == nil && d.official == "" {
		d.summary = billSummary(b)
	}
	d.summarize(nil, nil)
}

func refreshBillStats(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.title,d.citation,d.status,d.long_title,d.status_note,coalesce(d.year,0),d.enacted_on,d.last_amended,d.preview,
		d.bill_number,coalesce(d.parliament,0),coalesce(d.session,0),d.bill_type,d.sponsor,coalesce(s.source,'') FROM docs d LEFT JOIN summaries s ON s.doc=d.rid WHERE d.kind='bill' ORDER BY d.rid`)
	if err != nil {
		return err
	}
	var cards []store.DocCard
	for rows.Next() {
		c := store.DocCard{DocRef: store.DocRef{Kind: "bill"}}
		if err := rows.Scan(&c.ID, &c.Title, &c.Citation, &c.Status, &c.LongTitle, &c.StatusNote, &c.Year, &c.EnactedOn, &c.LastAmended, &c.Preview,
			&c.BillNumber, &c.Parliament, &c.Session, &c.BillType, &c.Sponsor, &c.Summary); err != nil {
			rows.Close()
			return err
		}
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	all := map[string]json.RawMessage{}
	var old string
	if tx.QueryRowContext(ctx, "SELECT json FROM content WHERE key='stats'").Scan(&old) == nil {
		json.Unmarshal([]byte(old), &all)
	}
	st := &stats{Counts: map[string]map[string]int{}}
	json.Unmarshal(all["counts"], &st.Counts)
	st.setBills(cards)
	all["counts"] = json.RawMessage(js(st.Counts))
	all["billsLatest"] = json.RawMessage(js(st.BillsLatest))
	all["billsByStage"] = json.RawMessage(js(st.BillsByStage))
	_, err = tx.ExecContext(ctx, "INSERT OR REPLACE INTO content(key,json) VALUES('stats',?)", js(all))
	return err
}
