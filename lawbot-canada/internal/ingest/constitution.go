package ingest

import (
	"io"
	"io/fs"
	"path"
	"strings"
)

// The official files leave out the Constitution. It comes with the app instead,
// as content/constitution/*.xml in the same format, made from the Department of
// Justice's own consolidation (see content/constitution/README.md).

type founding struct {
	citation string
	names    []string // other names people and laws use for it
}

const (
	constitutionURL  = "https://laws-lois.justice.gc.ca/eng/const/"
	constitutionNote = "Official text of January 1, 2013, with the changes made since then"
)

var constitution = map[string]founding{
	"act:CONST-1867": {"30 & 31 Vict., c. 3 (U.K.)", []string{"British North America Act, 1867", "BNA Act"}},
	"act:CONST-1982": {"Schedule B to the Canada Act 1982, c. 11 (U.K.)", []string{"Canadian Charter of Rights and Freedoms", "Charter", "Charter of Rights"}},
}

func constitutionFiles(content fs.FS) []srcFile {
	if content == nil {
		return nil
	}
	names, _ := fs.Glob(content, "constitution/*.xml")
	var out []srcFile
	for _, n := range names {
		out = append(out, srcFile{name: "content/" + n, base: strings.TrimSuffix(path.Base(n), ".xml"),
			open: func() (io.ReadCloser, error) { return content.Open(n) }})
	}
	return out
}

// nickname lets a reference to the Charter find the Act that holds it.
func (c *catalog) nickname(h *docHead) {
	for _, n := range constitution[h.id].names {
		k := normTitle(n)
		c.titles[k] = append(c.titles[k], h)
	}
}
