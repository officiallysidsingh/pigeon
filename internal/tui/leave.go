package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// leaveQuestion is what the interface asks before leaving an open stream.
const leaveQuestion = "A stream is open. Cancel it? y/n"

// leave does p once the stream is done with: with a stream open it asks
// whether to cancel it; while the stream is finishing p waits, replacing
// what waited before; otherwise p runs now.
func (m Model) leave(p pendingAction) (Model, tea.Cmd) {
	switch {
	case m.finishing():
		m.resp.stream.pending = p
		return m, nil
	case m.resp.stream.phase == streamOpen:
		return m.ask(leaveDialog{then: p}), nil
	}
	return p.run(m)
}

// affects reports whether c changes the open request, or something it is
// in; a copy of it changes neither.
func (m Model) affects(c changeSpec) bool {
	return m.open != nil && !c.copies && (under(m.open.ref, c.target) || under(m.open.ref, c.removes))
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
type leaveDialog struct{ then pendingAction }

func (d leaveDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	switch {
	case msg.String() != "y":
		if d.then.back != nil {
			m, _ = m.openDialog(d.then.back)
		}
		return m, nil
	case m.resp.stream.phase != streamOpen:
		return m.leave(d.then)
	}
	m.resp.stream.pending = d.then
	return m.cancelStream()
}

// question is what the dialog asks.
func (leaveDialog) question() string { return leaveQuestion }

// answers are the keys that answer the question.
func (leaveDialog) answers() []string { return yesNo }

func (leaveDialog) view(st styles, _ int) (string, []string) {
	return "Open stream", []string{"", " " + leaveQuestion, "", hintLine(st, "leave", "   ")}
}

func (leaveDialog) typing() bool { return false }

func (leaveDialog) context() string { return "leave" }

func (leaveDialog) caret() *tea.Cursor { return nil }

// dropPendingOnOpen drops what waits for the stream when it works on the
// open request, which has gone, and says so.
func (m *Model) dropPendingOnOpen() { m.resp.stream.pending = m.forGone(m.resp.stream.pending) }

// forGone is p, or nothing, said in the footer, when p works on the open
// request, which has gone.
func (m *Model) forGone(p pendingAction) pendingAction {
	if !p.needsOpen {
		return p
	}
	m.message = "the request was removed, so what waited for its stream was dropped"
	return pendingAction{}
}

// answerForGone closes a leave question about the open request, which has
// gone and whose stream was abandoned. What it would have done on the
// request is dropped, saying so; quitting or opening another request no
// longer needs asking and goes on.
func (m *Model) answerForGone() tea.Cmd {
	d, ok := m.dlg.(leaveDialog)
	if !ok {
		return nil
	}
	*m = m.closeDialog()
	p := m.forGone(d.then)
	if p.run == nil {
		return nil
	}
	var cmd tea.Cmd
	*m, cmd = p.run(*m)
	return cmd
}
