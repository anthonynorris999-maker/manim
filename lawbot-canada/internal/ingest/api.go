// Package ingest turns the official XML published by the Department of Justice
// Canada into the law database that the app reads.
//
// The rules it follows: no official text may be lost, repeated or put in a
// different order, and nothing is ever invented. Where the source leaves a
// label out, the importer leaves it out too.
package ingest

import (
	"io"
	"io/fs"
)

// Source is where the official files come from: an unpacked checkout or the
// GitHub zip. Names are relative to the repository root, with forward slashes.
type Source interface {
	Walk(prefix string, fn func(name string, open func() (io.ReadCloser, error)) error) error
}

// Options controls one build.
type Options struct {
	Out          string // database path to create (written to Out+".tmp" then renamed)
	Content      fs.FS  // the content/ folder; any file may be missing
	SourceCommit string
	Bills        []Bill    // may be nil
	Prov         []ProvDoc // may be nil
	// Progress may be nil. pct is 0 to 100 over the whole build.
	Progress func(step string, pct float64, detail string)
}

// Report says what a build produced and what it could not make sense of.
type Report struct {
	Counts   map[string]int
	Problems []string
}

// Bill mirrors one LEGISinfo bill. Filled by internal/bills.
type Bill struct {
	ID, Number, Title, ShortTitle, LongTitle, Status, StageText, Origin, Type, Sponsor, IntroducedOn, AssentOn, LatestOn, URL, TextURL, Chapter string

	Parliament, Session int
	Stages              []BillStage // stored in docs.extra as {"stages":[...],"textUrl":""}
}

// BillStage is one step of a bill through Parliament.
type BillStage struct {
	Name    string `json:"name"`
	Chamber string `json:"chamber"`
	Date    string `json:"date"`
	State   string `json:"state"`
}

// ProvDoc is a provincial statute or regulation.
type ProvDoc struct {
	ID, Jurisdiction, Title, Citation, URL, CurrentTo, Status string

	Year     int
	Sections []ProvSection
}

// ProvSection is one row of a provincial document. HTML must already follow
// the class list in docs/BLUEPRINT.md.
type ProvSection struct {
	Kind, Label, Title, HTML string
	Level                    int
}
