package rpc_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	spb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
)

var t0 = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// steppingClock returns t0 and then moves on 5 ms with every reading.
func steppingClock() func() time.Time {
	var n atomic.Int64
	return func() time.Time { return t0.Add(time.Duration(n.Add(1)-1) * 5 * time.Millisecond) }
}

// unaryClient starts a test server with reflection and returns a client for
// it and the target.
func unaryClient(t *testing.T, opts ...rpctest.Option) (*rpc.Client, string) {
	t.Helper()
	target, dial := rpctest.Start(t, append([]rpctest.Option{rpctest.WithReflection()}, opts...)...)
	return &rpc.Client{Dial: dial, Now: steppingClock()}, target
}

func callSpec(target, method, msg string, md ...core.Pair) core.GRPCSpec {
	spec := reflectionSpec(target, md...)
	spec.Service, spec.Method, spec.Message = echoService, method, msg
	return spec
}

func pair(name, value string) core.Pair { return core.Pair{Name: name, Value: value, Enabled: true} }

func TestUnaryEcho(t *testing.T) {
	c, target := unaryClient(t)
	skipped := core.Pair{Name: "x-skip", Value: "no"}
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{"text":"hi"}`, pair("X-Trace", "abc"), skipped))

	require.Empty(t, res.Err)
	require.Equal(t, core.KindGRPC, res.Kind)
	require.Equal(t, t0, res.Started)
	require.Equal(t, 10*time.Millisecond, res.Duration)
	require.Nil(t, res.REST)
	g := res.GRPC
	require.NotNil(t, g)
	require.Equal(t, "OK", g.Code)
	require.Zero(t, g.CodeNumber)
	require.Empty(t, g.Message)
	require.Empty(t, g.Details)
	require.Contains(t, g.Headers, pair("echo-x-trace", "abc"))
	require.NotContains(t, g.Headers, pair("echo-x-skip", "no"))
	require.Equal(t, core.OutcomeOK, res.Outcome())

	require.Len(t, g.Messages, 1)
	m := g.Messages[0]
	require.Equal(t, core.DirectionReceived, m.Direction)
	require.Equal(t, t0.Add(5*time.Millisecond), m.At)
	require.Contains(t, m.JSON, "{\n  \"text\": \"hi\",\n  \"metadataKeys\": [")
	var got struct {
		Text     string
		Metadata map[string]string
	}
	require.NoError(t, json.Unmarshal([]byte(m.JSON), &got))
	require.Equal(t, "hi", got.Text)
	require.Equal(t, "abc", got.Metadata["x-trace"])
	require.NotContains(t, got.Metadata, "x-skip")
}

// TestUnaryEmitsDefaults pins protojson's EmitDefaultValues: scalars, lists
// and maps appear with their zero values; unset messages and oneofs do not.
func TestUnaryEmitsDefaults(t *testing.T) {
	c, target := unaryClient(t)
	res := c.Unary(t.Context(), callSpec(target, "Shape", `{}`))
	require.Empty(t, res.Err)
	require.Equal(t, `{
  "name": "",
  "count": "0",
  "active": false,
  "colour": "COLOUR_UNSPECIFIED",
  "tags": [],
  "scores": {}
}`, res.GRPC.Messages[0].JSON)
}

func TestUnaryWellKnownTypes(t *testing.T) {
	c, target := unaryClient(t)
	msg := `{"createdAt":"2026-11-29T10:00:00Z","ttl":"1.500s",` +
		`"extra":{"@type":"type.googleapis.com/google.protobuf.Duration","value":"3s"},` +
		`"inner":{"label":"x","score":2}}`
	res := c.Unary(t.Context(), callSpec(target, "Shape", msg))
	require.Empty(t, res.Err)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(res.GRPC.Messages[0].JSON), &got))
	require.Equal(t, "2026-11-29T10:00:00Z", got["createdAt"])
	require.Equal(t, "1.500s", got["ttl"])
	require.Equal(t, map[string]any{"@type": "type.googleapis.com/google.protobuf.Duration", "value": "3s"}, got["extra"])
	require.Equal(t, map[string]any{"label": "x", "score": float64(2)}, got["inner"])
}

func TestUnaryInvalidMessageNamesField(t *testing.T) {
	var calls atomic.Int64
	c, target := unaryClient(t, rpctest.WithCallHook(func(context.Context, string) error {
		calls.Add(1)
		return nil
	}))
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{"nme":"x"}`))
	require.Contains(t, res.Err, "invalid message: ")
	require.Contains(t, res.Err, "nme")
	require.Nil(t, res.GRPC)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
	require.Zero(t, calls.Load(), "nothing is sent")

	res = c.Unary(t.Context(), callSpec(target, "Echo", `{"text":`))
	require.Contains(t, res.Err, "invalid message: ")
	require.Zero(t, calls.Load())
}

