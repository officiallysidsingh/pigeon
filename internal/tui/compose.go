package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// readOnlyText is what the footer says when a field other than the message
// is edited while a stream is open.
const readOnlyText = "cancel the stream (ctrl+x) to edit the request"

// composedMsg reports a message sent on the open stream.
type composedMsg struct{ err error }

// sendClosedMsg reports the sending side of the open stream closed.
type sendClosedMsg struct{ err error }

// sendMessage sends the message being composed on the open stream, in a
// command; the text stays to be edited. A server stream takes no more
// than its first message.
func (m Model) sendMessage() (Model, tea.Cmd) {
	st := m.resp.stream
	switch {
	case st.phase != streamOpen:
		return m, nil
	case st.kind == rpc.ServerStream:
		m.message = "this method takes a single request message"
		return m, nil
	}
	s, text := st.s, m.open.ed.work.GRPC.Message
	return m, func() tea.Msg { return composedMsg{err: s.Send(text)} }
}

// gotComposed says why a message was not sent: it is not valid for the
// method, which the stream survives, or the stream has ended.
func (m Model) gotComposed(msg composedMsg) Model {
	var me *rpc.MessageError
	switch {
	case msg.err == nil:
	case errors.As(msg.err, &me):
		m.message, m.failed = "invalid message: "+clean(me.Detail), true
	case errors.Is(msg.err, rpc.ErrStreamClosed):
		m.message, m.failed = "the stream has ended", true
	default:
		m.fail(msg.err)
	}
	return m
}

// closeSend closes the sending side of the open stream, in a command.
func (m Model) closeSend() (Model, tea.Cmd) {
	if m.resp.stream.phase != streamOpen {
		return m, nil
	}
	s := m.resp.stream.s
	return m, func() tea.Msg { return sendClosedMsg{err: s.CloseSend()} }
}

// gotSendClosed says the sending side is closed, or why it is not.
func (m Model) gotSendClosed(msg sendClosedMsg) Model {
	if msg.err != nil {
		m.fail(msg.err)
	} else {
		m.message = "sending side closed"
	}
	return m
}

// readOnly says, while a stream is open, that the request cannot be
// changed, and reports whether it did.
func (m *Model) readOnly() bool {
	if m.streaming() {
		m.message = readOnlyText
	}
	return m.streaming()
}
