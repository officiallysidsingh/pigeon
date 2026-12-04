package tui

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// timeZone is the zone message times are shown in.
type timeZone = *time.Location

// streamView is a stream's messages as lines. Each message is drawn once,
// when it arrives, and its lines are kept until the window forgets it, so
// that a new message costs only its own drawing; only the lines in view
// are given to the pager.
type streamView struct {
	lines   []string // each kept message's lines: a blank line, a header, its JSON
	counts  []int    // how many lines each kept message has, oldest first
	dropped string   // the line saying how many messages were forgotten, if any
	tail    []string // how the stream ended, after the messages, as last fitted
	end     *failure // how it ended, which the tail is drawn from
	gap     bool     // a blank line stands between the messages and the tail
	top     int      // the first line in view
	follow  bool     // the newest line stays in view
	h       int      // how many lines are in view
	pager   bodyView // the lines in view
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
	v.lines = append(v.lines, entry...)
	v.counts = append(v.counts, len(entry))
	for range drop {
		n := v.counts[0]
		v.lines, v.counts = v.lines[n:], v.counts[1:]
		v.top = max(v.top-n, 0)
	}
	if dropped > 0 {
		v.dropped = st.dim.Render(fmt.Sprintf("%d earlier messages dropped", dropped))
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
	n := len(v.lines) + len(v.tail)
	switch {
	case v.dropped != "":
		n++
	case len(v.lines) > 0:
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
	case len(v.lines) > 0:
		i++
	}
	if i < len(v.lines) {
		return v.lines[i]
	}
	return v.tail[i-len(v.lines)]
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
	case len(v.lines) > 0:
		i++
	}
	n := 0
	for n < len(v.counts)-1 && i >= v.counts[n] {
		i -= v.counts[n]
		n++
	}
	return n
}

// fit shows h lines w cells wide: the newest when following, and gives
// them to the pager.
func (v streamView) fit(st styles, w, h int) streamView {
	v.h = h
	v.tail = v.tailLines(st, w)
	bottom := max(v.size()-h, 0)
	v.top = min(v.top, bottom)
	if v.follow {
		v.top = bottom
	}
	shown := make([]string, 0, max(h, 0))
	for i := v.top; i < min(v.top+h, v.size()); i++ {
		shown = append(shown, v.line(i))
	}
	left := v.pager.left // the lines in view stay where sideways scrolling put them
	v.pager = newBody(shown)
	v.pager.left = left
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
