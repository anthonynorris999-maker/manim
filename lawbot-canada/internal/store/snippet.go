package store

import (
	"html"
	"strings"
	"unicode/utf8"
)

// The full text index keeps no copy of the text, so snippets are cut here from
// the section's own HTML: the 220 characters or so that hold the best cluster
// of matches, escaped, with the matching words in <mark>.

type highlighter struct {
	single map[string]markWord // stem -> unit
	runs   []markRun           // phrases
	prefix string              // a word still being typed
	pfUnit int
	stems  map[string]string // word -> stem, so each word is stemmed once
}

type markWord struct {
	unit int
	w    float64
}

type markRun struct {
	stems []string
	unit  int
	w     float64
}

func newHighlighter(q *query) *highlighter {
	h := &highlighter{single: map[string]markWord{}, stems: map[string]string{}}
	units := q.content(nil)
	add := func(i int, words []string, w float64) {
		stems := stemAll(words)
		if len(stems) == 1 {
			if old, ok := h.single[stems[0]]; !ok || old.w < w {
				h.single[stems[0]] = markWord{i, w}
			}
		} else if len(stems) > 1 {
			h.runs = append(h.runs, markRun{stems, i, w})
		}
	}
	for i, u := range units {
		add(i, u.words, 1)
		for _, a := range u.same {
			add(i, a, 1)
		}
		for _, m := range u.more {
			add(i, []string{m}, 1)
		}
		for _, a := range u.like {
			add(i, a, 0.4)
		}
		if u.prefix && len(u.words) == 1 {
			h.prefix, h.pfUnit = u.words[0], i
		}
	}
	return h
}

func (h *highlighter) stem(word string) string {
	if s, ok := h.stems[word]; ok {
		return s
	}
	s := Stem(word)
	h.stems[word] = s
	return s
}

type markSpan struct {
	lo, hi int
	unit   int
	w      float64
}

// find returns the places to highlight in a plain text, in order.
func (h *highlighter) find(text string) []markSpan {
	if len(h.single) == 0 && len(h.runs) == 0 && h.prefix == "" {
		return nil
	}
	var spans []markSpan
	var toks []Token
	eachToken(text, func(t Token) bool {
		t.Stem = h.stem(t.Word)
		if len(h.runs) > 0 {
			toks = append(toks, t)
		}
		if m, ok := h.single[t.Stem]; ok {
			spans = append(spans, markSpan{t.Start, t.End, m.unit, m.w})
		} else if h.prefix != "" && strings.HasPrefix(t.Word, h.prefix) {
			spans = append(spans, markSpan{t.Start, t.End, h.pfUnit, 1})
		}
		return true
	})
	if len(h.runs) == 0 {
		return spans
	}
	n := len(spans)
	for i := range toks {
	runs:
		for _, r := range h.runs {
			if i+len(r.stems) > len(toks) {
				continue
			}
			for j, s := range r.stems {
				if toks[i+j].Stem != s {
					continue runs
				}
			}
			spans = append(spans, markSpan{toks[i].Start, toks[i+len(r.stems)-1].End, r.unit, r.w})
		}
	}
	if len(spans) == n {
		return spans
	}
	return mergeSpans(spans)
}

// mergeSpans sorts spans by position and joins the ones that overlap.
func mergeSpans(in []markSpan) []markSpan {
	// Insertion sort: the list is two sorted runs and usually short.
	for i := 1; i < len(in); i++ {
		for j := i; j > 0 && (in[j].lo < in[j-1].lo || in[j].lo == in[j-1].lo && in[j].hi > in[j-1].hi); j-- {
			in[j], in[j-1] = in[j-1], in[j]
		}
	}
	out := in[:0]
	for _, s := range in {
		if n := len(out); n > 0 && s.lo < out[n-1].hi {
			out[n-1].hi = max(out[n-1].hi, s.hi)
			out[n-1].w = max(out[n-1].w, s.w)
			continue
		}
		out = append(out, s)
	}
	return out
}

const snippetChunk = 32_000 // schedules can be megabytes: read them piece by piece, up to the first match

// snippet cuts the most useful part out of a section's HTML.
func (h *highlighter) snippet(src string, size int) string {
	var text string
	var spans []markSpan
	for from := 0; ; {
		to := len(src)
		if to-from > snippetChunk {
			to = from + snippetChunk
			if cut := strings.LastIndexByte(src[from:to], '<'); cut > 0 {
				to = from + cut
			}
		}
		t := htmlText(src[from:to])
		s := h.find(t)
		if len(s) > 0 || from == 0 {
			text, spans = t, s
		}
		if from = to; len(s) > 0 || from >= len(src) || from > 2_400_000 {
			break
		}
	}
	if text == "" {
		return ""
	}
	lo, hi := bestWindow(text, spans, size)
	return h.render(text, spans, lo, hi)
}

