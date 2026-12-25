package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// Mine is the personal database: stars, notes, folders, edits, own entries,
// settings and history. It is a separate file that no update ever touches.
type Mine struct {
	db   *sql.DB
	path string
	// Notice is set when something had to be repaired and the person should know.
	Notice string
}

// Each entry moves the file up one version. Entries are only ever added.
var migrations = []string{`
CREATE TABLE stars(target TEXT PRIMARY KEY, title TEXT NOT NULL, sub TEXT NOT NULL, at TEXT NOT NULL) WITHOUT ROWID;
CREATE TABLE notes(target TEXT PRIMARY KEY, title TEXT NOT NULL, sub TEXT NOT NULL, body TEXT NOT NULL, updated TEXT NOT NULL) WITHOUT ROWID;
CREATE TABLE folders(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, color TEXT NOT NULL, created TEXT NOT NULL);
CREATE TABLE filed(folder INTEGER NOT NULL REFERENCES folders(id) ON DELETE CASCADE, target TEXT NOT NULL,
  title TEXT NOT NULL, sub TEXT NOT NULL, at TEXT NOT NULL, PRIMARY KEY(folder, target)) WITHOUT ROWID;
CREATE INDEX filed_target ON filed(target);
CREATE TABLE edits(target TEXT NOT NULL, field TEXT NOT NULL, value TEXT NOT NULL, updated TEXT NOT NULL, PRIMARY KEY(target, field)) WITHOUT ROWID;
CREATE TABLE entries(id INTEGER PRIMARY KEY AUTOINCREMENT, type TEXT NOT NULL, topic TEXT NOT NULL, title TEXT NOT NULL,
  body TEXT NOT NULL, link TEXT NOT NULL, created TEXT NOT NULL, updated TEXT NOT NULL);
CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT NOT NULL) WITHOUT ROWID;
CREATE TABLE seen(target TEXT PRIMARY KEY, title TEXT NOT NULL, sub TEXT NOT NULL, at TEXT NOT NULL) WITHOUT ROWID;
CREATE INDEX seen_at ON seen(at);
`}

const (
	keepSeen    = 100
	keepBackups = 10
	backupDir   = "backups"
)

// ErrBadInput marks a request that cannot be carried out as written. Its
// message is meant for the person.
type ErrBadInput string

func (e ErrBadInput) Error() string { return string(e) }

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// OpenMine opens the personal database, creating it on first use. A damaged
// file is set aside, never deleted, and the newest daily copy takes its place.
func OpenMine(path string) (*Mine, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	m, err := openMine(path)
	if err == nil {
		return m, nil
	}
	if !isDamaged(err) {
		return nil, err
	}
	aside := strings.TrimSuffix(path, ".db") + "-damaged-" + time.Now().Format("20060102-150405") + ".db"
	for _, ext := range []string{"", "-wal", "-shm"} {
		if e := renameRetry(path+ext, aside+ext); e != nil && ext == "" {
			return nil, fmt.Errorf("your personal file is damaged and could not be set aside: %w", e)
		}
	}
	notice := "Your personal file was damaged. It was kept as " + filepath.Base(aside) + "."
	backups := listBackups(filepath.Dir(path))
	for i := len(backups) - 1; i >= 0; i-- {
		if copyFile(backups[i], path) != nil {
			continue
		}
		if m, err = openMine(path); err == nil {
			day := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(backups[i]), "mydata-"), ".db")
			m.Notice = notice + " Your notes and folders were restored from the copy made on " + day + "."
			return m, nil
		}
		for _, ext := range []string{"", "-wal", "-shm"} {
			os.Remove(path + ext)
		}
	}
	if m, err = openMine(path); err != nil {
		return nil, err
	}
	m.Notice = notice + " A new, empty one was started because there was no copy to restore."
	return m, nil
}

func isDamaged(err error) bool {
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() & 0xff {
		case 11, 26: // SQLITE_CORRUPT, SQLITE_NOTADB
			return true
		}
	}
	return errors.Is(err, errDamaged)
}

var errDamaged = errors.New("the personal file is damaged")

