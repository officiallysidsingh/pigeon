package engine_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

const (
	echoService = "pigeon.test.v1.EchoService"
	testProto   = "../../api/proto/pigeon/test/v1/test.proto"
	guard       = 10 * time.Second
	secret      = "s3cr3t"
)

func TestWindowBoundsMemory(t *testing.T) {
	var w engine.Window
	for i := 0; i < engine.MaxStreamMessages+250; i++ {
		w.Add(core.StreamMessage{JSON: strconv.Itoa(i)})
	}
	require.Len(t, w.Messages(), engine.MaxStreamMessages)
	require.Equal(t, 250, w.Dropped())
	require.Equal(t, "250", w.Messages()[0].JSON)
	require.Equal(t, strconv.Itoa(engine.MaxStreamMessages+249), w.Messages()[engine.MaxStreamMessages-1].JSON)
	require.Equal(t, engine.MaxStreamMessages+250, w.Total())
	for i, m := range w.Messages() {
		require.Equal(t, strconv.Itoa(i+250), m.JSON)
	}
}

func TestWindowBelowTheLimit(t *testing.T) {
	var w engine.Window
	require.Empty(t, w.Messages())
	require.Zero(t, w.Dropped())
	require.Zero(t, w.Total())
	w.Add(core.StreamMessage{JSON: "a"})
	w.Add(core.StreamMessage{JSON: "b"})
	got := w.Messages()
	require.Equal(t, []core.StreamMessage{{JSON: "a"}, {JSON: "b"}}, got)
	got[0].JSON = "changed"
	require.Equal(t, "a", w.Messages()[0].JSON, "Messages returns a copy")
	require.Zero(t, w.Dropped())
	require.Equal(t, 2, w.Total())
}

// streamEngine makes collection "api" with a secret variable k and a gRPC
// request "rpc" for method of the test service, and returns an engine that
// calls a test server started with opts.
func streamEngine(t *testing.T, method, message string, opts ...rpctest.Option) (*engine.Engine, store.Ref) {
	t.Helper()
	target, dial := rpctest.Start(t, append([]rpctest.Option{rpctest.WithReflection()}, opts...)...)
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: secret, Secret: true}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = target
	g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = echoService, method, message
	g.GRPC.Metadata = []core.Pair{{Name: "x-key", Value: "{{k}}", Enabled: true}}
	ref := create(t, s, col, g)
	return &engine.Engine{Store: s, RPC: &rpc.Client{Dial: dial}}, ref
}

// drain reads a session until its channel closes.
func drain(t *testing.T, sess engine.Session) ([]core.StreamMessage, core.Result) {
	t.Helper()
	var msgs []core.StreamMessage
	var done *core.Result
	for {
		select {
		case ev, ok := <-sess.Events():
			if !ok {
				require.NotNil(t, done)
				select {
				case <-engine.SessionExited(sess):
				case <-time.After(guard):
					t.Fatal("the session's goroutine is still running")
				}
				return msgs, *done
			}
			require.Nil(t, done, "an event followed Done")
			if ev.Done != nil {
				done = ev.Done
				continue
			}
			msgs = append(msgs, *ev.Message)
		case <-time.After(guard):
			t.Fatal("the stream did not end")
		}
	}
}

func TestOpenStreamClientStream(t *testing.T) {
	e, ref := streamEngine(t, "Collect", "")
	var logs bytes.Buffer
	e.Log = slog.New(slog.NewTextHandler(&logs, nil))
	p, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, secret, p.Resolved.Request.GRPC.Metadata[0].Value)
	require.NoError(t, sess.Send(`{"text":"a"}`))
	require.NoError(t, sess.Send(`{"text":"`+secret+`"}`))
	require.NoError(t, sess.CloseSend())
	msgs, done := drain(t, sess)

	require.Len(t, msgs, 3)
	require.Equal(t, core.DirectionReceived, msgs[2].Direction)
	require.Contains(t, msgs[2].JSON, "a,"+secret, "messages are not redacted")
	require.Equal(t, "OK", done.GRPC.Code)
	require.Contains(t, logs.String(), "msg=stream ref=api/rpc env=\"\" outcome=ok duration=")
	require.Contains(t, logs.String(), "sent=2 received=1")
	require.NotContains(t, logs.String(), secret)
	require.NotContains(t, logs.String(), "text")
}

