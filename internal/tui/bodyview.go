package tui

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// bodyView is the lines of a response page, or of the stretch of a stream
// that is in view, as the response pane scrolls them. Its lines are made
// safe to draw and may be coloured. They are wrapped to the pane, a row
// that continues a line starting with a dim ↪, or else cut: a line wider
// than the pane ends with a dim … in its last cell, and starts with one
// once scrolled sideways.
type bodyView struct {
	lines []string // the lines, as given
	rows  []string // what scrolls: the lines, or the rows they wrap to
	spans []span   // for each row, where in its line its text is; nil unless wrapped
	maxW  int      // the widest line, in cells
	w, h  int      // the size of the view, in cells
	top   int      // the first row in view
	left  int      // the cells scrolled out of view at the left
	// wrapped is how the rows are laid out; laidW the width they were
	// wrapped to and laid whether they were laid out at all.
	wrapped bool
	laidW   int
	laid    bool
	// measure is how wide a row is; a test counts what is measured.
	measure func(string) int
}

// newBody is the view of lines, scrolled to the top left, not wrapped yet.
func newBody(lines []string) bodyView {
	b := bodyView{lines: lines, rows: lines, measure: displayWidth}
	for _, l := range lines {
		b.maxW = max(b.maxW, displayWidth(l))
	}
	return b
}

// resize makes b w by h cells, keeping its place as far as that still
// holds.
func (b bodyView) resize(w, h int) bodyView {
	b.w, b.h = w, h
	return b.clamp()
}

// clamp keeps the place of b inside its rows. A wrapped view has no
// sideways to scroll.
func (b bodyView) clamp() bodyView {
	b.top = max(min(b.top, len(b.rows)-b.h), 0)
	b.left = max(min(b.left, b.maxW-b.w), 0)
	if b.wrapped {
		b.left = 0
	}
	return b
}

// reflow lays the lines out for a view w cells wide, wrapped or not, and
// keeps the line at the top where it was. It does nothing when the layout is
// as it was, so that it can be asked at every change: only a new width or
// a new mode costs.
func (b bodyView) reflow(st styles, w int, wrap bool) bodyView {
	wrap = wrap && w >= minWrap
	if b.laid && wrap == b.wrapped && (!wrap || w == b.laidW) {
		return b
	}
	line := b.lineAt(b.top)
	b.laid, b.wrapped, b.laidW = true, wrap, w
	b.rows, b.spans = b.lines, nil
	if wrap {
		b.rows, b.spans = wrapLines(st, b.lines, w, 0)
	}
	b.top = b.rowOf(line)
	return b.clamp()
}

// lineAt is the line that row i belongs to.
func (b bodyView) lineAt(i int) int {
	if !b.wrapped || len(b.spans) == 0 {
		return i
	}
	return b.spans[max(min(i, len(b.spans)-1), 0)].line
}

// rowOf is the first row of line.
func (b bodyView) rowOf(line int) int {
	if !b.wrapped {
		return line
	}
	return sort.Search(len(b.spans), func(i int) bool { return b.spans[i].line >= line })
}

// tall reports whether b has more rows than it shows.
func (b bodyView) tall() bool { return len(b.rows) > b.h }

// content is all of b's lines, one to a line.
func (b bodyView) content() string { return strings.Join(b.lines, "\n") }

// scroll moves b: a row up or down, a page, to the top or bottom, or
// sideways.
func (b bodyView) scroll(how string) bodyView {
	switch how {
	case "up":
		b.top--
	case "down":
		b.top++
	case "pgup":
		b.top -= b.h
	case "pgdown":
		b.top += b.h
	case "top":
		b.top = 0
	case "bottom":
		b.top = len(b.rows)
	case "left":
		b.left -= sideStep
	case "right":
		b.left += sideStep
	}
	return b.clamp()
}

// position is the first and the last line in view, counted from 1, and how
// many lines there are: of the source, not of the rows they wrap to.
func (b bodyView) position() (first, last, total int) {
	end := min(b.top+b.h, len(b.rows))
	return b.lineAt(b.top) + 1, b.lineAt(end-1) + 1, len(b.lines)
}

// View draws the rows in view, each exactly the view's width. Only what is
// in view is measured, however long a line is.
func (b bodyView) View(st styles) []string {
	end := min(b.top+b.h, len(b.rows))
	out := make([]string, 0, max(end-b.top, 0))
	for _, r := range b.rows[b.top:end] {
		if b.wrapped {
			out = append(out, b.fitRow(r))
		} else {
			out = append(out, cutRow(st, r, b.left, b.w))
		}
	}
	return out
}

// fitRow pads a wrapped row, which is never wider than the view, to its
// width.
func (b bodyView) fitRow(row string) string {
	return row + strings.Repeat(" ", max(b.w-b.measure(row), 0))
}

// cutRow is the w cells of line from the left-th on, exactly w wide. Where
// the line goes on past either end a dim … stands in the cell at that end.
func cutRow(st styles, line string, left, w int) string {
	seen := ansi.Truncate(head(line, left+w+1), left+w+1, "") // a cell past the view, to see that there is more
	row := firstCells(fromCell(seen, left), w)
	if len(seen) < len(line) {
		row = firstCells(row, w-1) + st.dim.Render("…")
	}
	if left > 0 && displayWidth(seen) > left {
		row = st.dim.Render("…") + fromCell(row, 1)
	}
	return row
}

// head is the start of line that holds at least need cells, so that a line
// of any length is never measured whole: a line with no escapes in it is
// cut short, at a character, to what no more than need cells can take.
func head(line string, need int) string {
	limit := need*4 + 64
	if len(line) <= limit || strings.IndexByte(line, 0x1b) >= 0 {
		return line
	}
	for !utf8.RuneStart(line[limit]) {
		limit--
	}
	return line[:limit]
}

// thousands writes n with a comma between each three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
