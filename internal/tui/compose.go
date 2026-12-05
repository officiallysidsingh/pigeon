package tui

import (
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// readOnlyText is what the footer says when a field other than the message
// is edited while a stream is open.
const readOnlyText = "Cancel the stream (ctrl+x) to edit the request"

// writtenMsg reports one write to the stream of send number gen: a
// message sent, or the Sending side closed.
type writtenMsg struct {
	gen   int
	close bool
	err   error
}

// writeOp is a write waiting its turn: a message to send, or closing the
// sending side.
type writeOp struct {
	close bool
	text  string
}

// singleMessageText is what the footer says when a server stream is asked
// to send or close: it takes its one request message only.
const singleMessageText = "This method takes a single request message"

// sendClosedText is what the footer says once the sending side is closed,
// or closing it is asked for.
const sendClosedText = "Sending side closed"

// sendMessage queues the message being composed to be sent on the open
// stream; the text stays to be edited. A server stream takes no more than
// its first message, and nothing is sent once closing was asked for.
func (m Model) sendMessage() (Model, tea.Cmd) {
	st := m.resp.stream
	switch {
	case st.phase != streamOpen:
		return m, nil
	case st.kind == rpc.ServerStream:
		m.message = singleMessageText
		return m, nil
	case st.closeAsked:
		m.message = sendClosedText
		return m, nil
	}
	return m.queueWrite(writeOp{text: m.open.ed.work.GRPC.Message})
}

// closeSend queues closing the sending side of the open stream, once. A
// server stream has no sending side to close.
func (m Model) closeSend() (Model, tea.Cmd) {
	st := m.resp.stream
	switch {
	case st.phase != streamOpen || st.closeAsked:
		return m, nil
	case st.kind == rpc.ServerStream:
		m.message = singleMessageText
		return m, nil
	}
	m.resp.stream.closeAsked = true
	return m.queueWrite(writeOp{close: true})
}

// queueWrite adds op to the stream's writes, which run one at a time in
// the order asked.
func (m Model) queueWrite(op writeOp) (Model, tea.Cmd) {
	m.resp.stream.writes = append(slices.Clone(m.resp.stream.writes), op)
	return m.nextWrite()
}

// nextWrite starts the first queued write, in a command, unless one is
// running.
func (m Model) nextWrite() (Model, tea.Cmd) {
	st := &m.resp.stream
	if st.writing || len(st.writes) == 0 {
		return m, nil
	}
	op, s, gen := st.writes[0], st.s, m.resp.gen
	st.writes, st.writing = st.writes[1:], true
	return m, func() tea.Msg {
		if op.close {
			return writtenMsg{gen: gen, close: true, err: s.CloseSend()}
		}
		return writtenMsg{gen: gen, err: s.Send(op.text)}
	}
}

// gotWritten says how a write went, then starts the next one. A message
// that is not valid for the method is refused and the stream goes on. The
// result of a write to a stream that has ended, or is no longer shown, is
// dropped quietly.
func (m Model) gotWritten(msg writtenMsg) (Model, tea.Cmd) {
	if msg.gen != m.resp.gen || m.resp.stream.phase == streamNone || m.resp.stream.phase == streamEnded {
		return m, nil
	}
	m.resp.stream.writing = false
	var me *rpc.MessageError
	switch {
	case msg.err == nil && msg.close:
		m.message = sendClosedText
	case msg.err == nil:
	case errors.As(msg.err, &me):
		m.message, m.failed = invalidMessageText(me), true
	case errors.Is(msg.err, rpc.ErrStreamClosed):
		m.message, m.failed = "the stream has ended", true
	default:
		m.fail(msg.err)
	}
	return m.nextWrite()
}

// invalidMessageText says that a message is not valid JSON for the method,
// and where, without repeating the parser's words, which quote the text.
func invalidMessageText(me *rpc.MessageError) string {
	text := "The message is not valid JSON for this method"
	if me.Line > 0 {
		text += fmt.Sprintf(" (line %d, column %d)", me.Line, me.Column)
	}
	return text + "."
}

// readOnly says, while a history entry is shown or a stream is open, that
// the request cannot be changed, and reports whether it did.
func (m *Model) readOnly() bool {
	switch {
	case m.viewingHistory():
		m.message = historyReadOnlyText
	case m.streaming():
		m.message = readOnlyText
	default:
		return false
	}
	return true
}
