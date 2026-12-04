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
	// matches are the places a search found in the lines, in order, and cur
	// the one in hand: an index of matches.
	matches []match
	cur     int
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

// withMatches is b with the matches of a search to mark, cur the one in
// hand.
func (b bodyView) withMatches(ms []match, cur int) bodyView {
	b.matches, b.cur = ms, cur
	return b
}

// topLine is the line at the top of the view.
func (b bodyView) topLine() int { return b.lineAt(b.top) }

// rowOfMatch is the row where mt starts.
func (b bodyView) rowOfMatch(mt match) int {
	if !b.wrapped {
		return mt.line
	}
	return rowOfMatch(b.spans, mt, 0)
}

// rowOfMatch is the first of rows, which the spans describe, that holds the
// start of mt; the line numbers of spans are base more than those of mt.
func rowOfMatch(spans []span, mt match, base int) int {
	return sort.Search(len(spans), func(i int) bool {
		sp := spans[i]
		return sp.line > mt.line+base || (sp.line == mt.line+base && (sp.to < 0 || sp.to > mt.start))
	})
}

// reveal scrolls b to show mt: to the middle of the view if its row is out
// of it, and, when lines are cut, sideways if the match is out of the cells
// shown.
func (b bodyView) reveal(mt match) bodyView {
	row := b.rowOfMatch(mt)
	if row < b.top || row >= b.top+b.h {
		b.top = row - b.h/2
	}
	if !b.wrapped {
		b.left = leftFor(ansi.Strip(b.lines[mt.line]), mt, b.left, b.w)
	}
	return b.clamp()
}

// leftFor is how many cells of text to scroll away, from the left now, to
// show mt in a view w cells wide: the same, when it is in view.
func leftFor(text string, mt match, left, w int) int {
	at := displayWidth(text[:mt.start])
	if at >= left && at+displayWidth(text[mt.start:mt.end]) <= left+w {
		return left
	}
	return max(at-w/4, 0)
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

// View draws the rows in view, each exactly the view's width, with the
// matches of a search marked. Only what is in view is measured, however
// long a line is.
func (b bodyView) View(st styles) []string {
	end := min(b.top+b.h, len(b.rows))
	out := make([]string, 0, max(end-b.top, 0))
	for i := b.top; i < end; i++ {
		hits := b.hits(i)
		if b.wrapped {
			out = append(out, b.fitRow(markCells(st, b.rows[i], hits)))
		} else {
			out = append(out, cutRow(st, b.rows[i], b.left, b.w, hits))
		}
	}
	return out
}

// spanOf is where in its line the text of row i is.
func (b bodyView) spanOf(i int) span {
	if i < len(b.spans) {
		return b.spans[i]
	}
	return span{i, 0, -1}
}

// cellRange is cells of a row, from the first up to but not including the
// last, that a match covers; current says it is the match in hand.
type cellRange struct {
	from, to int
	current  bool
}

// hits are the cells of row i that the matches cover, counted from the
// start of the row as it is, a lead of a row that continues a line
// included. A match too far along a long line to be in view is not
// looked for.
func (b bodyView) hits(i int) []cellRange {
	sp := b.spanOf(i)
	k := firstFrom(b.matches, sp.line)
	if k >= len(b.matches) || b.matches[k].line != sp.line {
		return nil
	}
	reach := b.left + b.w
	text, cell := rowText(b.rows[i], sp, reach)
	var out []cellRange
	for pos := 0; k < len(b.matches) && b.matches[k].line == sp.line && cell < reach; k++ {
		from, to, ok := clipMatch(b.matches[k], sp, len(text))
		if !ok {
			break
		}
		if from = max(from, pos); from < to {
			at := cell + displayWidth(text[pos:from])
			if at >= reach {
				break
			}
			cell = at + displayWidth(text[from:to])
			out = append(out, cellRange{at, cell, k == b.cur})
			pos = to
		}
	}
	return out
}

// rowText is the text of a row, without its colours and without the lead
// of a row that continues a line, as far as reach cells need, and the cell
// where that text starts.
func rowText(row string, sp span, reach int) (string, int) {
	text := ansi.Strip(head(row, reach+1))
	if sp.from > 0 {
		return strings.TrimPrefix(text, wrapLead), wrapLeadW
	}
	return text, 0
}

// clipMatch is the part of mt that is in the text of a row spanning sp, as
// byte offsets into that text of n bytes; ok is false when the match starts
// beyond the row, and so every later one does.
func clipMatch(mt match, sp span, n int) (from, to int, ok bool) {
	from = mt.start - sp.from
	if from >= n || (sp.to >= 0 && mt.start >= sp.to) {
		return 0, 0, false
	}
	to = min(mt.end-sp.from, n)
	if sp.to >= 0 {
		to = min(to, sp.to-sp.from)
	}
	return from, to, true
}

// markCells draws the cells of row that hits cover as matches. The hits are
// in order, and none reaches past the row.
func markCells(st styles, row string, hits []cellRange) string {
	if len(hits) == 0 {
		return row
	}
	var out strings.Builder
	at := 0
	for _, h := range hits {
		out.WriteString(ansi.Cut(row, at, h.from))
		out.WriteString(st.mark(ansi.Strip(ansi.Cut(row, h.from, h.to)), h.current))
		at = h.to
	}
	out.WriteString(ansi.Cut(row, at, displayWidth(row)))
	return out.String()
}

// shifted is hits as they are once left cells are scrolled away, those in
// the w cells that remain.
func shifted(hits []cellRange, left, w int) []cellRange {
	var out []cellRange
	for _, h := range hits {
		h.from, h.to = max(h.from-left, 0), min(h.to-left, w)
		if h.from < h.to {
			out = append(out, h)
		}
	}
	return out
}

// fitRow pads a wrapped row, which is never wider than the view, to its
// width.
func (b bodyView) fitRow(row string) string {
	return row + strings.Repeat(" ", max(b.w-b.measure(row), 0))
}

// cutRow is the w cells of line from the left-th on, exactly w wide, with
// the cells hits cover marked as matches. Where the line goes on past either
// end a dim … stands in the cell at that end.
func cutRow(st styles, line string, left, w int, hits []cellRange) string {
	seen := ansi.Truncate(head(line, left+w+1), left+w+1, "") // a cell past the view, to see that there is more
	row := markCells(st, firstCells(fromCell(seen, left), w), shifted(hits, left, w))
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
