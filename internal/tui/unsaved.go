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
	// discardQuestion is what to ask before dropping the changes.
	discardQuestion() string
}

// editsQuestion asks before dropping the changes of the dialog back: on y
// they are dropped and, when the question was asked for quitting, the quit
// goes on; any other key returns to the dialog, its changes kept. It is the
// one question for esc and for quitting.
type editsQuestion struct {
	back guarded
	quit bool
}

// askDiscard asks before dropping d's changes, for quitting when quit is
// set.
func (m Model) askDiscard(d guarded, quit bool) Model {
	return m.keepDialog(editsQuestion{back: d, quit: quit})
}

func (q editsQuestion) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if msg.String() != "y" {
		return m.keepDialog(q.back), nil
	}
	m = m.closeDialog()
	if q.quit {
		return m.quit()
	}
	return m, nil
}

// question is what the dialog asks.
func (q editsQuestion) question() string { return q.back.discardQuestion() }

func (q editsQuestion) view(st styles, w int) (string, []string) {
	return "Unsaved changes", []string{"", " " + truncate(q.question(), w-1), "", hintLine(st, "discard", "   ")}
}

func (editsQuestion) typing() bool { return false }

func (editsQuestion) context() string { return "discard" }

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
// once it has worked; after a failed save the dialog stays, showing why.
func (m Model) afterDialogSave(saved bool, cmd tea.Cmd) (Model, tea.Cmd) {
	if !m.quitting {
		return m, cmd
	}
	m.quitting = false
	if !saved {
		return m, cmd
	}
	m, quit := m.quit()
	return m, tea.Batch(cmd, quit)
}

// savingText is what the footer says while a quit waits for a save.
const savingText = "saving…"
