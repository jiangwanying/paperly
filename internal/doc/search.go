package doc

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Query is what to look for in the document.
type Query struct {
	Text string
	Case bool // match the case of the text
	Word bool // whole words only
}

// Hit is one match: its bytes in the source, and the block they fall in.
// Block is -1 for a match that falls between blocks, in the blank lines of
// the source.
type Hit struct {
	Span
	Block int
}

// FindAll returns every match of q in the document, in the order they read.
func (d *Doc) FindAll(q Query) []Hit {
	pattern := SearchPattern(q.Text, q.Case)
	if pattern == nil {
		return nil
	}
	var hits []Hit
	for at := 0; at < len(d.src); {
		loc := pattern.FindStringIndex(d.src[at:])
		if loc == nil {
			break
		}
		s, e := at+loc[0], at+loc[1]
		if q.Word && !wholeWord(d.src, s, e) {
			_, size := utf8.DecodeRuneInString(d.src[s:])
			at = s + size
			continue
		}
		hits = append(hits, Hit{Span: Span{s, e}, Block: d.BlockAt(s)})
		at = e
	}
	return hits
}

// ReplaceAll writes text in place of every match of q, and returns how many
// there were.
func (d *Doc) ReplaceAll(q Query, text string) int {
	hits := d.FindAll(q)
	if len(hits) == 0 {
		return 0
	}
	var b strings.Builder
	b.Grow(len(d.src))
	last := 0
	for _, h := range hits {
		b.WriteString(d.src[last:h.Start])
		b.WriteString(text)
		last = h.End
	}
	b.WriteString(d.src[last:])
	d.SetSource(b.String())
	return len(hits)
}

// SearchPattern gives document and folder searches the same literal
// matching rules. Keep both byte offsets in the original string: Unicode
// case equivalents such as K and K can occupy different numbers of bytes.
func SearchPattern(text string, matchCase bool) *regexp.Regexp {
	if text == "" {
		return nil
	}
	pattern := regexp.QuoteMeta(text)
	if !matchCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil
	}
	return re
}

// wholeWord reports whether the bytes s to e stand alone: what touches them
// is not the stuff of a word. Only the letters and digits of ASCII, and the
// underscore, are that stuff: a Chinese character beside a match does not
// make it part of a longer word, as few, if any, words are written without a
// break around them, and as \b in the scripts the other editors match with
// reads it.
func wholeWord(src string, s, e int) bool {
	word := func(b byte) bool {
		return b == '_' || ('0' <= b && b <= '9') ||
			('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
	}
	if s > 0 && word(src[s-1]) {
		return false
	}
	if e < len(src) && word(src[e]) {
		return false
	}
	return true
}
