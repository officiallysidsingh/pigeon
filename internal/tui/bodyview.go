package tui

import (
	"sort"
	"strconv"
	"strings"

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
	// ix has the cell index of each line too long to be measured whole at
	// every frame, by its number.
	ix map[int]*cellIndex
	// measure is how wide a row is, and probe is told how many bytes of a
	// line are looked at to draw one row of it: a test counts both.
	measure func(string) int
	probe   func(int)
}

// newBody is the view of lines, scrolled to the top left, not wrapped yet.
func newBody(lines []string) bodyView {
	b := bodyView{lines: lines, rows: lines, measure: displayWidth}
	for i, l := range lines {
		if len(l) <= indexMin {
			b.maxW = max(b.maxW, displayWidth(l))
			continue
		}
		if b.ix == nil {
			b.ix = map[int]*cellIndex{}
		}
		b.ix[i] = buildIndex(l)
		b.maxW = max(b.maxW, b.ix[i].total)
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
		at, width := b.matchCells(mt)
		b.left = leftFor(at, width, b.left, b.w)
	}
	return b.clamp()
}

// matchCells is the cell where mt starts in its line, and how many cells it
// covers. A line with an index is not measured from its start.
func (b bodyView) matchCells(mt match) (at, width int) {
	line := b.lines[mt.line]
	if ix := b.ix[mt.line]; ix != nil && !ix.esc {
		return ix.cellAt(line, mt.start), displayWidth(line[mt.start:mt.end])
	}
	return textCells(ansi.Strip(line), mt)
}

// textCells is the cell where mt starts in text, and how many it covers.
func textCells(text string, mt match) (at, width int) {
	return displayWidth(text[:mt.start]), displayWidth(text[mt.start:mt.end])
}

// leftFor is how many cells of text to scroll away, from the left now, to
// show a match that starts at cell at and covers width cells in a view w
// cells wide: the same, when it is in view.
func leftFor(at, width, left, w int) int {
	if at >= left && at+width <= left+w {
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
		text, cell, total, base := b.window(i)
		hits := b.hitsIn(i, text, cell, base)
		if b.wrapped {
			out = append(out, b.fitRow(markCells(st, text, hits)))
		} else {
			out = append(out, cutRow(st, text, cell, total, b.left, b.w, hits))
		}
	}
	return out
}

// saw tells the probe, which a test sets, that n more units of work were
// done for a frame: bytes of a line looked at, or matches looked at.
func (b bodyView) saw(n int) {
	if b.probe != nil {
		b.probe(n)
	}
}

