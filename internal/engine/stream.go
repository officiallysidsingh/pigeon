package engine

import (
	"context"
	"errors"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

var (
	errNotGRPC       = errors.New("not a gRPC request")
	errNotConfigured = errors.New("gRPC is not configured")
)

// Session is an open stream. Its events and their delivery are those of
// rpc.Stream.Events: a sent event comes before the message is sent, nothing
// is dropped unless the consumer cancels, and a consumer must read Events
// until it is closed. Cancel may be called from any goroutine. Send and
// CloseSend wait while the event channel is full, so they must not be
// called from the goroutine reading Events.
type Session interface {
	Events() <-chan rpc.Event
	Send(messageJSON string) error
	CloseSend() error
	Cancel()
	// Opened reports whether the stream reached its server: see
	// rpc.Stream.Opened. When it is false the Done event says why not.
	Opened() bool
}

// OpenStream prepares a gRPC request and opens a stream of its method,
// which must be a streaming one. An error means nothing was opened; its
// text, and that of the Done event's Err, has every secret value replaced
// by ***. Messages, status, details, headers and trailers are returned as
// received. The engine logs one line when the stream ends.
func (e *Engine) OpenStream(ctx context.Context, o SendOptions) (Prepared, Session, error) {
	p, err := e.Prepare(o)
	if err != nil {
		return p, nil, err
	}
	if err := e.grpcReady(p); err != nil {
		return p, nil, err
	}
	s, err := e.open(ctx, p)
	return p, s, err
}

// OpenMessages is OpenStream for a method that takes a stream of messages:
// it sends those of the request, in order, and closes the sending side. All
// of them are checked before the stream is opened.
func (e *Engine) OpenMessages(ctx context.Context, o SendOptions) (Prepared, Session, error) {
	p, err := e.Prepare(o)
	if err != nil {
		return p, nil, err
	}
	if err := e.grpcReady(p); err != nil {
		return p, nil, err
	}
	s, err := e.openMessages(ctx, p)
	return p, s, err
}

// openMessages is OpenMessages for a gRPC request that is prepared.
func (e *Engine) openMessages(ctx context.Context, p Prepared) (Session, error) {
	g := *p.Resolved.Request.GRPC
	if err := e.RPC.CheckMessages(ctx, g); err != nil {
		return nil, redact(core.NewRedactor(p.Resolved.Secrets), err)
	}
	s, err := e.open(ctx, p)
	if err != nil {
		return nil, err
	}
	go func() { // sending waits for the reader of Events
		for _, m := range g.Messages {
			if s.Send(m) != nil {
				return // the stream has ended
			}
		}
		_ = s.CloseSend()
	}()
	return s, nil
}

// open is OpenStream for a gRPC request that is prepared.
func (e *Engine) open(ctx context.Context, p Prepared) (Session, error) {
	r := p.Resolved.Request
	red := core.NewRedactor(p.Resolved.Secrets)
	st, err := e.RPC.Stream(ctx, *r.GRPC)
	if err != nil {
		return nil, redact(red, err)
	}
	s := &session{stream: st, red: red, e: e, p: p, eval: core.NewEvaluator(r),
		events: make(chan rpc.Event), exited: make(chan struct{})}
	go s.forward()
	return s, nil
}

// IsStreaming reports whether p calls a streaming gRPC method: false for a
// REST request; for gRPC it discovers the method, from the cache when it
// can. Front ends call Prepare, then IsStreaming, then Send or OpenStream.
func (e *Engine) IsStreaming(ctx context.Context, p Prepared) (bool, error) {
	if p.Resolved.Request.Kind != core.KindGRPC {
		return false, nil
	}
	m, err := e.Method(ctx, p)
	if err != nil {
		return false, err
	}
	return m.Kind != rpc.Unary, nil
}

// Method discovers the gRPC method p calls, from the cache when it can. The
// error text has every secret value replaced by ***.
func (e *Engine) Method(ctx context.Context, p Prepared) (rpc.Method, error) {
	cat, err := e.Catalog(ctx, p)
	if err != nil {
		return rpc.Method{}, err
	}
	g := p.Resolved.Request.GRPC
	m, err := cat.Method(g.Service, g.Method)
	if err != nil {
		return rpc.Method{}, redact(core.NewRedactor(p.Resolved.Secrets), err)
	}
	return m, nil
}

// Catalog discovers the services of the server p calls, from the cache
// when it can. The error text has every secret value replaced by ***.
func (e *Engine) Catalog(ctx context.Context, p Prepared) (*rpc.Catalog, error) {
	if err := e.grpcReady(p); err != nil {
		return nil, err
	}
	cat, err := e.RPC.Discover(ctx, *p.Resolved.Request.GRPC)
	if err != nil {
		return nil, redact(core.NewRedactor(p.Resolved.Secrets), err)
	}
	return cat, nil
}

// Forget drops the cached discovery for p, so that the next Catalog or
// Method asks the server, or reads the proto files, again.
func (e *Engine) Forget(p Prepared) error {
	if err := e.grpcReady(p); err != nil {
		return err
	}
	e.RPC.Forget(*p.Resolved.Request.GRPC)
	return nil
}

// grpcReady says why p cannot be discovered: it is not a gRPC request, or
// the engine has no gRPC caller.
func (e *Engine) grpcReady(p Prepared) error {
	switch {
	case p.Resolved.Request.Kind != core.KindGRPC:
		return errNotGRPC
	case e.RPC == nil:
		return errNotConfigured
	}
	return nil
}

// redact is err with every secret value in its text replaced by ***, and
// the reason it was marked with.
func redact(red core.Redactor, err error) error {
	out := errors.New(red.String(err.Error()))
	if r := core.ReasonOf(err); r != "" {
		return core.WithReason(r, out)
	}
	return out
}

// session passes a stream's events on, checking each message as it goes by,
// completes the Done event with the results, redacts its Err, and logs the
// end.
type session struct {
	stream *rpc.Stream
	red    core.Redactor
	e      *Engine
	p      Prepared
	eval   *core.Evaluator // used by forward only
	events chan rpc.Event
	exited chan struct{}
}

func (s *session) Events() <-chan rpc.Event { return s.events }

// Send passes the stream's errors on with their text redacted, keeping
// rpc.ErrStreamClosed and *rpc.MessageError recognisable with errors.Is and
// errors.As.
func (s *session) Send(messageJSON string) error {
	err := s.stream.Send(messageJSON)
	var me *rpc.MessageError
	switch {
	case err == nil || errors.Is(err, rpc.ErrStreamClosed):
		return err
	case errors.As(err, &me):
		return &rpc.MessageError{Line: me.Line, Column: me.Column, Detail: s.red.String(me.Detail)}
	}
	return redact(s.red, err)
}

func (s *session) CloseSend() error { return s.stream.CloseSend() }

func (s *session) Cancel() { s.stream.Cancel() }

func (s *session) Opened() bool { return s.stream.Opened() }

// forward passes every event on until the stream's channel closes.
func (s *session) forward() {
	defer close(s.exited)
	defer close(s.events)
	counts := map[core.Direction]int{}
	for ev := range s.stream.Events() {
		if ev.Message != nil {
			counts[ev.Message.Direction]++
			if ev.Message.Direction == core.DirectionReceived {
				s.eval.Message(ev.Message.JSON)
			}
		} else {
			res := *ev.Done
			res.Err = s.red.String(res.Err)
			res = s.p.finish(s.eval, res)
			s.p.values.keep(s.p.from, res)
			ev.Done = &res
			s.e.logger().Info("stream", "ref", string(s.p.Ref), "env", s.p.Env,
				"outcome", outcomeName(res.Outcome()), "duration", res.Duration,
				"sent", counts[core.DirectionSent], "received", counts[core.DirectionReceived])
		}
		s.events <- ev
	}
}

// MaxStreamMessages is how many messages a Window keeps.
const MaxStreamMessages = 10000

// Window is a bounded history of a stream's messages for front ends: it
// keeps the newest MaxStreamMessages and counts the rest, so the memory for
// a stream that never ends stays bounded. The zero value is ready to use. A
// Window is not safe for concurrent use.
type Window struct {
	buf   []core.StreamMessage
	start int // index of the oldest message once buf is full
	total int
}

// Add appends m, dropping the oldest message when the window is full.
func (w *Window) Add(m core.StreamMessage) {
	w.total++
	if len(w.buf) < MaxStreamMessages {
		w.buf = append(w.buf, m)
		return
	}
	w.buf[w.start] = m
	w.start = (w.start + 1) % MaxStreamMessages
}

// Messages returns a copy of the kept messages, at most MaxStreamMessages,
// oldest first.
func (w *Window) Messages() []core.StreamMessage {
	out := make([]core.StreamMessage, 0, len(w.buf))
	out = append(out, w.buf[w.start:]...)
	return append(out, w.buf[:w.start]...)
}

// Dropped is how many messages were added but are no longer kept.
func (w *Window) Dropped() int { return w.total - len(w.buf) }

// Total is how many messages were added.
func (w *Window) Total() int { return w.total }