func TestOpenStreamRedactsDoneErr(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: secret, Secret: true}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "passthrough:///{{k}}"
	g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{testProto}}
	g.GRPC.Service, g.GRPC.Method = echoService, "Chat"
	ref := create(t, s, col, g)
	var logs bytes.Buffer
	e := &engine.Engine{Store: s, Log: slog.New(slog.NewTextHandler(&logs, nil)), RPC: &rpc.Client{
		Dial: func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
			return grpc.NewClient(target,
				grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return nil, errors.New("refused") }),
				grpc.WithTransportCredentials(insecure.NewCredentials()))
		}}}

	_, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	_, done := drain(t, sess)
	require.Regexp(t, `^connect to passthrough:///\*\*\*: `, done.Err)
	require.NotContains(t, done.Err, secret)
	require.Contains(t, logs.String(), "outcome=transport")
	require.Contains(t, logs.String(), "sent=0 received=0")
}

func TestOpenStreamErrorIsRedacted(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: secret, Secret: true}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "{{k}}:1"
	g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{testProto}}
	g.GRPC.Service, g.GRPC.Method = echoService, "Chat"
	ref := create(t, s, col, g)
	e := &engine.Engine{Store: s, RPC: &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		return nil, errors.New("no")
	}}}
	_, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.EqualError(t, err, "connect to ***:1: no")
	require.Nil(t, sess)
}

func TestOpenStreamDoesNotRedactResponseData(t *testing.T) {
	e, ref := streamEngine(t, "Chat", "", rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		if err := grpc.SendHeader(ctx, metadata.Pairs("x-echo", secret)); err != nil {
			return err
		}
		return status.Error(codes.NotFound, "no "+secret)
	}))
	_, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	_, done := drain(t, sess)
	require.Equal(t, "NOT_FOUND", done.GRPC.Code)
	require.Equal(t, "no "+secret, done.GRPC.Message)
	require.Contains(t, done.GRPC.Headers, core.Pair{Name: "x-echo", Value: secret, Enabled: true})
}

func TestSessionSendErrors(t *testing.T) {
	e, ref := streamEngine(t, "Chat", "")
	_, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	err = sess.Send(`{"text":` + secret + `}`)
	require.Regexp(t, `^invalid message: proto:.syntax error \(line 1:9\): invalid value \*\*\*$`, err.Error())
	var me *rpc.MessageError
	require.ErrorAs(t, err, &me, "the type survives redaction")
	require.Equal(t, [2]int{1, 9}, [2]int{me.Line, me.Column})
	require.NotContains(t, me.Detail, secret)
	require.NoError(t, sess.CloseSend())
	require.ErrorIs(t, sess.Send(`{}`), rpc.ErrStreamClosed)
	sess.Cancel()
	_, done := drain(t, sess)
	require.Contains(t, []string{"", "cancelled"}, done.Err)
}

func TestSessionCancel(t *testing.T) {
	e, ref := streamEngine(t, "Count", `{"n":0}`)
	_, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	ev := <-sess.Events()
	require.Equal(t, core.DirectionSent, ev.Message.Direction)
	require.EqualError(t, sess.Send(`{}`), "pigeon.test.v1.EchoService/Count takes a single request message")
	sess.Cancel()
	_, done := drain(t, sess)
	require.Equal(t, "cancelled", done.Err)
}

func TestOpenStreamRefusals(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	restRef := create(t, s, col, restReq("get", "https://x/"))
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "x:1"
	grpcRef := create(t, s, col, g)
	e := &engine.Engine{Store: s}

	_, _, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: "api/missing"})
	require.Error(t, err)
	_, _, err = e.OpenStream(t.Context(), engine.SendOptions{Ref: restRef})
	require.EqualError(t, err, "not a gRPC request")
	_, _, err = e.OpenStream(t.Context(), engine.SendOptions{Ref: grpcRef})
	require.EqualError(t, err, "gRPC is not configured")
}