func TestUnaryEmptyMessage(t *testing.T) {
	c, target := unaryClient(t)
	for _, msg := range []string{"", " \n\t "} {
		res := c.Unary(t.Context(), callSpec(target, "Echo", msg))
		require.Empty(t, res.Err, "%q", msg)
		require.Contains(t, res.GRPC.Messages[0].JSON, `"text": ""`)
	}
}

func TestUnaryStatusWithDetails(t *testing.T) {
	c, target := unaryClient(t)
	res := c.Unary(t.Context(), callSpec(target, "Fail", `{"code":5,"message":"no such thing"}`))
	require.Empty(t, res.Err)
	require.Equal(t, core.KindGRPC, res.Kind)
	require.Equal(t, 5*time.Millisecond, res.Duration)
	g := res.GRPC
	require.NotNil(t, g)
	require.Equal(t, "NOT_FOUND", g.Code)
	require.Equal(t, 5, g.CodeNumber)
	require.Equal(t, "no such thing", g.Message)
	require.Empty(t, g.Messages)
	require.Equal(t, []string{
		`{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"TEST_FAILURE","domain":"pigeon.test","metadata":{"code":"NotFound"}}`,
	}, g.Details)
	require.Equal(t, core.OutcomeErrorStatus, res.Outcome())
}

func TestUnaryStatusCodeNames(t *testing.T) {
	c, target := unaryClient(t)
	// 1 and 4 may also be produced locally; with a live context they are
	// the server's answer and a completed call.
	for num, name := range map[int]string{1: "CANCELLED", 4: "DEADLINE_EXCEEDED", 14: "UNAVAILABLE", 16: "UNAUTHENTICATED"} {
		msg, err := json.Marshal(map[string]any{"code": num, "message": "m"})
		require.NoError(t, err)
		res := c.Unary(t.Context(), callSpec(target, "Fail", string(msg)))
		require.Empty(t, res.Err, name)
		require.Equal(t, name, res.GRPC.Code)
		require.Equal(t, num, res.GRPC.CodeNumber)
	}
}

func TestUnaryDefaultTimeout(t *testing.T) {
	var deadline atomic.Value
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		d, ok := ctx.Deadline()
		if ok {
			deadline.Store(d)
		}
		return nil
	}))
	spec := callSpec(target, "Echo", `{}`)
	before := time.Now()
	require.Empty(t, c.Unary(t.Context(), spec).Err)
	d := deadline.Load().(time.Time)
	require.WithinDuration(t, before.Add(30*time.Second), d, 5*time.Second)

	spec.Timeout = 2 * time.Minute
	require.Empty(t, c.Unary(t.Context(), spec).Err)
	d = deadline.Load().(time.Time)
	require.WithinDuration(t, before.Add(2*time.Minute), d, 5*time.Second)
}

func TestUnaryTimeout(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}))
	spec := callSpec(target, "Echo", `{}`)
	spec.Timeout = 50 * time.Millisecond
	res := c.Unary(t.Context(), spec)
	require.Equal(t, "timed out after 50ms", res.Err)
	require.Equal(t, core.ReasonTimeout, res.Reason)
	require.Nil(t, res.GRPC)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

// deadlineSoon is a call hook that answers DEADLINE_EXCEEDED as soon as the
// deadline the server received is less than 100 ms away, without waiting for
// it to pass, so the status reaches the client before the client's own
// context expires. A call without a deadline fails the test's expectations
// with FAILED_PRECONDITION.
func deadlineSoon(ctx context.Context, _ string) error {
	d, ok := ctx.Deadline()
	if !ok {
		return status.Error(codes.FailedPrecondition, "no deadline")
	}
	<-time.After(time.Until(d) - 100*time.Millisecond)
	return status.Error(codes.DeadlineExceeded, "server noticed first")
}

