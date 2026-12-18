package tui

import (
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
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
	// meta says how wide each of the lines is, and has the cell index of
	// those too long to be walked at every frame; it is of the lines, and
	// stands for the rows while they are the lines.
	meta []lineMeta
	// measure is how wide a row is, and probe is told how many bytes of a
	// line are looked at to draw one row of it: a test counts both.
	measure func(string) int
	probe   func(int)
}

// newBody is the view of lines, scrolled to the top left, not wrapped yet.
func newBody(lines []string) bodyView {
	meta := make([]lineMeta, len(lines))
	for i, l := range lines {
		meta[i] = metaOf(l)
	}
	return bodyOf(lines, meta)
}

// bodyOf is newBody for lines whose widths and indexes are known already.
func bodyOf(lines []string, meta []lineMeta) bodyView {
	b := bodyView{lines: lines, rows: lines, meta: meta, measure: displayWidth}
	for _, m := range meta {
		b.maxW = max(b.maxW, m.width)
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
// covers. A line with an index is not walked from its start.
func (b bodyView) matchCells(mt match) (at, width int) {
	line := b.lines[mt.line]
	if ix := b.meta[mt.line].ix; ix != nil {
		at = ix.cellAt(line, mt.start)
		return at, ix.cellAt(line, mt.end) - at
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
// the stretch that holds the cells in view, with the colour in force at its
// start. It says at which cell of the row that part starts, how wide the
// whole row is (not for a wrapped row) and at which byte of the row's text,
// without its colours, the part starts.
func (b bodyView) window(i int) (text string, cell, total, base int) {
	row := b.rows[i]
	defer func() { b.saw(len(text)) }()
	from := b.spanOf(i).from // not 0 for a row of a wrapped line a stream gave
	if b.wrapped {
		return row, 0, 0, from
	}
	m := b.meta[i]
	if m.ix == nil {
		return row, 0, m.width, from
	}
	text, base, cell = m.ix.slice(row, b.left, b.left+b.w+1)
	return text, cell, m.width, base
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
		out.WriteString(cellsBetween(row, at, h.from))
		out.WriteString(st.mark(ansi.Strip(cellsBetween(row, h.from, h.to)), h.current))
		at = h.to
	}
	out.WriteString(cellsBetween(row, at, displayWidth(row)))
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
	row := markCells(st, cells(text, left-cell0, w), shifted(hits, left, w))
	if total > left+w {
		row = firstCells(row, w-1) + st.dim.Render("…")
	}
	if left > 0 && total > left {
		row = st.dim.Render("…") + fromCell(row, 1)
	}
	return row
}

// cells is the n cells of text from the from-th on, exactly n wide, in one
// pass that goes no further than it must: a wide character that the cut
// would split is a space, as fromCell and firstCells make it. The colour in
// force at the first cell is set, and none is left set after the last.
func cells(text string, from, n int) string {
	c := &cutter{from: from, n: n}
	parser := ansi.NewParser()
	for rest := text; rest != "" && c.put < n; {
		rest = rest[c.next(rest, parser):]
	}
	if c.state != "" {
		c.out.WriteString(ansi.ResetStyle)
	}
	return c.out.String() + strings.Repeat(" ", n-c.put)
}

// cutter is cells at work: what it has written, the colour in force, the cell
// of the text it is at and how many cells it has put out.
type cutter struct {
	out       strings.Builder
	state     string
	from, n   int
	cell, put int
}

// next goes past the start of rest, putting it out if it is in view, and
// says how many bytes it went past.
func (c *cutter) next(rest string, parser *ansi.Parser) int {
	if k := c.run(rest); k > 0 {
		return k
	}
	seq, width := nextCell(rest, parser)
	switch {
	case seq[0] == ansi.ESC:
		c.state = trackSGR(c.state, seq)
		if c.put > 0 {
			c.out.WriteString(seq)
		}
	case c.cell+width <= c.from:
		c.cell += width
	case c.cell < c.from: // half a wide character is in view: a space is
		c.start()
		c.out.WriteString(strings.Repeat(" ", c.cell+width-c.from))
		c.put += c.cell + width - c.from
		c.cell += width
	case c.put+width > c.n:
		return len(rest)
	default:
		c.start()
		c.out.WriteString(seq)
		c.cell, c.put = c.cell+width, c.put+width
	}
	return len(seq)
}

// run goes past, and puts out when it is in view, a run of ASCII.
func (c *cutter) run(rest string) int {
	if c.cell < c.from {
		k := asciiRun(rest, c.from-c.cell)
		c.cell += k
		return k
	}
	k := asciiRun(rest, c.n-c.put)
	if k > 0 {
		c.start()
		c.out.WriteString(rest[:k])
		c.cell, c.put = c.cell+k, c.put+k
	}
	return k
}

// start sets the colour in force before the first cell put out.
func (c *cutter) start() {
	if c.put == 0 {
		c.out.WriteString(c.state)
	}
}

// nextCell is the first escape sequence of s, with no width, or else its
// first character as the terminal draws it, which is a grapheme cluster, with
// its width in cells, as displayWidth counts it.
func nextCell(s string, parser *ansi.Parser) (seq string, width int) {
	if s[0] != ansi.ESC {
		seq, _, _, _ = uniseg.FirstGraphemeClusterInString(s, -1)
		return seq, ansi.StringWidth(seq) // not the cluster's own width, which differs for an emoji style
	}
	seq, _, _, _ = ansi.DecodeSequence(s, 0, parser)
	return seq, 0
}

// asciiRun is how many bytes at the start of s, no more than limit, are
// printable ASCII that nothing follows to join to: the last of them is left
// out when a character that may extend it comes next, so that it is decoded
// with that character.
func asciiRun(s string, limit int) int {
	run := 0
	for run < limit && run < len(s) && s[run] >= 0x20 && s[run] < 0x7f {
		run++
	}
	if run > 0 && run < len(s) && s[run] >= 0x80 {
		run--
	}
	return run
}

// trackSGR is the colour in force after seq, given that in force before it:
// the escapes that set it since the last reset.
func trackSGR(state, seq string) string {
	if len(seq) < 3 || seq[1] != '[' || seq[len(seq)-1] != 'm' {
		return state
	}
	if p := seq[2 : len(seq)-1]; p == "" || p == "0" {
		return ""
	}
	return state + seq
}

// indexMin is how long, in bytes, a line is when it is given a cell index
// and is drawn from it: a few marks' worth.
const (
	indexMin  = 2 * indexStep
	indexStep = 4096
)

// lineMeta is what is known of a line without walking it: how wide it is,
// and, when it is long, where its cells are.
type lineMeta struct {
	width int
	ix    *cellIndex
}

// metaOf measures line, walking it once, and indexes it when it is long.
func metaOf(line string) lineMeta {
	if len(line) <= indexMin {
		return lineMeta{width: displayWidth(line)}
	}
	ix := buildIndex(line)
	return lineMeta{width: ix.total, ix: ix}
}

// cellIndex says where in a long line its cells are, so that any stretch of
// it can be drawn from the nearest mark instead of from its start. A mark is
// set every indexStep cells, at the first character boundary there, and has
// the byte of the line, the byte of its text without colours, the cell, and
// the colour in force there.
type cellIndex struct {
	total               int
	bytes, plain, cells []int
	sgr                 []string
}

// indexBuilder is buildIndex's place in the line.
type indexBuilder struct {
	ix               *cellIndex
	line, state      string
	pos, plain, cell int
	next             int
	parser           *ansi.Parser
}

// buildIndex indexes line, which is walked once.
func buildIndex(line string) *cellIndex {
	b := &indexBuilder{ix: &cellIndex{}, line: line, parser: ansi.NewParser()}
	for b.pos < len(line) {
		b.mark()
		b.step()
	}
	b.ix.total = b.cell
	return b.ix
}

// mark sets a mark here when the next is due.
func (b *indexBuilder) mark() {
	if b.cell < b.next {
		return
	}
	ix := b.ix
	ix.bytes, ix.plain, ix.cells = append(ix.bytes, b.pos), append(ix.plain, b.plain), append(ix.cells, b.cell)
	ix.sgr = append(ix.sgr, b.state)
	b.next = b.cell + indexStep
}

// step goes past a run of ASCII, a character, or an escape.
func (b *indexBuilder) step() {
	if k := asciiRun(b.line[b.pos:], b.next-b.cell); k > 0 {
		b.pos, b.plain, b.cell = b.pos+k, b.plain+k, b.cell+k
		return
	}
	seq, width := nextCell(b.line[b.pos:], b.parser)
	b.pos += len(seq)
	if seq[0] == ansi.ESC {
		b.state = trackSGR(b.state, seq)
		return
	}
	b.plain, b.cell = b.plain+len(seq), b.cell+width
}

// slice is the part of line from the last mark at or before cell from to
// the first one at or after cell to, led by the colour in force at the
// first, with the byte of the text without colours and the cell it starts
// at.
func (ix *cellIndex) slice(line string, from, to int) (text string, plain, cell int) {
	k := max(sort.Search(len(ix.cells), func(i int) bool { return ix.cells[i] > from })-1, 0)
	end := len(line)
	if j := sort.Search(len(ix.cells), func(i int) bool { return ix.cells[i] >= to }); j < len(ix.cells) {
		end = ix.bytes[j]
	}
	return ix.sgr[k] + line[ix.bytes[k]:end], ix.plain[k], ix.cells[k]
}

// cellAt is the cell of line where byte off of its text without colours is.
func (ix *cellIndex) cellAt(line string, off int) int {
	k := max(sort.Search(len(ix.plain), func(i int) bool { return ix.plain[i] > off })-1, 0)
	end := len(line)
	if k+1 < len(ix.bytes) {
		end = ix.bytes[k+1]
	}
	text := ansi.Strip(line[ix.bytes[k]:end])
	return ix.cells[k] + displayWidth(text[:min(off-ix.plain[k], len(text))])
}

// thousands writes n with a comma between each three digits.
func thousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
