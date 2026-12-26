package store

// The JSON shapes shared by the importer, the server and the interface.

// DocRef is the smallest useful pointer to a document.
type DocRef struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Citation string `json:"citation"`
	Status   string `json:"status"`
	Note     string `json:"note,omitempty"`
}

// DocCard is a row in a list.
type DocCard struct {
	DocRef
	LongTitle   string   `json:"longTitle,omitempty"`
	Aka         []string `json:"aka,omitempty"` // common names and short forms, from docs.extra
	StatusNote  string   `json:"statusNote,omitempty"`
	Year        int      `json:"year,omitempty"`
	EnactedOn   string   `json:"enactedOn,omitempty"`
	LastAmended string   `json:"lastAmended,omitempty"`
	Words       int      `json:"words"`
	Sections    int      `json:"sections"`
	Preview     string   `json:"preview,omitempty"`
	Topics      []string `json:"topics,omitempty"`
	Tier        string   `json:"tier,omitempty"`    // when listed inside a topic
	Group       string   `json:"group,omitempty"`   // when listed inside a topic
	Why         string   `json:"why,omitempty"`     // when listed inside a topic
	Summary     string   `json:"summary,omitempty"` // written | official | auto
	BillNumber  string   `json:"billNumber,omitempty"`
	Parliament  int      `json:"parliament,omitempty"`
	Session     int      `json:"session,omitempty"`
	BillType    string   `json:"billType,omitempty"`
	Sponsor     string   `json:"sponsor,omitempty"`
	Starred     bool     `json:"starred,omitempty"`
}

// Jump is a shortcut from a summary to a section.
type Jump struct {
	Label   string `json:"label"`   // Purpose, Who it applies to, Definitions, Offences and penalties, ...
	Section string `json:"section"` // section label
	Title   string `json:"title,omitempty"`
	Anchor  string `json:"anchor,omitempty"`
}

// Summary is what the Summary button shows.
type Summary struct {
	Source string   `json:"source"`           // written: by hand from the text | official: Parliament's own | auto: assembled from the text
	Plain  string   `json:"plain"`            // plain language, one or two short paragraphs separated by \n\n
	Who    string   `json:"who,omitempty"`    // who it affects
	Points []string `json:"points,omitempty"` // key points
	Jumps  []Jump   `json:"jumps,omitempty"`  // filled in by the importer
}

// Cite points at the law (Doc, optionally Section) or at an official web page (URL).
type Cite struct {
	Doc        string `json:"doc,omitempty"`     // act:M-10.01
	Section    string `json:"section,omitempty"` // 10 or 10(1)(a)
	URL        string `json:"url,omitempty"`
	Label      string `json:"label"`
	Checked    string `json:"checked,omitempty"` // ISO date the web page was read
	Historical bool   `json:"historical,omitempty"`
}

// TocItem is one line of a document's table of contents.
type TocItem struct {
	Ord    int    `json:"ord"`
	Kind   string `json:"kind"`
	Level  int    `json:"level,omitempty"`
	Label  string `json:"label,omitempty"`
	Title  string `json:"title,omitempty"`
	Anchor string `json:"anchor"`
	Flag   string `json:"flag,omitempty"`
}

// SectionRow is one rendered section.
type SectionRow struct {
	TocItem
	HTML    string `json:"html"`
	History string `json:"history,omitempty"`
}

// Hit is one search result.
type Hit struct {
	Doc     DocRef `json:"doc"`
	Ord     int    `json:"ord"`
	Kind    string `json:"kind"`
	Label   string `json:"label,omitempty"`
	Title   string `json:"title,omitempty"`
	Anchor  string `json:"anchor,omitempty"`
	Snippet string `json:"snippet"` // escaped HTML with <mark>
}