func TestServerDeadlineStatusBeforeLocalExpiryIsATimeout(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(deadlineSoon))
	spec := callSpec(target, "Echo", `{}`)
	spec.Timeout = 400 * time.Millisecond
	res := c.Unary(t.Context(), spec)
	require.Equal(t, "timed out after 400ms", res.Err)
	require.Nil(t, res.GRPC)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestServerSentDeadlineExceededFarFromDeadlineIsAStatus(t *testing.T) {
	c, target := unaryClient(t)
	spec := callSpec(target, "Fail", `{"code":4,"message":"m"}`)
	spec.Timeout = 30 * time.Second
	res := c.Unary(t.Context(), spec)
	require.Empty(t, res.Err)
	require.Equal(t, "DEADLINE_EXCEEDED", res.GRPC.Code)
	require.Equal(t, core.OutcomeErrorStatus, res.Outcome())
}

func TestCallerDeadlineExpiresFirst(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		<-ctx.Done()
		return status.FromContextError(ctx.Err()).Err()
	}))
	spec := callSpec(target, "Echo", `{}`)
	spec.Timeout = 30 * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	res := c.Unary(ctx, spec)
	require.Equal(t, "timed out", res.Err)
	require.Equal(t, core.ReasonTimeout, res.Reason)
	require.Nil(t, res.GRPC)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestUnaryCancel(t *testing.T) {
	started := make(chan struct{})
	var once sync.Once
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return ctx.Err()
	}))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan core.Result, 1)
	go func() { done <- c.Unary(ctx, callSpec(target, "Echo", `{}`)) }()
	<-started
	cancel()
	res := <-done
	require.Equal(t, "cancelled", res.Err)
	require.Equal(t, core.ReasonCanceled, res.Reason)
	require.Nil(t, res.GRPC)
}

func TestUnaryConnectFailure(t *testing.T) {
	var c rpc.Client
	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method, spec.Message = "passthrough:///nowhere", echoService, "Echo", `{}`
	spec.Metadata = []core.Pair{pair("x-api-key", "s3cr3t")}
	c.Dial = func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target, append(opts, grpc.WithContextDialer(
			func(context.Context, string) (net.Conn, error) { return nil, errors.New("refused") }))...)
	}
	res := c.Unary(t.Context(), spec)
	require.Regexp(t, `^connect to passthrough:///nowhere: `, res.Err)
	require.Contains(t, res.Err, "refused")
	require.NotContains(t, res.Err, "s3cr3t")
	require.Nil(t, res.GRPC)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
	require.Equal(t, core.ReasonConnect, res.Reason)

	// the reason says which kind of failure to connect it was
	for text, want := range map[string]core.Reason{
		"dial tcp 127.0.0.1:1: connect: connection refused": core.ReasonRefused,
		"dial tcp: lookup nope.invalid: no such host":       core.ReasonNoHost,
		"network is unreachable":                            core.ReasonConnect,
	} {
		c.Dial = func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
			return grpc.NewClient(target, append(opts, grpc.WithContextDialer(
				func(context.Context, string) (net.Conn, error) { return nil, errors.New(text) }))...)
		}
		res := c.Unary(t.Context(), spec)
		require.Equal(t, want, res.Reason, text)
		require.Contains(t, res.Err, text)
	}
}

func TestUnaryDialFailure(t *testing.T) {
	c := rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		return nil, errors.New("boom")
	}}
	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method = "t:1", echoService, "Echo"
	res := c.Unary(t.Context(), spec)
	require.Equal(t, "connect to t:1: boom", res.Err)
	require.Equal(t, core.ReasonConnect, res.Reason)

	spec.TLS = "bogus"
	res = c.Unary(t.Context(), spec)
	require.Equal(t, `unknown tls mode "bogus"`, res.Err)
	require.Empty(t, res.Reason)
}

func TestUnaryRejectsStreamingMethod(t *testing.T) {
	var calls atomic.Int64
	c, target := unaryClient(t, rpctest.WithCallHook(func(context.Context, string) error {
		calls.Add(1)
		return nil
	}))
	for _, m := range []string{"Count", "Collect", "Chat"} {
		res := c.Unary(t.Context(), callSpec(target, m, `{}`))
		require.Equal(t, echoService+"/"+m+" is a streaming method", res.Err)
		require.Nil(t, res.GRPC)
	}
	require.Zero(t, calls.Load())
}

