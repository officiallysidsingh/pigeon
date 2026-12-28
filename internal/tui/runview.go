package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/engine"
)

// runState is the run whose results are kept.
type runState struct {
	runChoices
	on       bool // the results fill the window
	kept     bool // there are results, shown or waiting
	gen      int
	starting bool // it is to run again, and the files are being read
	run      Running
	cancel   context.CancelFunc
	end      *runEnd
}

// going reports whether the run goes on.
func (r runState) going() bool { return r.kept && r.end == nil }

// startRun runs what msg read, with the choices it was read for.
func (m Model) startRun(msg runReadyMsg) (Model, tea.Cmd) {
	c := msg.choices
	ctx, cancel := context.WithCancel(context.Background())
	o := engine.RunOptions{Env: c.env, Iterations: c.iterations, Rows: msg.rows, Delay: c.delay, Bail: c.bail}
	m.run = runState{runChoices: c, on: true, kept: true, gen: m.run.gen + 1, cancel: cancel,
		run: m.backend.StartRun(ctx, msg.plan, o)}
	return m, nil
}
