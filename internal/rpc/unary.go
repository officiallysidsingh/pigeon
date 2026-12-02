package rpc

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// DefaultUnaryTimeout bounds a unary call whose spec sets no timeout.
const DefaultUnaryTimeout = 30 * time.Second

// deadlineMargin is how close to a call's deadline a DEADLINE_EXCEEDED
// status may arrive and still be the call timing out. The server enforces
// the deadline too, and its status can reach the client a moment before the
// client's own timer fires.
// A call whose timeout is no longer than the margin is always within it, so
// every DEADLINE_EXCEEDED on such a call is reported as the timeout.
const deadlineMargin = 250 * time.Millisecond

func (c *Client) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

// Unary calls the unary method spec names. A status the server answered
// with, an error status included, is a completed call and fills Result.GRPC.
// When no status came from the server (the connection failed, the call timed
// out or was cancelled, discovery failed, the method is unknown or not unary,
// or the message is invalid) Result.Err says why and Result.GRPC is nil;
// Result.Reason then says which of core's reasons it was, if any.
// Metadata values never appear in Err.
func (c *Client) Unary(ctx context.Context, spec core.GRPCSpec) core.Result {
	started := c.now()
	g, err := c.unary(ctx, spec)
	return c.result(started, g, err)
}

// result is the result of a call that started at started and ended now,
// with the status g or, when it did not complete, err.
func (c *Client) result(started time.Time, g *core.GRPCResult, err error) core.Result {
	res := core.Result{Kind: core.KindGRPC, Started: started, GRPC: g, Duration: c.now().Sub(started)}
	if err != nil {
		res.Err, res.Reason = err.Error(), core.ReasonOf(err)
	}
	return res
}

// unary discovers the method, parses the message and makes the call.
func (c *Client) unary(ctx context.Context, spec core.GRPCSpec) (*core.GRPCResult, error) {
	m, r, err := c.lookup(ctx, spec)
	if err != nil {
		return nil, err
	}
	if m.Kind != Unary {
		return nil, fmt.Errorf("%s/%s is a streaming method", m.Service, m.Name)
	}
	req, err := parseMessage(m.Input, spec.Message, r)
	if err != nil {
		return nil, err
	}
	conn, err := c.dial(spec)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	return c.invoke(ctx, conn, spec, m, req, r)
}

// lookup discovers the method spec names and returns it with a resolver for
// its catalog's types.
func (c *Client) lookup(ctx context.Context, spec core.GRPCSpec) (Method, resolver, error) {
	cat, err := c.Discover(ctx, spec)
	if err != nil {
		return Method{}, resolver{}, err
	}
	m, err := cat.Method(spec.Service, spec.Method)
	return m, resolver{types: cat.Types()}, err
}

// invoke makes the call on conn and classifies how it ended.
func (c *Client) invoke(ctx context.Context, conn *grpc.ClientConn, spec core.GRPCSpec, m Method, req proto.Message, r resolver) (*core.GRPCResult, error) {
	timeout := spec.Timeout
	if timeout == 0 {
		timeout = DefaultUnaryTimeout
	}
	ctx, cancel, timeout := callContext(ctx, timeout)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, outgoingMetadata(spec.Metadata))
	resp := dynamicpb.NewMessage(m.Output)
	var header, trailer metadata.MD
	callErr := conn.Invoke(ctx, fullMethod(m), req, resp, grpc.Header(&header), grpc.Trailer(&trailer))
	out, err := completion(ctx, callErr, spec.Target, timeout, header, trailer, r)
	if err != nil || callErr != nil {
		return out, err
	}
	if err := c.receive(out, resp, r); err != nil {
		return nil, err
	}
	return out, nil
}

// fullMethod is the path a call of m is sent to.
func fullMethod(m Method) string { return "/" + m.Service + "/" + m.Name }

// completion classifies how a call on ctx ended. A nil callErr is OK. An
// error that did not come from the server (see localFailure) is returned as
// the error; any other is the status the server sent.
func completion(ctx context.Context, callErr error, target string, timeout time.Duration, header, trailer metadata.MD, r resolver) (*core.GRPCResult, error) {
	out := &core.GRPCResult{Code: "OK", Headers: metadataPairs(header), Trailers: metadataPairs(trailer)}
	if callErr == nil {
		return out, nil
	}
	if local := localFailure(ctx, callErr, target, timeout, header, trailer); local != nil {
		return nil, local
	}
	setStatus(out, callErr, r)
	return out, nil
}

