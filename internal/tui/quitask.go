package tui

import tea "charm.land/bubbletea/v2"

// quitDialog asks whether to quit, so that a stray q or ctrl+c does not.
type quitDialog struct{}

// quitText is what the dialog asks.
const quitText = "Quit pigeon?"

// key quits on y or enter, and stays on n or esc.
func (quitDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "y", "enter":
		return m.closeDialog().quitNow()
	case "n", "esc":
		m = m.closeDialog()
	}
	return m, nil
}

func (quitDialog) question() string { return quitText }

// answers are the keys that answer the question.
func (quitDialog) answers() []string { return yesNo }

func (d quitDialog) view(st styles, _ int) (string, []string) {
	return "Quit", []string{"", " " + quitText, "", hintLine(st, d.context(), "   ")}
}

func (quitDialog) typing() bool { return false }

func (quitDialog) context() string { return "quit" }

func (quitDialog) caret() *tea.Cursor { return nil }
