package tui

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// A run starts from the choices, or again from the results of the last one:
// an open stream is left, the open request is saved, the files are read, and
// only then is anything sent.

// runReadyMsg carries what was read for a run, asked for by choices number
// form or, when that is 0, by the results of run number run. With err, what
// is wrong is on line field of the choices.
type runReadyMsg struct {
	form, run int
	choices   runChoices
	plan      engine.Plan
	rows      []engine.Row
	field     int
	err       error
}

// start begins the run d asks for. What goes wrong leaves the choices open.
func (d runForm) start(m Model) (Model, tea.Cmd) {
	wait := d
	wait.starting = true
	p := pendingAction{back: d, run: func(m Model) (Model, tea.Cmd) {
		m, _ = m.openDialog(d) // closed for the stream
		return d.start(m)
	}}
	switch {
	case m.busy:
		m.message, m.failed = sentence(busyReason), true
		return m, nil
	case m.finishing():
		return m.keepDialog(wait).leave(p)
	case m.streamBusy():
		return m.closeDialog().leave(p)
	}
	next, cmd := m.keepDialog(wait).save(func(m Model) (Model, tea.Cmd) {
		if _, open := m.runForm(d.id); !open {
			return m, nil
		}
		return m, readRun(m.backend, runReadyMsg{form: d.id, choices: d.runChoices})
	})
	if cmd == nil { // the open request cannot be saved, and the footer says why
		next = next.keepDialog(d)
	}
	return next, cmd
}

// runAgain reads the files again and runs them with the choices of the run
// that has ended.
func (m Model) runAgain() (Model, tea.Cmd) {
	switch {
	case !m.run.on || m.run.end == nil || m.run.starting:
		return m, nil
	case m.streamBusy():
		return m.leave(pendingAction{run: Model.runAgain})
	}
	return m.save(func(m Model) (Model, tea.Cmd) {
		m.run.starting = true
		return m, readRun(m.backend, runReadyMsg{run: m.run.gen, choices: m.run.runChoices})
	})
}

// readRun reads what msg asks to run.
func readRun(b Backend, msg runReadyMsg) tea.Cmd {
	return func() tea.Msg {
		c := msg.choices
		msg.plan, msg.err = b.Plan(c.ref)
		if msg.err == nil && len(msg.plan.Requests) == 0 {
			msg.err = errNothingToSend
		}
		if msg.err != nil {
			return msg
		}
		if c.env != "" {
			msg.field = runEnv
			_, msg.err = b.LoadEnvironment(c.env)
			if errors.Is(msg.err, store.ErrNotFound) {
				msg.err = fmt.Errorf("environment %q not found", c.env)
			}
		}
		if c.data != "" && msg.err == nil {
			msg.field = runData
			msg.rows, msg.err = b.ReadData(c.data)
		}
		return msg
	}
}

// gotRunReady starts the run, unless what asked for it was closed.
func (m Model) gotRunReady(msg runReadyMsg) (Model, tea.Cmd) {
	d, open := m.runForm(msg.form)
	again := msg.form == 0 && m.run.on && m.run.starting && m.run.gen == msg.run
	if !open && !again {
		return m, nil
	}
	m.run.starting = false
	if msg.err != nil {
		m.fail(msg.err)
		d.starting = false
		d.problems[msg.field] = msg.err
		return m.keepDialog(d), nil
	}
	if open {
		m = m.closeDialog()
	}
	return m.startRun(msg)
}

// runNotSaved gives the choices back when the save before a run failed.
func (m Model) runNotSaved() Model {
	if d, ok := m.dlg.(runForm); ok {
		d.starting = false
		return m.keepDialog(d)
	}
	return m
}
