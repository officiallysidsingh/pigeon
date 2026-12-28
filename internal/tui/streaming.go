package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// Stream is an open gRPC stream: its events, in the order they happened,
// end with one Done event and then the channel closes. Whoever reads the
// events must go on until the channel is closed, even after Cancel. Send
// and CloseSend must not be called from the goroutine reading the events.
// Record adds the stream, ended with result, to the history with messages.
type Stream interface {
	Events() <-chan rpc.Event
	Send(json string) error
	CloseSend() error
	Cancel()
	Record(result core.Result, messages []core.StreamMessage) error
}

// streamPhase is how far a stream has got.
type streamPhase int

// The phases of a stream: none shown, open, closing after a cancel while
// its last events are read, or ended.
const (
	streamNone streamPhase = iota
	streamOpen
	streamClosing
	streamEnded
)

// streamState is the stream the response pane shows: the stream, the kind
// of its method, its messages and how it ended. Only Update changes it.
type streamState struct {
	phase  streamPhase
	s      Stream
	kind   rpc.MethodKind
	cancel context.CancelFunc // ends the context the stream was opened with
	win    engine.Window
	view   streamView
	done   *core.Result
	// recording is set while the stream that ended is being recorded.
	recording bool
	// pending is what waits for the stream to close and be recorded.
	pending pendingAction
	// writes are the writes waiting their turn; writing is set while one
	// runs, and closeAsked once closing the sending side was asked for.
	writes     []writeOp
	writing    bool
	closeAsked bool
}

// pendingAction is something that waits for the stream to finish: it
// runs once the stream has closed and been recorded. quit marks quitting;
// needsOpen marks an action on the open request, dropped if that request
// is removed meanwhile.
type pendingAction struct {
	run       afterSave
	quit      bool
	needsOpen bool
	back      dialog // opened again when the stream is not left
}

// finishingText is what the footer says while a stream finishes.
const finishingText = "finishing the stream…"

// openingText is what the response pane says while a stream opens.
const openingText = "Opening…"

// errNoStatus is how a stream that closed without a Done event ended.
var errNoStatus = errors.New("the stream ended without a status")

// streamOpenedMsg carries the stream of a method of kind opened for send
// number gen, or why it could not be opened.
type streamOpenedMsg struct {
	gen  int
	env  string // the environment it was opened with
	kind rpc.MethodKind
	s    Stream
	err  error
	spec core.Request // the request as it was sent
}

// streamRecordedMsg reports the stream of send number gen recorded in the
// history.
type streamRecordedMsg struct {
	gen int
	err error
}

// streamEventMsg is one event read from the stream of send number gen; ok
// is false once the channel is closed.
type streamEventMsg struct {
	gen int
	ev  rpc.Event
	ok  bool
}

// streaming reports whether a stream is open or closing.
func (m Model) streaming() bool {
	p := m.resp.stream.phase
	return p == streamOpen || p == streamClosing
}

// finishing reports whether stream work is still in flight: the stream is
// closing, or the one that ended is being recorded.
func (m Model) finishing() bool {
	return m.resp.stream.phase == streamClosing || m.resp.stream.recording
}

// streamBusy reports whether a stream is open or finishing, so that leaving
// it must wait or ask.
func (m Model) streamBusy() bool { return m.resp.stream.phase == streamOpen || m.finishing() }

// openCmd opens a stream of the saved open request with ctx, for send
// number gen of a method of kind.
func (m Model) openCmd(ctx context.Context, gen int, kind rpc.MethodKind) tea.Cmd {
	b, ref, env := m.backend, m.open.ref, m.env
	return func() tea.Msg {
		s, err := b.OpenStream(ctx, ref, env)
		return streamOpenedMsg{gen: gen, env: env, kind: kind, s: s, err: err, spec: b.Sent(ref, env)}
	}
}

// gotStream shows the stream that opened and starts reading its events. A
// stream opened for a send that is no longer shown is cancelled and
// drained; one that failed to open means nothing was sent. While the
// stream is open only the message can be edited, so a field or a cell
// still being edited is left here, with its text, which is what was sent:
// nothing typed after that, and no step from cell to cell, can then change
// the request.
func (m Model) gotStream(msg streamOpenedMsg) (Model, tea.Cmd) {
	switch {
	case !m.resp.sending || msg.gen != m.resp.gen:
		return m, abandon(msg.s)
	case msg.err != nil:
		return m.gotSent(sentMsg{gen: msg.gen, err: msg.err, spec: msg.spec}), nil
	}
	st := streamState{phase: streamOpen, s: msg.s, kind: msg.kind, cancel: m.resp.cancel, view: newStreamView()}
	// a send is running, so no stream is finishing: this always takes
	m, _ = m.setResponse(response{gen: msg.gen, env: msg.env, stream: st, spec: msg.spec, view: respView{labels: []string{"Messages"}}})
	if e, ok := m.ed(); ok && e.edit.on && !e.edit.multi {
		m.setEd(e.endEdit())
	}
	return m, readEvent(msg.s, msg.gen)
}

