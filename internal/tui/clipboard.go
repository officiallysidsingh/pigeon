package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
)

// systemClipboard writes text to the system clipboard.
var systemClipboard = clipboard.WriteAll

// copiedMsg reports a copy to the clipboard.
type copiedMsg struct{ err error }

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
// and tries the system clipboard with system too. The copy succeeds if
// either does; the terminal does not say whether OSC 52 worked, so it
// always counts as done.
func defaultClipboard(osc func(string) tea.Cmd, system func(string) error) func(string) tea.Cmd {
	return func(text string) tea.Cmd {
		return tea.Batch(osc(text), func() tea.Msg {
			_ = system(text) // OSC 52 was sent, so the copy counts as done either way
			return copiedMsg{}
		})
	}
}

// copyBody copies the response body as it came, formatted when it is
// JSON, but not made safe to draw.
func (m Model) copyBody() (Model, tea.Cmd) {
	if m.resp.stream.phase != streamNone || !m.resp.answered() {
		return m, nil
	}
	if !m.resp.view.text {
		m.fail(errNotText)
		return m, nil
	}
	return m, m.copy(m.resp.view.raw)
}

// gotCopied says whether the copy worked.
func (m Model) gotCopied(msg copiedMsg) Model {
	if msg.err != nil {
		m.fail(msg.err)
	} else {
		m.message = "copied"
	}
	return m
}

// toggleExpanded makes the response fill the window, or restores it.
func (m Model) toggleExpanded() Model {
	m.expanded = !m.expanded
	m.layout = ComputeLayout(m.width, m.height, m.expanded)
	return m
}
