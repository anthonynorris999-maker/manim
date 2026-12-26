package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNoLaw is returned while there is no usable law database: on first run,
// or when the file on disk was made by a different version of the app.
var ErrNoLaw = errors.New("the law library has not been downloaded yet")

// ErrNotFound is returned when a document or section does not exist.
var ErrNotFound = errors.New("not found")

// Law is a handle on the law database that can be replaced while in use.
// Every read goes through View, which keeps the file open for its duration;
// Replace waits for running reads, swaps the file and opens the new one.
type Law struct {
	mu   sync.RWMutex
	cur  *lawDB
	path string
	why  error // why cur is nil
}

// lawDB is one opened database file with the maps the app keeps in memory.
type lawDB struct {
	db    *sql.DB
	idx   *lawIndex
	cache *resultCache
	dash  struct {
		sync.Mutex
		v *Dashboard
	}
}

// NewLaw returns a handle with no database behind it.
func NewLaw() *Law { return &Law{why: ErrNoLaw} }

// Open opens the database at path, closing any other one first.
func (l *Law) Open(path string) error {
	next, err := openLawDB(path)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closeLocked()
	l.path = path
	if err != nil {
		l.why = err
		return err
	}
	l.cur, l.why = next, nil
	return nil
}

// Close closes the database. Reads fail with ErrNoLaw afterwards.
func (l *Law) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closeLocked()
	l.why = ErrNoLaw
}

func (l *Law) closeLocked() {
	if l.cur != nil {
		l.cur.db.Close()
		l.cur = nil
	}
}

// Path is the file last opened.
func (l *Law) Path() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.path
}

// Ready reports whether a law database is open.
func (l *Law) Ready() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.cur != nil
}

// Why explains why the database is not open, or returns nil.
func (l *Law) Why() error {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.why
}

// View runs fn against the open database. The file cannot be swapped until fn
// returns, so fn must not keep the Reader and must not take long.
func (l *Law) View(ctx context.Context, fn func(*Reader) error) error {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.cur == nil {
		return ErrNoLaw
	}
	return fn(&Reader{lawDB: l.cur, ctx: ctx})
}

// Reader answers questions about the law. It is only valid inside View.
type Reader struct {
	*lawDB
	ctx context.Context
}

// Replace puts the finished database newFile in the place of dst and opens it.
// Readers are held only for the rename. If anything fails, the previous
// database is put back and stays in use.
func (l *Law) Replace(newFile, dst string) error {
	// Load the new file's maps before anyone has to wait.
	next, err := openLawDB(newFile)
	if err != nil {
		return fmt.Errorf("the new library cannot be used: %w", err)
	}
	idx := next.idx
	next.db.Close()

	l.mu.Lock()
	defer l.mu.Unlock()
	oldPath := l.path
	wasOpen := l.cur != nil
	l.closeLocked()

	old := dst + ".old"
	hadOld := false
	removeRetry(old)
	if _, err := os.Stat(dst); err == nil {
		if err := renameRetry(dst, old); err != nil {
			l.reopenLocked(oldPath, wasOpen)
			return fmt.Errorf("the current library file is in use by another program: %w", err)
		}
		hadOld = true
	}
	restore := func(cause error) error {
		if hadOld {
			removeRetry(dst)
			if err := renameRetry(old, dst); err != nil {
				cause = fmt.Errorf("%w (the previous library was kept as %s: %v)", cause, old, err)
			}
		}
		l.reopenLocked(oldPath, wasOpen)
		return cause
	}
	if err := renameRetry(newFile, dst); err != nil {
		return restore(fmt.Errorf("could not put the new library in place: %w", err))
	}
	db, err := openLawConns(dst)
	if err != nil {
		return restore(fmt.Errorf("the new library did not open: %w", err))
	}
	l.cur = &lawDB{db: db, idx: idx, cache: newResultCache()}
	l.path, l.why = dst, nil
	if hadOld {
		removeRetry(old)
	}
	return nil
}

func (l *Law) reopenLocked(path string, wasOpen bool) {
	if !wasOpen {
		return
	}
	next, err := openLawDB(path)
	if err != nil {
		l.why = err
		return
	}
	l.cur, l.path, l.why = next, path, nil
}

