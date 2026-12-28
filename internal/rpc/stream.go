package rpc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// eventBuffer is the capacity of a stream's event channel.
const eventBuffer = 64

// ErrStreamClosed is returned by Stream.Send once the sending side has been
// closed or the stream has ended.
var ErrStreamClosed = errors.New("stream is closed")

// Event is one step of a stream: a message, or the end.
type Event struct {
	Message *core.StreamMessage // one message sent or received
	Done    *core.Result        // final event; the channel closes after it
}

// Stream is an open server-streaming, client-streaming or bidirectional
// call. Cancel may be called from any goroutine. Send and CloseSend may be
// called from any goroutine but the one reading Events: they can wait for
// the consumer to make room on the channel.
type Stream struct {
	c      *Client
	spec   core.GRPCSpec
	method Method
	r      resolver
	conn   *grpc.ClientConn
	// ctx is the call's context, with its deadline; abort ends the call
	// alone, and timeout is the one callContext says bounds it. cancel is
	// the consumer's: Cancel, or the caller's context ending, closes
	// stopped, and only then may events be discarded.
	ctx     context.Context
	abort   context.CancelFunc
	timeout time.Duration
	cancel  context.CancelFunc
	stopped <-chan struct{}
	started time.Time
	events  chan Event
	exited  chan struct{}
	// recvEnded is closed once the receive loop has returned.
	recvEnded chan struct{}

	// header and trailer are filled in by grpc-go by the time the stream
	// has finished.
	header, trailer metadata.MD

	// sendMu is held by a Send from its sent event through SendMsg, and by
	// CloseSend. It serialises SendMsg and CloseSend, which grpc-go forbids
	// calling concurrently, and run takes it to set closed before Done, so
	// no event follows Done.
	sendMu sync.Mutex
	cs     grpc.ClientStream
	opened bool // NewStream started the call; set before the stream is returned
	closed bool // the sending side is closed or the stream ended; guarded by sendMu

	// emitMu is held only while one event is put on the channel; it keeps
	// the timestamps in channel order. It is never held across SendMsg, so
	// receiving never waits for a send.
	emitMu sync.Mutex
}

// renderError is a received message that cannot be written as JSON.
type renderError struct{ error }

// Stream opens a streaming call of the method spec names. Discovery, an
// unknown method, a unary method, an unknown TLS mode or a failure to dial
// is returned as the error, and nothing is opened. For a server-streaming
// method the request message is spec.Message (empty means {}), checked
// before anything is opened; the stream sends it and closes its sending
// side itself. For client-streaming and bidirectional methods spec.Message
// is ignored and nothing is sent until Send. The stream has a deadline only
// when spec.Timeout is set. Everything else, a failure to connect included,
// is reported by the Done event.
func (c *Client) Stream(ctx context.Context, spec core.GRPCSpec) (*Stream, error) {
	m, r, err := c.lookup(ctx, spec)
	if err != nil {
		return nil, err
	}
	if m.Kind == Unary {
		return nil, fmt.Errorf("%s/%s is a unary method", m.Service, m.Name)
	}
	var first proto.Message
	var firstJSON string
	if m.Kind == ServerStream {
		if first, firstJSON, err = encodeMessage(m.Input, spec.Message, r); err != nil {
			return nil, err
		}
	}
	conn, err := c.dial(spec)
	if err != nil {
		return nil, err
	}
	s := &Stream{c: c, spec: spec, method: m, r: r, conn: conn,
		events: make(chan Event, eventBuffer), exited: make(chan struct{}), recvEnded: make(chan struct{})}
	s.open(ctx, first, firstJSON)
	return s, nil
}

// CheckMessages reports the first of spec.Messages that is not valid for the
// method spec names, by its number and where in it the problem is, and
// repeats nothing of it. For a method that takes a single message there is
// nothing to check.
func (c *Client) CheckMessages(ctx context.Context, spec core.GRPCSpec) error {
	m, r, err := c.lookup(ctx, spec)
	if err != nil || m.Kind == Unary || m.Kind == ServerStream {
		return err
	}
	for i, text := range spec.Messages {
		if _, _, err := encodeMessage(m.Input, text, r); err != nil {
			return fmt.Errorf("invalid message %d%s", i+1, place(err))
		}
	}
	return nil
}

