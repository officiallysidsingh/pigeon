package tui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// errNoSystemClipboard is what writing the system clipboard says on a
// machine that has none.
var errNoSystemClipboard = errors.New("no system clipboard")

// noSystemClipboard reports whether this machine has no system clipboard
// to write.
func noSystemClipboard() bool { return clipboard.Unsupported }

// systemClipboard writes the system clipboard with write, unless missing
// says there is none.
func systemClipboard(missing func() bool, write func(string) error) func(string) error {
	return func(text string) error {
		if missing() {
			return errNoSystemClipboard
		}
		return write(text)
	}
}

// oscLimit is the most text, in bytes, sent to the terminal's clipboard
// with OSC 52: terminals drop or cut a longer escape, and it has to cross
// the connection whole.
const oscLimit = 100 << 10

// copiedMsg reports a copy of what the footer calls name, size bytes
// long. err is why it failed. With the default clipboard, system is why
// the system clipboard did not take it, and sent whether the terminal was
// asked to, which does not answer.
type copiedMsg struct {
	name   string
	size   int
	err    error
	system error
	sent   bool
}

// notText is what y says of a body that is not text.
const notText = "The body is not text, so it cannot be copied"

// clipboardOf is how the interface copies: with copy when it is set,
// otherwise with defaultClipboard.
func clipboardOf(copyText func(string) error) func(copyable) tea.Cmd {
	if copyText == nil {
		return defaultClipboard(tea.SetClipboard, systemClipboard(noSystemClipboard, clipboard.WriteAll))
	}
	return func(c copyable) tea.Cmd {
		return func() tea.Msg { return copiedMsg{name: c.name, err: copyText(c.text())} }
	}
}

// defaultClipboard copies, in a command, with the system clipboard,
// written by system, and with the terminal's OSC 52 escape, sent by osc.
// Text longer than oscLimit is not sent to the terminal. The terminal does
// not say whether OSC 52 worked, so the copy is sure only when the system
// clipboard took it.
func defaultClipboard(osc func(string) tea.Cmd, system func(string) error) func(copyable) tea.Cmd {
	return func(c copyable) tea.Cmd {
		return func() tea.Msg {
			text := c.text()
			done := copiedMsg{name: c.name, size: len(text), system: system(text), sent: len(text) <= oscLimit}
			report := func() tea.Msg { return done }
			if !done.sent {
				return report()
			}
			return tea.BatchMsg{osc(text), report}
		}
	}
}

// nothingToCopy is what y says on a tab that shows nothing to copy.
const nothingToCopy = "Nothing to copy"

// copyable is what y takes from a tab: what the footer calls it, whether
// there is any of it, and its text, which is built only when it is copied.
// refused is why it cannot be copied at all.
type copyable struct {
	name    string
	any     bool
	text    func() string
	refused string
}

// onTab is what the tab shown has to copy, as it shows it: the body or the
// gRPC message as it came, a Name: value line for each header or trailer,
// a line of JSON for each message of a stream that is kept, or how the
// checks and captures ended. There is
// nothing when no response is shown, and a body that is not text is
// refused. It builds no text: the footer asks it on every frame.
func (r response) onTab() copyable {
	if r.stream.phase == streamNone && !r.answered() {
		return copyable{}
	}
	label, _, _ := strings.Cut(r.view.labels[r.tab], " ")
	raw := func() string { return r.view.raw }
	switch label {
	case "Headers":
		return pairsCopy("header", r.headers())
	case "Trailers":
		return pairsCopy("trailer", r.res.GRPC.Trailers)
	case testsLabel:
		return testsCopy(r.res)
	case "Messages":
		return r.messagesCopy()
	case "Message":
		return copyable{name: "the message", any: r.view.raw != "", text: raw}
	}
	c := copyable{name: "the body", any: r.view.raw != "", text: raw}
	switch {
	case !r.view.text:
		c.refused = notText
	case r.res.REST.Truncated:
		c.name = "the first " + maxBodyLimit + " of the body"
	}
	return c
}

// headers are the headers of the response shown.
func (r response) headers() []core.Pair {
	if r.res.REST != nil {
		return r.res.REST.Headers
	}
	return r.res.GRPC.Headers
}

// pairsCopy is the lines of a Headers or Trailers tab, as drawn.
func pairsCopy(noun string, pairs []core.Pair) copyable {
	return copyable{name: plural(len(pairs), noun), any: len(pairs) > 0,
		text: func() string { return strings.Join(headerLines(pairs), "\n") }}
}

// messagesCopy is the messages of the stream shown: those the window
// keeps of a stream of this session, which may be only the last of them,
// or those recorded with a history entry.
func (r response) messagesCopy() copyable {
	if r.stream.phase == streamNone {
		msgs := r.res.GRPC.Messages
		return copyable{name: plural(len(msgs), "message"), any: len(msgs) > 0,
			text: func() string { return copiedLines(msgs) }}
	}
	win := r.stream.win
	kept, total := win.Total()-win.Dropped(), win.Total()
	name := plural(kept, "message")
	if kept < total {
		name = fmt.Sprintf("the last %d of %d messages", kept, total)
	}
	return copyable{name: name, any: kept > 0, text: func() string { return copiedLines(win.Messages()) }}
}

// copiedMessage is a message of a stream as y copies it.
type copiedMessage struct {
	Direction core.Direction  `json:"direction"`
	At        time.Time       `json:"at"`
	Message   json.RawMessage `json:"message"`
}

// copiedLines is one line of JSON for each of msgs: its direction, its
// time in UTC and the message, which is a string when it is not JSON
// itself.
func copiedLines(msgs []core.StreamMessage) string {
	lines := make([]string, len(msgs))
	for i, msg := range msgs {
		body := json.RawMessage(msg.JSON)
		if !json.Valid(body) {
			body, _ = json.Marshal(msg.JSON) // a string always marshals
		}
		line, _ := json.Marshal(copiedMessage{Direction: msg.Direction, At: msg.At.UTC(), Message: body}) // valid JSON: see above
		lines[i] = string(line)
	}
	return strings.Join(lines, "\n")
}

// copyTab copies what the tab shown has to copy, and says so when that is
// nothing or cannot be copied.
func (m Model) copyTab() (Model, tea.Cmd) {
	c := m.resp.onTab()
	switch {
	case c.refused != "":
		m.message, m.failed = c.refused, true
		return m, nil
	case !c.any:
		m.message = nothingToCopy
		return m, nil
	}
	return m, m.copy(c)
}

// gotCopied says what was copied, once the clipboard took it, or why it
// could not be. When only the terminal was asked it says no more than
// that, and when the text was too long to ask it, that nothing was copied.
func (m Model) gotCopied(msg copiedMsg) Model {
	why := "the system clipboard could not be written"
	if errors.Is(msg.system, errNoSystemClipboard) {
		why = "no system clipboard"
	}
	switch {
	case msg.err != nil:
		m.message, m.failed = "Could not copy: "+clean(msg.err.Error()), true
	case msg.system == nil:
		m.message = "Copied " + msg.name
	case !msg.sent:
		m.message, m.failed = "Too large to send to the terminal's clipboard ("+core.FormatSize(int64(msg.size))+"); "+why, true
	default:
		m.message = "Sent " + msg.name + " to the terminal (OSC 52); " + why
	}
	return m
}

// toggleExpanded makes the response fill the window, or restores it.
func (m Model) toggleExpanded() Model {
	m.expanded = !m.expanded
	m.layout = ComputeLayout(m.width, m.height, m.expanded)
	return m
}
