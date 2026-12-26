package ingest

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Folders of the official repository that the importer reads.
const (
	dirActs   = "eng/acts"
	dirRegs   = "eng/regulations"
	dirAnnual = "annual-statutes-lois-annuelles/en"
	dirTOPS   = "tops-tdlp/ENGLISH"
	fileLook  = "lookup/lookup.xml"
)

type dirSource struct{ root string }

// DirSource reads an unpacked checkout of the official repository.
func DirSource(root string) Source { return dirSource{root} }

func (s dirSource) Walk(prefix string, fn func(string, func() (io.ReadCloser, error)) error) error {
	start := filepath.Join(s.root, filepath.FromSlash(prefix))
	if _, err := os.Stat(start); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return filepath.WalkDir(start, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(s.root, p)
		if err != nil {
			return err
		}
		return fn(filepath.ToSlash(rel), func() (io.ReadCloser, error) { return os.Open(p) })
	})
}

type zipSource struct {
	names []string
	files map[string]*zip.File
}

// ZipSource reads the zip that GitHub serves for a repository, without
// unpacking it. The single top-level folder GitHub adds is stripped. Call the
// returned function when done.
func ZipSource(name string) (Source, func() error, error) {
	zr, err := zip.OpenReader(name)
	if err != nil {
		return nil, nil, fmt.Errorf("open the downloaded law files: %w", err)
	}
	top := ""
	for i, f := range zr.File {
		first, _, ok := strings.Cut(f.Name, "/")
		if !ok || (i > 0 && first != top) {
			top = ""
			break
		}
		top = first
	}
	s := &zipSource{files: make(map[string]*zip.File, len(zr.File))}
	for _, f := range zr.File {
		n := f.Name
		if top != "" {
			n = strings.TrimPrefix(n, top+"/")
		}
		// A name that climbs out of the archive has no business here.
		if n == "" || strings.HasSuffix(n, "/") || path.Clean("/"+n) != "/"+n {
			continue
		}
		s.files[n] = f
		s.names = append(s.names, n)
	}
	sort.Strings(s.names)
	return s, zr.Close, nil
}

func (s *zipSource) Walk(prefix string, fn func(string, func() (io.ReadCloser, error)) error) error {
	dir := strings.TrimSuffix(prefix, "/") + "/"
	for _, n := range s.names {
		if n != prefix && !strings.HasPrefix(n, dir) && prefix != "" {
			continue
		}
		f := s.files[n]
		if err := fn(n, func() (io.ReadCloser, error) { return f.Open() }); err != nil {
			return err
		}
	}
	return nil
}

// srcFile is one official file waiting to be read.
type srcFile struct {
	name string // full name in the source
	base string // file name without folder and extension, tidied
	open func() (io.ReadCloser, error)
}

func (f srcFile) read() ([]byte, error) {
	rc, err := f.open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.name, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.name, err)
	}
	return b, nil
}

// listXML lists the XML files under a folder. The extension is matched without
// regard to case: 111 of the 682 Acts as passed are published as ".XML".
func listXML(src Source, prefix string) ([]srcFile, error) {
	var out []srcFile
	err := src.Walk(prefix, func(name string, open func() (io.ReadCloser, error)) error {
		ext := path.Ext(name)
		if !strings.EqualFold(ext, ".xml") {
			return nil
		}
		base := strings.TrimSpace(strings.TrimSuffix(path.Base(name), ext))
		out = append(out, srcFile{name: name, base: base, open: open})
		return nil
	})
	return out, err
}
