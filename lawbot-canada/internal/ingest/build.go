package ingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"lawbot/internal/store"

	_ "modernc.org/sqlite"
)

// job is one document still to be made.
type job struct {
	file srcFile
	id   string
	size int
	make func(data []byte) (*doc, error)
}

type progress struct {
	fn   func(string, float64, string)
	last time.Time
}

func (p *progress) at(step string, pct float64, detail string) {
	if p.fn == nil || time.Since(p.last) < 80*time.Millisecond && pct < 100 {
		return
	}
	p.last = time.Now()
	p.fn(step, pct, detail)
}

// Build reads everything and writes a new law database. The file appears at
// opt.Out only when it is complete.
func Build(ctx context.Context, src Source, opt Options) (*Report, error) {
	p := &progress{fn: opt.Progress}
	rep := &Report{Counts: map[string]int{}}
	p.at("Reading the list of laws", 0, "")
	cat, jobs, err := scan(ctx, src, opt.Content, rep, p)
	if err != nil {
		return nil, err
	}
	con := readContent(opt.Content)
	for id, f := range constitution {
		con.aka[id] = append(con.aka[id], f.names...)
	}

	tmp := opt.Out + ".tmp"
	if err := os.MkdirAll(filepath.Dir(opt.Out), 0o755); err != nil {
		return nil, err
	}
	os.Remove(tmp)
	w, err := newWriter(ctx, tmp)
	if err != nil {
		return nil, err
	}
	done := false
	defer func() {
		if !done {
			w.db.Close()
			os.Remove(tmp)
		}
	}()

	total := len(jobs) + len(opt.Bills) + len(opt.Prov)
	became := byChapter(opt.Bills)
	err = each(ctx, cat, con, jobs, func(i int, d *doc) error {
		if b, ok := became[d.citation]; ok && d.kind == "enacted" {
			d.parl, d.sess, d.bill = b.Parliament, b.Session, b.Number
		}
		p.at("Reading the laws", 6+78*float64(i)/float64(total), d.title)
		return w.write(d)
	})
	if err != nil {
		return nil, err
	}
	summaries := map[string]string{} // Parliament's own, by bill
	for _, d := range w.docs {
		if d.kind == "enacted" {
			summaries[billKey(d.parl, d.sess, d.bill)] = d.official
		}
	}
	for _, b := range opt.Bills {
		d := buildBill(b)
		d.adopt(summaries[billKey(d.parl, d.sess, d.bill)])
		d.summarize(cat, con.summaries[d.id])
		if err := w.write(d); err != nil {
			return nil, err
		}
	}
	for _, x := range opt.Prov {
		d := buildProv(x)
		d.summarize(cat, con.summaries[d.id])
		if err := w.write(d); err != nil {
			return nil, err
		}
	}
	p.at("Linking the laws", 86, "")
	for _, d := range w.docs {
		rep.Problems = append(rep.Problems, d.problems...)
	}
	if err := w.finish(cat, con, opt); err != nil {
		return nil, err
	}
	p.at("Building the search index", 90, "")
	if err := w.close(); err != nil {
		return nil, err
	}
	rep.Problems = append(rep.Problems, con.problems...)
	for _, d := range w.docs {
		rep.Counts[d.kind]++
		rep.Counts["terms"] += len(d.terms)
	}
	rep.Counts["sections"] = w.nextSection - 1
	rep.Counts["questions"] = len(con.questions)
	if err := ctx.Err(); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	done = true
	if err := os.Rename(tmp, opt.Out); err != nil {
		return nil, fmt.Errorf("put the new law database in place: %w", err)
	}
	p.at("Done", 100, "")
	return rep, nil
}

var enactedName = regexp.MustCompile(`^(\d{4})-c0*(\d+)[_ ]*(?i:E?)[_ ]*$`)

