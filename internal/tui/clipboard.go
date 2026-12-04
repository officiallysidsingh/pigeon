package tui

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// systemClipboard writes text to the system clipboard.
var systemClipboard = clipboard.WriteAll

// copiedMsg reports a copy to the clipboard: why it failed, or, with
// unsure, that only the terminal was asked to copy, which does not answer.
type copiedMsg struct {
	err    error
	unsure bool
}

// errNotText is what copying a body that is not text says.
var errNotText = errors.New("the body is not text")

// clipboardOf is how the interface copies: with copy when it is set,
// otherwise with defaultClipboard.
func clipboardOf(copyText func(string) error) func(string) tea.Cmd {
	if copyText == nil {
		return defaultClipboard(tea.SetClipboard, systemClipboard)
	}
	return func(text string) tea.Cmd {
		return func() tea.Msg { return copiedMsg{err: copyText(text)} }
	}
}

// defaultClipboard copies with the terminal's OSC 52 escape, sent by osc,
// and with the system clipboard, written by system. The terminal does not
// say whether OSC 52 worked, so the copy is sure only when the system
// clipboard took it; it never counts as failed, since the terminal may
// have taken it.
func defaultClipboard(osc func(string) tea.Cmd, system func(string) error) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		return tea.Batch(osc(text), func() tea.Msg { return copiedMsg{unsure: system(text) != nil} })
	}
}

// nothingToCopy is what y says on a tab that shows nothing to copy.
const nothingToCopy = "Nothing to copy"

// copyable is what y takes from a tab: its text, and what the footer calls
// it.
type copyable struct{ text, name string }

// onTab is what the tab shown has to copy, as it shows it: the body or the
// gRPC message as it came, a Name: value line for each header or trailer,
// or a line of JSON for each message of a stream that is kept. There is
// nothing when no response is shown, and a body that is not text is
// refused.
func (r response) onTab() (copyable, error) {
	if r.stream.phase == streamNone && !r.answered() {
		return copyable{}, nil
	}
	label, _, _ := strings.Cut(r.view.labels[r.tab], " ")
	switch label {
	case "Headers":
		return pairsCopy("header", r.headers()), nil
	case "Trailers":
		return pairsCopy("trailer", r.res.GRPC.Trailers), nil
	case "Messages":
		return messagesCopy(r.messages()), nil
	case "Message":
		return copyable{text: r.view.raw, name: "the message"}, nil
	}
	if !r.view.text {
		return copyable{}, errNotText
	}
	return copyable{text: r.view.raw, name: "the body"}, nil
}

// headers are the headers of the response shown.
func (r response) headers() []core.Pair {
	if r.res.REST != nil {
		return r.res.REST.Headers
	}
	return r.res.GRPC.Headers
}

// messages are the messages of the stream shown: those the window keeps of
// a stream of this session, or those recorded with a history entry.
func (r response) messages() []core.StreamMessage {
	if r.stream.phase != streamNone {
		return r.stream.win.Messages()
	}
	return r.res.GRPC.Messages
}

// pairsCopy is the lines of a Headers or Trailers tab, as drawn.
func pairsCopy(noun string, pairs []core.Pair) copyable {
	return copyable{text: strings.Join(headerLines(pairs), "\n"), name: plural(len(pairs), noun)}
}

// copiedMessage is a message of a stream as y copies it.
type copiedMessage struct {
	Direction core.Direction  `json:"direction"`
	At        time.Time       `json:"at"`
	Message   json.RawMessage `json:"message"`
}

// messagesCopy is one line of JSON for each of msgs: its direction, its
// time and the message, which is a string when it is not JSON itself.
func messagesCopy(msgs []core.StreamMessage) copyable {
	lines := make([]string, len(msgs))
	for i, msg := range msgs {
		body := json.RawMessage(msg.JSON)
		if !json.Valid(body) {
			body, _ = json.Marshal(msg.JSON) // a string always marshals
		}
		line, _ := json.Marshal(copiedMessage{Direction: msg.Direction, At: msg.At, Message: body}) // valid JSON: see above
		lines[i] = string(line)
	}
	return copyable{text: strings.Join(lines, "\n"), name: plural(len(msgs), "message")}
}

// copyTab copies what the tab shown has to copy, and says so when that is
// nothing.
func (m Model) copyTab() (Model, tea.Cmd) {
	c, err := m.resp.onTab()
	switch {
	case err != nil:
		m.fail(err)
		return m, nil
	case c.text == "":
		m.message = nothingToCopy
		return m, nil
	}
	m.copying = c.name
	return m, m.copy(c.text)
}

// gotCopied says what was copied, once the clipboard took it, or why it
// could not be. When only the terminal was asked it says no more than
// that.
func (m Model) gotCopied(msg copiedMsg) Model {
	what := m.copying
	m.copying = ""
	switch {
	case msg.err != nil:
		m.message, m.failed = "Could not copy: "+clean(msg.err.Error()), true
	case msg.unsure:
		m.message = "Sent " + what + " to the terminal (OSC 52); no system clipboard"
	default:
		m.message = "Copied " + what
	}
	return m
}

// toggleExpanded makes the response fill the window, or restores it.
func (m Model) toggleExpanded() Model {
	m.expanded = !m.expanded
	m.layout = ComputeLayout(m.width, m.height, m.expanded)
	return m
}
