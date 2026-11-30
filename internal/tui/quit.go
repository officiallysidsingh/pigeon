package tui

import tea "charm.land/bubbletea/v2"

// This file is the only one that tells the program to quit: every way out
// saves the open request first, or asks before dropping its edits.

// quit saves the open request and quits. With a stream open it asks
// whether to cancel it first, and goes on once it has closed. When the
// request cannot be saved, or a change is still running, it asks whether
// to drop the edits.
func (m Model) quit() (Model, tea.Cmd) {
	m = m.cancelLookup()
	if m.streamBusy() {
		return m.leave(pendingAction{run: Model.quit, quit: true})
	}
	if !m.modified() {
		return m, tea.Quit
	}
	e, _ := m.ed()
	if m.busy || e.work.Validate() != nil {
		m = m.openDialog(m.discard())
		return m, nil
	}
	return m.startSave(e.work, func(m Model) (Model, tea.Cmd) { return m, tea.Quit }, true)
}

// interrupt is ctrl+c: quit as q does, or, when the discard question is
// already shown, quit without the edits. In a window too small to show
// the question as a dialog it stays asked: only y drops the edits.
func (m Model) interrupt() (Model, tea.Cmd) {
	_, asking := m.dlg.(discardDialog)
	switch {
	case asking && m.layout.TooSmall:
		return m, nil
	case asking:
		return m, tea.Quit
	}
	return m.closeDialog().quit()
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
