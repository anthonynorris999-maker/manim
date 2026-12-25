package ingest

import (
	"strings"
	"unicode/utf8"
)

// hw writes HTML and collapses white space the way a browser would, so that
// the stored text has exactly one space between words and none at the edges of
// a block.
type hw struct {
	b      []byte
	space  bool // a space is waiting to be written
	begin  bool // nothing visible written yet in this block
	joined bool // the last thing written was visible text (no space after it)
	ink    bool // something visible was written since the paragraph opened
}

func isXMLSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// text writes escaped text.
func (w *hw) text(s string) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isXMLSpace(c) {
			w.space = true
			continue
		}
		if wideSpace(s[i:]) {
			w.space = true
			i += 2
			continue
		}
		w.flush()
		w.begin, w.joined, w.ink = false, true, true
		switch c {
		case '&':
			w.b = append(w.b, "&amp;"...)
		case '<':
			w.b = append(w.b, "&lt;"...)
		case '>':
			w.b = append(w.b, "&gt;"...)
		default:
			w.b = append(w.b, c)
		}
	}
}

func (w *hw) flush() {
	if w.space {
		if !w.begin {
			w.b = append(w.b, ' ')
			w.joined = false
		}
		w.space = false
	}
}

// wideSpace reports whether s starts with one of the typographic spaces U+2000
// to U+200A. The files use them for looks only, and leaving them in glues words
// together wherever text is searched, cut or copied.
func wideSpace(s string) bool {
	return len(s) > 2 && s[0] == 0xe2 && s[1] == 0x80 && s[2] >= 0x80 && s[2] <= 0x8a
}

// open and close write a block tag: white space around it is dropped.
func (w *hw) open(tag string) {
	w.space, w.begin, w.joined = false, true, false
	w.b = append(w.b, tag...)
}

func (w *hw) close(tag string) {
	w.space, w.begin, w.joined = false, true, false
	w.b = append(w.b, tag...)
}

// in and out write an inline tag. A space waiting before a closing tag moves
// outside it.
func (w *hw) in(tag string)  { w.flush(); w.b = append(w.b, tag...) }
func (w *hw) out(tag string) { w.b = append(w.b, tag...) }

func escAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func escText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// squash collapses runs of XML white space and trims the ends.
func squash(s string) string {
	clean := true
	prev := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		sp := isXMLSpace(c)
		if sp && (prev || c != ' ') {
			clean = false
			break
		}
		prev = sp
	}
	if clean && !prev {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if isXMLSpace(c) {
			space = b.Len() > 0
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Tags that do not end a word: everything else does.
func inlineTag(name string) bool {
	switch name {
	case "a", "b", "i", "sup", "sub", "cite", "span", "dfn":
		return true
	}
	return false
}

// plainText turns our own HTML back into plain text, one space between words.
// A table head that is repeated for display only (data-cont) is left out.
func plainText(h string) string {
	if h == "" {
		return ""
	}
	b := make([]byte, 0, len(h)*3/4)
	space := false
	put := func(c byte) {
		if space && len(b) > 0 {
			b = append(b, ' ')
		}
		space = false
		b = append(b, c)
	}
	for i := 0; i < len(h); {
		c := h[i]
		switch {
		case c == '<':
			e := strings.IndexByte(h[i:], '>')
			if e < 0 {
				return string(b)
			}
			tag := h[i+1 : i+e]
			i += e + 1
			if strings.HasPrefix(tag, "thead data-cont") {
				if j := strings.Index(h[i:], "</thead>"); j >= 0 {
					i += j + len("</thead>")
				}
				space = true
				continue
			}
			tag = strings.TrimPrefix(tag, "/")
			if k := strings.IndexAny(tag, " /"); k >= 0 {
				tag = tag[:k]
			}
			if !inlineTag(tag) {
				space = true
			}
		case isXMLSpace(c):
			space = true
			i++
		case c == 0xc2 && i+1 < len(h) && h[i+1] == 0xa0: // no-break space
			space = true
			i += 2
		case c == '&':
			e := strings.IndexByte(h[i:min(len(h), i+10)], ';')
			if e < 0 {
				put(c)
				i++
				continue
			}
			switch h[i+1 : i+e] {
			case "amp":
				put('&')
			case "lt":
				put('<')
			case "gt":
				put('>')
			case "quot":
				put('"')
			default:
				for _, x := range []byte(h[i : i+e+1]) {
					put(x)
				}
			}
			i += e + 1
		default:
			put(c)
			i++
		}
	}
	return string(b)
}

// countWords counts runs of non-space characters that hold a letter or digit.
func countWords(s string) int {
	n := 0
	in := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case isXMLSpace(c):
			in = false
		case !in && (c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= utf8.RuneSelf):
			in = true
			n++
		}
	}
	return n
}

// clip shortens text to at most n characters, ending on a whole word.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n-1]
	cut := len(r)
	for i := len(r) - 1; i > len(r)*2/3; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimRight(string(r[:cut]), " ,;:.(—–-") + "…"
}