// place is where in a message the problem err is, when that is known.
func place(err error) string {
	var me *MessageError
	switch {
	case !errors.As(err, &me) || me.Column == 0:
		return ""
	case me.Line == 1:
		return fmt.Sprintf(" at column %d", me.Column)
	}
	return fmt.Sprintf(" at line %d, column %d", me.Line, me.Column)
}

// encodeMessage parses text as a md message and renders what will be sent.
func encodeMessage(md protoreflect.MessageDescriptor, text string, r resolver) (proto.Message, string, error) {
	msg, err := parseMessage(md, text, r)
	if err != nil {
		return nil, "", err
	}
	rendered, err := renderMessage(msg, r)
	return msg, rendered, err
}

// open starts the call on a context derived from ctx, sends the single
// request of a server stream, and starts the goroutine that receives.
func (s *Stream) open(ctx context.Context, first proto.Message, firstJSON string) {
	ctx, cancel := context.WithCancel(ctx)
	s.cancel, s.stopped = cancel, ctx.Done()
	ctx, abort, timeout := callContext(ctx, s.spec.Timeout)
	s.ctx, s.abort, s.timeout = ctx, abort, timeout
	desc := &grpc.StreamDesc{
		ServerStreams: s.method.Kind != ClientStream,
		ClientStreams: s.method.Kind != ServerStream,
	}
	s.started = s.c.now()
	cs, err := s.conn.NewStream(metadata.NewOutgoingContext(ctx, outgoingMetadata(s.spec.Metadata)),
		desc, fullMethod(s.method), grpc.Header(&s.header), grpc.Trailer(&s.trailer))
	s.cs, s.opened = cs, err == nil
	// A server stream's single message is its last: grpc-go closes the
	// sending side after it, so the stream takes no other.
	s.closed = err != nil || first != nil
	if err == nil && first != nil {
		// A failure here ends the stream; the Done event reports it.
		_ = s.sendLocked(first, firstJSON)
	}
	go s.run(err)
}

// Events returns the stream's events, in the order they happened: every
// message sent and received, then one event with Done set, after which the
// channel is closed.
//
// A message is sent only after its sent event is on the channel, so a
// reply never comes before the message it answers.
//
// Delivery of a message event blocks until the consumer reads it, so a slow
// consumer slows the stream and nothing is dropped: not while the stream is
// live, and not when it ends by itself (with a status, a deadline or a
// failure), when every event already accepted is delivered before Done.
// Only once the consumer cancels (Cancel, or the context passed to
// Client.Stream ends) may message events not yet delivered be discarded.
// The Done event is always delivered, with a blocking send, so a consumer
// must keep reading until the channel is closed. By then the connection is
// closed and every goroutine the stream started has returned.
//
// Done.GRPC holds the status, headers and trailers when the server ended
// the stream with a status, OK included, and its Messages is empty: the
// consumer owns the messages. When no status came from the server Done.Err
// says why (cancelled, timed out after <timeout>, connect to <target>: ...)
// and Done.GRPC is nil. A DEADLINE_EXCEEDED status that arrives at or just
// before the stream's deadline is the stream timing out, not a status.
func (s *Stream) Events() <-chan Event { return s.events }

