package rpc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// defaultUnaryTimeout bounds a unary call whose spec sets no timeout.
const defaultUnaryTimeout = 30 * time.Second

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
// or the message is invalid) Result.Err says why and Result.GRPC is nil.
// Metadata values never appear in Err.
func (c *Client) Unary(ctx context.Context, spec core.GRPCSpec) core.Result {
	res := core.Result{Kind: core.KindGRPC, Started: c.now()}
	g, err := c.unary(ctx, spec)
	if err != nil {
		res.Err = err.Error()
	}
	res.GRPC = g
	res.Duration = c.now().Sub(res.Started)
	return res
}

// unary discovers the method, parses the message and makes the call.
func (c *Client) unary(ctx context.Context, spec core.GRPCSpec) (*core.GRPCResult, error) {
	cat, err := c.Discover(ctx, spec)
	if err != nil {
		return nil, err
	}
	m, err := cat.Method(spec.Service, spec.Method)
	if err != nil {
		return nil, err
	}
	if m.Kind != Unary {
		return nil, fmt.Errorf("%s/%s is a streaming method", m.Service, m.Name)
	}
	r := resolver{types: cat.Types()}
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

// invoke makes the call on conn and classifies how it ended.
func (c *Client) invoke(ctx context.Context, conn *grpc.ClientConn, spec core.GRPCSpec, m Method, req proto.Message, r resolver) (*core.GRPCResult, error) {
	timeout := spec.Timeout
	if timeout == 0 {
		timeout = defaultUnaryTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, outgoingMetadata(spec.Metadata))
	resp := dynamicpb.NewMessage(m.Output)
	var header, trailer metadata.MD
	err := conn.Invoke(ctx, "/"+m.Service+"/"+m.Name, req, resp, grpc.Header(&header), grpc.Trailer(&trailer))
	out := &core.GRPCResult{Code: "OK", Headers: metadataPairs(header), Trailers: metadataPairs(trailer)}
	if err == nil {
		if err := c.receive(out, resp, r); err != nil {
			return nil, err
		}
		return out, nil
	}
	if local := localFailure(ctx, err, spec.Target, timeout, header, trailer); local != nil {
		return nil, local
	}
	setStatus(out, err, r)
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

// localFailure returns an error when err did not come from the server: the
// call's context ended, or the transport failed before the server answered.
// Anything else is a status the server sent.
func localFailure(ctx context.Context, err error, target string, timeout time.Duration, header, trailer metadata.MD) error {
	switch code := status.Code(err); {
	case code == codes.Canceled && ctx.Err() != nil:
		return errors.New("cancelled")
	case code == codes.DeadlineExceeded && ctx.Err() != nil:
		return fmt.Errorf("timed out after %s", timeout)
	case code == codes.Unavailable && len(header) == 0 && len(trailer) == 0:
		return fmt.Errorf("connect to %s: %s", target, status.Convert(err).Message())
	}
	return nil
}
