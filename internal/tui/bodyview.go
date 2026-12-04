package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// bodyView is the lines of a response page, or of the stretch of a stream
// that is in view, as the response pane scrolls them. Its lines are made
// safe to draw and may be coloured. A line wider than the pane is cut at
// the right, and at the left once scrolled sideways, with a dim … in the
// cell where it was cut.
type bodyView struct {
	lines []string // the lines, as given
	maxW  int      // the widest line, in cells
	w, h  int      // the size of the view, in cells
	top   int      // the first line in view
	left  int      // the cells scrolled out of view at the left
}

// newBody is the view of lines, scrolled to the top left.
func newBody(lines []string) bodyView {
	b := bodyView{lines: lines}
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

// clamp keeps the place of b inside its lines.
func (b bodyView) clamp() bodyView {
	b.top = max(min(b.top, len(b.lines)-b.h), 0)
	b.left = max(min(b.left, b.maxW-b.w), 0)
	return b
}

// tall reports whether b has more lines than it shows.
func (b bodyView) tall() bool { return len(b.lines) > b.h }

// content is all of b's lines, one to a line.
func (b bodyView) content() string { return strings.Join(b.lines, "\n") }

// scroll moves b: a line up or down, a page, to the top or bottom, or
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
		b.top = len(b.lines)
	case "left":
		b.left -= sideStep
	case "right":
		b.left += sideStep
	}
	return b.clamp()
}

// position is the first and the last line in view, counted from 1, and how
// many lines there are.
func (b bodyView) position() (first, last, total int) {
	return b.top + 1, min(b.top+b.h, len(b.lines)), len(b.lines)
}

// View draws the lines in view, each exactly the view's width. Only what is
// in view is measured, however long a line is.
func (b bodyView) View(st styles) []string {
	end := min(b.top+b.h, len(b.lines))
	rows := make([]string, 0, max(end-b.top, 0))
	for _, l := range b.lines[b.top:end] {
		rows = append(rows, cutRow(st, l, b.left, b.w))
	}
	return rows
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
