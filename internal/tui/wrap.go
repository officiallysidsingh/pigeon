package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// span is the part of a source line that a row of a wrapped view shows: the
// bytes of the line's text, its escapes left out, from from up to to, or up
// to its end when to is -1. line counts from the first line ever kept, so
// that a stream forgetting its oldest lines moves none of them.
type span struct{ line, from, to int }

// wrapLead is what a row that continues a line starts with, and wrapLeadW
// its width in cells.
const (
	wrapLead  = "↪ "
	wrapLeadW = 2
)

// minWrap is the narrowest view lines are wrapped in; in a narrower one
// they are cut.
const minWrap = 8

// wrapper breaks one line into rows as the cells run out.
type wrapper struct {
	w      int // the width of a row
	lead   string
	rows   []string
	starts []int // for each row, the bytes of text before it
	cur    strings.Builder
	active string // the style in force: the SGR sequences since the last reset
	col    int    // the cells the row has so far, its lead included
	text   int    // the bytes of text so far
	filled bool   // the row has some text
}

// begin starts a row: the first of the line, or one that continues it with
// lead and the style the last one ended in.
func (r *wrapper) begin(lead string) {
	r.cur.WriteString(lead)
	r.cur.WriteString(r.active)
	r.col, r.filled = displayWidth(lead), false
	r.starts = append(r.starts, r.text)
}

// end finishes the row, closing a style left open at its end.
func (r *wrapper) end() {
	if r.active != "" {
		r.cur.WriteString(ansi.ResetStyle)
	}
	r.rows = append(r.rows, r.cur.String())
	r.cur.Reset()
}

// escape adds an escape sequence, remembering the style it sets.
func (r *wrapper) escape(seq string) {
	r.cur.WriteString(seq)
	switch {
	case seq == ansi.ResetStyle || seq == "\x1b[0m":
		r.active = ""
	case strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"):
		r.active += seq
	}
}

// char adds a character of the given width, on a new row when the row has
// no room for it; a row always takes one character, however wide.
func (r *wrapper) char(seq string, width int) {
	if r.filled && r.col+width > r.w {
		r.end()
		r.begin(r.lead)
	}
	r.cur.WriteString(seq)
	r.col += width
	r.text += len(seq)
	r.filled = true
}

// wrapLine breaks line, which may be coloured, into rows of at most w
// cells, never inside a character. Every row after the first starts with
// lead, and a style in force where a row ends is closed there and taken up
// again at the start of the next. starts says for each row how many bytes
// of the line's text come before it.
func wrapLine(line string, w int, lead string) (rows []string, starts []int) {
	r := &wrapper{w: w, lead: lead}
	r.begin("")
	parser, state := ansi.NewParser(), byte(0)
	for rest := line; rest != ""; {
		seq, width, n, next := ansi.DecodeSequence(rest, state, parser)
		rest, state = rest[n:], next
		if seq[0] == ansi.ESC {
			r.escape(seq)
		} else {
			r.char(seq, width)
		}
	}
	r.end()
	return r.rows, r.starts
}

// wrapLines breaks lines into rows of at most w cells, and says where each
// row's text is: the line numbers of the spans count from first. A line that
// fits is its own row.
func wrapLines(st styles, lines []string, w, first int) ([]string, []span) {
	rows := make([]string, 0, len(lines))
	spans := make([]span, 0, len(lines))
	for i, l := range lines {
		if displayWidth(l) <= w {
			rows, spans = append(rows, l), append(spans, span{first + i, 0, -1})
			continue
		}
		parts, starts := wrapLine(l, w, st.dim.Render(wrapLead))
		for j, p := range parts {
			to := -1
			if j+1 < len(starts) {
				to = starts[j+1]
			}
			rows, spans = append(rows, p), append(spans, span{first + i, starts[j], to})
		}
	}
	return rows, spans
}