// readEvent reads one event of s, for send number gen. It is the only
// command that reads events; each event read issues the next.
func readEvent(s Stream, gen int) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-s.Events()
		return streamEventMsg{gen: gen, ev: ev, ok: ok}
	}
}

// gotEvent adds a message to the stream shown, or keeps the final result,
// then reads the next event; once the channel is closed the stream has
// ended. An event of a stream no longer shown is dropped.
func (m Model) gotEvent(msg streamEventMsg) (Model, tea.Cmd) {
	if msg.gen != m.resp.gen || !m.streaming() {
		return m, nil
	}
	st := m.resp.stream
	switch {
	case !msg.ok:
		return m.streamEnded()
	case msg.ev.Done != nil:
		st.done = msg.ev.Done
	default:
		st = st.add(m.st, m.zone, *msg.ev.Message)
	}
	m.resp.stream = st
	return m, readEvent(st.s, msg.gen)
}

// add keeps msg, drawing it once, and forgets the oldest message when the
// window is full.
func (s streamState) add(st styles, zone timeZone, msg core.StreamMessage) streamState {
	before := s.win.Dropped()
	s.win.Add(msg)
	s.view = s.view.push(st, entryLines(st, zone, s.win.Total(), msg), s.win.Dropped()-before, s.win.Dropped())
	return s
}

// streamEnded shows how the stream ended: its status, with the headers and
// trailers in tabs of their own, or why it failed; and records it, with
// the messages kept, in a command.
func (m Model) streamEnded() (Model, tea.Cmd) {
	st := m.resp.stream
	st.cancel()
	res := core.Result{Kind: core.KindGRPC, Err: errNoStatus.Error()}
	if st.done != nil {
		res = *st.done
	}
	st.phase, st.writes, st.writing = streamEnded, nil, false
	m.resp.res, m.resp.shown = res, true
	m.forgetKnownAfter(res)
	st.view = st.view.ending(m.resp.failure(), st.win.Total() > 0)
	m.resp.stream = st
	if g := res.GRPC; g != nil {
		m.resp.view = respView{pages: []bodyView{newBody(nil), pairsPage(m.st, "headers", g.Headers), pairsPage(m.st, "trailers", g.Trailers)},
			labels: []string{"Messages", counted("Headers", len(g.Headers)), counted("Trailers", len(g.Trailers))}}.withTests(m.st, res)
	}
	m.resp.stream.recording = true
	s, msgs, gen := st.s, st.win.Messages(), m.resp.gen
	return m, func() tea.Msg { return streamRecordedMsg{gen: gen, err: s.Record(res, msgs)} }
}

// gotRecorded ends the stream's work, then does what was waiting for it.
// A failure to record is shown, unless the program is quitting.
func (m Model) gotRecorded(msg streamRecordedMsg) (Model, tea.Cmd) {
	if msg.gen != m.resp.gen || !m.resp.stream.recording {
		m.fail(msg.err)
		return m, nil
	}
	p := m.resp.stream.pending
	m.resp.stream.recording, m.resp.stream.pending = false, pendingAction{}
	if !p.quit {
		m.fail(msg.err)
	}
	if p.run == nil {
		return m, nil
	}
	// what waited takes over: a dialog opened meanwhile gives way to it, but
	// a quit asks about a dialog's changes first
	if !p.quit {
		m = m.closeDialog()
	}
	return p.run(m)
}

// endingLines say how a stream that ended as f says went wrong, if it did:
// why it failed, wrapped to w cells, or its status's message and details.
func endingLines(st styles, f failure, w int) []string {
	switch f.res.Outcome() {
	case core.OutcomeTransport:
		return append(explain(f).lines(st, w), notChecked(st, f.res, w)...)
	case core.OutcomeErrorStatus:
		lines, _ := statusLines(st, f.res.GRPC)
		return lines
	}
	return nil
}

// cancelStream cancels the open stream, in a command; its last events are
// read as usual.
func (m Model) cancelStream() (Model, tea.Cmd) {
	m.resp.stream.phase = streamClosing
	m.resp.stream.writes = nil
	s := m.resp.stream.s
	return m, func() tea.Msg {
		s.Cancel()
		return nil
	}
}

// abandon cancels s and reads its events to the end, dropping them: for a
// stream no longer shown. It does nothing for no stream.
func abandon(s Stream) tea.Cmd {
	if s == nil {
		return nil
	}
	return func() tea.Msg {
		s.Cancel()
		for range s.Events() { //nolint:revive // the events are dropped
		}
		return nil
	}
}
