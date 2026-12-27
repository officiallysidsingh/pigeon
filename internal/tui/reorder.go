package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// reorder moves the selected request or folder one place up (by is -1) or
// down (1) among its neighbours, in the order they are shown and run in. It
// writes only the file of what holds them, so edits of the open request and
// an open stream are left alone.
func (m Model) reorder(by int) (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		return m.nothingSelected(), nil
	case r.typ == store.NodeCollection:
		m.message = "Collections are in alphabetical order"
		return m, nil
	case m.filter != "":
		m.message = "Clear the filter first (" + keyFor(actClearFilter) + ")"
		return m, nil
	}
	b, moved := m.backend, false
	run := func() (store.Ref, error) {
		var err error
		moved, err = b.Shift(r.ref, by)
		return r.ref, err
	}
	note := func() string {
		switch {
		case moved:
			return ""
		case by < 0:
			return "Already first here"
		}
		return "Already last here"
	}
	return m.startChange(changeSpec{run: run, note: note})
}
