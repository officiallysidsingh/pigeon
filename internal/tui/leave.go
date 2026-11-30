package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// leaveQuestion is what the interface asks before leaving an open stream.
const leaveQuestion = "A stream is open. Cancel it? y/n"

// leave asks whether to cancel the open stream before doing then. While
// the stream is closing it does nothing: then is already waiting.
func (m Model) leave(then afterSave) (Model, tea.Cmd) {
	if m.resp.stream.phase == streamOpen {
		m = m.openDialog(leaveDialog{then: then})
	}
	return m, nil
}

// affects reports whether c changes the open request, or something it is
// in.
func (m Model) affects(c changeSpec) bool {
	return m.open != nil && (under(m.open.ref, c.target) || under(m.open.ref, c.removes))
}

// under reports whether above is ref, or a container of ref; nothing is
// under an empty above.
func under(ref, above store.Ref) bool {
	_, ok := ref.Rebase(above, above)
	return ok
}

// leaveDialog asks before leaving an open stream to do then. On y the
// stream is cancelled, its last events are read and it is recorded; then
// is done after that.
type leaveDialog struct{ then afterSave }

func (d leaveDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	switch {
	case msg.String() != "y":
		return m, nil
	case !m.streaming():
		return d.then(m)
	}
	m.resp.stream.then = d.then
	return m.cancelStream()
}

// question is what the dialog asks.
func (leaveDialog) question() string { return leaveQuestion }

func (leaveDialog) view(st styles, _ int) (string, []string) {
	return "Open stream", []string{"", " " + leaveQuestion, "", hintLine(st, "leave", "   ")}
}

func (leaveDialog) typing() bool { return false }

func (leaveDialog) context() string { return "leave" }

func (leaveDialog) caret() *tea.Cursor { return nil }
