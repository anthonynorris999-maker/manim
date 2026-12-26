// Package store defines the law database that the importer writes and the
// server reads, plus the separate personal database that holds the user's edits.
package store

// SchemaVersion is bumped whenever the law database layout changes. The app
// rebuilds the law database when the file on disk has a different version.
const SchemaVersion = "2"

// Kinds of document.
const (
	KindAct     = "act"     // consolidated Act of Parliament, as in force today
	KindReg     = "reg"     // consolidated regulation, order or rule
	KindEnacted = "enacted" // Act exactly as Parliament passed it (annual statutes)
	KindBill    = "bill"    // bill tracked by LEGISinfo, passed or not
	KindProv    = "prov"    // provincial or territorial statute or regulation
)

// Schema creates the law database. It holds official text only: nothing the
// user writes is ever stored here, so the file can be replaced on update.
const Schema = `
CREATE TABLE meta(key TEXT PRIMARY KEY, value TEXT NOT NULL);

CREATE TABLE docs(
  rid            INTEGER PRIMARY KEY,
  id             TEXT NOT NULL UNIQUE,         -- act:I-11.8, reg:SOR-2001-102, enacted:2024-c10, bill:44-1-C-288
  kind           TEXT NOT NULL,
  title          TEXT NOT NULL,                -- short title, else long title
  long_title     TEXT NOT NULL DEFAULT '',
  sort_title     TEXT NOT NULL DEFAULT '',     -- lower case, accents folded, leading quotes/articles removed
  citation       TEXT NOT NULL DEFAULT '',     -- S.C. 1991, c. 47 | R.S.C. 1985, c. C-46 | SOR/2001-102
  status         TEXT NOT NULL,                -- act/reg: in_force|not_in_force|repealed; enacted: passed; bill: law|active|died|defeated|withdrawn
  status_note    TEXT NOT NULL DEFAULT '',     -- repeal note, or latest stage of a bill
  jurisdiction   TEXT NOT NULL DEFAULT 'ca',   -- ca, on, bc, ...
  year           INTEGER,                      -- first enacted, registered or introduced
  enacted_on     TEXT NOT NULL DEFAULT '',     -- ISO date
  last_amended   TEXT NOT NULL DEFAULT '',     -- ISO date
  current_to     TEXT NOT NULL DEFAULT '',     -- ISO date the consolidation is current to
  bill_number    TEXT NOT NULL DEFAULT '',     -- C-288
  parliament     INTEGER,
  session        INTEGER,
  bill_origin    TEXT NOT NULL DEFAULT '',     -- commons | senate
  bill_type      TEXT NOT NULL DEFAULT '',     -- Government | Private member's | Senate public | Private
  sponsor        TEXT NOT NULL DEFAULT '',
  minister       TEXT NOT NULL DEFAULT '',     -- responsible minister (Table of Public Statutes)
  words          INTEGER NOT NULL DEFAULT 0,
  section_count  INTEGER NOT NULL DEFAULT 0,
  official_summary TEXT NOT NULL DEFAULT '',   -- Parliament's own SUMMARY for a bill, as safe HTML
  preview        TEXT NOT NULL DEFAULT '',     -- plain text, at most 240 characters, for cards
  source_url     TEXT NOT NULL DEFAULT '',
  extra          TEXT NOT NULL DEFAULT '{}'    -- JSON, kind specific (bill stages, enabling text, ...)
);
CREATE INDEX docs_kind ON docs(kind, status, sort_title);
CREATE INDEX docs_year ON docs(kind, year);
CREATE INDEX docs_amended ON docs(last_amended);

-- One row per heading, section, schedule or preamble, in reading order.
CREATE TABLE sections(
  id      INTEGER PRIMARY KEY,
  doc     INTEGER NOT NULL REFERENCES docs(rid),
  ord     INTEGER NOT NULL,                    -- 0,1,2,... within the document
  kind    TEXT NOT NULL,                       -- heading | section | schedule | preamble | enacts | related | note
  level   INTEGER NOT NULL DEFAULT 0,          -- headings: 1 (Part) to 6
  label   TEXT NOT NULL DEFAULT '',            -- 10.1 | SCHEDULE I | PART II
  title   TEXT NOT NULL DEFAULT '',            -- marginal note or heading text
  anchor  TEXT NOT NULL DEFAULT '',            -- s-10.1, sch-1, sch-1-s-3, h-12 (unique in the document)
  html    TEXT NOT NULL DEFAULT '',            -- rendered body, see docs/BLUEPRINT.md for the class list
  history TEXT NOT NULL DEFAULT '',            -- historical note, plain text
  flag    TEXT NOT NULL DEFAULT ''             -- '' | repealed | not_in_force
);
CREATE INDEX sections_doc ON sections(doc, ord, kind, flag); -- covering: the app loads this map at start without touching html
CREATE INDEX sections_label ON sections(doc, label);

-- Contentless full text indexes: rowid = sections.id / docs.rid.
CREATE VIRTUAL TABLE sections_fts USING fts5(title, body, content='', tokenize="porter unicode61 remove_diacritics 2");
CREATE VIRTUAL TABLE docs_fts USING fts5(title, long_title, citation, content='', tokenize="porter unicode61 remove_diacritics 2", prefix='2 3 4');

-- Every term the law itself defines.
CREATE TABLE terms(
  id     INTEGER PRIMARY KEY,
  term   TEXT NOT NULL,                        -- as written: "motor vehicle"
  doc    INTEGER NOT NULL REFERENCES docs(rid),
  label  TEXT NOT NULL DEFAULT '',             -- section that defines it
  text   TEXT NOT NULL                         -- the definition, plain text
);
CREATE INDEX terms_term ON terms(term COLLATE NOCASE, doc, label); -- covering, see sections_doc

CREATE TABLE relations(
  src  INTEGER NOT NULL REFERENCES docs(rid),
  dst  INTEGER NOT NULL REFERENCES docs(rid),
  type TEXT NOT NULL,                          -- made_under (reg->act) | amends (enacted->act/reg) | enacts (enacted->act) | cites | same_bill (bill->enacted)
  note TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(src, dst, type)
) WITHOUT ROWID;
CREATE INDEX relations_dst ON relations(dst, type);

-- Section-by-section amendment history since the 1985 revision (Table of Public Statutes).
CREATE TABLE amendments(
  doc   INTEGER NOT NULL REFERENCES docs(rid),
  ord   INTEGER NOT NULL,
  label TEXT NOT NULL,                         -- section affected, or "Long title", "General", ...
  note  TEXT NOT NULL                          -- "1991, c. 47, s. 758(a); 2026, c. 7, s. 12"
);
CREATE INDEX amendments_doc ON amendments(doc, ord);

-- The "recent amendments" list published with each consolidation.
CREATE TABLE recent_amendments(
  doc      INTEGER NOT NULL REFERENCES docs(rid),
  citation TEXT NOT NULL,                      -- 2014, c. 20, s. 366(3)
  date     TEXT NOT NULL,                      -- ISO date in force
  by_doc   INTEGER                             -- the amending enacted Act or regulation, when we hold it
);
CREATE INDEX recent_date ON recent_amendments(date DESC);
CREATE INDEX recent_doc ON recent_amendments(doc);

CREATE TABLE doc_topics(
  doc   INTEGER NOT NULL REFERENCES docs(rid),
  topic TEXT NOT NULL,                         -- automotive | insurance | business
  tier  TEXT NOT NULL,                         -- core | related
  grp   TEXT NOT NULL DEFAULT '',              -- group shown in the section, e.g. "Vehicle safety"
  why   TEXT NOT NULL DEFAULT '',              -- one line: why it matters to this topic
  PRIMARY KEY(topic, doc)
) WITHOUT ROWID;

CREATE TABLE summaries(
  doc    INTEGER PRIMARY KEY REFERENCES docs(rid),
  source TEXT NOT NULL,                        -- written | official | auto
  json   TEXT NOT NULL                         -- Summary, see types.go
);
CREATE INDEX summaries_source ON summaries(source);

CREATE TABLE questions(
  id    TEXT PRIMARY KEY,
  topic TEXT NOT NULL,
  ord   INTEGER NOT NULL,
  json  TEXT NOT NULL
);
CREATE VIRTUAL TABLE questions_fts USING fts5(id UNINDEXED, q, a, tags, tokenize="porter unicode61 remove_diacritics 2");

-- Researched content and precomputed statistics, keyed JSON:
-- guide:automotive, guide:insurance, guide:business, timeline, provinces, stats
CREATE TABLE content(key TEXT PRIMARY KEY, json TEXT NOT NULL);
`