// On Windows a virus scanner or the search indexer may hold a new file for a
// moment, so file operations are tried for a few seconds.
const fileRetryFor = 8 * time.Second

func retryFile(limit time.Duration, f func() error) error {
	deadline := time.Now().Add(limit)
	for wait := 20 * time.Millisecond; ; wait = min(wait*2, 500*time.Millisecond) {
		err := f()
		if err == nil || runtime.GOOS != "windows" || errors.Is(err, os.ErrNotExist) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(wait)
	}
}

func renameRetry(from, to string) error {
	return retryFile(fileRetryFor, func() error { return os.Rename(from, to) })
}

func removeRetry(path string) {
	retryFile(fileRetryFor/4, func() error { return os.Remove(path) })
}

// FileURI turns a file path into the URI SQLite expects, on every platform and
// for any name: spaces, accents, "#", "%" and "?" included.
func FileURI(path string, params ...string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") { // C:/Users/...
		p = "/" + p
	}
	u := "file://" + (&url.URL{Path: p}).EscapedPath()
	if len(params) > 0 {
		u += "?" + strings.Join(params, "&")
	}
	return u
}

func openLawConns(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", FileURI(path, "mode=ro", "immutable=0",
		"_pragma=busy_timeout(5000)", "_pragma=query_only(1)", "_pragma=cache_size(-16000)", "_pragma=temp_store(2)"))
	if err != nil {
		return nil, err
	}
	n := min(max(runtime.NumCPU(), 3), 6)
	db.SetMaxOpenConns(n)
	db.SetMaxIdleConns(n)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func openLawDB(path string) (*lawDB, error) {
	st, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && st.Size() == 0 {
		return nil, ErrNoLaw
	} else if err != nil {
		return nil, err
	}
	db, err := openLawConns(path)
	if err != nil {
		return nil, err
	}
	idx, err := loadIndex(db)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &lawDB{db: db, idx: idx, cache: newResultCache()}, nil
}

// LawInfo holds the few facts needed to choose between two database files.
type LawInfo struct {
	SchemaVersion string
	LawsCurrentTo string
	BuiltAt       string
	SourceCommit  string
}

// Inspect opens a law database just long enough to read its version and dates.
func Inspect(path string) (LawInfo, error) {
	st, err := os.Stat(path)
	if err != nil || st.Size() == 0 {
		return LawInfo{}, ErrNoLaw
	}
	db, err := openLawConns(path)
	if err != nil {
		return LawInfo{}, err
	}
	defer db.Close()
	m, err := readMeta(db)
	if err != nil {
		return LawInfo{}, err
	}
	return LawInfo{m["schema_version"], m["laws_current_to"], m["built_at"], m["source_commit"]}, nil
}