// setStatus copies the status in err, which the server sent, into out.
func setStatus(out *core.GRPCResult, err error, r resolver) {
	st, _ := status.FromError(err)
	out.Code, out.CodeNumber, out.Message = codeName(st.Code()), int(st.Code()), st.Message()
	for _, d := range st.Proto().GetDetails() {
		out.Details = append(out.Details, renderDetail(d, r))
	}
}

// receive adds the response message to out.
func (c *Client) receive(out *core.GRPCResult, resp proto.Message, r resolver) error {
	text, err := renderMessage(resp, r)
	if err != nil {
		return err
	}
	out.Messages = append(out.Messages, core.StreamMessage{Direction: core.DirectionReceived, At: c.now(), JSON: text})
	return nil
}

// callContext is ctx bounded by timeout when it is set. It also returns the
// timeout that bounds the call: zero when there is none, or when ctx's own
// deadline comes first.
func callContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc, time.Duration) {
	if timeout <= 0 {
		ctx, cancel := context.WithCancel(ctx)
		return ctx, cancel, 0
	}
	parent, bounded := ctx.Deadline()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	// An earlier parent deadline is kept as it is, so the two are equal.
	if d, _ := ctx.Deadline(); bounded && d.Equal(parent) {
		return ctx, cancel, 0
	}
	return ctx, cancel, timeout
}

// timedOut reports whether a DEADLINE_EXCEEDED status on a call on ctx is
// the call's deadline passing: ctx has a deadline and it has passed or is
// within deadlineMargin. The server enforces the deadline too, so its status
// may arrive before ctx expires. Far from the deadline, or without one, the
// status is the server's own answer. The deadline is measured with the
// clock ctx uses, not Client.Now.
func timedOut(ctx context.Context) bool {
	d, ok := ctx.Deadline()
	return ok && time.Until(d) < deadlineMargin
}

// timeoutError says the call timed out, and after how long when the
// deadline was pigeon's own timeout.
func timeoutError(timeout time.Duration) error {
	if timeout == 0 {
		return core.WithReason(core.ReasonTimeout, errors.New("timed out"))
	}
	return core.WithReason(core.ReasonTimeout, fmt.Errorf("timed out after %s", timeout))
}

// unreachable is err, a failure to connect, marked with the reason for it:
// the address refused the connection, the name has no address, or anything
// else. grpc-go reports all of them as text, so the text is what tells
// them apart.
// ConnectCause is the cause in text, the text of a failure to connect to
// target: without the "connect to <target>: " this package puts in front,
// and without what grpc-go wraps a cause in, where the text has exactly
// that shape. Anything else is returned as it is.
func ConnectCause(text, target string) string {
	text = strings.TrimPrefix(text, "connect to "+target+": ")
	text = strings.TrimPrefix(text, "rpc error: code = Unavailable desc = ")
	if quoted, ok := strings.CutPrefix(text, "connection error: desc = "); ok {
		if inner, err := strconv.Unquote(quoted); err == nil {
			text = inner
		}
	}
	for _, wrap := range []string{"transport: Error while dialing: ", "transport: authentication handshake failed: ",
		"name resolver error: "} {
		text = strings.TrimPrefix(text, wrap)
	}
	return text
}

// zeroAddresses is in what grpc-go says when its resolver found no address
// for the target's name: its dns resolver reports a name that does not
// exist this way, not as the system's "no such host".
const zeroAddresses = "produced zero addresses"

func unreachable(err error) error {
	reason := core.ReasonConnect
	switch text := err.Error(); {
	case strings.Contains(text, "connection refused"):
		reason = core.ReasonRefused
	case strings.Contains(text, "no such host"), strings.Contains(text, zeroAddresses):
		reason = core.ReasonNoHost
	}
	return core.WithReason(reason, err)
}

// localFailure returns an error when err did not come from the server: the
// call's context ended, or the transport failed before the server answered.
// Anything else is a status the server sent. timeout is the one callContext
// returned: zero when the deadline, if any, was the caller's.
//
// CANCELLED is local only once ctx has ended. Unlike a deadline, a
// cancellation starts at the local context and reaches the server only
// after ctx has ended, so there is no race: a CANCELLED status on a live
// context is the server's own.
func localFailure(ctx context.Context, err error, target string, timeout time.Duration, header, trailer metadata.MD) error {
	switch code := status.Code(err); {
	case code == codes.Canceled && ctx.Err() != nil:
		return core.WithReason(core.ReasonCanceled, errors.New("cancelled"))
	case code == codes.DeadlineExceeded && timedOut(ctx):
		return timeoutError(timeout)
	case code == codes.Unavailable && len(header) == 0 && len(trailer) == 0:
		return unreachable(fmt.Errorf("connect to %s: %s", target, status.Convert(err).Message()))
	}
	return nil
}
