package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// histRemovedMsg carries the history as it was read after a removal of
// visit number gen: err is why the removal failed, said after what, and
// then is the ID of the entry to select.
type histRemovedMsg struct {
	gen     int
	entries []core.HistoryEntry
	listErr error
	what    string
	err     error
	then    string
}

// histCountedMsg carries how many entries the history of visit number gen
// holds, for the question D asks.
type histCountedMsg struct {
	gen int
	n   int
	err error
}

// removeHistory runs remove and reads the history again, in a command.
// Until it answers, d and D do nothing.
func (m Model) removeHistory(remove func(Backend) error, what, then string) (Model, tea.Cmd) {
	m.hist.removing = true
	b, gen := m.backend, m.hist.gen
	return m, func() tea.Msg {
		err := remove(b)
		entries, listErr := b.History(historyLimit)
		return histRemovedMsg{gen: gen, entries: entries, listErr: listErr, what: what, err: err, then: then}
	}
}

// gotHistRemoved shows the history read after a removal, with the entry
// that follows the removed one selected, and says why a removal failed. An
// answer for a history that was left, or shown anew since, is dropped.
func (m Model) gotHistRemoved(msg histRemovedMsg) Model {
	if !m.hist.on || msg.gen != m.hist.gen {
		return m
	}
	m.hist.removing = false
	m = m.gotHistory(historyMsg{gen: msg.gen, entries: msg.entries, err: msg.listErr})
	m.hist.cursor = max(slices.IndexFunc(msg.entries, func(e core.HistoryEntry) bool { return e.ID == msg.then }), 0)
	if msg.err != nil {
		m.message, m.failed = msg.what+friendly(msg.err), true
	}
	return m
}

// neighbour is the ID of the entry shown below the selected one, or of the
// one above it when it is the last: what is selected once it is gone.
func (m Model) neighbour() string {
	var shown []int
	for _, l := range m.historyLines() {
		if l.entry >= 0 {
			shown = append(shown, l.entry)
		}
	}
	i := slices.Index(shown, m.hist.cursor)
	switch {
	case i+1 < len(shown):
		return m.hist.entries[shown[i+1]].ID
	case i > 0:
		return m.hist.entries[shown[i-1]].ID
	}
	return ""
}

// askHistDelete asks before deleting the selected entry.
func (m Model) askHistDelete() (Model, tea.Cmd) {
	e, ok := m.selectedEntry()
	if !ok || m.hist.removing {
		return m, nil
	}
	return m.ask(histDeleteDialog{id: e.ID, then: m.neighbour()}), nil
}

// histDeleteDialog asks before deleting the history entry with id; then is
// the entry to select afterwards.
type histDeleteDialog struct{ id, then string }

// histDeleteText is the question d asks in the history.
const histDeleteText = "Delete this entry?"

// key deletes on y; any other key cancels. When the entry cannot be
// deleted it stays selected.
func (d histDeleteDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	if msg.String() != "y" {
		return m, nil
	}
	id, then := d.id, d.then
	var failed bool
	remove := func(b Backend) error {
		err := b.DeleteHistoryEntry(id)
		failed = err != nil
		return err
	}
	m, cmd := m.removeHistory(remove, "The entry could not be deleted: ", "")
	return m, func() tea.Msg {
		msg := cmd().(histRemovedMsg)
		if msg.then = then; failed {
			msg.then = id
		}
		return msg
	}
}

func (histDeleteDialog) question() string { return histDeleteText + " y/n" }

func (histDeleteDialog) answers() []string { return yesNo }

func (d histDeleteDialog) view(st styles, _ int) (string, []string) {
	return "Delete", []string{"", " " + histDeleteText + " " + cannotUndo, "", hintLine(st, d.context(), "   ")}
}

func (histDeleteDialog) typing() bool { return false }

func (histDeleteDialog) context() string { return "delete" }

func (histDeleteDialog) caret() *tea.Cursor { return nil }

// askHistClear counts the history, in a command, to ask before deleting
// all of it.
func (m Model) askHistClear() (Model, tea.Cmd) {
	if m.hist.removing {
		return m, nil
	}
	m.hist.removing = true
	b, gen := m.backend, m.hist.gen
	return m, func() tea.Msg {
		n, err := b.HistoryCount()
		return histCountedMsg{gen: gen, n: n, err: err}
	}
}

// noHistoryText is what D says when there is nothing to clear.
const noHistoryText = "There is no history to clear."

// gotHistCount asks before clearing the history that was counted, with
// the days that could not be read, which go too. It says so when there is
// nothing to clear or the history could not be counted, and asks nothing
// when the history was left or another question is open.
func (m Model) gotHistCount(msg histCountedMsg) Model {
	if !m.hist.on || msg.gen != m.hist.gen {
		return m
	}
	m.hist.removing = false
	days := 0
	var skipped *store.HistorySkipped
	switch {
	case errors.As(msg.err, &skipped):
		days = len(skipped.Files)
	case msg.err != nil:
		m.message, m.failed = "The history could not be counted: "+friendly(msg.err), true
		return m
	case msg.n == 0:
		m.message = noHistoryText
		return m
	}
	m, _ = m.openDialog(histClearDialog{n: msg.n, days: days})
	return m
}

// histClearDialog asks before deleting the n entries of the history, and
// the days of it that could not be read.
type histClearDialog struct {
	n, days int
	// nudged is set once y was pressed: only Y deletes.
	nudged bool
}

// ask is the question: everything that goes.
func (d histClearDialog) ask() string {
	var what []string
	switch {
	case d.n == 1:
		what = append(what, "the only history entry")
	case d.n > 1:
		what = append(what, fmt.Sprintf("all %d history entries", d.n))
	}
	if d.days > 0 {
		what = append(what, "the "+plural(d.days, "day")+" that could not be read")
	}
	return "Delete " + strings.Join(what, " and ") + "?"
}

// key deletes everything on Y alone; y only makes the dialog say so, and
// any other key cancels.
func (d histClearDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "Y":
	case "y":
		d.nudged = true
		return m.keepDialog(d), nil
	default:
		return m.closeDialog(), nil
	}
	return m.closeDialog().removeHistory(Backend.ClearHistory, "The history could not be cleared: ", "")
}

// question is the question as a window too small for dialogs asks it.
func (d histClearDialog) question() string {
	if d.nudged {
		return d.ask() + " Press Y (shift+y)."
	}
	return d.ask() + " Y/n"
}

func (histClearDialog) answers() []string { return []string{"Y", "y", "n"} }

// view asks the question and says it cannot be undone, on one line when
// the box has room and on lines of their own otherwise.
func (d histClearDialog) view(st styles, w int) (string, []string) {
	body := []string{""}
	parts := []string{d.ask() + " " + cannotUndo}
	if displayWidth(parts[0]) > w-2 {
		parts = append(wrapWords(d.ask(), w-2), cannotUndo)
	}
	for _, l := range parts {
		body = append(body, " "+l)
	}
	body = append(body, "")
	if d.nudged {
		body = append(body, " "+st.busy.Render(needCapital), "")
	}
	return "Clear history", append(body, hintLine(st, d.context(), "   "))
}

func (histClearDialog) typing() bool { return false }

func (histClearDialog) context() string { return "clear-history" }

func (histClearDialog) caret() *tea.Cursor { return nil }