func TestUnaryFromProtoFiles(t *testing.T) {
	target, dial := rpctest.Start(t) // no reflection
	c := &rpc.Client{Dial: dial}
	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method, spec.Message = target, echoService, "Echo", `{"text":"from files"}`
	res := c.Unary(t.Context(), spec)
	require.Empty(t, res.Err)
	require.Contains(t, res.GRPC.Messages[0].JSON, `"text": "from files"`)
	require.False(t, res.Started.IsZero(), "a nil Now uses the real clock")
}

func TestUnaryDiscoveryFailures(t *testing.T) {
	target, dial := rpctest.Start(t) // no reflection
	c := &rpc.Client{Dial: dial}
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{}`))
	require.Equal(t, noReflection, res.Err)
	require.Nil(t, res.GRPC)

	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method = target, echoService, "Nope"
	require.Contains(t, c.Unary(t.Context(), spec).Err, `unknown method "Nope"`)
	spec.Service = "nope.Service"
	require.Contains(t, c.Unary(t.Context(), spec).Err, `unknown service "nope.Service"`)
}

func TestUnaryHeadersAndTrailers(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		if err := grpc.SendHeader(ctx, metadata.Pairs("zeta", "1", "bin-bin", "\x00\x01", "alpha", "b", "alpha", "a")); err != nil {
			return err
		}
		return grpc.SetTrailer(ctx, metadata.Pairs("t-two", "2", "t-one", "1", "t-one", "1b"))
	}))
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{}`))
	require.Empty(t, res.Err)
	bin := base64.StdEncoding.EncodeToString([]byte("\x00\x01"))
	var got []core.Pair
	for _, h := range res.GRPC.Headers {
		switch h.Name {
		case "alpha", "bin-bin", "zeta":
			got = append(got, h)
		}
	}
	require.Equal(t, []core.Pair{pair("alpha", "b"), pair("alpha", "a"), pair("bin-bin", bin), pair("zeta", "1")}, got)
	require.Equal(t, []core.Pair{pair("t-one", "1"), pair("t-one", "1b"), pair("t-two", "2")}, res.GRPC.Trailers)
}

func TestUnaryUnavailableFromServerIsACompletedCall(t *testing.T) {
	// A server that answers with UNAVAILABLE after sending headers.
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		if err := grpc.SendHeader(ctx, metadata.Pairs("x-seen", "1")); err != nil {
			return err
		}
		return status.Error(codes.Unavailable, "try later")
	}))
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{}`))
	require.Empty(t, res.Err)
	require.Equal(t, "UNAVAILABLE", res.GRPC.Code)
	require.Equal(t, "try later", res.GRPC.Message)
	require.Contains(t, res.GRPC.Headers, pair("x-seen", "1"))
}

func TestUnaryUnavailableWithTrailersOnly(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		return status.Error(codes.Unavailable, "overloaded")
	}))
	res := c.Unary(t.Context(), callSpec(target, "Fail", `{"code":14,"message":"x"}`))
	require.Empty(t, res.Err, "a server's trailers-only UNAVAILABLE is not a connection failure")
	require.Equal(t, "UNAVAILABLE", res.GRPC.Code)
}

func TestUnaryDetailsThatCannotBeDecoded(t *testing.T) {
	bad := &spb.Status{Code: int32(codes.NotFound), Message: "m", Details: []*anypb.Any{
		{TypeUrl: "type.googleapis.com/nope.Unknown", Value: []byte{1}},
		{TypeUrl: "type.googleapis.com/google.rpc.ErrorInfo", Value: []byte{0xff, 0xff}},
		// A proto2 string that is not UTF-8 parses but cannot be rendered.
		{TypeUrl: "type.googleapis.com/google.protobuf.FileDescriptorProto", Value: []byte{0x0a, 0x01, 0xff}},
	}}
	c, target := unaryClient(t, rpctest.WithCallHook(func(context.Context, string) error {
		return status.FromProto(bad).Err()
	}))
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{}`))
	require.Empty(t, res.Err)
	require.Equal(t, []string{
		"type.googleapis.com/nope.Unknown (cannot decode)",
		"type.googleapis.com/google.rpc.ErrorInfo (cannot decode)",
		"type.googleapis.com/google.protobuf.FileDescriptorProto (cannot decode)",
	}, res.GRPC.Details)
}