// scan is the quick first pass: it lists every file and learns the title,
// number and section labels of every law.
func scan(ctx context.Context, src Source, content fs.FS, rep *Report, p *progress) (*catalog, []job, error) {
	cat := newCatalog()
	acts, err := listXML(src, dirActs)
	if err != nil {
		return nil, nil, err
	}
	regs, err := listXML(src, dirRegs)
	if err != nil {
		return nil, nil, err
	}
	annual, err := listXML(src, dirAnnual)
	if err != nil {
		return nil, nil, err
	}
	topsFiles, err := listXML(src, dirTOPS)
	if err != nil {
		return nil, nil, err
	}
	if len(acts) == 0 {
		return nil, nil, errors.New("no Acts found: this does not look like the official law files")
	}
	acts = append(acts, constitutionFiles(content)...)
	err = src.Walk(fileLook, func(name string, open func() (io.ReadCloser, error)) error {
		b, err := srcFile{name: name, open: open}.read()
		if err != nil {
			return err
		}
		cat.look, err = readLookup(b)
		return err
	})
	if err != nil {
		return nil, nil, err
	}

	// Heads of the consolidated laws and the Table of Public Statutes.
	files := append(append(append([]srcFile{}, acts...), regs...), topsFiles...)
	heads := make([]*docHead, len(acts)+len(regs))
	entries := make([][]*topsEntry, len(topsFiles))
	bad := make([]string, len(files))
	err = parallel(ctx, len(files), func(i int) error {
		b, err := files[i].read()
		if err != nil {
			return err
		}
		switch {
		case i < len(acts):
			heads[i], err = readHead("act:"+files[i].base, "act", b)
		case i < len(heads):
			heads[i], err = readHead("reg:"+files[i].base, "reg", b)
		default:
			r := (&builder{cat: cat, d: &doc{}}).renderer()
			r.link = true
			entries[i-len(heads)], err = readTOPS(files[i].name, b, r)
		}
		if err != nil {
			bad[i] = files[i].name + ": " + err.Error()
		}
		if i%200 == 0 {
			p.at("Reading the list of laws", 5*float64(i)/float64(len(files)), "")
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	for _, s := range bad {
		if s != "" {
			rep.Problems = append(rep.Problems, s)
		}
	}
	cat.tops = &tops{byKey: map[string]*topsEntry{}}
	for _, l := range entries {
		for _, e := range l {
			if old := cat.tops.byKey[e.chapter]; old == nil || len(e.notes) > len(old.notes) {
				cat.tops.byKey[e.chapter] = e
			}
		}
	}
	var jobs []job
	for i, h := range heads {
		if h == nil {
			continue
		}
		if h.stub {
			rep.Problems = append(rep.Problems, h.id+": placeholder page, the official files do not hold this Act (left out)")
			continue
		}
		cat.add(h)
		cat.nickname(h)
		jobs = append(jobs, job{file: files[i], id: h.id, make: func(b []byte) (*doc, error) { return buildLaw(cat, h, b) }})
	}
	if cat.look != nil {
		for ch, list := range cat.look.regsOf {
			if h := cat.byID["act:"+ch]; h != nil {
				for _, rid := range list {
					cat.enabledBy[rid] = append(cat.enabledBy[rid], h.id)
				}
			}
		}
		for _, l := range cat.enabledBy {
			sort.Strings(l)
		}
	}
	for _, f := range annual {
		m := enactedName.FindStringSubmatch(f.base)
		if m == nil {
			rep.Problems = append(rep.Problems, f.name+": unexpected file name (left out)")
			continue
		}
		id := "enacted:" + m[1] + "-c" + m[2]
		if cat.annual[m[1]+"-"+m[2]] != "" {
			rep.Problems = append(rep.Problems, f.name+": a second file for "+id+" (left out)")
			continue
		}
		cat.annual[m[1]+"-"+m[2]] = id
		jobs = append(jobs, job{file: f, id: id, make: func(b []byte) (*doc, error) { return buildEnacted(cat, id, b) }})
	}
	return cat, jobs, nil
}

func workers() int { return min(max(runtime.NumCPU(), 2), 8) }

// parallel runs fn for 0..n-1 on a few workers.
func parallel(ctx context.Context, n int, fn func(int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers() {
		wg.Go(func() {
			for i := range next {
				if err := fn(i); err != nil {
					cancel(err)
				}
			}
		})
	}
loop:
	for i := range n {
		select {
		case next <- i:
		case <-ctx.Done():
			break loop
		}
	}
	close(next)
	wg.Wait()
	return context.Cause(ctx)
}

// each makes the documents in parallel and hands them over in order, so that
// two builds of the same files give the same database.
func each(ctx context.Context, cat *catalog, con *content, jobs []job, use func(int, *doc) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		d   *doc
		err error
	}
	type slot struct {
		j   job
		out chan result
	}
	queue := make(chan slot, 32) // also bounds how many finished documents wait
	work := make(chan slot)
	var wg sync.WaitGroup
	for range workers() {
		wg.Go(func() {
			for s := range work {
				b, err := s.j.file.read()
				if err != nil {
					s.out <- result{nil, err}
					continue
				}
				d, err := s.j.make(b)
				if err != nil {
					s.out <- result{nil, fmt.Errorf("%s: %w", s.j.file.name, err)}
					continue
				}
				d.summarize(cat, con.summaries[d.id])
				s.out <- result{d, nil}
			}
		})
	}
	wg.Go(func() {
		defer close(queue)
		defer close(work)
		for _, j := range jobs {
			s := slot{j, make(chan result, 1)}
			select {
			case queue <- s:
			case <-ctx.Done():
				return
			}
			select {
			case work <- s:
			case <-ctx.Done():
				return
			}
		}
	})
	defer wg.Wait()
	defer cancel()
	i := 0
	for s := range queue {
		var r result
		select {
		case r = <-s.out:
		case <-ctx.Done():
			return ctx.Err()
		}
		if r.err != nil {
			return r.err
		}
		if err := use(i, r.d); err != nil {
			return err
		}
		i++
	}
	return ctx.Err()
}

// ---- writing ----

type writer struct {
	ctx         context.Context
	db          *sql.DB
	conn        *sql.Conn
	insSection  *sql.Stmt
	insText     *sql.Stmt
	insTerm     *sql.Stmt
	docs        []*doc
	nextSection int
	labels      map[string]map[string]string // document -> section label -> flag
	later       []string                     // indexes, made after loading
}

func newWriter(ctx context.Context, file string) (*writer, error) {
	db, err := sql.Open("sqlite", file)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	w := &writer{ctx: ctx, db: db, conn: conn, nextSection: 1, labels: map[string]map[string]string{}}
	fail := func(err error) (*writer, error) { conn.Close(); db.Close(); return nil, err }
	run := func(q string) error {
		if _, err := conn.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%w in %s", err, clip(squash(q), 60))
		}
		return nil
	}
	for _, q := range []string{"PRAGMA page_size=8192", "PRAGMA journal_mode=OFF", "PRAGMA synchronous=OFF", "PRAGMA locking_mode=EXCLUSIVE", "PRAGMA cache_size=-65536", "PRAGMA temp_store=MEMORY"} {
		if err := run(q); err != nil {
			return fail(err)
		}
	}
	for _, q := range splitSQL(store.Schema) {
		if strings.HasPrefix(q, "CREATE INDEX") {
			w.later = append(w.later, q)
			continue
		}
		if err := run(q); err != nil {
			return fail(err)
		}
	}
	for _, q := range []string{
		"INSERT INTO sections_fts(sections_fts, rank) VALUES('hashsize', 33554432)",
		"BEGIN",
	} {
		if err := run(q); err != nil {
			return fail(err)
		}
	}
	for q, st := range map[string]**sql.Stmt{
		"INSERT INTO sections(id,doc,ord,kind,level,label,title,anchor,html,history,flag) VALUES(?,?,?,?,?,?,?,?,?,?,?)": &w.insSection,
		"INSERT INTO sections_fts(rowid,title,body) VALUES(?,?,?)":                                                       &w.insText,
		"INSERT INTO terms(term,doc,label,text) VALUES(?,?,?,?)":                                                         &w.insTerm,
	} {
		if *st, err = conn.PrepareContext(ctx, q); err != nil {
			return fail(err)
		}
	}
	return w, nil
}

// splitSQL cuts the schema into statements. Comments may hold semicolons.
func splitSQL(s string) []string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		b.WriteString(line + "\n")
	}
	var out []string
	for _, q := range strings.Split(b.String(), ";") {
		if q = strings.TrimSpace(q); q != "" {
			out = append(out, q)
		}
	}
	return out
}