func openMine(path string) (*Mine, error) {
	db, err := sql.Open("sqlite", FileURI(path, "_pragma=busy_timeout(8000)", "_pragma=foreign_keys(1)",
		"_pragma=synchronous(FULL)", "_txlock=immediate"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer, no surprises; every query here is tiny
	m := &Mine{db: db, path: path}
	if err := m.prepare(); err != nil {
		db.Close()
		return nil, err
	}
	return m, nil
}

func (m *Mine) prepare() error {
	var check string
	if err := m.db.QueryRow(`PRAGMA quick_check(1)`).Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return fmt.Errorf("%w: %s", errDamaged, check)
	}
	var mode string
	if err := m.db.QueryRow(`PRAGMA journal_mode=WAL`).Scan(&mode); err != nil {
		return err // some network drives refuse WAL but then report another mode, not an error
	}
	var v int
	if err := m.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	for ; v < len(migrations); v++ {
		if err := m.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec(migrations[v]); err != nil {
				return err
			}
			_, err := tx.Exec(`PRAGMA user_version = ` + strconv.Itoa(v+1))
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mine) tx(f func(*sql.Tx) error) error {
	tx, err := m.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Close flushes and closes the file.
func (m *Mine) Close() error {
	m.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return m.db.Close()
}

// Path is the file's location.
func (m *Mine) Path() string { return m.path }

// ---- daily copies ----

func listBackups(dir string) []string {
	list, _ := filepath.Glob(filepath.Join(dir, backupDir, "mydata-????-??-??.db"))
	sort.Strings(list)
	return list
}

// Empty reports whether the person has saved nothing yet.
func (m *Mine) Empty() bool {
	var n int
	err := m.db.QueryRow(`SELECT (SELECT count(*) FROM stars) + (SELECT count(*) FROM notes) + (SELECT count(*) FROM folders)
		+ (SELECT count(*) FROM edits) + (SELECT count(*) FROM entries)`).Scan(&n)
	return err == nil && n == 0
}

// DailyCopy keeps one copy of the file per day, for the last ten days of use.
func (m *Mine) DailyCopy() error {
	dir := filepath.Join(filepath.Dir(m.path), backupDir)
	to := filepath.Join(dir, "mydata-"+time.Now().Format("2006-01-02")+".db")
	if _, err := os.Stat(to); err == nil || m.Empty() {
		return nil
	}
	if err := m.copyTo(to); err != nil {
		return err
	}
	if list := listBackups(filepath.Dir(m.path)); len(list) > keepBackups {
		for _, old := range list[:len(list)-keepBackups] {
			os.Remove(old)
		}
	}
	return nil
}

func (m *Mine) copyTo(to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	tmp := to + ".tmp"
	os.Remove(tmp)
	if _, err := m.db.Exec(`VACUUM INTO ?`, tmp); err != nil {
		return err
	}
	return renameRetry(tmp, to)
}

func copyFile(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, b, 0o644)
}

// Adopt copies the personal file of another LawBot folder into an empty one,
// so that unpacking a new version somewhere else does not hide the notes.
func (m *Mine) Adopt(from string) error {
	if !m.Empty() {
		return nil
	}
	other, err := openMine(from)
	if err != nil {
		return err
	}
	defer other.Close()
	if other.Empty() {
		return nil
	}
	b, err := other.Backup()
	if err != nil {
		return err
	}
	return m.Restore(b)
}

// ---- shapes ----

// Saved is a starred, filed or recently seen item.
type Saved struct {
	Target string `json:"target"`
	Title  string `json:"title"`
	Sub    string `json:"sub"`
	At     string `json:"at"`
}

// Note is the person's note on a target.
type Note struct {
	Target  string `json:"target"`
	Title   string `json:"title"`
	Sub     string `json:"sub"`
	Body    string `json:"body"`
	Updated string `json:"updated"`
}

// Folder groups filed items.
type Folder struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	N     int    `json:"n"`
}

// FolderPage is a folder with its items.
type FolderPage struct {
	Folder
	Items []Saved `json:"items"`
}

// Entry is something the person wrote: a question with its answer, a note or a law.
type Entry struct {
	ID      int64  `json:"id"`
	Type    string `json:"type"`
	Topic   string `json:"topic"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	Link    string `json:"link"`
	Created string `json:"created"`
	Updated string `json:"updated"`
}

// UserLayer is everything personal about one target.
type UserLayer struct {
	Starred bool                       `json:"starred"`
	Note    string                     `json:"note"`
	Edits   map[string]json.RawMessage `json:"edits"`
	Folders []int64                    `json:"folders"`
}

func newLayer() *UserLayer {
	return &UserLayer{Edits: map[string]json.RawMessage{}, Folders: []int64{}}
}

// Me is what /api/me returns.
type Me struct {
	Folders  []Folder                   `json:"folders"`
	Filed    map[string][]int64         `json:"filed"`
	Stars    []Saved                    `json:"stars"`
	Notes    []Note                     `json:"notes"`
	Recent   []Saved                    `json:"recent"`
	Entries  []Entry                    `json:"entries"`
	Settings map[string]json.RawMessage `json:"settings"`
	Notice   string                     `json:"notice,omitempty"`
}

// ---- reads ----

func each(db interface {
	Query(string, ...any) (*sql.Rows, error)
}, q string, args []any, f func(*sql.Rows) error) error {
	rows, err := db.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := f(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (m *Mine) saved(q string, args ...any) ([]Saved, error) {
	out := []Saved{}
	err := each(m.db, q, args, func(rows *sql.Rows) error {
		var s Saved
		if err := rows.Scan(&s.Target, &s.Title, &s.Sub, &s.At); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	})
	return out, err
}

// Me returns the whole personal overview.
func (m *Mine) Me() (*Me, error) {
	out := &Me{Filed: map[string][]int64{}, Notes: []Note{}, Settings: map[string]json.RawMessage{}, Notice: m.Notice}
	var err error
	if out.Folders, err = m.Folders(); err != nil {
		return nil, err
	}
	if err = each(m.db, `SELECT target, folder FROM filed ORDER BY target, folder`, nil, func(rows *sql.Rows) error {
		var t string
		var f int64
		if err := rows.Scan(&t, &f); err != nil {
			return err
		}
		out.Filed[t] = append(out.Filed[t], f)
		return nil
	}); err != nil {
		return nil, err
	}
	if out.Stars, err = m.saved(`SELECT target, title, sub, at FROM stars ORDER BY at DESC, target`); err != nil {
		return nil, err
	}
	if err = each(m.db, `SELECT target, title, sub, body, updated FROM notes ORDER BY updated DESC, target`, nil, func(rows *sql.Rows) error {
		var n Note
		if err := rows.Scan(&n.Target, &n.Title, &n.Sub, &n.Body, &n.Updated); err != nil {
			return err
		}
		out.Notes = append(out.Notes, n)
		return nil
	}); err != nil {
		return nil, err
	}
	if out.Recent, err = m.saved(`SELECT target, title, sub, at FROM seen ORDER BY at DESC, target LIMIT 40`); err != nil {
		return nil, err
	}
	if out.Entries, err = m.Entries(); err != nil {
		return nil, err
	}
	err = each(m.db, `SELECT key, value FROM settings`, nil, func(rows *sql.Rows) error {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		if json.Valid([]byte(v)) {
			out.Settings[k] = json.RawMessage(v)
		}
		return nil
	})
	return out, err
}

// Folders lists the folders with the number of items in each.
func (m *Mine) Folders() ([]Folder, error) {
	out := []Folder{}
	err := each(m.db, `SELECT id, name, color, (SELECT count(*) FROM filed WHERE folder = folders.id) FROM folders ORDER BY name COLLATE NOCASE, id`,
		nil, func(rows *sql.Rows) error {
			var f Folder
			if err := rows.Scan(&f.ID, &f.Name, &f.Color, &f.N); err != nil {
				return err
			}
			out = append(out, f)
			return nil
		})
	return out, err
}

// Folder returns one folder with its items, newest first.
func (m *Mine) Folder(id int64) (*FolderPage, error) {
	p := &FolderPage{}
	err := m.db.QueryRow(`SELECT id, name, color FROM folders WHERE id = ?`, id).Scan(&p.ID, &p.Name, &p.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.Items, err = m.saved(`SELECT target, title, sub, at FROM filed WHERE folder = ? ORDER BY at DESC, target`, id)
	p.N = len(p.Items)
	return p, err
}

// Entries lists the person's own entries, newest first.
func (m *Mine) Entries() ([]Entry, error) {
	out := []Entry{}
	err := each(m.db, `SELECT id, type, topic, title, body, link, created, updated FROM entries ORDER BY updated DESC, id DESC`, nil,
		func(rows *sql.Rows) error {
			var e Entry
			if err := rows.Scan(&e.ID, &e.Type, &e.Topic, &e.Title, &e.Body, &e.Link, &e.Created, &e.Updated); err != nil {
				return err
			}
			out = append(out, e)
			return nil
		})
	return out, err
}

// OwnQuestions returns the person's own questions in the shape of researched ones.
func (m *Mine) OwnQuestions() ([]Question, error) {
	entries, err := m.Entries()
	if err != nil {
		return nil, err
	}
	var out []Question
	for _, e := range entries {
		if e.Type == "question" {
			out = append(out, Question{ID: "my-" + strconv.FormatInt(e.ID, 10), Topic: e.Topic, Group: ownGroup, Q: e.Title,
				A: e.Body, Tags: []string{}, Cites: []Cite{}, Mine: true, Entry: e.ID, Link: e.Link})
		}
	}
	return out, nil
}

// StarSet returns every starred target.
func (m *Mine) StarSet() (map[string]bool, error) {
	out := map[string]bool{}
	err := each(m.db, `SELECT target FROM stars`, nil, func(rows *sql.Rows) error {
		var t string
		if err := rows.Scan(&t); err != nil {
			return err
		}
		out[t] = true
		return nil
	})
	return out, err
}

// Layer returns what is personal about one target.
func (m *Mine) Layer(target string) (*UserLayer, error) {
	all, err := m.layers(`target = ?`, target)
	if err != nil {
		return nil, err
	}
	if l := all[target]; l != nil {
		return l, nil
	}
	return newLayer(), nil
}

// Layers returns the personal layer of every target that starts with prefix
// and has one.
func (m *Mine) Layers(prefix string) (map[string]*UserLayer, error) {
	return m.layers(`substr(target, 1, ?1) = ?2`, len([]rune(prefix)), prefix)
}

func (m *Mine) layers(where string, args ...any) (map[string]*UserLayer, error) {
	out := map[string]*UserLayer{}
	at := func(t string) *UserLayer {
		if out[t] == nil {
			out[t] = newLayer()
		}
		return out[t]
	}
	for _, p := range []struct {
		sql string
		f   func(*UserLayer, string, string) error
	}{
		{`SELECT target, '', '' FROM stars WHERE `, func(l *UserLayer, _, _ string) error { l.Starred = true; return nil }},
		{`SELECT target, body, '' FROM notes WHERE `, func(l *UserLayer, body, _ string) error { l.Note = body; return nil }},
		{`SELECT target, field, value FROM edits WHERE `, func(l *UserLayer, field, value string) error {
			if json.Valid([]byte(value)) {
				l.Edits[field] = json.RawMessage(value)
			}
			return nil
		}},
		{`SELECT target, CAST(folder AS TEXT), '' FROM filed WHERE `, func(l *UserLayer, id, _ string) error {
			n, err := strconv.ParseInt(id, 10, 64)
			l.Folders = append(l.Folders, n)
			return err
		}},
	} {
		if err := each(m.db, p.sql+where, args, func(rows *sql.Rows) error {
			var t, a, b string
			if err := rows.Scan(&t, &a, &b); err != nil {
				return err
			}
			return p.f(at(t), a, b)
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ---- writes ----

func needTarget(t string) error {
	if strings.TrimSpace(t) == "" {
		return ErrBadInput("Nothing was selected to save.")
	}
	if len(t) > 500 {
		return ErrBadInput("That item cannot be saved: its name is too long.")
	}
	return nil
}

func (m *Mine) exec(q string, args ...any) error {
	_, err := m.db.Exec(q, args...)
	return err
}

// SetStar adds or removes a star.
func (m *Mine) SetStar(s Saved, on bool) error {
	if err := needTarget(s.Target); err != nil {
		return err
	}
	if !on {
		return m.exec(`DELETE FROM stars WHERE target = ?`, s.Target)
	}
	return m.exec(`INSERT INTO stars(target, title, sub, at) VALUES(?1, ?2, ?3, ?4)
		ON CONFLICT(target) DO UPDATE SET title = ?2, sub = ?3`, s.Target, s.Title, s.Sub, now())
}

// SetNote saves a note. An empty one is removed.
func (m *Mine) SetNote(n Note) error {
	if err := needTarget(n.Target); err != nil {
		return err
	}
	if strings.TrimSpace(n.Body) == "" {
		return m.exec(`DELETE FROM notes WHERE target = ?`, n.Target)
	}
	return m.exec(`INSERT INTO notes(target, title, sub, body, updated) VALUES(?1, ?2, ?3, ?4, ?5)
		ON CONFLICT(target) DO UPDATE SET title = ?2, sub = ?3, body = ?4, updated = ?5`, n.Target, n.Title, n.Sub, n.Body, now())
}

func folderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ErrBadInput("Give the folder a name first.")
	}
	if r := []rune(name); len(r) > 120 {
		name = string(r[:120])
	}
	return name, nil
}

// AddFolder creates a folder.
func (m *Mine) AddFolder(name, color string) (*Folder, error) {
	name, err := folderName(name)
	if err != nil {
		return nil, err
	}
	res, err := m.db.Exec(`INSERT INTO folders(name, color, created) VALUES(?, ?, ?)`, name, color, now())
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	return &Folder{ID: id, Name: name, Color: color}, err
}

// UpdateFolder renames or recolours a folder.
func (m *Mine) UpdateFolder(id int64, name, color string) (*Folder, error) {
	name, err := folderName(name)
	if err != nil {
		return nil, err
	}
	res, err := m.db.Exec(`UPDATE folders SET name = ?, color = ? WHERE id = ?`, name, color, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	f := &Folder{ID: id, Name: name, Color: color}
	err = m.db.QueryRow(`SELECT count(*) FROM filed WHERE folder = ?`, id).Scan(&f.N)
	return f, err
}

// DeleteFolder removes a folder. What was filed in it stays in the library.
func (m *Mine) DeleteFolder(id int64) error {
	return m.exec(`DELETE FROM folders WHERE id = ?`, id)
}

// File puts an item in a folder.
func (m *Mine) File(folder int64, s Saved) error {
	if err := needTarget(s.Target); err != nil {
		return err
	}
	var n int
	if err := m.db.QueryRow(`SELECT count(*) FROM folders WHERE id = ?`, folder).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return m.exec(`INSERT INTO filed(folder, target, title, sub, at) VALUES(?1, ?2, ?3, ?4, ?5)
		ON CONFLICT(folder, target) DO UPDATE SET title = ?3, sub = ?4`, folder, s.Target, s.Title, s.Sub, now())
}

// Unfile takes an item out of a folder.
func (m *Mine) Unfile(folder int64, target string) error {
	return m.exec(`DELETE FROM filed WHERE folder = ? AND target = ?`, folder, target)
}

// SetEdit saves the person's version of a field. The original is never touched.
func (m *Mine) SetEdit(target, field string, value json.RawMessage) error {
	if err := needTarget(target); err != nil {
		return err
	}
	if field = strings.TrimSpace(field); field == "" || len(field) > 200 {
		return ErrBadInput("That change cannot be saved: the part to change is missing.")
	}
	if len(value) == 0 || string(value) == "null" {
		return m.DeleteEdit(target, field)
	}
	return m.exec(`INSERT INTO edits(target, field, value, updated) VALUES(?1, ?2, ?3, ?4)
		ON CONFLICT(target, field) DO UPDATE SET value = ?3, updated = ?4`, target, field, string(value), now())
}

// DeleteEdit goes back to the original text of a field, or of all fields when field is empty.
func (m *Mine) DeleteEdit(target, field string) error {
	if field == "" {
		return m.exec(`DELETE FROM edits WHERE target = ?`, target)
	}
	return m.exec(`DELETE FROM edits WHERE target = ? AND field = ?`, target, field)
}

func checkEntry(e *Entry) error {
	e.Title, e.Topic, e.Link = strings.TrimSpace(e.Title), strings.TrimSpace(e.Topic), strings.TrimSpace(e.Link)
	switch e.Type {
	case "question", "note", "law":
	case "":
		e.Type = "note"
	default:
		return ErrBadInput("An entry has to be a question, a note or a law.")
	}
	if e.Title == "" && strings.TrimSpace(e.Body) == "" {
		return ErrBadInput("Write a title or some text first.")
	}
	if e.Link != "" && !strings.HasPrefix(e.Link, "http://") && !strings.HasPrefix(e.Link, "https://") {
		if strings.Contains(e.Link, ":") && !strings.Contains(e.Link, ".") {
			return ErrBadInput("The link has to be a web address.")
		}
		e.Link = "https://" + e.Link
	}
	return nil
}

// SaveEntry adds an entry, or changes it when it has an id.
func (m *Mine) SaveEntry(e Entry) (*Entry, error) {
	if err := checkEntry(&e); err != nil {
		return nil, err
	}
	e.Updated = now()
	if e.ID == 0 {
		e.Created = e.Updated
		res, err := m.db.Exec(`INSERT INTO entries(type, topic, title, body, link, created, updated) VALUES(?, ?, ?, ?, ?, ?, ?)`,
			e.Type, e.Topic, e.Title, e.Body, e.Link, e.Created, e.Updated)
		if err != nil {
			return nil, err
		}
		e.ID, err = res.LastInsertId()
		return &e, err
	}
	res, err := m.db.Exec(`UPDATE entries SET type = ?, topic = ?, title = ?, body = ?, link = ?, updated = ? WHERE id = ?`,
		e.Type, e.Topic, e.Title, e.Body, e.Link, e.Updated, e.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	err = m.db.QueryRow(`SELECT created FROM entries WHERE id = ?`, e.ID).Scan(&e.Created)
	return &e, err
}

// DeleteEntry removes an entry and what was attached to it.
func (m *Mine) DeleteEntry(id int64) error {
	target := "q:my-" + strconv.FormatInt(id, 10)
	return m.tx(func(tx *sql.Tx) error {
		for _, q := range []string{`DELETE FROM stars WHERE target = ?`, `DELETE FROM notes WHERE target = ?`,
			`DELETE FROM filed WHERE target = ?`, `DELETE FROM edits WHERE target = ?`, `DELETE FROM seen WHERE target = ?`} {
			if _, err := tx.Exec(q, target); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`DELETE FROM entries WHERE id = ?`, id)
		return err
	})
}

// SetSetting saves a setting as JSON. null removes it.
func (m *Mine) SetSetting(key string, value json.RawMessage) error {
	if key = strings.TrimSpace(key); key == "" || len(key) > 300 {
		return ErrBadInput("That setting has no name.")
	}
	if len(value) == 0 || string(value) == "null" {
		return m.exec(`DELETE FROM settings WHERE key = ?`, key)
	}
	return m.exec(`INSERT INTO settings(key, value) VALUES(?1, ?2) ON CONFLICT(key) DO UPDATE SET value = ?2`, key, string(value))
}

// Setting reads one setting, or nil.
func (m *Mine) Setting(key string) json.RawMessage {
	var v string
	if m.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v) != nil {
		return nil
	}
	return json.RawMessage(v)
}

// SetSeen remembers that something was opened.
func (m *Mine) SetSeen(s Saved) error {
	if err := needTarget(s.Target); err != nil {
		return err
	}
	return m.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO seen(target, title, sub, at) VALUES(?1, ?2, ?3, ?4)
			ON CONFLICT(target) DO UPDATE SET title = ?2, sub = ?3, at = ?4`, s.Target, s.Title, s.Sub, now()); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM seen WHERE target NOT IN (SELECT target FROM seen ORDER BY at DESC LIMIT ?)`, keepSeen)
		return err
	})
}

// ---- backup and restore ----

const backupKind = "lawbot-canada-personal"

type backupFolder struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Color string  `json:"color"`
	Items []Saved `json:"items"`
}

type backupEdit struct {
	Target  string          `json:"target"`
	Field   string          `json:"field"`
	Value   json.RawMessage `json:"value"`
	Updated string          `json:"updated"`
}

type backupFile struct {
	Kind     string                     `json:"kind"`
	Version  int                        `json:"version"`
	Saved    string                     `json:"saved"`
	Folders  []backupFolder             `json:"folders"`
	Stars    []Saved                    `json:"stars"`
	Notes    []Note                     `json:"notes"`
	Edits    []backupEdit               `json:"edits"`
	Entries  []Entry                    `json:"entries"`
	Settings map[string]json.RawMessage `json:"settings"`
	Recent   []Saved                    `json:"recent"`
}

// Backup returns the whole personal file as readable JSON.
func (m *Mine) Backup() ([]byte, error) {
	me, err := m.Me()
	if err != nil {
		return nil, err
	}
	b := backupFile{Kind: backupKind, Version: 1, Saved: now(), Folders: []backupFolder{}, Stars: me.Stars, Notes: me.Notes,
		Edits: []backupEdit{}, Entries: me.Entries, Settings: me.Settings}
	for _, f := range me.Folders {
		p, err := m.Folder(f.ID)
		if err != nil {
			return nil, err
		}
		b.Folders = append(b.Folders, backupFolder{p.ID, p.Name, p.Color, p.Items})
	}
	if b.Recent, err = m.saved(`SELECT target, title, sub, at FROM seen ORDER BY at DESC`); err != nil {
		return nil, err
	}
	if err := each(m.db, `SELECT target, field, value, updated FROM edits ORDER BY target, field`, nil, func(rows *sql.Rows) error {
		var e backupEdit
		var v string
		if err := rows.Scan(&e.Target, &e.Field, &v, &e.Updated); err != nil {
			return err
		}
		if json.Valid([]byte(v)) {
			e.Value = json.RawMessage(v)
			b.Edits = append(b.Edits, e)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return json.MarshalIndent(b, "", " ")
}

// Restore puts the contents of a backup in the place of everything personal, all
// or nothing. A copy of the current file is kept in the backups folder first.
func (m *Mine) Restore(js []byte) error {
	var b backupFile
	if err := json.Unmarshal(js, &b); err != nil || b.Kind != backupKind {
		return ErrBadInput("That file is not a LawBot backup.")
	}
	if b.Version > 1 {
		return ErrBadInput("That backup was made by a newer version of LawBot. Update LawBot first.")
	}
	if !m.Empty() {
		safety := filepath.Join(filepath.Dir(m.path), backupDir, "before-restore-"+time.Now().Format("20060102-150405")+".db")
		if err := m.copyTo(safety); err != nil {
			return fmt.Errorf("could not make a safety copy first: %w", err)
		}
	}
	orNow := func(s string) string {
		if s == "" {
			return now()
		}
		return s
	}
	return m.tx(func(tx *sql.Tx) error {
		for _, table := range []string{"filed", "folders", "stars", "notes", "edits", "entries", "settings", "seen"} {
			if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
				return err
			}
		}
		// Entries first: their ids can change, and other items point at them.
		moved := map[string]string{}
		for i := len(b.Entries) - 1; i >= 0; i-- {
			e := b.Entries[i]
			if checkEntry(&e) != nil {
				continue
			}
			old := e.ID
			err := tx.QueryRow(`SELECT id FROM entries WHERE id = ? AND created = ?`, e.ID, e.Created).Scan(&e.ID)
			if errors.Is(err, sql.ErrNoRows) {
				err = tx.QueryRow(`SELECT id FROM entries WHERE type = ? AND title = ? AND body = ?`, e.Type, e.Title, e.Body).Scan(&e.ID)
			}
			switch {
			case errors.Is(err, sql.ErrNoRows):
				res, err := tx.Exec(`INSERT INTO entries(type, topic, title, body, link, created, updated) VALUES(?, ?, ?, ?, ?, ?, ?)`,
					e.Type, e.Topic, e.Title, e.Body, e.Link, orNow(e.Created), orNow(e.Updated))
				if err != nil {
					return err
				}
				if e.ID, err = res.LastInsertId(); err != nil {
					return err
				}
			case err != nil:
				return err
			default:
				if _, err := tx.Exec(`UPDATE entries SET type = ?, topic = ?, title = ?, body = ?, link = ?, updated = ? WHERE id = ?`,
					e.Type, e.Topic, e.Title, e.Body, e.Link, orNow(e.Updated), e.ID); err != nil {
					return err
				}
			}
			moved["q:my-"+strconv.FormatInt(old, 10)] = "q:my-" + strconv.FormatInt(e.ID, 10)
		}
		target := func(t string) string {
			if n, ok := moved[t]; ok {
				return n
			}
			return t
		}
		put := func(q string, args ...any) error {
			_, err := tx.Exec(q, args...)
			return err
		}
		for _, f := range b.Folders {
			name, err := folderName(f.Name)
			if err != nil {
				continue
			}
			var id int64
			err = tx.QueryRow(`SELECT id FROM folders WHERE name = ? COLLATE NOCASE ORDER BY id LIMIT 1`, name).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				res, err := tx.Exec(`INSERT INTO folders(name, color, created) VALUES(?, ?, ?)`, name, f.Color, now())
				if err != nil {
					return err
				}
				if id, err = res.LastInsertId(); err != nil {
					return err
				}
			} else if err != nil {
				return err
			}
			for _, s := range f.Items {
				if needTarget(s.Target) != nil {
					continue
				}
				if err := put(`INSERT INTO filed(folder, target, title, sub, at) VALUES(?1, ?2, ?3, ?4, ?5)
					ON CONFLICT(folder, target) DO UPDATE SET title = ?3, sub = ?4, at = ?5`, id, target(s.Target), s.Title, s.Sub, orNow(s.At)); err != nil {
					return err
				}
			}
		}
		for _, l := range []struct {
			table string
			items []Saved
		}{{"stars", b.Stars}, {"seen", b.Recent}} {
			for _, s := range l.items {
				if needTarget(s.Target) != nil {
					continue
				}
				if err := put(`INSERT INTO `+l.table+`(target, title, sub, at) VALUES(?1, ?2, ?3, ?4)
					ON CONFLICT(target) DO UPDATE SET title = ?2, sub = ?3, at = max(at, ?4)`, target(s.Target), s.Title, s.Sub, orNow(s.At)); err != nil {
					return err
				}
			}
		}
		for _, n := range b.Notes {
			if needTarget(n.Target) != nil || strings.TrimSpace(n.Body) == "" {
				continue
			}
			if err := put(`INSERT INTO notes(target, title, sub, body, updated) VALUES(?1, ?2, ?3, ?4, ?5)
				ON CONFLICT(target) DO UPDATE SET title = ?2, sub = ?3, body = ?4, updated = ?5`, target(n.Target), n.Title, n.Sub, n.Body, orNow(n.Updated)); err != nil {
				return err
			}
		}
		for _, e := range b.Edits {
			if needTarget(e.Target) != nil || e.Field == "" || len(e.Value) == 0 || string(e.Value) == "null" {
				continue
			}
			if err := put(`INSERT INTO edits(target, field, value, updated) VALUES(?1, ?2, ?3, ?4)
				ON CONFLICT(target, field) DO UPDATE SET value = ?3, updated = ?4`, target(e.Target), e.Field, string(e.Value), orNow(e.Updated)); err != nil {
				return err
			}
		}
		for k, v := range b.Settings {
			if k == "" || len(v) == 0 || string(v) == "null" {
				continue
			}
			if err := put(`INSERT INTO settings(key, value) VALUES(?1, ?2) ON CONFLICT(key) DO UPDATE SET value = ?2`, k, string(v)); err != nil {
				return err
			}
		}
		return nil
	})
}