// bestWindow picks the byte range to show.
func bestWindow(text string, spans []markSpan, size int) (int, int) {
	start := 0
	if len(spans) > 0 {
		inner := size - 50 // leave some room for context
		bestScore := -1.0
		best := 0
		for i := range spans {
			seen := uint64(0)
			score := 0.0
			for j := i; j < len(spans) && (j == i || spans[j].hi-spans[i].lo <= inner); j++ {
				bit := uint64(1) << (uint(spans[j].unit) % 64)
				if seen&bit == 0 {
					seen |= bit
					score += 10 * spans[j].w
				} else {
					score += 0.5 * spans[j].w
				}
			}
			if score > bestScore+0.01 {
				bestScore, best = score, i
			}
			if i > 4000 {
				break
			}
		}
		start = spans[best].lo
		// Begin at the start of a sentence or paragraph when one is near.
		switch back := text[max(0, start-70):start]; {
		case start <= 70:
			start = 0
		default:
			if k := lastBreak(back); k >= 0 {
				start = start - len(back) + k
			} else {
				start = nextWord(text, max(0, start-45))
			}
		}
	}
	end := min(len(text), advance(text, start, size))
	if end < len(text) {
		if k := strings.LastIndexByte(text[start:end], ' '); k > size/2 {
			end = start + k
		}
	}
	return start, end
}

// advance returns the offset n characters after start.
func advance(text string, start, n int) int {
	i := start
	for ; n > 0 && i < len(text); n-- {
		_, w := utf8.DecodeRuneInString(text[i:])
		i += w
	}
	return i
}

// lastBreak finds where the last sentence or list item in s starts.
func lastBreak(s string) int {
	for i := len(s) - 2; i > 0; i-- {
		if s[i] == ' ' && (s[i-1] == '.' && i > 2 && !isUpperByte(s[i-2]) || s[i-1] == ';' || s[i-1] == ':') {
			return i + 1
		}
	}
	return -1
}

func isUpperByte(c byte) bool { return 'A' <= c && c <= 'Z' }

func nextWord(text string, i int) int {
	for i > 0 && i < len(text) && text[i-1] != ' ' {
		i++
	}
	return i
}

// render escapes text[lo:hi] and marks the matches in it.
func (h *highlighter) render(text string, spans []markSpan, lo, hi int) string {
	var b strings.Builder
	if lo > 0 {
		b.WriteString("… ")
	}
	at := lo
	for i := 0; i < len(spans); i++ {
		s := spans[i]
		if s.lo < at || s.hi > hi {
			continue
		}
		// Neighbouring matches read better as one: "motor vehicle".
		for i+1 < len(spans) && spans[i+1].hi <= hi && strings.TrimSpace(text[s.hi:max(s.hi, spans[i+1].lo)]) == "" {
			i++
			s.hi = spans[i].hi
		}
		b.WriteString(html.EscapeString(text[at:s.lo]))
		b.WriteString("<mark>")
		b.WriteString(html.EscapeString(text[s.lo:s.hi]))
		b.WriteString("</mark>")
		at = s.hi
	}
	b.WriteString(html.EscapeString(strings.TrimRight(text[at:hi], " ")))
	if hi < len(text) {
		b.WriteString(" …")
	}
	return b.String()
}

// Highlight escapes a short plain text and marks the matches in it.
func (h *highlighter) highlight(text string) string {
	return h.render(text, h.find(text), 0, len(text))
}

// htmlText turns section HTML into one line of plain text.
func htmlText(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	space := true // suppresses leading and double spaces
	put := func(s string) {
		for i := 0; i < len(s); {
			c := s[i]
			if c == ' ' || c == '\n' || c == '\t' || c == '\r' {
				if !space {
					b.WriteByte(' ')
					space = true
				}
				i++
				continue
			}
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\n' && s[j] != '\t' && s[j] != '\r' {
				j++
			}
			b.WriteString(s[i:j])
			space = false
			i = j
		}
	}
	for i := 0; i < len(src); {
		k := strings.IndexByte(src[i:], '<')
		if k < 0 {
			k = len(src) - i
		}
		if k > 0 {
			t := src[i : i+k]
			if strings.IndexByte(t, '&') >= 0 {
				t = strings.ReplaceAll(html.UnescapeString(t), "\u00a0", " ")
			}
			put(t)
			i += k
			continue
		}
		e := strings.IndexByte(src[i:], '>')
		if e < 0 {
			break
		}
		if tag := src[i+1 : i+e]; !inlineTag(tag) && !space {
			b.WriteByte(' ')
			space = true
		}
		i += e + 1
	}
	return strings.TrimRight(b.String(), " ")
}

// inlineTag reports whether a tag sits inside a line of text, so that no space
// belongs in its place.
func inlineTag(tag string) bool {
	tag = strings.TrimPrefix(tag, "/")
	if i := strings.IndexAny(tag, " \t\n/"); i >= 0 {
		if tag[:i] == "span" && strings.Contains(tag, `"lb"`) {
			return false
		}
		tag = tag[:i]
	}
	switch tag {
	case "a", "b", "i", "em", "strong", "sup", "sub", "cite", "dfn", "mark", "u", "small":
		return true
	}
	return false
}