func (w *writer) write(d *doc) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	w.docs = append(w.docs, d)
	rid := len(w.docs)
	labels := map[string]string{}
	for i := range d.rows {
		rw := &d.rows[i]
		if _, err := w.insSection.Exec(w.nextSection, rid, i, rw.kind, rw.level, rw.label, rw.title, rw.anchor, rw.html, rw.history, rw.flag); err != nil {
			return fmt.Errorf("store %s: %w", d.id, err)
		}
		title := strings.TrimSpace(rw.label + " " + rw.title)
		if title != "" || rw.plain != "" {
			if _, err := w.insText.Exec(w.nextSection, title, rw.plain); err != nil {
				return fmt.Errorf("index %s: %w", d.id, err)
			}
		}
		w.nextSection++
		if rw.label != "" {
			if _, ok := labels[rw.label]; !ok || rw.main {
				labels[rw.label] = rw.flag
			}
		}
	}
	for _, t := range d.terms {
		if _, err := w.insTerm.Exec(t.term, rid, t.label, t.text); err != nil {
			return err
		}
	}
	w.labels[d.id] = labels
	d.rows = nil // the text is stored; keep only what the linking step needs
	for i := range d.terms {
		d.terms[i] = term{}
	}
	return nil
}

func js(v any) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if e.Encode(v) != nil {
		return "null"
	}
	return strings.TrimSpace(b.String())
}

