package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// types names the content type of every kind of file the interface uses. The
// Windows registry often has wrong ones, so it is never asked.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".mjs": "text/javascript; charset=utf-8", ".json": "application/json; charset=utf-8", ".webmanifest": "application/manifest+json",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".gif": "image/gif",
	".ico": "image/x-icon", ".woff2": "font/woff2", ".woff": "font/woff", ".ttf": "font/ttf", ".txt": "text/plain; charset=utf-8",
	".md": "text/plain; charset=utf-8", ".map": "application/json; charset=utf-8", ".pdf": "application/pdf",
}

// files serves the interface.
type files struct {
	fsys fs.FS
	dev  bool
	tags sync.Map // name and time of a file to its tag
}

func newFiles(fsys fs.FS, dev bool) *files { return &files{fsys: fsys, dev: dev} }

func (f *files) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		sendError(w, http.StatusMethodNotAllowed, "LawBot cannot do that with this request.")
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || path.Ext(name) == "" {
		name = "index.html" // every page of the interface lives in one file
	}
	if f.fsys == nil || !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) {
		http.NotFound(w, r)
		return
	}
	body, err := fs.ReadFile(f.fsys, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	kind := types[strings.ToLower(path.Ext(name))]
	if kind == "" {
		kind = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", kind)
	if f.dev {
		h.Set("Cache-Control", "no-store")
	} else {
		h.Set("Cache-Control", "no-cache") // may be kept, but is checked every time
		h.Set("ETag", f.tag(name, body))
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

func (f *files) tag(name string, body []byte) string {
	key := name
	if st, err := fs.Stat(f.fsys, name); err == nil {
		key += "|" + st.ModTime().String()
		if t, ok := f.tags.Load(key); ok && !st.ModTime().IsZero() {
			return t.(string)
		}
	}
	sum := sha256.Sum256(body)
	t := `"` + hex.EncodeToString(sum[:10]) + `"`
	f.tags.Store(key, t)
	return t
}
