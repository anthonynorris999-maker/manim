package store

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file repeats, in Go, exactly what the full text index does to words:
// SQLite's "unicode61 remove_diacritics 2" tokenizer followed by its porter
// stemmer. Highlighting, title matching and prefix handling all depend on the
// two agreeing, and text_test.go checks that they do.

// Token is one word of a text.
type Token struct {
	Start, End int    // byte offsets in the original text
	Word       string // folded: lower case, no accents
	Stem       string // what the index stores
}

// Accented Latin letters and the plain letter the index files them under.
var foldPairs = map[rune]string{
	'a': "àáâãäåāăąǎǟǡǻȁȃȧạảấầẩẫậắằẳẵặḁ",
	'b': "ḃḅḇ",
	'c': "çćĉċčḉ",
	'd': "ďḋḍḏḑḓ",
	'e': "èéêëēĕėęěȅȇȩẹẻẽếềểễệḕḗḙḛḝ",
	'f': "ḟ",
	'g': "ĝğġģǧǵḡ",
	'h': "ĥȟḣḥḧḩḫẖ",
	'i': "ìíîïĩīĭįǐȉȋỉịḭḯ",
	'j': "ĵǰ",
	'k': "ķǩḱḳḵ",
	'l': "ĺļľḷḹḻḽ",
	'm': "ḿṁṃ",
	'n': "ñńņňǹṅṇṉṋ",
	'o': "òóôõöōŏőơǒǫǭȍȏȫȭȯȱọỏốồổỗộớờởỡợṍṏṑṓ",
	'p': "ṕṗ",
	'r': "ŕŗřȑȓṙṛṝṟ",
	's': "śŝşšșṡṣṥṧṩ",
	't': "ţťțṫṭṯṱẗ",
	'u': "ùúûüũūŭůűųưǔǖǘǚǜȕȗụủứừửữựṳṵṷṹṻ",
	'v': "ṽṿ",
	'w': "ŵẁẃẅẇẉẘ",
	'x': "ẋẍ",
	'y': "ýÿŷȳẏẙỳỵỷỹ",
	'z': "źżžẑẓẕ",
}

var foldTable = func() map[rune]rune {
	t := make(map[rune]rune, 400)
	for base, list := range foldPairs {
		for _, r := range list {
			t[r] = base
		}
	}
	return t
}()

// foldRune lower-cases r and strips its accent.
func foldRune(r rune) rune {
	if r < utf8.RuneSelf {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}
	r = unicode.ToLower(r)
	if b, ok := foldTable[r]; ok {
		return b
	}
	return r
}

func isMark(r rune) bool { return r >= 0x300 && r <= 0x36F }

func isTokenRune(r rune) bool {
	if r < utf8.RuneSelf {
		return '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
	}
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

// Tokenize splits s the way the index does.
func Tokenize(s string) []Token {
	toks := make([]Token, 0, len(s)/6+1)
	eachToken(s, func(t Token) bool {
		t.Stem = Stem(t.Word)
		toks = append(toks, t)
		return true
	})
	return toks
}

// eachToken calls f with every word of s, unstemmed, until f returns false.
func eachToken(s string, f func(Token) bool) {
	var buf []byte
	for i := 0; i < len(s); {
		r, n := rune(s[i]), 1
		if r >= utf8.RuneSelf {
			r, n = utf8.DecodeRuneInString(s[i:])
		}
		if !isTokenRune(r) {
			i += n
			continue
		}
		start := i
		plain := true // already folded ASCII: the word can share s's memory
		buf = buf[:0]
		for i < len(s) {
			r, n = rune(s[i]), 1
			if r >= utf8.RuneSelf {
				r, n = utf8.DecodeRuneInString(s[i:])
			}
			if !isTokenRune(r) && !isMark(r) {
				break
			}
			if r >= utf8.RuneSelf || 'A' <= r && r <= 'Z' {
				plain = false
			}
			if !isMark(r) {
				buf = utf8.AppendRune(buf, foldRune(r))
			}
			i += n
		}
		word := s[start:i]
		if !plain {
			word = string(buf)
		}
		if !f(Token{Start: start, End: i, Word: word}) {
			return
		}
	}
}

// Fold returns s in lower case without accents or punctuation, words separated
// by single spaces. Two titles that differ only in case, accents or hyphens
// fold to the same text.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	eachToken(s, func(t Token) bool {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(t.Word)
		return true
	})
	return b.String()
}

// ---- Porter stemmer, as written in SQLite's fts5_tokenize.c ----

func isVowel(c byte, yIsVowel bool) bool {
	return c == 'a' || c == 'e' || c == 'i' || c == 'o' || c == 'u' || yIsVowel && c == 'y'
}

func gobble(z []byte, prevCons bool) int {
	i, cons := 0, prevCons
	for ; i < len(z); i++ {
		if cons = !isVowel(z[i], cons); !cons {
			break
		}
	}
	for i++; i < len(z); i++ {
		if cons = !isVowel(z[i], cons); cons {
			return i + 1
		}
	}
	return 0
}

func mGt0(z []byte) bool { return gobble(z, false) != 0 }

func mGt1(z []byte) bool {
	n := gobble(z, false)
	return n != 0 && gobble(z[n:], true) != 0
}

func mEq1(z []byte) bool {
	n := gobble(z, false)
	return n != 0 && gobble(z[n:], true) == 0
}

func oStar(z []byte) bool {
	switch z[len(z)-1] {
	case 'w', 'x', 'y':
		return false
	}
	mask, cons := 0, false
	for _, c := range z {
		cons = !isVowel(c, cons)
		mask <<= 1
		if cons {
			mask++
		}
	}
	return mask&7 == 5
}

