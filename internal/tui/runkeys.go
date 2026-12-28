package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// PaneRunner names the keys of the results of a run while they fill the
// window, whichever pane has the focus below them.
const PaneRunner Pane = 4

// runMove is the handler that moves the selection by what by says.
func runMove(by func(Model) int) handler {
	return func(m Model) (Model, tea.Cmd) {
		m.run = m.run.move(by(m))
		return m, nil
	}
}

// followRun selects the newest result, and each that comes after it.
func (m Model) followRun() (Model, tea.Cmd) {
	m.run.moved, m.run.sel = false, max(len(m.run.lines)-1, 0)
	return m, nil
}

func (m Model) toggleRunFailures() (Model, tea.Cmd) {
	m.run = m.run.toggleFailures()
	return m, nil
}

// stopRun stops the run: what is being sent is cancelled, and the results
// stay.
func (m Model) stopRun() (Model, tea.Cmd) {
	if m.run.going() {
		m.run.stopping = true
		m.run.cancel()
	}
	return m, nil
}

// closeRun closes the results of a run that has ended, going back to the
// sidebar, and asks before stopping one that has not.
func (m Model) closeRun() (Model, tea.Cmd) {
	if m.run.going() {
		return m.ask(stopDialog{}), nil
	}
	m.run = runState{gen: m.run.gen}
	if m.expanded {
		m = m.toggleExpanded()
	}
	m.focus = PaneSidebar
	return m, nil
}

// stopDialog asks whether to stop the run, and with quit set to quit then.
type stopDialog struct{ quit bool }

func (d stopDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	switch {
	case msg.String() != "y":
		return m, nil
	case d.quit && !m.run.going():
		return m.quitNow()
	}
	m.run.quit = d.quit
	return m.stopRun()
}

// question is what the dialog asks.
func (d stopDialog) question() string {
	if d.quit {
		return "A run is going on. Stop it and quit? y/n"
	}
	return "Stop the run? y/n"
}

// answers are the keys that answer the question.
func (stopDialog) answers() []string { return yesNo }

func (d stopDialog) view(st styles, _ int) (string, []string) {
	return "Run", []string{"", " " + d.question(), "", hintLine(st, d.context(), "   ")}
}

func (stopDialog) typing() bool { return false }

func (stopDialog) context() string { return "stop-run" }

func (stopDialog) caret() *tea.Cursor { return nil }

// runEntryMsg carries the history entry of a result of run number gen.
type runEntryMsg struct {
	gen   int
	entry core.HistoryEntry
	err   error
}

// openResult shows the entry the selected result has in the history, or says
// why it has none.
func (m Model) openResult() (Model, tea.Cmd) {
	l, ok := m.run.selected()
	switch {
	case !ok:
		return m, nil
	case l.unsaved != "":
		m.message, m.failed = "It could not be written to the history: "+l.unsaved, true
		return m, nil
	case l.entry == "":
		m.message, m.failed = l.note, l.failed()
		return m, nil
	}
	return m.openEntry(l.entry)
}

// openEntry leaves an open stream and saves the open request, as viewing an
// entry of the history does, and reads the entry called id.
func (m Model) openEntry(id string) (Model, tea.Cmd) {
	if m.streamBusy() {
		return m.leave(pendingAction{run: func(m Model) (Model, tea.Cmd) { return m.openEntry(id) }})
	}
	return m.save(func(m Model) (Model, tea.Cmd) {
		b, gen := m.backend, m.run.gen
		return m, func() tea.Msg {
			e, err := b.HistoryEntry(id)
			return runEntryMsg{gen: gen, entry: e, err: err}
		}
	})
}

// gotRunEntry shows the entry read, unless the results were closed since.
// They wait for H.
func (m Model) gotRunEntry(msg runEntryMsg) (Model, tea.Cmd) {
	switch {
	case !m.run.on || msg.gen != m.run.gen:
		return m, nil
	case errors.Is(msg.err, store.ErrNotFound):
		m.message, m.failed = "Its history entry was deleted", true
		return m, nil
	case msg.err != nil:
		m.fail(msg.err)
		return m, nil
	}
	m.run.on, m.focus = false, PaneResponse
	m, cmd := m.showEntry(msg.entry)
	m.open.run = msg.gen
	return m, cmd
}

// fromRun reports whether the entry shown is one of the results kept.
func (m Model) fromRun() bool { return m.run.kept && m.viewingHistory() && m.open.run == m.run.gen }

// runShows reports whether a result is selected, for enter to open.
func runShows(m Model) bool {
	_, ok := m.run.selected()
	return ok
}

// canStop reports whether the run can be stopped, and canRunAgain whether it
// has ended and can be started again.
func canStop(m Model) bool     { return m.run.going() && !m.run.stopping }
func canRunAgain(m Model) bool { return !m.run.going() && !m.run.starting }

// failuresHint is what f is hinted as.
func failuresHint(m Model) string {
	if m.run.failures {
		return "all"
	}
	return "failures"
}
