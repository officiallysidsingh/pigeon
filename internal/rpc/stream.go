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
// call. Send, CloseSend and Cancel may be called from any goroutine,
// including one other than the goroutine reading Events.
type Stream struct {
	c       *Client
	spec    core.GRPCSpec
	method  Method
	r       resolver
	conn    *grpc.ClientConn
	ctx     context.Context
	cancel  context.CancelFunc
	started time.Time
	events  chan Event
	exited  chan struct{}

	// header and trailer are filled in by grpc-go by the time the stream
	// has finished.
	header, trailer metadata.MD

	// sendMu serialises SendMsg and CloseSend, which grpc-go forbids
	// calling concurrently, and keeps sends off the channel once it closes.
	sendMu sync.Mutex
	cs     grpc.ClientStream
	closed bool // the sending side is closed; guarded by sendMu

	// emitMu orders events on the channel and their timestamps.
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
		events: make(chan Event, eventBuffer), exited: make(chan struct{})}
	s.open(ctx, first, firstJSON)
	return s, nil
}

// streamContext is ctx with a deadline only when timeout is set.
func streamContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout > 0 {
		return context.WithTimeout(ctx, timeout)
	}
	return context.WithCancel(ctx)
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
	ctx, cancel := streamContext(ctx, s.spec.Timeout)
	s.ctx, s.cancel = ctx, cancel
	desc := &grpc.StreamDesc{
		ServerStreams: s.method.Kind != ClientStream,
		ClientStreams: s.method.Kind != ServerStream,
	}
	s.started = s.c.now()
	cs, err := s.conn.NewStream(metadata.NewOutgoingContext(ctx, outgoingMetadata(s.spec.Metadata)),
		desc, fullMethod(s.method), grpc.Header(&s.header), grpc.Trailer(&s.trailer))
	s.cs = cs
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
// Delivery of a message event blocks until the consumer reads it or the
// stream's context is cancelled, so a slow consumer slows the stream and
// nothing is dropped while it is live. Once the context is cancelled (by
// Cancel, by the context passed to Client.Stream, or by the deadline),
// message events not yet delivered may be discarded; the Done event is
// still delivered, with a blocking send, so a consumer must keep reading
// until the channel is closed. By then the connection is closed and every
// goroutine the stream started has returned.
//
// Done.GRPC holds the status, headers and trailers when the server ended
// the stream with a status, OK included, and its Messages is empty: the
// consumer owns the messages. When no status came from the server Done.Err
// says why (cancelled, timed out after <timeout>, connect to <target>: ...)
// and Done.GRPC is nil.
func (s *Stream) Events() <-chan Event { return s.events }

// Send sends one message, the JSON form of the method's input type, and
// emits its sent event. Invalid JSON is an error and leaves the stream open.
// A server-streaming method takes no message but its first. Once CloseSend
// was called or the stream has ended, Send returns ErrStreamClosed. Send
// may block while the event channel is full.
func (s *Stream) Send(messageJSON string) error {
	if s.method.Kind == ServerStream {
		return fmt.Errorf("%s/%s takes a single request message", s.method.Service, s.method.Name)
	}
	msg, rendered, err := encodeMessage(s.method.Input, messageJSON, s.r)
	if err != nil {
		return err
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.closed {
		return ErrStreamClosed
	}
	return s.sendLocked(msg, rendered)
}

// sendLocked sends msg and emits its event. The caller holds sendMu, or no
// other goroutine can see the stream yet.
func (s *Stream) sendLocked(msg proto.Message, rendered string) error {
	if err := s.cs.SendMsg(msg); err != nil {
		// grpc-go reports why through RecvMsg; the Done event has it.
		return ErrStreamClosed
	}
	s.emit(core.DirectionSent, rendered)
	return nil
}

// CloseSend closes the sending side; the server sees the end of its input.
// It is idempotent, and a no-op for a server-streaming method.
func (s *Stream) CloseSend() error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.cs.CloseSend()
}

// Cancel ends the stream; Done.Err is then "cancelled" unless the stream
// had already ended. It is idempotent and safe after the end.
func (s *Stream) Cancel() { s.cancel() }

// emit delivers a message event unless the stream's context ends first.
func (s *Stream) emit(dir core.Direction, text string) {
	s.emitMu.Lock()
	defer s.emitMu.Unlock()
	ev := Event{Message: &core.StreamMessage{Direction: dir, At: s.c.now(), JSON: text}}
	select {
	case s.events <- ev:
	case <-s.ctx.Done():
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
	res := s.result(err)
	s.cancel()
	_ = s.conn.Close()
	// Wait for a Send in progress, so no event follows Done. Any later
	// SendMsg fails, because the stream has finished.
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.events <- Event{Done: &res}
	close(s.events)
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

// abandon cancels the stream and waits for grpc-go to finish it.
func (s *Stream) abandon(err error) error {
	s.cancel()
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
	return completion(s.ctx, err, s.spec.Target, s.spec.Timeout, s.header, s.trailer, s.r)
}
