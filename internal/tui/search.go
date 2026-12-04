package tui

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// match is a place a search found its text: line counts from the first line
// of the lines searched, and start and end are byte offsets into that
// line's text, the escapes of its colours left out.
type match struct{ line, start, end int }

// findMatches lists where query is in lines, in order, none overlapping:
// the text as it is, not a pattern. The case is ignored unless query has an
// upper-case letter. An empty query matches nothing.
func findMatches(lines []string, query string) []match {
	if query == "" {
		return nil
	}
	q, fold := []rune(query), !strings.ContainsFunc(query, unicode.IsUpper)
	if fold {
		for i, r := range q {
			q[i] = unicode.ToLower(r)
		}
	}
	var out []match
	for i, l := range lines {
		for at := 0; at < len(l); {
			if n := runesAt(l[at:], q, fold); n > 0 {
				out = append(out, match{i, at, at + n})
				at += n
				continue
			}
			_, size := utf8.DecodeRuneInString(l[at:])
			at += size
		}
	}
	return out
}

// runesAt is how many bytes of the start of s are the runes of q, or 0 when
// s does not start with them; fold lets a rune match its lower case, q
// being in lower case already.
func runesAt(s string, q []rune, fold bool) int {
	n := 0
	for _, want := range q {
		r, size := utf8.DecodeRuneInString(s[n:])
		if size == 0 || (r != want && (!fold || unicode.ToLower(r) != want)) {
			return 0
		}
		n += size
	}
	return n
}

// firstFrom is the index of the first of matches on line or after it, or
// len(matches) when there is none.
func firstFrom(matches []match, line int) int {
	return sort.Search(len(matches), func(i int) bool { return matches[i].line >= line })
}

// plainLines is lines with the escapes of their colours taken out, which is
// the text a search looks in and its matches are counted in.
func plainLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l
		if strings.IndexByte(l, 0x1b) >= 0 {
			out[i] = ansi.Strip(l)
		}
	}
	return out
}