// Send emits the sent event of one message, the JSON form of the method's
// input type, then sends it. Once CloseSend was called or the stream has
// ended, Send returns ErrStreamClosed, whatever the message. Invalid JSON is
// an error and leaves the stream open. A server-streaming method takes no
// message but its first. If the consumer has cancelled, nothing is sent and
// Send returns ErrStreamClosed. If sending fails after the event was
// emitted, the event stays, Send returns ErrStreamClosed and the Done event
// says why the stream ended. Send waits while the event channel is full, so
// it must not be called from the goroutine reading Events.
func (s *Stream) Send(messageJSON string) error {
	if s.method.Kind == ServerStream {
		return fmt.Errorf("%s/%s takes a single request message", s.method.Service, s.method.Name)
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.closed {
		return ErrStreamClosed
	}
	msg, rendered, err := encodeMessage(s.method.Input, messageJSON, s.r)
	if err != nil {
		return err
	}
	return s.sendLocked(msg, rendered)
}

// sendLocked emits msg's sent event and then sends it. The caller holds
// sendMu, or no other goroutine can see the stream yet.
func (s *Stream) sendLocked(msg proto.Message, rendered string) error {
	if !s.emit(core.DirectionSent, rendered) {
		return ErrStreamClosed
	}
	if err := s.cs.SendMsg(msg); err != nil {
		// grpc-go reports why through RecvMsg; the Done event has it.
		return ErrStreamClosed
	}
	if s.c.afterSendMsg != nil {
		s.c.afterSendMsg(s)
	}
	return nil
}

// CloseSend closes the sending side; the server sees the end of its input.
// It is idempotent, and a no-op for a server-streaming method or after the
// end. It waits for a Send in progress, so like Send it must not be called
// from the goroutine reading Events.
func (s *Stream) CloseSend() error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.cs.CloseSend()
}

// Opened reports whether the call was started on a connection to the
// server. grpc-go starts a call only once it has picked a transport that is
// ready, waiting while the connection is being made, so true means the
// server was reached; false means the Done event says why it was not.
func (s *Stream) Opened() bool { return s.opened }

// Cancel ends the stream; Done.Err is then "cancelled" unless the stream
// had already ended. It is idempotent and safe after the end.
func (s *Stream) Cancel() { s.cancel() }

// emit delivers a message event, unless the consumer cancels first; it
// reports whether the event was delivered.
func (s *Stream) emit(dir core.Direction, text string) bool {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	ev := Event{Message: &core.StreamMessage{Direction: dir, At: s.c.now(), JSON: text}}
	select {
	case s.events <- ev:
		return true
	case <-s.stopped:
		return false
	}
}

// run receives until the stream ends, then releases everything and
// delivers the Done event. openErr is why the stream could not be opened.
func (s *Stream) run(openErr error) {
	defer close(s.exited)
	err := openErr
	if err == nil {
		err = s.receive()
	}
	close(s.recvEnded)
	if s.c.beforeClose != nil {
		s.c.beforeClose(s)
	}
	res := s.result(err)
	_ = s.conn.Close()
	// Wait for a Send in progress, whose event is delivered, then close
	// the stream so no later Send touches the channel.
	s.sendMu.Lock()
	s.closed = true
	s.events <- Event{Done: &res}
	close(s.events)
	s.sendMu.Unlock()
	s.cancel()
}

// receive emits every received message and returns how the stream ended:
// io.EOF for OK, a renderError, or the error RecvMsg returned. It returns
// only once grpc-go has finished the stream.
func (s *Stream) receive() error {
	for {
		msg := dynamicpb.NewMessage(s.method.Output)
		if err := s.cs.RecvMsg(msg); err != nil {
			return err
		}
		text, err := renderMessage(msg, s.r)
		if err != nil {
			return s.abandon(renderError{err})
		}
		s.emit(core.DirectionReceived, text)
	}
}

// abandon ends the call and waits for grpc-go to finish it. Events already
// accepted are still delivered.
func (s *Stream) abandon(err error) error {
	s.abort()
	for {
		if s.cs.RecvMsg(dynamicpb.NewMessage(s.method.Output)) != nil {
			return err
		}
	}
}

// result is the Done event's result for a stream that ended with err.
func (s *Stream) result(err error) core.Result {
	g, err := s.outcome(err)
	return s.c.result(s.started, g, err)
}

// outcome classifies how the stream ended, as Unary does for a call.
func (s *Stream) outcome(err error) (*core.GRPCResult, error) {
	var render renderError
	if errors.As(err, &render) {
		return nil, render.error
	}
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return completion(s.ctx, err, s.spec.Target, s.timeout, s.header, s.trailer, s.r)
}
