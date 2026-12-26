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
	env  string // the environment it was sent with
	res  core.Result
	err  error
	spec core.Request // the request as it was sent, when it failed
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
	case !ok || m.resp.sending || m.resp.stream.recording:
		return m, nil
	case m.viewingHistory():
		m.readOnly()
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
// What comes back opens on its first tab, whichever the last one was on.
// While a stream is finishing nothing new starts, and ok is false.
func (m Model) begin(doing string) (_ Model, _ context.Context, gen int, ok bool) {
	gen = m.resp.gen + 1
	if m, ok = m.setResponse(response{sending: true, doing: doing, gen: gen}); !ok {
		return m, nil, 0, false
	}
	m = m.cancelLookup()
	ctx, cancel := context.WithCancel(context.Background())
	m.resp.cancel = cancel
	return m, ctx, gen, true
}

// setResponse is the only way the response pane's state is replaced. While
// a stream is finishing (closing, or being recorded) it changes nothing and
// reports false, so that the stream's recording and what waits for it are
// never lost.
func (m Model) setResponse(r response) (Model, bool) {
	if m.finishing() {
		return m, false
	}
	m.resp = r
	return m, true
}

// startSend sends the open request in a command and starts the clock.
func (m Model) startSend() (Model, tea.Cmd) {
	m, ctx, gen, ok := m.begin(sendingText)
	if !ok {
		return m, nil
	}
	return m, tea.Batch(m.sendCmd(ctx, gen), m.tick(gen))
}

// sendingText is what the response pane says while a request is sent.
const sendingText = "Sending…"

// sendCmd sends the saved open request with ctx, as send number gen.
func (m Model) sendCmd(ctx context.Context, gen int) tea.Cmd {
	b, ref, env, st := m.backend, m.open.ref, m.env, m.st
	return func() tea.Msg {
		f := failure{}
		if f.res, f.err = b.Send(ctx, ref, env); f.failed() {
			f.spec = b.Sent(ref, env)
		}
		return sentMsg{gen: gen, env: env, res: f.res, err: f.err, spec: f.spec, view: present(st, f)}
	}
}

// cancelSend cancels the send that is running, or the open stream, if
// any; what comes back is shown as usual.
func (m Model) cancelSend() (Model, tea.Cmd) {
	m = m.cancelLookup()
	switch {
	case m.resp.sending:
		m.resp.cancelled = true
		m.resp.cancel()
	case m.resp.stream.phase == streamOpen:
		m.resp.cancelled = true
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
	m.forgetKnownAfter(msg.res)
	if !m.resp.sending || msg.gen != m.resp.gen {
		return m
	}
	m.resp.cancel()
	m.resp.sending, m.resp.shown, m.resp.env = false, true, msg.env
	m.resp.res, m.resp.err, m.resp.spec, m.resp.view = msg.res, msg.err, msg.spec, msg.view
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
	*m, _ = m.setResponse(response{gen: m.resp.gen}) // not finishing: see above
	return cmd
}