func mGt1SorT(z []byte) bool {
	c := z[len(z)-1]
	return (c == 's' || c == 't') && mGt1(z)
}

func hasVowel(z []byte) bool {
	for i, c := range z {
		if isVowel(c, i > 0) {
			return true
		}
	}
	return false
}

type stemRule struct {
	suffix, repl string
	cond         func([]byte) bool
}

// Rules are grouped by the last but one letter, longest match first, as in the
// C code: once a suffix matches, no other rule of the step is tried.
var step2 = map[byte][]stemRule{
	'a': {{"ational", "ate", mGt0}, {"tional", "tion", mGt0}},
	'c': {{"enci", "ence", mGt0}, {"anci", "ance", mGt0}},
	'e': {{"izer", "ize", mGt0}},
	'g': {{"logi", "log", mGt0}},
	'l': {{"bli", "ble", mGt0}, {"alli", "al", mGt0}, {"entli", "ent", mGt0}, {"eli", "e", mGt0}, {"ousli", "ous", mGt0}},
	'o': {{"ization", "ize", mGt0}, {"ation", "ate", mGt0}, {"ator", "ate", mGt0}},
	's': {{"alism", "al", mGt0}, {"iveness", "ive", mGt0}, {"fulness", "ful", mGt0}, {"ousness", "ous", mGt0}},
	't': {{"aliti", "al", mGt0}, {"iviti", "ive", mGt0}, {"biliti", "ble", mGt0}},
}

var step3 = map[byte][]stemRule{
	'a': {{"ical", "ic", mGt0}},
	's': {{"ness", "", mGt0}},
	't': {{"icate", "ic", mGt0}, {"iciti", "ic", mGt0}},
	'u': {{"ful", "", mGt0}},
	'v': {{"ative", "", mGt0}},
	'z': {{"alize", "al", mGt0}},
}

var step4 = map[byte][]stemRule{
	'a': {{"al", "", mGt1}},
	'c': {{"ance", "", mGt1}, {"ence", "", mGt1}},
	'e': {{"er", "", mGt1}},
	'i': {{"ic", "", mGt1}},
	'l': {{"able", "", mGt1}, {"ible", "", mGt1}},
	'n': {{"ant", "", mGt1}, {"ement", "", mGt1}, {"ment", "", mGt1}, {"ent", "", mGt1}},
	'o': {{"ion", "", mGt1SorT}, {"ou", "", mGt1}},
	's': {{"ism", "", mGt1}},
	't': {{"ate", "", mGt1}, {"iti", "", mGt1}},
	'u': {{"ous", "", mGt1}},
	'v': {{"ive", "", mGt1}},
	'z': {{"ize", "", mGt1}},
}

func applyStep(rules map[byte][]stemRule, z []byte) []byte {
	if len(z) < 2 {
		return z
	}
	for _, r := range rules[z[len(z)-2]] {
		if len(z) > len(r.suffix) && string(z[len(z)-len(r.suffix):]) == r.suffix {
			if base := z[:len(z)-len(r.suffix)]; r.cond(base) {
				return append(base, r.repl...)
			}
			return z
		}
	}
	return z
}

// Stem reduces a folded word to the form stored in the full text index.
func Stem(word string) string {
	if len(word) < 3 || len(word) > 64 {
		return word
	}
	var arr [72]byte
	z := append(arr[:0], word...)

	// Step 1a
	if n := len(z); z[n-1] == 's' {
		switch {
		case z[n-2] == 'e':
			if n > 4 && z[n-4] == 's' && z[n-3] == 's' || n > 3 && z[n-3] == 'i' {
				z = z[:n-2]
			} else {
				z = z[:n-1]
			}
		case z[n-2] != 's':
			z = z[:n-1]
		}
	}

	// Step 1b
	cut := false
	if n := len(z); n >= 2 {
		switch z[n-2] {
		case 'e':
			if n > 3 && string(z[n-3:]) == "eed" {
				if mGt0(z[:n-3]) {
					z = z[:n-1]
				}
			} else if n > 2 && string(z[n-2:]) == "ed" && hasVowel(z[:n-2]) {
				z, cut = z[:n-2], true
			}
		case 'n':
			if n > 3 && string(z[n-3:]) == "ing" && hasVowel(z[:n-3]) {
				z, cut = z[:n-3], true
			}
		}
	}
	if cut {
		n := len(z)
		switch {
		case n > 2 && (string(z[n-2:]) == "at" || string(z[n-2:]) == "bl" || string(z[n-2:]) == "iz"):
			z = append(z, 'e')
		default:
			c := z[n-1]
			if n > 1 && !isVowel(c, false) && c != 'l' && c != 's' && c != 'z' && c == z[n-2] {
				z = z[:n-1]
			} else if mEq1(z) && oStar(z) {
				z = append(z, 'e')
			}
		}
	}

	// Step 1c
	if n := len(z); z[n-1] == 'y' && hasVowel(z[:n-1]) {
		z[n-1] = 'i'
	}

	z = applyStep(step2, z)
	z = applyStep(step3, z)
	z = applyStep(step4, z)

	// Step 5
	if n := len(z); z[n-1] == 'e' && n > 1 {
		if mGt1(z[:n-1]) || mEq1(z[:n-1]) && !oStar(z[:n-1]) {
			z = z[:n-1]
		}
	}
	if n := len(z); n > 1 && z[n-1] == 'l' && z[n-2] == 'l' && mGt1(z[:n-1]) {
		z = z[:n-1]
	}
	if string(z) == word {
		return word
	}
	return string(z)
}