// window is the part of row i that a frame needs: all of a row that is
// wrapped, or of a line that is short; else, of a long line with an index,
// the stretch that holds the cells in view, as plain text. It says at which
// cell of the row that part starts, how wide the whole row is (not for a
// wrapped row) and at which byte of its line the part starts.
func (b bodyView) window(i int) (text string, cell, total, base int) {
	row := b.rows[i]
	defer func() { b.saw(len(text)) }()
	from := b.spanOf(i).from // not 0 for a row of a wrapped line a stream gave
	if b.wrapped {
		return row, 0, 0, from
	}
	ix := b.ix[i]
	switch {
	case ix == nil:
		return row, 0, displayWidth(row), from
	case ix.esc:
		return row, 0, ix.total, from
	}
	text, base, cell = ix.slice(row, b.left, b.left+b.w+1)
	return text, cell, ix.total, base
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
// included.
func (b bodyView) hits(i int) []cellRange {
	text, cell, _, base := b.window(i)
	return b.hitsIn(i, text, cell, base)
}

// hitsIn is hits for the part of row i that window gave: text, which starts
// at the given cell of the row and at the given byte of the line. Matches
// before it are skipped by a search, not walked past, and those past the
// cells in view are not looked for.
func (b bodyView) hitsIn(i int, text string, cell, base int) []cellRange {
	sp := b.spanOf(i)
	k := b.firstHit(sp.line, base)
	if k >= len(b.matches) || b.matches[k].line != sp.line {
		return nil
	}
	text, cell = plainRow(text, sp, cell)
	reach := b.left + b.w
	var out []cellRange
	for pos := 0; k < len(b.matches) && b.matches[k].line == sp.line && cell < reach; k++ {
		b.saw(1)
		from, to, ok := clipMatch(b.matches[k], base, sp.to, len(text))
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

// plainRow is text without its colours, and without the lead of a row that
// continues a line, with the cell it starts at.
func plainRow(text string, sp span, cell int) (string, int) {
	text = ansi.Strip(text)
	if sp.from > 0 {
		return strings.TrimPrefix(text, wrapLead), wrapLeadW
	}
	return text, cell
}

// firstHit is the index of the first of the matches that is on line, or
// after it, and ends after byte from of it; matches are in order and do not
// overlap, so that this is a search and not a walk.
func (b bodyView) firstHit(line, from int) int {
	return sort.Search(len(b.matches), func(i int) bool {
		b.saw(1)
		mt := b.matches[i]
		return mt.line > line || (mt.line == line && mt.end > from)
	})
}

// clipMatch is the part of mt that is in text of n bytes, which starts at
// byte base of its line and ends before byte limit of it (no end when limit
// is below 0), as byte offsets into text; ok is false when the match
// starts beyond it, and so every later one does.
func clipMatch(mt match, base, limit, n int) (from, to int, ok bool) {
	from = mt.start - base
	if from >= n || (limit >= 0 && mt.start >= limit) {
		return 0, 0, false
	}
	to = min(mt.end-base, n)
	if limit >= 0 {
		to = min(to, limit-base)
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

// cutRow is the w cells of a line from the left-th on, exactly w wide, with
// the cells hits cover marked as matches. Where the line goes on past either
// end a dim … stands in the cell at that end. The line is given as text,
// which starts at cell cell0 of it, no further on than left, and reaches at
// least a cell past the view; total is how wide the whole line is.
func cutRow(st styles, text string, cell0, total, left, w int, hits []cellRange) string {
	row := markCells(st, firstCells(fromCell(text, left-cell0), w), shifted(hits, left, w))
	if total > left+w {
		row = firstCells(row, w-1) + st.dim.Render("…")
	}
	if left > 0 && total > left {
		row = st.dim.Render("…") + fromCell(row, 1)
	}
	return row
}

// indexMin is how long, in bytes, a line is when it is given a cell index;
// a message of a stream, and a coloured body, are shorter lines than this
// or have escapes in them, as the wider ones do.
const (
	indexMin  = 256 << 10
	indexStep = 4096
)

// cellIndex says where in a long line its cells are, so that any stretch of
// it can be drawn from the nearest mark instead of from its start: every
// indexStep cells, at the first character boundary there, the byte and the
// cell. A line with escapes in it has no marks, only its width: it is
// shorter than a coloured body is allowed to be.
type cellIndex struct {
	total        int
	esc          bool
	bytes, cells []int
}

// buildIndex indexes line, which is walked once.
func buildIndex(line string) *cellIndex {
	if strings.IndexByte(line, ansi.ESC) >= 0 {
		return &cellIndex{esc: true, total: displayWidth(line)}
	}
	ix := &cellIndex{}
	parser, state := ansi.NewParser(), byte(0)
	pos, cell, next := 0, 0, 0
	for pos < len(line) {
		if cell >= next {
			ix.bytes, ix.cells, next = append(ix.bytes, pos), append(ix.cells, cell), cell+indexStep
		}
		end := min(len(line), pos+next-cell)
		run := pos
		for run < end && line[run] >= 0x20 && line[run] < 0x7f {
			run++
		}
		if run > pos {
			cell, pos, state = cell+run-pos, run, 0
			continue
		}
		_, width, n, nx := ansi.DecodeSequence(line[pos:], state, parser)
		pos, cell, state = pos+n, cell+width, nx
	}
	ix.total = cell
	return ix
}

// slice is the part of line from the last mark at or before cell from to
// the first one at or after cell to, with the byte and the cell it starts
// at.
func (ix *cellIndex) slice(line string, from, to int) (text string, off, cell int) {
	k := max(sort.Search(len(ix.cells), func(i int) bool { return ix.cells[i] > from })-1, 0)
	end := len(line)
	if j := sort.Search(len(ix.cells), func(i int) bool { return ix.cells[i] >= to }); j < len(ix.cells) {
		end = ix.bytes[j]
	}
	return line[ix.bytes[k]:end], ix.bytes[k], ix.cells[k]
}

// cellAt is the cell of line where byte off is.
func (ix *cellIndex) cellAt(line string, off int) int {
	k := max(sort.Search(len(ix.bytes), func(i int) bool { return ix.bytes[i] > off })-1, 0)
	return ix.cells[k] + displayWidth(line[ix.bytes[k]:off])
}

// thousands writes n with a comma between each three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