func TestUnaryStatusDetailsOfOtherStandardTypes(t *testing.T) {
	st, err := status.New(codes.InvalidArgument, "bad").WithDetails(&errdetails.BadRequest{
		FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: "text", Description: "empty"}},
	})
	require.NoError(t, err)
	c, target := unaryClient(t, rpctest.WithCallHook(func(context.Context, string) error { return st.Err() }))
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{}`))
	require.Equal(t, []string{
		`{"@type":"type.googleapis.com/google.rpc.BadRequest","fieldViolations":[{"field":"text","description":"empty","reason":""}]}`,
	}, res.GRPC.Details)
}

func TestUnaryMetadataReachesDiscoveryAndCall(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithAPIKey("k"))
	res := c.Unary(t.Context(), callSpec(target, "Echo", `{}`, pair("x-api-key", "k")))
	require.Empty(t, res.Err)

	c.Forget(callSpec(target, "Echo", `{}`))
	res = c.Unary(t.Context(), callSpec(target, "Echo", `{}`, pair("x-api-key", "wrong-secret")))
	require.NotEmpty(t, res.Err, "reflection is refused")
	require.NotContains(t, res.Err, "wrong-secret")

	// Discovery from files needs no key, so the refusal comes from the call.
	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method = target, echoService, "Echo"
	res = c.Unary(t.Context(), spec)
	require.Empty(t, res.Err)
	require.Equal(t, "UNAUTHENTICATED", res.GRPC.Code)
	require.Equal(t, "missing or invalid x-api-key", res.GRPC.Message)
}

// TestUnaryResponseThatCannotBeRendered serves a proto2 message whose string
// is not UTF-8, which parses but cannot be written as JSON.
func TestUnaryResponseThatCannotBeRendered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fake.proto")
	require.NoError(t, os.WriteFile(file, []byte(`syntax = "proto3";
package fake.v1;
import "google/protobuf/descriptor.proto";
service Fake { rpc Get(google.protobuf.FileDescriptorProto) returns (google.protobuf.FileDescriptorProto); }
`), 0o600))
	lis := bufconn.Listen(1 << 20)
	gs := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, st grpc.ServerStream) error {
		if err := st.RecvMsg(&descriptorpb.FileDescriptorProto{}); err != nil {
			return err
		}
		return st.SendMsg(&descriptorpb.FileDescriptorProto{Name: proto.String("\xff")})
	}))
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	c := &rpc.Client{Dial: func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target,
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
	}}
	spec := protoSpec([]string{file})
	spec.Target, spec.Service, spec.Method, spec.Message = "passthrough:///fake", "fake.v1.Fake", "Get", `{}`
	res := c.Unary(t.Context(), spec)
	require.Regexp(t, `^render response: `, res.Err)
	require.Nil(t, res.GRPC)
}

func TestUnaryNamesPigeonAsTheUserAgent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fake.proto")
	require.NoError(t, os.WriteFile(file, []byte(`syntax = "proto3";
package fake.v1;
import "google/protobuf/empty.proto";
service Fake { rpc Get(google.protobuf.Empty) returns (google.protobuf.Empty); }
`), 0o600))
	var agent []string
	lis := bufconn.Listen(1 << 20)
	gs := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, st grpc.ServerStream) error {
		md, _ := metadata.FromIncomingContext(st.Context())
		agent = md.Get("user-agent")
		if err := st.RecvMsg(&emptypb.Empty{}); err != nil {
			return err
		}
		return st.SendMsg(&emptypb.Empty{})
	}))
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	// The options the client dials with are kept; the listener is added.
	c := &rpc.Client{UserAgent: "pigeon/1.2.3", Dial: func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target, append(opts,
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }))...)
	}}
	spec := protoSpec([]string{file})
	spec.Target, spec.Service, spec.Method, spec.Message = "passthrough:///fake", "fake.v1.Fake", "Get", `{}`
	res := c.Unary(t.Context(), spec)
	require.Empty(t, res.Err)
	require.Len(t, agent, 1)
	require.True(t, strings.HasPrefix(agent[0], "pigeon/1.2.3 grpc-go/"), agent[0])
}
