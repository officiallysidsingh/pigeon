package tui

import (
	"errors"
	"fmt"
	"reflect"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// afterSave is what to do once the open request is saved.
type afterSave func(Model) (Model, tea.Cmd)

// savedMsg reports a save of the open request, with the tree read after
// it, so that the sidebar shows a changed method.
type savedMsg struct {
	ref  store.Ref
	req  core.Request
	err  error
	tree treeMsg
	then afterSave
	quit bool // the save was for quitting
}

// sameRequest reports whether a and b hold the same values.
func sameRequest(a, b core.Request) bool {
	return reflect.DeepEqual(cloneRequest(a), cloneRequest(b))
}

// modified reports whether the open request has edits not saved.
func (m Model) modified() bool {
	e, ok := m.ed()
	return ok && !sameRequest(e.work, e.saved)
}

// problems is the text the footer shows for a save that was refused: the
// first problem of a request that is not valid and how many more there
// are, or the error.
func problems(err error) string {
	var v *core.ValidationError
	if !errors.As(err, &v) {
		return friendly(err)
	}
	text := v.Problems[0]
	if n := len(v.Problems) - 1; n > 0 {
		text += fmt.Sprintf(" (+%d more)", n)
	}
	return clean(text)
}

// save saves the open request when it has edits and then does then; with
// no edits it does then at once. A request that is not valid, or a save
// that fails, keeps the edits, says why in the footer and does not do
// then. Saving is a change: while another runs it does nothing.
func (m Model) save(then afterSave) (Model, tea.Cmd) {
	switch {
	case !m.modified():
		return then(m)
	case m.busy:
		return m, nil
	}
	e, _ := m.ed()
	if err := e.work.Validate(); err != nil {
		m.message, m.failed = problems(err), true
		return m, nil
	}
	return m.startSave(e.work, then, false)
}

// startSave saves r as the open request, as change number gen, and reads
// the tree again.
func (m Model) startSave(r core.Request, then afterSave, quit bool) (Model, tea.Cmd) {
	m.busy = true
	m.gen++
	b, ref, gen := m.backend, m.open.ref, m.gen
	r = cloneRequest(r)
	return m, func() tea.Msg {
		if err := b.SaveRequest(ref, r); err != nil {
			return savedMsg{ref: ref, err: err, quit: quit}
		}
		t := reload(b, "", false, gen)
		t.change = true
		return savedMsg{ref: ref, req: r, tree: t, then: then}
	}
}

// gotSaved records a save and does what was waiting for it; a failed save
// says why, or, when quitting, asks whether to drop the edits.
func (m Model) gotSaved(msg savedMsg) (Model, tea.Cmd) {
	m.busy = false
	switch {
	case msg.err != nil && msg.quit:
		m.dlg = m.discard()
		return m, nil
	case msg.err != nil:
		m.message, m.failed = problems(msg.err), true
		return m, nil
	}
	m, cmd := m.gotTree(msg.tree)
	if e, ok := m.ed(); ok && m.open.ref == msg.ref {
		e.saved = msg.req
		m.setEd(e)
	}
	m, next := msg.then(m)
	return m, tea.Batch(cmd, next)
}

// quit saves the open request and quits. When it cannot be saved, or a
// change is still running, it asks whether to drop the edits.
func (m Model) quit() (Model, tea.Cmd) {
	if !m.modified() {
		return m, tea.Quit
	}
	e, _ := m.ed()
	if m.busy || e.work.Validate() != nil {
		m.dlg = m.discard()
		return m, nil
	}
	return m.startSave(e.work, func(m Model) (Model, tea.Cmd) { return m, tea.Quit }, true)
}

// discard is the question asked before quitting without the edits.
func (m Model) discard() discardDialog { return discardDialog{name: clean(m.open.req.Name)} }

// discardDialog asks whether to quit without saving the edits.
type discardDialog struct{ name string }

func (discardDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m.dlg = nil
	if msg.String() == "y" {
		return m, tea.Quit
	}
	return m, nil
}

// view asks the question on one line, cutting the name to make it fit.
func (d discardDialog) view(st styles, w int) (string, []string) {
	before, after := ` Discard unsaved changes to "`, `"? y/n`
	name := truncate(d.name, w-displayWidth(before)-displayWidth(after))
	return "Unsaved changes", []string{"", before + name + after, "", hintLine(st, "discard", "   ")}
}

func (discardDialog) typing() bool { return false }

func (discardDialog) context() string { return "discard" }

func (discardDialog) caret() *tea.Cursor { return nil }