func readMeta(db *sql.DB) (map[string]string, error) {
	rows, err := db.Query(`SELECT key, value FROM meta`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

// ---- in-memory index ----

// Placeholder Acts in the official data: numbers without a law behind them.
var stubDocs = map[string]bool{
	"act:Z-0.91": true, "act:Z-0.98": true, "act:Z-01": true, "act:Z-02": true, "act:Z-040": true, "act:Z-041": true,
}

// DocTopic says why a document belongs to one of the researched topics.
type DocTopic struct {
	Topic string `json:"topic"`
	Tier  string `json:"tier"`
	Group string `json:"group"`
	Why   string `json:"why"`
}

// doc is everything a list needs to know about a document.
type doc struct {
	rid    int64
	card   DocCard // as sent, minus what depends on the topic or the person
	sort   string
	letter string
	fold   string // title without case, accents or punctuation
	topics []DocTopic
	stems  []string // of the title
	core   bool     // core to any topic
	// sections counts rows as /api/sections pages them.
	sections int
}

func (d *doc) ref() DocRef { return d.card.DocRef }

type termEntry struct {
	id    int64
	term  string
	fold  string
	doc   int32
	label string
}

type lawIndex struct {
	meta     map[string]string
	docs     []doc
	byID     map[string]int32
	byRid    map[int64]int32
	order    []int32 // documents by sort title
	secDoc   []int32 // section id -> index in docs, -1 when hidden
	secKind  []byte
	secFlag  []byte
	secNorm  []float32       // how much a match counts for the length of the section, 1 = average
	became   map[int32]int32 // bill -> the Act as passed that it became
	nSec     int
	byCite   map[string][]int32 // folded citation or number -> documents
	byTitle  map[string][]int32 // folded title or common name -> documents
	maxTitle int                // longest key of byTitle, in words
	terms    []termEntry        // sorted by fold
	words    []string           // words of titles and defined terms, sorted, for completion

	questions []questionEntry
}

const (
	secHeading = iota
	secSection
	secSchedule
	secPreamble
	secRelated
	secOther
)

const (
	flagRepealed   = 1
	flagNotInForce = 2
	maxSectionID   = 50_000_000
	hiddenDoc      = int32(-1)
)

var secKinds = map[string]byte{"heading": secHeading, "section": secSection, "schedule": secSchedule,
	"preamble": secPreamble, "enacts": secPreamble, "related": secRelated, "note": secOther}

func loadIndex(db *sql.DB) (*lawIndex, error) {
	x := &lawIndex{byID: map[string]int32{}, byRid: map[int64]int32{}, byCite: map[string][]int32{}, byTitle: map[string][]int32{}}
	var err error
	if x.meta, err = readMeta(db); err != nil {
		return nil, err
	}
	if v := x.meta["schema_version"]; v != SchemaVersion {
		return nil, fmt.Errorf("%w: the library file was made for another version of LawBot", ErrNoLaw)
	}
	for _, f := range []func(*sql.DB) error{x.loadDocs, x.loadTopics, x.loadSummaries, x.loadSections, x.loadLengths, x.loadBecame, x.loadTerms, x.loadQuestions} {
		if err := f(db); err != nil {
			return nil, err
		}
	}
	if len(x.docs) == 0 {
		return nil, fmt.Errorf("%w: the library file is empty", ErrNoLaw)
	}
	x.finish()
	return x, nil
}

func (x *lawIndex) loadDocs(db *sql.DB) error {
	rows, err := db.Query(`SELECT rid, id, kind, title, long_title, sort_title, citation, status, status_note,
		coalesce(year,0), enacted_on, last_amended, words, section_count, preview, bill_number, coalesce(parliament,0),
		coalesce(session,0), bill_type, sponsor, CASE WHEN extra LIKE '%"aka"%' THEN extra ELSE '' END FROM docs`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d doc
		var extra string
		c := &d.card
		if err := rows.Scan(&d.rid, &c.ID, &c.Kind, &c.Title, &c.LongTitle, &d.sort, &c.Citation, &c.Status, &c.StatusNote,
			&c.Year, &c.EnactedOn, &c.LastAmended, &c.Words, &c.Sections, &c.Preview, &c.BillNumber, &c.Parliament,
			&c.Session, &c.BillType, &c.Sponsor, &extra); err != nil {
			return err
		}
		if stubDocs[c.ID] {
			continue
		}
		if extra != "" {
			var e struct {
				Aka []string `json:"aka"`
			}
			if json.Unmarshal([]byte(extra), &e) == nil {
				c.Aka = e.Aka
			}
		}
		if c.LongTitle == c.Title {
			c.LongTitle = ""
		}
		if d.sort == "" {
			d.sort = Fold(c.Title)
		}
		d.letter = letterOf(d.sort)
		x.byID[c.ID] = int32(len(x.docs))
		x.byRid[d.rid] = int32(len(x.docs))
		x.docs = append(x.docs, d)
	}
	return rows.Err()
}

// letterOf files a title under A to Z, or "#" for anything else.
func letterOf(sortTitle string) string {
	for _, r := range sortTitle {
		if r = foldRune(r); 'a' <= r && r <= 'z' {
			return string(r - 'a' + 'A')
		}
		break
	}
	return "#"
}

func (x *lawIndex) loadTopics(db *sql.DB) error {
	rows, err := db.Query(`SELECT doc, topic, tier, grp, why FROM doc_topics ORDER BY topic, doc`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rid int64
		var t DocTopic
		if err := rows.Scan(&rid, &t.Topic, &t.Tier, &t.Group, &t.Why); err != nil {
			return err
		}
		if i, ok := x.byRid[rid]; ok {
			d := &x.docs[i]
			d.topics = append(d.topics, t)
			d.card.Topics = append(d.card.Topics, t.Topic)
			d.core = d.core || t.Tier == "core"
		}
	}
	return rows.Err()
}

func (x *lawIndex) loadSummaries(db *sql.DB) error {
	rows, err := db.Query(`SELECT doc, source FROM summaries`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var rid int64
		var source string
		if err := rows.Scan(&rid, &source); err != nil {
			return err
		}
		if i, ok := x.byRid[rid]; ok {
			x.docs[i].card.Summary = source
		}
	}
	return rows.Err()
}

func (x *lawIndex) loadSections(db *sql.DB) error {
	var maxID sql.NullInt64
	if err := db.QueryRow(`SELECT max(id) FROM sections`).Scan(&maxID); err != nil {
		return err
	}
	if maxID.Int64 < 0 || maxID.Int64 > maxSectionID {
		return fmt.Errorf("the library file has unexpected section numbers (%d)", maxID.Int64)
	}
	n := int(maxID.Int64) + 1
	x.secDoc, x.secKind, x.secFlag = make([]int32, n), make([]byte, n), make([]byte, n)
	for i := range x.secDoc {
		x.secDoc[i] = hiddenDoc
	}
	rows, err := db.Query(`SELECT id, doc, kind, flag FROM sections INDEXED BY sections_doc`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var kind, flag sql.RawBytes
	lastRid, lastIdx := int64(-1), hiddenDoc
	for rows.Next() {
		var id, rid int64
		if err := rows.Scan(&id, &rid, &kind, &flag); err != nil {
			return err
		}
		if rid != lastRid {
			lastRid, lastIdx = rid, hiddenDoc
			if i, ok := x.byRid[rid]; ok {
				lastIdx = i
			}
		}
		if id < 0 || int(id) >= n || lastIdx == hiddenDoc {
			continue
		}
		x.nSec++
		x.docs[lastIdx].sections++
		x.secDoc[id] = lastIdx
		x.secKind[id] = secOther
		if k, ok := secKinds[string(kind)]; ok {
			x.secKind[id] = k
		}
		switch string(flag) {
		case "repealed":
			x.secFlag[id] = flagRepealed
		case "not_in_force":
			x.secFlag[id] = flagNotInForce
		}
	}
	return rows.Err()
}

// loadLengths reads how many words each section has from the full text index.
// It only sharpens the order of results, so a file without it still opens.
func (x *lawIndex) loadLengths(db *sql.DB) error {
	x.secNorm = make([]float32, len(x.secDoc))
	for i := range x.secNorm {
		x.secNorm[i] = 1
	}
	rows, err := db.Query(`SELECT id, sz FROM sections_fts_docsize`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	total, n := 0.0, 0
	var sz sql.RawBytes
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id, &sz); err != nil {
			return err
		}
		if id < 0 || id >= int64(len(x.secNorm)) {
			continue
		}
		// One SQLite varint per column.
		words, v := 0, 0
		for _, b := range sz {
			v = v<<7 | int(b&0x7f)
			if b < 0x80 {
				words, v = words+v, 0
			}
		}
		x.secNorm[id] = float32(words)
		total, n = total+float64(words), n+1
	}
	if n == 0 || total == 0 {
		return rows.Err()
	}
	// The usual bm25 length correction, for a word that occurs twice.
	avg := total / float64(n)
	for i, w := range x.secNorm {
		x.secNorm[i] = float32(2 * 2.2 / (2 + 1.2*(0.25+0.75*float64(w)/avg)) / 1.375)
	}
	return rows.Err()
}

func (x *lawIndex) loadBecame(db *sql.DB) error {
	rows, err := db.Query(`SELECT src, dst FROM relations WHERE type = 'same_bill'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	x.became = map[int32]int32{}
	for rows.Next() {
		var src, dst int64
		if err := rows.Scan(&src, &dst); err != nil {
			return err
		}
		a, okA := x.byRid[src]
		b, okB := x.byRid[dst]
		if okA && okB {
			x.became[a] = b
		}
	}
	return rows.Err()
}

func (x *lawIndex) loadTerms(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, term, doc, label FROM terms INDEXED BY terms_term`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t termEntry
		var rid int64
		if err := rows.Scan(&t.id, &t.term, &rid, &t.label); err != nil {
			return err
		}
		if i, ok := x.byRid[rid]; ok {
			t.doc = i
			if t.fold = Fold(t.term); t.fold != "" {
				x.terms = append(x.terms, t)
			}
		}
	}
	return rows.Err()
}

// finish builds the lookup maps that need all documents and terms.
func (x *lawIndex) finish() {
	sort.SliceStable(x.terms, func(a, b int) bool {
		ta, tb := &x.terms[a], &x.terms[b]
		if ta.fold != tb.fold {
			return ta.fold < tb.fold
		}
		return docRank(&x.docs[ta.doc]) < docRank(&x.docs[tb.doc])
	})
	words := map[string]bool{}
	addWords := func(s string) {
		eachToken(s, func(t Token) bool {
			if len(t.Word) > 2 {
				words[t.Word] = true
			}
			return true
		})
	}
	addTitle := func(key string, i int32) {
		if key == "" {
			return
		}
		for _, j := range x.byTitle[key] {
			if j == i {
				return
			}
		}
		x.byTitle[key] = append(x.byTitle[key], i)
		x.maxTitle = max(x.maxTitle, strings.Count(key, " ")+1)
	}
	for i := range x.docs {
		d := &x.docs[i]
		x.order = append(x.order, int32(i))
		for _, t := range Tokenize(d.card.Title) {
			d.stems = append(d.stems, t.Stem)
		}
		addWords(d.card.Title)
		full := Fold(d.card.Title)
		d.fold = full
		addTitle(full, int32(i))
		if s, ok := strings.CutSuffix(full, " act"); ok && d.card.Kind == KindAct && strings.Contains(s, " ") {
			addTitle(s, int32(i)) // people write "motor vehicle safety" for the Motor Vehicle Safety Act
		}
		for _, a := range d.card.Aka {
			addTitle(Fold(a), int32(i))
			addWords(a)
		}
		for _, key := range citeKeys(d) {
			x.byCite[key] = append(x.byCite[key], int32(i))
		}
	}
	for _, m := range []map[string][]int32{x.byCite, x.byTitle} {
		for _, list := range m {
			sort.SliceStable(list, func(a, b int) bool { return docRank(&x.docs[list[a]]) < docRank(&x.docs[list[b]]) })
		}
	}
	sort.SliceStable(x.order, func(a, b int) bool {
		da, db := &x.docs[x.order[a]], &x.docs[x.order[b]]
		if da.sort != db.sort {
			return da.sort < db.sort
		}
		return docRank(da) < docRank(db)
	})
	for i := range x.terms {
		addWords(x.terms[i].fold)
	}
	x.words = make([]string, 0, len(words))
	for w := range words {
		x.words = append(x.words, w)
	}
	sort.Strings(x.words)
}

// docRank orders documents that match equally well: law in force first, Acts
// before regulations before Acts as passed before bills, newer before older.
func docRank(d *doc) int {
	r := 0
	switch d.card.Kind {
	case KindReg:
		r = 1
	case KindProv:
		r = 2
	case KindEnacted:
		r = 3
	case KindBill:
		r = 4
	}
	if d.card.Status == "repealed" {
		r += 5
	}
	r *= 1000
	if d.core {
		r -= 500
	}
	return r*1000 - (d.card.Parliament*10+d.card.Session)*300 - max(0, d.card.Year-1800)
}

// wordsWithPrefix returns known words that start with p, in order.
func (x *lawIndex) wordsWithPrefix(p string, limit int) []string {
	i := sort.SearchStrings(x.words, p)
	j := i
	for j < len(x.words) && j-i < limit && strings.HasPrefix(x.words[j], p) {
		j++
	}
	return x.words[i:j]
}
