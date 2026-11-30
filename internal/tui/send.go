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

// send saves the open request, then sends it, or for gRPC finds out what
// kind its method is first. A second send while one is running does
// nothing.
func (m Model) send() (Model, tea.Cmd) {
	e, ok := m.ed()
	switch {
	case !ok || m.resp.sending:
		return m, nil
	case m.streaming():
		return m.sendMessage()
	case e.grpc():
		return m.save(Model.startCall)
	}
	return m.save(Model.startSend)
}

// begin starts something new in the response pane, as send number gen,
// saying it is doing it, with a context ctrl+x cancels; the clock starts.
func (m Model) begin(doing string) (Model, context.Context, int) {
	m = m.cancelLookup()
	ctx, cancel := context.WithCancel(context.Background())
	gen := m.resp.gen + 1
	m.resp = response{sending: true, doing: doing, gen: gen, cancel: cancel, tab: m.resp.tab}
	return m, ctx, gen
}

// startSend sends the open request in a command and starts the clock.
func (m Model) startSend() (Model, tea.Cmd) {
	m, ctx, gen := m.begin(sendingText)
	return m, tea.Batch(m.sendCmd(ctx, gen), m.tick(gen))
}

// sendingText is what the response pane says while a request is sent.
const sendingText = "Sending…"

// sendCmd sends the saved open request with ctx, as send number gen.
func (m Model) sendCmd(ctx context.Context, gen int) tea.Cmd {
	b, ref, env, st := m.backend, m.open.ref, m.env, m.st
	return func() tea.Msg {
		res, err := b.Send(ctx, ref, env)
		return sentMsg{gen: gen, res: res, err: err, view: present(st, res, err)}
	}
}

// cancelSend cancels the send that is running, or the open stream, if
// any; what comes back is shown as usual.
func (m Model) cancelSend() (Model, tea.Cmd) {
	m = m.cancelLookup()
	switch {
	case m.resp.sending:
		m.resp.cancel()
	case m.resp.stream.phase == streamOpen:
		return m.cancelStream()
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
	m.resp.tab = min(m.resp.tab, max(len(msg.view.pages)-1, 0))
	return m
}

// dropResponse forgets the response, cancelling a send that is running,
// when another request is opened or the open one has gone. An open stream
// is cancelled and drained, in the command returned, and not recorded; a
// stream finishing is kept, to close, be recorded and do what waits.
func (m *Model) dropResponse() tea.Cmd {
	var cmd tea.Cmd
	switch {
	case m.finishing():
		return nil // it is shown until it has closed and been recorded
	case m.resp.sending:
		m.resp.cancel()
	case m.streaming():
		m.resp.stream.cancel()
		cmd = abandon(m.resp.stream.s)
	}
	m.resp = response{gen: m.resp.gen, tab: m.resp.tab}
	return cmd
}
