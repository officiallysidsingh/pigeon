package tui

import (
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

// plainProblems are problems the engine words as a field of the file, said
// as someone looking at the request would.
var plainProblems = map[string]string{
	"method is required": "the method cannot be empty",
}

// problems is the text the footer shows for a request that cannot be
// saved or sent as it is: its first problem, without the section of the
// file the engine names it by, and how many more there are.
func problems(v *core.ValidationError) string {
	text := v.Plain()[0]
	if plain, ok := plainProblems[text]; ok {
		text = plain
	}
	if n := len(v.Problems) - 1; n > 0 {
		text += fmt.Sprintf(" (+%d more)", n)
	}
	return sentence(clean(text))
}

// save saves the open request when it has edits and then does then; with
// no edits, or while a stream is open, it does then at once: the edits
// made to the message while streaming are saved once the stream has
// ended. A request with no URL or target yet is saved like any other:
// that is checked when it is sent. One that cannot be saved, or a save
// that fails, keeps the edits, says why in the footer and does not do
// then. Saving is a change: while another runs it does nothing.
func (m Model) save(then afterSave) (Model, tea.Cmd) {
	switch {
	case !m.modified(), m.streaming():
		return then(m)
	case m.busy:
		return m, nil
	}
	e, _ := m.ed()
	if err := e.work.ValidateDraft(); err != nil {
		m.fail(err)
		return m, nil
	}
	return m.startSave(then, false)
}

// startSave saves the open request's working copy, as change number gen,
// and reads the tree again. Every save of a request goes through here, so
// this is where a row just added that is still being typed, and is empty,
// is dropped: it is never in the file. When nothing else was
// changed there is nothing to save, and then is done at once.
func (m Model) startSave(then afterSave, quit bool) (Model, tea.Cmd) {
	e, _ := m.ed()
	if e.unfilled() {
		m.setEd(e.endEdit())
	}
	if !m.modified() {
		return then(m)
	}
	m.busy = true
	m.gen++
	b, ref, gen := m.backend, m.open.ref, m.gen
	e, _ = m.ed()
	r := cloneRequest(e.work)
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
		m = m.ask(m.discard(friendly(msg.err)))
		return m, nil
	case msg.err != nil:
		m.fail(msg.err)
		return m.runNotSaved(), nil
	}
	m, cmd := m.gotTree(msg.tree)
	if e, ok := m.ed(); ok && m.open.ref == msg.ref {
		e.saved = msg.req
		m.setEd(e)
	}
	m, next := msg.then(m)
	return m, tea.Batch(cmd, next)
}
