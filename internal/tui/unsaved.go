package tui

import tea "charm.land/bubbletea/v2"

// guarded is a dialog that can hold edits not saved: the environment
// editor and the settings of a collection or folder. Closing it with
// changes, with esc or by quitting, asks first; quitting while it saves
// waits for the save.
type guarded interface {
	dialog
	// unsaved reports whether the dialog has changes not saved.
	unsaved() bool
	// busySaving reports whether a save the dialog started is running.
	busySaving() bool
	// saveQuestion is what to ask before closing with the changes.
	saveQuestion() string
	// save saves the changes in a command, or shows in the dialog why it
	// cannot.
	save(m Model) (Model, tea.Cmd)
}

// editsQuestion asks what to do with the changes of the dialog back before
// it closes: s saves them and d drops them, and then the dialog closes
// and, when the question was asked for quitting, the quit goes on; esc
// returns to the dialog, its changes kept. Any other key does nothing. It
// is the one question for esc and for quitting.
type editsQuestion struct {
	back guarded
	quit bool
}

// askDiscard asks what to do with d's changes, for quitting when quit is
// set.
func (m Model) askDiscard(d guarded, quit bool) Model {
	return m.keepDialog(editsQuestion{back: d, quit: quit})
}

func (q editsQuestion) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "s":
		return q.save(m)
	case "d":
		m = m.closeDialog()
		if q.quit {
			return m.quitNow()
		}
	case "esc":
		m = m.keepDialog(q.back)
	}
	return m, nil
}

// save goes back to the dialog and saves it, which closes it once the
// changes are written; a quit the question was asked for then goes on. A
// save that is refused leaves the dialog open, showing why, and the quit
// is given up.
func (q editsQuestion) save(m Model) (Model, tea.Cmd) {
	m, cmd := q.back.save(m.keepDialog(q.back))
	d, open := m.dlg.(guarded)
	m.quitting = q.quit && open && d.busySaving()
	m.quitAsked = m.quitting
	return m, cmd
}

// question is what the dialog asks.
func (q editsQuestion) question() string { return q.back.saveQuestion() }

// answers are the keys that answer the question.
func (editsQuestion) answers() []string { return []string{"s", "d", "esc"} }

func (q editsQuestion) view(st styles, w int) (string, []string) {
	return "Unsaved changes", []string{"", " " + truncate(q.question(), w-1), "", hintLine(st, "unsaved", "   ")}
}

func (editsQuestion) typing() bool { return false }

func (editsQuestion) context() string { return "unsaved" }

func (editsQuestion) caret() *tea.Cursor { return nil }

// resized fits the dialog waiting behind the question to the window, so
// that it comes back laid out for the window it returns to.
func (q editsQuestion) resized(m Model) dialog {
	if r, ok := q.back.(resizer); ok {
		q.back, _ = r.resized(m).(guarded)
	}
	return q
}

// leadsTo is the question's next step: back to its dialog.
func (editsQuestion) leadsTo(next dialog) bool {
	_, ok := next.(guarded)
	return ok
}

// afterDialogSave goes on with a quit that waited for a dialog's save,
// once it has worked: it asks whether to quit, unless the save was itself
// the answer to a question about quitting; after a failed save the dialog
// stays, showing why.
func (m Model) afterDialogSave(saved bool, cmd tea.Cmd) (Model, tea.Cmd) {
	if !m.quitting {
		return m, cmd
	}
	asked := m.quitAsked
	m.quitting, m.quitAsked = false, false
	if !saved {
		return m, cmd
	}
	next := Model.quit
	if asked {
		next = Model.quitNow
	}
	m, quit := next(m)
	return m, tea.Batch(cmd, quit)
}

// savingText is what the footer says while a quit waits for a save.
const savingText = "saving…"
