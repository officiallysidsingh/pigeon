package tui

import (
	"fmt"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// timeZone is the zone message times are shown in.
type timeZone = *time.Location

// streamView is a stream's messages as lines. Each message is drawn once,
// when it arrives, and its lines are kept until the window forgets it, so
// that a new message costs only its own drawing; only the lines in view
// are given to the pager.
type streamView struct {
	lines   []string   // each kept message's lines: a blank line, a header, its JSON
	meta    []lineMeta // how wide each of the lines is, and where the cells of a long one are
	counts  []int      // how many lines each kept message has, oldest first
	dropped string     // the line saying how many messages were forgotten, if any
	tail    []string   // how the stream ended, after the messages, as last fitted
	end     *failure   // how it ended, which the tail is drawn from
	gap     bool       // a blank line stands between the messages and the tail
	top     int        // the first line in view
	follow  bool       // the newest line stays in view
	h       int        // how many lines are in view
	pager   bodyView   // the lines in view
	// While wrapped, rows are the lines broken to the width w, with spans
	// saying where each row's text is, and rowCounts how many rows each
	// kept message has; lineBase is how many lines were forgotten before
	// the first one kept, so that the spans of the rest stay as they were.
	wrapped   bool
	w         int
	rows      []string
	spans     []span
	rowCounts []int
	lineBase  int
	// While a search is on, query is its text, matches where it was found
	// in the kept lines (their line numbers count from the first line ever
	// kept, as the spans do) and cur the one in hand.
	query   string
	matches []match
	cur     int
}

// newStreamView is the view of a stream with no messages, following.
func newStreamView() streamView { return streamView{follow: true, pager: newBody(nil)} }

// entryLines draws the n-th message: a header with its number, time and
// direction, then its JSON indented under it.
func entryLines(st styles, zone timeZone, n int, msg core.StreamMessage) []string {
	mark, look := "↓", st.received
	if msg.Direction == core.DirectionSent {
		mark, look = "↑", st.sent
	}
	head := look.Render(fmt.Sprintf("#%d", n)) + "  " + st.stamp.Render(msg.At.In(zone).Format("15:04:05.000")) + "  " +
		look.Render(mark)
	out := []string{"", head}
	for _, l := range streamMessageLines(st, msg.JSON) {
		out = append(out, "  "+l)
	}
	return out
}

// streamMessageLines is a message's JSON indented and coloured; one larger
// than maxDisplayMessage is cut there, left as it is, and says so.
func streamMessageLines(st styles, text string) []string {
	if len(text) <= maxDisplayMessage {
		return jsonLines(st, text)
	}
	cut := maxDisplayMessage
	for !utf8.RuneStart(text[cut]) {
		cut--
	}
	note := "… message truncated for display (" + core.FormatSize(int64(len(text))) + ")"
	return append(bodyText(text[:cut]), st.dim.Render(note))
}

// push adds a message's lines, forgets the lines of the drop oldest, and
// notes that dropped messages are forgotten in all.
func (v streamView) push(st styles, entry []string, drop, dropped int) streamView {
	v = v.findIn(entry)
	if v.wrapped {
		rows, spans := wrapLines(st, entry, v.w, v.lineBase+len(v.lines))
		v.rows, v.spans, v.rowCounts = append(v.rows, rows...), append(v.spans, spans...), append(v.rowCounts, len(rows))
	}
	v.lines = append(v.lines, entry...)
	for _, l := range entry {
		v.meta = append(v.meta, metaOf(l))
	}
	v.counts = append(v.counts, len(entry))
	for range drop {
		n := v.counts[0]
		v.lines, v.meta, v.counts, v.lineBase = v.lines[n:], v.meta[n:], v.counts[1:], v.lineBase+n
		gone := n
		if v.wrapped {
			gone = v.rowCounts[0]
			v.rows, v.spans, v.rowCounts = v.rows[gone:], v.spans[gone:], v.rowCounts[1:]
		}
		v.top = max(v.top-gone, 0)
	}
	v = v.forgetMatches()
	if dropped > 0 {
		v.dropped = st.dim.Render(fmt.Sprintf("%d earlier messages dropped", dropped))
	}
	return v
}

// findIn adds the matches of the search in entry, the lines of a message
// about to be kept.
func (v streamView) findIn(entry []string) streamView {
	if v.query != "" {
		v.matches = append(v.matches, offsetMatches(findMatches(plainLines(entry), v.query), v.lineBase+len(v.lines))...)
	}
	return v
}

// forgetMatches drops the matches in lines no longer kept, keeping the one
// in hand where it is, or the nearest.
func (v streamView) forgetMatches() streamView {
	i := firstFrom(v.matches, v.lineBase)
	v.matches = v.matches[i:]
	v.cur = max(min(v.cur-i, len(v.matches)-1), 0)
	return v
}

// offsetMatches is matches with n more on each line number.
func offsetMatches(matches []match, n int) []match {
	for i := range matches {
		matches[i].line += n
	}
	return matches
}

// reveal scrolls the view to show mt: to the middle of the view if its row
// is out of it, and sideways if the match is out of the cells shown. Having
// scrolled, the view no longer follows the newest line unless it is at the
// end.
func (v streamView) reveal(mt match) streamView {
	row := v.fromFlat(mt.line - v.lineBase)
	if v.wrapped {
		row = v.fromFlat(rowOfMatch(v.spans, mt, 0))
	}
	if row < v.top || row >= v.top+v.h {
		v.top = row - v.h/2
	}
	bottom := max(v.size()-v.h, 0)
	v.top = max(min(v.top, bottom), 0)
	v.follow = v.top == bottom
	if !v.wrapped {
		at, width := textCells(ansi.Strip(v.lines[mt.line-v.lineBase]), mt)
		v.pager.left = leftFor(at, width, v.pager.left, v.pager.w)
	}
	return v
}

// ending notes how the stream ended, to be said after the messages, after
// a blank line when there are any. The lines are drawn when the view is
// fitted, so that they are wrapped to the pane as wide as it is then.
func (v streamView) ending(f failure, messages bool) streamView {
	v.end, v.gap = &f, messages
	return v
}

// tailLines are the lines saying how the stream ended, w cells wide.
func (v streamView) tailLines(st styles, w int) []string {
	if v.end == nil {
		return nil
	}
	lines := endingLines(st, *v.end, w)
	if len(lines) > 0 && v.gap {
		lines = append([]string{""}, lines...)
	}
	return lines
}

// size is how many lines the view has: the note on dropped messages, the
// messages, with no blank line before the first unless the note is there,
// and the ending.
func (v streamView) size() int {
	n := len(v.flat()) + len(v.tail)
	switch {
	case v.dropped != "":
		n++
	case len(v.flat()) > 0:
		n--
	}
	return n
}

// line is line i of the view.
func (v streamView) line(i int) string {
	switch {
	case v.dropped != "" && i == 0:
		return v.dropped
	case v.dropped != "":
		i--
	case len(v.flat()) > 0:
		i++
	}
	if i < len(v.flat()) {
		return v.flat()[i]
	}
	return v.tail[i-len(v.flat())]
}

// tall reports whether the view has more lines than it shows, and a
// message to say which are in view.
func (v streamView) tall() bool { return v.size() > v.h && len(v.counts) > 0 }

// messageAt is which of the kept messages line i of the view belongs to,
// the first for the note on dropped messages and the last for the ending.
func (v streamView) messageAt(i int) int {
	switch {
	case v.dropped != "":
		i--
	case len(v.flat()) > 0:
		i++
	}
	counts, n := v.flatCounts(), 0
	for n < len(counts)-1 && i >= counts[n] {
		i -= counts[n]
		n++
	}
	return n
}

// flat is the lines the view scrolls: the rows the kept lines wrap to while
// they are wrapped, or else the lines.
func (v streamView) flat() []string {
	if v.wrapped {
		return v.rows
	}
	return v.lines
}

// flatCounts is how many of flat each kept message has.
func (v streamView) flatCounts() []int {
	if v.wrapped {
		return v.rowCounts
	}
	return v.counts
}

// flatIndex is the place in flat of line i of the view, and fromFlat the
// reverse: the view has the note on dropped messages before the messages,
// or else leaves out the blank line before the first.
func (v streamView) flatIndex(i int) int {
	switch {
	case v.dropped != "":
		return i - 1
	case len(v.flat()) > 0:
		return i + 1
	}
	return i
}

func (v streamView) fromFlat(f int) int {
	switch {
	case v.dropped != "":
		return f + 1
	case len(v.flat()) > 0:
		return f - 1
	}
	return f
}

// lineAt is the kept line that line i of the view is of, or is nearest to.
func (v streamView) lineAt(i int) int {
	f := max(min(v.flatIndex(i), len(v.flat())-1), 0)
	if v.wrapped && len(v.spans) > 0 {
		return v.spans[f].line - v.lineBase
	}
	return f
}

// rowOf is the line of the view that shows the start of the kept line.
func (v streamView) rowOf(line int) int {
	if !v.wrapped {
		return max(v.fromFlat(line), 0)
	}
	f := sort.Search(len(v.spans), func(i int) bool { return v.spans[i].line-v.lineBase >= line })
	return max(v.fromFlat(f), 0)
}

// layout wraps the kept lines to w cells, or stops wrapping them, keeping
// the line at the top where it was. It does nothing when they are laid out
// so already.
func (v streamView) layout(st styles, w int, wrap bool) streamView {
	wrap = wrap && w >= minWrap
	if wrap == v.wrapped && (!wrap || w == v.w) {
		return v
	}
	line := v.lineAt(v.top)
	v.wrapped, v.w = wrap, w
	v.rows, v.spans, v.rowCounts = nil, nil, nil
	if wrap {
		at := 0
		for _, c := range v.counts {
			rows, spans := wrapLines(st, v.lines[at:at+c], w, v.lineBase+at)
			v.rows, v.spans, v.rowCounts = append(v.rows, rows...), append(v.spans, spans...), append(v.rowCounts, len(rows))
			at += c
		}
	}
	if v.flatIndex(v.top) >= 0 { // the note on dropped messages, at the very top, stays there
		v.top = v.rowOf(line)
	}
	return v
}

// spanAt is where in its kept line the text of line i of the view is; the
// note on dropped messages, the blank lines and the ending are of none.
func (v streamView) spanAt(i int) span {
	f := v.flatIndex(i)
	switch {
	case f < 0 || f >= len(v.flat()):
		return span{-1, 0, -1}
	case v.wrapped:
		return v.spans[f]
	}
	return span{v.lineBase + f, 0, -1}
}

// metaAt is what is known of line i of the view: kept for a line of a
// message, and measured, as they are short, for any other line and for a row
// of one that is wrapped.
func (v streamView) metaAt(i int) lineMeta {
	if f := v.flatIndex(i); !v.wrapped && f >= 0 && f < len(v.meta) {
		return v.meta[f]
	}
	return metaOf(v.line(i))
}

// fit shows h lines w cells wide: the newest when following, and gives
// them to the pager. The lines are wrapped to w when wrap is set.
func (v streamView) fit(st styles, w, h int, wrap bool) streamView {
	v = v.layout(st, w, wrap)
	v.h = h
	v.tail = v.tailLines(st, w)
	bottom := max(v.size()-h, 0)
	v.top = min(v.top, bottom)
	if v.follow {
		v.top = bottom
	}
	shown := make([]string, 0, max(h, 0))
	spans := make([]span, 0, max(h, 0))
	meta := make([]lineMeta, 0, max(h, 0))
	for i := v.top; i < min(v.top+h, v.size()); i++ {
		shown, spans, meta = append(shown, v.line(i)), append(spans, v.spanAt(i)), append(meta, v.metaAt(i))
	}
	left := v.pager.left // the lines in view stay where sideways scrolling put them
	v.pager = bodyOf(shown, meta)
	v.pager.left, v.pager.spans, v.pager.matches, v.pager.cur = left, spans, v.matches, v.cur
	v.pager = v.pager.resize(w, h)
	return v
}

// scroll moves the view as how says. Scrolling up stops following the
// newest message; reaching the end follows it again. Left and right
// scroll the lines in view sideways.
func (v streamView) scroll(how string) streamView {
	bottom := max(v.size()-v.h, 0)
	switch how {
	case "up":
		v.top--
	case "down":
		v.top++
	case "pgup":
		v.top -= v.h
	case "pgdown":
		v.top += v.h
	case "top":
		v.top = 0
	case "bottom":
		v.top = bottom
	default:
		v.pager = v.pager.scroll(how)
		return v
	}
	v.top = max(min(v.top, bottom), 0)
	v.follow = v.top == bottom
	return v
}

// streamBody is what the response pane shows of a stream: its tabs, then
// the messages, or the headers or trailers once it has ended.
func (m Model) streamBody() []string {
	r := m.resp
	rows := r.stream.view.pager.View(m.st)
	switch {
	case r.tab > 0:
		rows = r.view.pages[r.tab].View(m.st)
	case r.stream.view.size() == 0 && r.stream.phase == streamEnded:
		rows = []string{m.st.dim.Render("No messages.")}
	case r.stream.view.size() == 0:
		rows = m.noMessagesYet()
	}
	out := []string{m.responseTabs()}
	for _, l := range rows {
		out = append(out, " "+l)
	}
	return out
}

// noMessagesYet is what a stream with no messages shows while it goes on:
// that, and the keys that work on it while it is open, wrapped to the pane.
func (m Model) noMessagesYet() []string {
	text := "No messages yet."
	switch {
	case m.resp.stream.phase != streamOpen:
	case canWrite(m):
		message := "the message above"
		if m.expanded {
			message = "the message" // the request pane is not in view
		}
		text += " " + keyFor(actSend) + " sends " + message + " · " + keyFor(actCloseSend) + " finishes sending · " +
			keyFor(actCancel) + " cancels"
	default:
		text += " " + keyFor(actCancel) + " cancels"
	}
	var out []string
	for _, l := range wrapWords(text, m.layout.Response.W-3) {
		out = append(out, m.st.dim.Render(l))
	}
	return out
}

// streamStatus is the response pane's title for a stream: streaming and
// how many messages, closing, or how it ended.
func (m Model) streamStatus() string {
	st := m.resp.stream
	n := fmt.Sprintf("%d messages", st.win.Total())
	switch {
	case st.phase == streamOpen:
		return m.st.busy.Render("streaming") + m.st.dim.Render(" · "+n)
	case st.phase == streamClosing:
		return m.st.busy.Render("closing…")
	case m.resp.failure().failed() && explain(m.resp.failure()).note:
		return m.st.busy.Render("cancelled") + m.st.dim.Render(" · "+n)
	case m.resp.res.GRPC != nil:
		return m.st.codeStyle(m.resp.res).Render(clean(m.resp.res.GRPC.Code)) +
			m.st.dim.Render(" · "+n+" · "+core.FormatDuration(m.resp.res.Duration))
	}
	return m.st.dim.Render("ended · " + n)
}
