package tui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// tickEvery is how often the time shown while sending moves on.
const tickEvery = 100 * time.Millisecond

// spinnerFrames turn beside the time while sending, with colour on.
var spinnerFrames = spinner.MiniDot.Frames

// tickMsg is the clock of send number gen.
type tickMsg struct{ gen int }

// sentMsg is what came back from send number gen, with its body and
// headers already made ready to show.
type sentMsg struct {
	gen  int
	res  core.Result
	err  error
	view respView
}

// tick is the command that ticks for send gen.
func (m Model) tick(gen int) tea.Cmd {
	return m.every(tickEvery, func(time.Time) tea.Msg { return tickMsg{gen: gen} })
}

// send saves the open REST request, then sends it. A second send while
// one is running does nothing.
func (m Model) send() (Model, tea.Cmd) {
	_, ok := m.ed()
	switch {
	case !ok && m.open != nil && m.open.err == nil:
		m.message = "gRPC sending arrives in the next update."
		return m, nil
	case !ok || m.resp.sending:
		return m, nil
	}
	return m.save(Model.startSend)
}

// startSend sends the open request in a command, with a context ctrl+x
// cancels, and starts the clock.
func (m Model) startSend() (Model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	gen := m.resp.gen + 1
	m.resp = response{sending: true, gen: gen, cancel: cancel, tab: m.resp.tab}
	b, ref, env, st := m.backend, m.open.ref, m.env, m.st
	send := func() tea.Msg {
		res, err := b.Send(ctx, ref, env)
		return sentMsg{gen: gen, res: res, err: err, view: present(st, res, err)}
	}
	return m, tea.Batch(send, m.tick(gen))
}

// cancelSend cancels the send that is running, if any; what comes back is
// shown as usual.
func (m Model) cancelSend() (Model, tea.Cmd) {
	if m.resp.sending {
		m.resp.cancel()
	}
	return m, nil
}

// gotTick moves the clock on while send gen runs.
func (m Model) gotTick(msg tickMsg) (Model, tea.Cmd) {
	if !m.resp.sending || msg.gen != m.resp.gen {
		return m, nil
	}
	m.resp.elapsed += tickEvery
	return m, m.tick(msg.gen)
}

// gotSent shows what came back, unless it is for an earlier send.
func (m Model) gotSent(msg sentMsg) Model {
	if !m.resp.sending || msg.gen != m.resp.gen {
		return m
	}
	m.resp.cancel()
	m.resp.sending, m.resp.shown = false, true
	m.resp.res, m.resp.err, m.resp.view = msg.res, msg.err, msg.view
	return m
}

// dropResponse forgets the response, cancelling a send that is running,
// when another request is opened.
func (m *Model) dropResponse() {
	if m.resp.sending {
		m.resp.cancel()
	}
	m.resp = response{gen: m.resp.gen, tab: m.resp.tab}
}