func TestIsStreaming(t *testing.T) {
	e, _ := streamEngine(t, "Count", "")
	for method, want := range map[string]bool{"Echo": false, "Count": true, "Collect": true, "Chat": true} {
		g := core.NewGRPC(method)
		g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = rpctest.Target, echoService, method
		ref := create(t, e.Store, "api", g)
		p, err := e.Prepare(engine.SendOptions{Ref: ref})
		require.NoError(t, err)
		got, err := e.IsStreaming(t.Context(), p)
		require.NoError(t, err)
		require.Equal(t, want, got, method)
		m, err := e.Method(t.Context(), p)
		require.NoError(t, err)
		require.Equal(t, method, m.Name)
	}

	p, err := e.Prepare(engine.SendOptions{Ref: create(t, e.Store, "api", restReq("get", "https://x/"))})
	require.NoError(t, err)
	got, err := e.IsStreaming(t.Context(), p)
	require.NoError(t, err)
	require.False(t, got)
	_, err = e.Method(t.Context(), p)
	require.EqualError(t, err, "not a gRPC request")
}

func TestIsStreamingErrors(t *testing.T) {
	e, ref := streamEngine(t, "Nope", "")
	p, err := e.Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	streaming, err := e.IsStreaming(t.Context(), p)
	require.ErrorContains(t, err, `unknown method "Nope"`)
	require.False(t, streaming)

	p.Resolved.Request.GRPC.Target = "passthrough:///" + secret
	e.RPC = &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) { return nil, errors.New("no") }}
	_, err = e.IsStreaming(t.Context(), p)
	require.EqualError(t, err, "connect to passthrough:///***: no")

	e.RPC = nil
	_, err = e.IsStreaming(t.Context(), p)
	require.EqualError(t, err, "gRPC is not configured")
}

func TestSendRefusesStreamingMethods(t *testing.T) {
	var calls atomic.Int64
	e, ref := streamEngine(t, "Count", `{"n":1}`, rpctest.WithCallHook(func(context.Context, string) error {
		calls.Add(1)
		return nil
	}))
	_, res, err := e.Send(t.Context(), engine.SendOptions{Ref: ref})
	require.EqualError(t, err, "pigeon.test.v1.EchoService/Count is a streaming method; open a stream")
	require.Equal(t, core.Result{}, res)
	require.Zero(t, calls.Load(), "nothing is sent")
}

func TestSendReportsDiscoveryFailure(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: secret, Secret: true}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "{{k}}:1", echoService, "Echo"
	ref := create(t, s, col, g)
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	ticks := 0
	e := &engine.Engine{Store: s, Now: func() time.Time { ticks++; return now.Add(time.Duration(ticks) * time.Millisecond) },
		RPC: &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) { return nil, errors.New("no") }}}
	_, res, err := e.Send(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, core.KindGRPC, res.Kind)
	require.Equal(t, "connect to ***:1: no", res.Err)
	require.Nil(t, res.GRPC)
	require.Equal(t, now.Add(2*time.Millisecond), res.Started, "the first tick is for the built-in variables")
	require.Equal(t, time.Millisecond, res.Duration)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestSessionOpenedIsTheStreams(t *testing.T) {
	e, ref := streamEngine(t, "Chat", "")
	_, sess, err := e.OpenStream(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.True(t, sess.Opened())
	sess.Cancel()
	drain(t, sess)

	// a server that is not there: opened at the engine, not at the server
	file, err := filepath.Abs("../../api/proto/pigeon/test/v1/test.proto")
	require.NoError(t, err)
	g := core.NewGRPC("down")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "127.0.0.1:1", echoService, "Chat"
	g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{file}}
	down := create(t, e.Store, "api", g)
	e.RPC = &rpc.Client{}
	_, sess, err = e.OpenStream(t.Context(), engine.SendOptions{Ref: down})
	require.NoError(t, err)
	require.False(t, sess.Opened())
	_, done := drain(t, sess)
	require.Equal(t, core.ReasonRefused, done.Reason)
}
