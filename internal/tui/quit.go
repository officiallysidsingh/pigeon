package tui

import tea "charm.land/bubbletea/v2"

// This file is the only one that tells the program to quit: every way out
// saves the open request first, or asks before dropping its edits.

// quit saves the open request and quits. A dialog with changes not saved
// is asked about first, and one that is saving is waited for; any other
// dialog is closed. With a stream open it asks whether to cancel it, and
// goes on once it has closed. A request with no URL or target yet is saved
// like any other. When the request cannot be saved, or a change is still
// running, it asks whether to drop the edits.
func (m Model) quit() (Model, tea.Cmd) {
	m = m.cancelLookup()
	if d, ok := m.dlg.(guarded); ok {
		switch {
		case d.busySaving():
			m.quitting = true
			return m, nil
		case d.unsaved():
			return m.askDiscard(d, true), nil
		}
	}
	m = m.closeDialog()
	if m.streamBusy() {
		return m.leave(pendingAction{run: Model.quit, quit: true})
	}
	if !m.modified() {
		return m, tea.Quit
	}
	e, _ := m.ed()
	if m.busy || e.work.ValidateDraft() != nil {
		m = m.ask(m.discard())
		return m, nil
	}
	return m.startSave(e.work, func(m Model) (Model, tea.Cmd) { return m, tea.Quit }, true)
}

// interrupt is ctrl+c: quit as q does, or, when a discard question is
// already shown, quit without those edits. In a window too small to show
// the question as a dialog it stays asked: only y drops the edits.
func (m Model) interrupt() (Model, tea.Cmd) {
	_, asking := m.dlg.(discardDialog)
	_, edits := m.dlg.(editsQuestion)
	switch {
	case (asking || edits) && m.layout.TooSmall:
		return m, nil
	case asking:
		return m, tea.Quit
	case edits:
		return m.closeDialog().quit()
	}
	return m.quit()
}

// discard is the question asked before quitting without the edits.
func (m Model) discard() discardDialog { return discardDialog{name: clean(m.open.req.Name)} }

// discardDialog asks whether to quit without saving the edits.
type discardDialog struct{ name string }

func (discardDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	if msg.String() == "y" {
		return m, tea.Quit
	}
	return m, nil
}

// question is what the dialog asks.
func (d discardDialog) question() string { return `Discard unsaved changes to "` + d.name + `"? y/n` }

// view asks the question on one line, cutting the name to make it fit.
func (d discardDialog) view(st styles, w int) (string, []string) {
	before, after := ` Discard unsaved changes to "`, `"? y/n`
	name := truncate(d.name, w-displayWidth(before)-displayWidth(after))
	return "Unsaved changes", []string{"", before + name + after, "", hintLine(st, "discard", "   ")}
}

func (discardDialog) typing() bool { return false }

func (discardDialog) context() string { return "discard" }

func (discardDialog) caret() *tea.Cursor { return nil }