func nullZero(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

const insDoc = `INSERT INTO docs(rid,id,kind,title,long_title,sort_title,citation,status,status_note,jurisdiction,year,enacted_on,last_amended,current_to,
	bill_number,parliament,session,bill_origin,bill_type,sponsor,minister,words,section_count,official_summary,preview,source_url,extra)
	VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`

func (d *doc) values(rid int) []any {
	extra := "{}"
	if len(d.extra) > 0 {
		extra = js(d.extra)
	}
	return []any{rid, d.id, d.kind, d.title, d.long, d.sort, d.citation, d.status, d.note, first(d.jurisdiction, "ca"), nullZero(d.year), d.enacted, d.amended, d.current,
		d.bill, nullZero(d.parl), nullZero(d.sess), d.origin, d.billType, d.sponsor, d.minister, d.words, d.sections, d.official, d.preview, d.url, extra}
}

// titleIndex gives the three columns of docs_fts. The index keeps no copy of
// its text, so they must always be derivable from the docs row.
func titleIndex(title, long, citation, bill string, aka []string) (string, string, string) {
	return title, strings.TrimSpace(long + " " + strings.Join(aka, " ")), strings.TrimSpace(citation + " " + bill)
}

func (w *writer) exec(q string, args ...any) error {
	if _, err := w.conn.ExecContext(w.ctx, q, args...); err != nil {
		return fmt.Errorf("%w in %s", err, clip(squash(q), 60))
	}
	return nil
}

// finish writes everything that needs the whole collection.
func (w *writer) finish(cat *catalog, con *content, opt Options) error {
	rid := make(map[string]int, len(w.docs))
	byID := make(map[string]*doc, len(w.docs))
	bills := map[string]string{} // "44-1-C-288" -> bill id
	for i, d := range w.docs {
		if rid[d.id] != 0 {
			return fmt.Errorf("two documents share the id %s", d.id)
		}
		rid[d.id], byID[d.id] = i+1, d
		if d.kind == "bill" {
			bills[billKey(d.parl, d.sess, d.bill)] = d.id
		}
	}
	for i, d := range w.docs {
		var aka []string
		for _, a := range con.aka[d.id] {
			if k := normTitle(a); k != normTitle(d.title) && k != normTitle(d.long) {
				aka = append(aka, a)
			}
		}
		if len(aka) > 0 {
			if d.extra == nil {
				d.extra = map[string]any{}
			}
			d.extra["aka"] = aka
		}
		if err := w.exec(insDoc, d.values(i+1)...); err != nil {
			return fmt.Errorf("%s: %w", d.id, err)
		}
		t, l, c := titleIndex(d.title, d.long, d.citation, d.bill, aka)
		if err := w.exec("INSERT INTO docs_fts(rowid,title,long_title,citation) VALUES(?,?,?,?)", i+1, t, l, c); err != nil {
			return err
		}
		if err := w.exec("INSERT INTO summaries(doc,source,json) VALUES(?,?,?)", i+1, d.summary.Source, js(d.summary)); err != nil {
			return err
		}
		for j, n := range d.notes {
			if err := w.exec("INSERT INTO amendments(doc,ord,label,note) VALUES(?,?,?,?)", i+1, j, n.label, n.note); err != nil {
				return err
			}
		}
		for _, a := range d.recent {
			by := 0
			if y, n, ok := strings.Cut(a.link, "_"); ok {
				by = rid[cat.annual[y+"-"+strings.TrimLeft(n, "0")]]
			}
			if by == 0 {
				if l := chaptersIn(a.citation); len(l) > 0 {
					by = rid[cat.annual[l[0]]]
				}
			}
			if by == 0 {
				by = rid[cat.byInstrument(a.citation)]
			}
			if err := w.exec("INSERT INTO recent_amendments(doc,citation,date,by_doc) VALUES(?,?,?,?)", i+1, a.citation, a.date, nullZero(by)); err != nil {
				return err
			}
			if by != 0 && w.docs[by-1].kind == "enacted" {
				w.docs[by-1].amend(d.id, "")
			}
		}
		for _, ch := range d.by {
			if e := byID[cat.annual[ch]]; e != nil {
				e.amend(d.id, "")
			}
		}
	}
	rel := func(src, dst, typ, note string) error {
		a, b := rid[src], rid[dst]
		if a == 0 || b == 0 || a == b {
			return nil
		}
		return w.exec("INSERT OR IGNORE INTO relations(src,dst,type,note) VALUES(?,?,?,?)", a, b, typ, note)
	}
	for _, d := range w.docs {
		for _, id := range d.enabling {
			if err := rel(d.id, id, "made_under", ""); err != nil {
				return err
			}
		}
		for _, id := range d.enacts {
			if err := rel(d.id, id, "enacts", ""); err != nil {
				return err
			}
		}
		if d.kind == "enacted" {
			ids := make([]string, 0, len(d.amends))
			for id := range d.amends {
				if !contains(d.enacts, id) {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			for _, id := range ids {
				if err := rel(d.id, id, "amends", d.amends[id]); err != nil {
					return err
				}
			}
			if b := bills[billKey(d.parl, d.sess, d.bill)]; b != "" {
				if err := rel(b, d.id, "same_bill", ""); err != nil {
					return err
				}
			}
		}
	}
	core := map[string]string{}
	inTopic := map[string]map[string]bool{}
	for _, t := range con.topics {
		if rid[t.Doc] == 0 {
			continue
		}
		if err := w.exec("INSERT OR IGNORE INTO doc_topics(doc,topic,tier,grp,why) VALUES(?,?,?,?,?)", rid[t.Doc], t.topic, t.Tier, t.Group, t.Why); err != nil {
			return err
		}
		if inTopic[t.topic] == nil {
			inTopic[t.topic] = map[string]bool{}
		}
		inTopic[t.topic][t.Doc] = true
		if t.Tier == "core" && (core[t.Doc] == "" || topicRank(t.topic) < topicRank(core[t.Doc])) {
			core[t.Doc] = t.topic
		}
	}
	for _, q := range con.questions {
		if err := w.exec("INSERT OR REPLACE INTO questions(id,topic,ord,json) VALUES(?,?,?,?)", q.id, q.topic, q.order, string(q.raw)); err != nil {
			return err
		}
		if err := w.exec("INSERT INTO questions_fts(id,q,a,tags) VALUES(?,?,?,?)", q.id, q.q, strings.ReplaceAll(q.a, "**", ""), q.tags); err != nil {
			return err
		}
	}
	con.checkCites(byID, w.labels)
	for k, v := range con.keys {
		if err := w.exec("INSERT INTO content(key,json) VALUES(?,?)", k, string(v)); err != nil {
			return err
		}
	}
	st := newStats(w.docs, core, inTopic, con.questions, cat, rid)
	if err := w.exec("INSERT INTO content(key,json) VALUES('stats',?)", js(st)); err != nil {
		return err
	}
	newest, newestBill := "", ""
	if cat.look != nil {
		newest = cat.look.newest
	}
	for _, d := range w.docs {
		switch d.kind {
		case "act", "reg":
			newest = max(newest, d.current)
		case "bill":
			newestBill = max(newestBill, d.amended)
		}
	}
	for _, kv := range [][2]string{
		{"schema_version", store.SchemaVersion}, {"laws_current_to", newest}, {"bills_current_to", newestBill},
		{"built_at", time.Now().UTC().Format(time.RFC3339)}, {"source_commit", opt.SourceCommit},
	} {
		if err := w.exec("INSERT INTO meta(key,value) VALUES(?,?)", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func billKey(parl, sess int, number string) string {
	return fmt.Sprintf("%d-%d-%s", parl, sess, strings.ToUpper(strings.TrimSpace(number)))
}

func (d *doc) amend(id, note string) {
	if d.amends == nil {
		d.amends = map[string]string{}
	}
	if _, ok := d.amends[id]; !ok {
		d.amends[id] = note
	}
}

func topicRank(t string) int {
	for i, n := range store.TopicNames {
		if n == t {
			return i
		}
	}
	return 99
}

// close indexes, tidies and closes the file. It ends in an ordinary rollback
// journal, so that the app can open it read-only from any folder.
func (w *writer) close() error {
	for _, q := range append(append([]string{}, w.later...),
		"INSERT INTO sections_fts(sections_fts) VALUES('optimize')",
		"INSERT INTO docs_fts(docs_fts) VALUES('optimize')",
		"INSERT INTO questions_fts(questions_fts) VALUES('optimize')",
		"INSERT INTO sections_fts(sections_fts, rank) VALUES('hashsize', 1048576)",
		"COMMIT", "ANALYZE", "PRAGMA journal_mode=DELETE") {
		if err := w.exec(q); err != nil {
			return err
		}
	}
	w.insSection.Close()
	w.insText.Close()
	w.insTerm.Close()
	if err := w.conn.Close(); err != nil {
		return err
	}
	return w.db.Close()
}
