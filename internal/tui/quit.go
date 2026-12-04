package tui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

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
	switch err := e.work.ValidateDraft(); {
	case m.busy:
		return m.ask(m.discard(busyReason)), nil
	case err != nil:
		return m.ask(m.discard(friendly(err))), nil
	}
	return m.startSave(func(m Model) (Model, tea.Cmd) { return m, tea.Quit }, true)
}

// busyReason is why a request cannot be saved while a change runs.
const busyReason = "another change is still running"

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

// discard is the question asked before quitting without the edits, which
// could not be saved because of reason, as the footer would give it: here
// it goes on a sentence.
func (m Model) discard(reason string) discardDialog {
	r, n := utf8.DecodeRuneInString(reason)
	reason = string(unicode.ToLower(r)) + reason[n:]
	return discardDialog{name: clean(m.open.req.Name), reason: strings.TrimSuffix(reason, ".")}
}

// discardDialog asks whether to quit without the edits to the request
// called name, which could not be saved, and says why not.
type discardDialog struct{ name, reason string }

func (discardDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	if msg.String() == "y" {
		return m, tea.Quit
	}
	return m, nil
}

// question is what the dialog asks.
func (d discardDialog) question() string {
	return `"` + d.name + `" could not be saved: ` + d.reason + `. Discard it?`
}

// answers are the keys that answer the question.
func (discardDialog) answers() []string { return yesNo }

// discardLines is the most lines the question takes in its dialog.
const discardLines = 4

// view asks the question, on as many lines as it takes up to
// discardLines: a long name is cut to leave the reason room, and a reason
// longer than that is cut.
func (d discardDialog) view(st styles, w int) (string, []string) {
	short := discardDialog{name: truncate(d.name, w/2), reason: d.reason}
	body := []string{""}
	for _, l := range wrapWords(truncate(short.question(), discardLines*(w-2)-w/2), w-2) {
		body = append(body, " "+l)
	}
	return "Unsaved changes", append(body, "", hintLine(st, "discard", "   "))
}

// boxWidth is as wide as the whole question, so that it is on one line
// when the window has room.
func (d discardDialog) boxWidth() int { return max(dialogWidth, displayWidth(d.question())+4) }

func (discardDialog) typing() bool { return false }

func (discardDialog) context() string { return "discard" }

func (discardDialog) caret() *tea.Cursor { return nil }
