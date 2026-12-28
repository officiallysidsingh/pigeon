package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
)

// guard bounds every wait in these tests; it only fires when a test fails.
const guard = 10 * time.Second

// openStream opens a stream and fails the test on error.
func openStream(t *testing.T, c *rpc.Client, spec core.GRPCSpec) *rpc.Stream {
	t.Helper()
	s, err := c.Stream(t.Context(), spec)
	require.NoError(t, err)
	require.NotNil(t, s)
	t.Cleanup(s.Cancel)
	return s
}

// next reads one event.
func next(t *testing.T, s *rpc.Stream) rpc.Event {
	t.Helper()
	select {
	case ev, ok := <-s.Events():
		require.True(t, ok, "the stream ended early")
		return ev
	case <-time.After(guard):
		t.Fatal("no event")
	}
	return rpc.Event{}
}

// nextMessage reads one event and requires it to be a message.
func nextMessage(t *testing.T, s *rpc.Stream) core.StreamMessage {
	t.Helper()
	ev := next(t, s)
	require.Nil(t, ev.Done, "want a message, got the end: %+v", ev.Done)
	require.NotNil(t, ev.Message)
	return *ev.Message
}

// drain reads every remaining event until the channel closes and returns the
// messages and the final result.
func drain(t *testing.T, s *rpc.Stream) ([]core.StreamMessage, core.Result) {
	t.Helper()
	var msgs []core.StreamMessage
	var done *core.Result
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				require.NotNil(t, done, "the channel closed without a Done event")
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

func sent(text string) core.StreamMessage {
	return core.StreamMessage{Direction: core.DirectionSent, JSON: text}
}

func received(text string) core.StreamMessage {
	return core.StreamMessage{Direction: core.DirectionReceived, JSON: text}
}

// withoutTimes drops the arrival times so messages compare by content.
func withoutTimes(msgs []core.StreamMessage) []core.StreamMessage {
	out := make([]core.StreamMessage, len(msgs))
	for i, m := range msgs {
		out[i] = core.StreamMessage{Direction: m.Direction, JSON: m.JSON}
	}
	return out
}

func number(n int) string { return fmt.Sprintf("{\n  \"number\": %d\n}", n) }

func echoed(text string) string {
	return fmt.Sprintf("{\n  \"text\": %q,\n  \"metadataKeys\": [],\n  \"metadata\": {}\n}", text)
}

func TestServerStreamOrderAndDone(t *testing.T) {
	c, target := unaryClient(t)
	s := openStream(t, c, callSpec(target, "Count", `{"n":3}`))
	msgs, done := drain(t, s)

	require.Equal(t, []core.StreamMessage{
		sent("{\n  \"n\": 3,\n  \"intervalMs\": 0\n}"),
		received(number(1)), received(number(2)), received(number(3)),
	}, withoutTimes(msgs))
	for i, m := range msgs {
		require.Equal(t, t0.Add(time.Duration(i+1)*5*time.Millisecond), m.At, "message %d", i)
	}
	require.Empty(t, done.Err)
	require.Equal(t, core.KindGRPC, done.Kind)
	require.Equal(t, t0, done.Started)
	require.Equal(t, 25*time.Millisecond, done.Duration)
	require.Nil(t, done.REST)
	require.NotNil(t, done.GRPC)
	require.Equal(t, "OK", done.GRPC.Code)
	require.Zero(t, done.GRPC.CodeNumber)
	require.Empty(t, done.GRPC.Message)
	require.Empty(t, done.GRPC.Messages, "the consumer owns the messages")
	require.Contains(t, done.GRPC.Headers, pair("content-type", "application/grpc"))
	require.Equal(t, core.OutcomeOK, done.Outcome())
}

func TestServerStreamEmptyMessageIsEmptyObject(t *testing.T) {
	c, target := unaryClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	s, err := c.Stream(ctx, callSpec(target, "Count", ""))
	require.NoError(t, err)
	require.Equal(t, sent("{\n  \"n\": 0,\n  \"intervalMs\": 0\n}"), withoutTimes([]core.StreamMessage{nextMessage(t, s)})[0])
	require.Equal(t, number(1), nextMessage(t, s).JSON)
	cancel()
	_, done := drain(t, s)
	require.Equal(t, "cancelled", done.Err)
	require.Equal(t, core.ReasonCanceled, done.Reason)
	require.Nil(t, done.GRPC)
}

func TestServerStreamTakesOneMessage(t *testing.T) {
	c, target := unaryClient(t)
	s := openStream(t, c, callSpec(target, "Count", `{"n":1}`))
	require.EqualError(t, s.Send(`{"n":2}`), "pigeon.test.v1.EchoService/Count takes a single request message")
	require.NoError(t, s.CloseSend())
	msgs, done := drain(t, s)
	require.Len(t, msgs, 2)
	require.Equal(t, "OK", done.GRPC.Code)
}

func TestClientStream(t *testing.T) {
	c, target := unaryClient(t)
	s := openStream(t, c, callSpec(target, "Collect", `{"text":"ignored"}`))
	require.NoError(t, s.Send(`{"text":"a"}`))
	require.NoError(t, s.Send(`{"text":"b"}`))
	require.NoError(t, s.CloseSend())
	require.NoError(t, s.CloseSend(), "CloseSend is idempotent")
	err := s.Send(`{"text":"c"}`)
	require.EqualError(t, err, "stream is closed")
	require.ErrorIs(t, err, rpc.ErrStreamClosed)

	msgs, done := drain(t, s)
	require.Equal(t, []core.StreamMessage{
		sent("{\n  \"text\": \"a\"\n}"), sent("{\n  \"text\": \"b\"\n}"), received("{\n  \"text\": \"a,b\"\n}"),
	}, withoutTimes(msgs))
	require.Equal(t, "OK", done.GRPC.Code)
	require.Empty(t, done.GRPC.Messages)
}

func TestBidiInterleaved(t *testing.T) {
	gate := make(chan struct{})
	c, target := unaryClient(t, rpctest.WithEchoGate(gate))
	s := openStream(t, c, callSpec(target, "Chat", ""))
	var msgs []core.StreamMessage
	for _, text := range []string{"a", "b"} {
		require.NoError(t, s.Send(fmt.Sprintf(`{"text":%q}`, text)))
		gate <- struct{}{}
		msgs = append(msgs, nextMessage(t, s), nextMessage(t, s))
	}
	require.NoError(t, s.CloseSend())
	rest, done := drain(t, s)
	require.Empty(t, rest)
	require.Equal(t, []core.StreamMessage{
		sent("{\n  \"text\": \"a\"\n}"), received(echoed("a")),
		sent("{\n  \"text\": \"b\"\n}"), received(echoed("b")),
	}, withoutTimes(msgs))
	for i := 1; i < len(msgs); i++ {
		require.True(t, msgs[i].At.After(msgs[i-1].At))
	}
	require.Equal(t, "OK", done.GRPC.Code)
}

func TestStreamNoDeadlineByDefault(t *testing.T) {
	deadlines := make(chan bool, 1)
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		_, ok := ctx.Deadline()
		deadlines <- ok
		return nil
	}))
	s := openStream(t, c, callSpec(target, "Count", `{"n":1}`))
	_, done := drain(t, s)
	require.Equal(t, "OK", done.GRPC.Code)
	require.False(t, <-deadlines, "a stream without a timeout has no deadline")
}

func TestStreamTimeout(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		if _, ok := ctx.Deadline(); !ok {
			return status.Error(codes.FailedPrecondition, "no deadline")
		}
		<-ctx.Done()
		return status.FromContextError(ctx.Err()).Err()
	}))
	spec := callSpec(target, "Count", `{"n":1}`)
	spec.Timeout = 50 * time.Millisecond
	s := openStream(t, c, spec)
	_, done := drain(t, s)
	require.Equal(t, "timed out after 50ms", done.Err)
	require.Equal(t, core.ReasonTimeout, done.Reason)
	require.Nil(t, done.GRPC)
	require.Equal(t, core.OutcomeTransport, done.Outcome())
}

func TestStreamTimeoutIsReportedAsATimeout(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(deadlineSoon))
	spec := callSpec(target, "Count", `{"n":0}`)
	spec.Timeout = 400 * time.Millisecond
	s := openStream(t, c, spec)
	_, done := drain(t, s)
	require.Equal(t, "timed out after 400ms", done.Err)
	require.Nil(t, done.GRPC)
	require.Equal(t, core.OutcomeTransport, done.Outcome())
}

func TestStreamWithoutDeadlineKeepsServerDeadlineStatus(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(context.Context, string) error {
		return status.Error(codes.DeadlineExceeded, "upstream")
	}))
	s := openStream(t, c, callSpec(target, "Count", `{"n":0}`))
	_, done := drain(t, s)
	require.Empty(t, done.Err)
	require.Equal(t, "DEADLINE_EXCEEDED", done.GRPC.Code)
	require.Equal(t, "upstream", done.GRPC.Message)
	require.Equal(t, core.OutcomeErrorStatus, done.Outcome())
}

func TestStreamCancel(t *testing.T) {
	c, target := unaryClient(t)
	s := openStream(t, c, callSpec(target, "Count", `{"n":0}`))
	require.Equal(t, core.DirectionSent, nextMessage(t, s).Direction)
	require.Equal(t, number(1), nextMessage(t, s).JSON)
	s.Cancel()
	s.Cancel()
	_, done := drain(t, s)
	require.Equal(t, "cancelled", done.Err)
	require.Nil(t, done.GRPC)
	s.Cancel() // safe after the end
	require.NoError(t, s.CloseSend())
}

func TestStreamReleasesEverythingAfterCancel(t *testing.T) {
	c, target := unaryClient(t)
	s := openStream(t, c, callSpec(target, "Chat", ""))
	require.NoError(t, s.Send(`{"text":"x"}`))
	s.Cancel()
	_, done := drain(t, s)
	require.Equal(t, "cancelled", done.Err)
	select {
	case <-rpc.StreamExited(s):
	case <-time.After(guard):
		t.Fatal("a goroutine of the stream is still running")
	}
	require.Equal(t, connectivity.Shutdown, rpc.StreamConn(s).GetState())
	require.ErrorIs(t, s.Send(`{"text":"y"}`), rpc.ErrStreamClosed)
}

// TestCheckMessages: an error names the message by its number and position,
// and repeats nothing of it.
func TestCheckMessages(t *testing.T) {
	c, target := unaryClient(t)
	for _, tt := range []struct {
		method   string
		messages []string
		want     string
	}{
		{"Collect", []string{`{"text":"a"}`, ""}, ""},
		{"Collect", []string{`{}`, `{"hush":"a"}`}, "invalid message 2 at column 2"},
		{"Chat", []string{"{\n  \"hush\": 1}"}, "invalid message 1 at line 2, column 3"},
		{"Chat", []string{`{"text":`}, "invalid message 1"},
		{"Count", []string{"hush"}, ""},
		{"Nope", []string{"hush"}, "unknown method"},
	} {
		spec := callSpec(target, tt.method, "")
		spec.Messages = tt.messages
		err := c.CheckMessages(t.Context(), spec)
		if tt.want == "" {
			require.NoError(t, err, tt.method)
			continue
		}
		require.ErrorContains(t, err, tt.want)
		require.NotContains(t, err.Error(), "hush")
	}
}

func TestStreamSendInvalidJSONKeepsStreamOpen(t *testing.T) {
	c, target := unaryClient(t)
	s := openStream(t, c, callSpec(target, "Collect", ""))
	err := s.Send(`{"txt":"a"}`)
	require.ErrorContains(t, err, "invalid message: ")
	require.ErrorContains(t, err, "txt")
	var me *rpc.MessageError
	require.ErrorAs(t, err, &me)
	require.Equal(t, [2]int{1, 2}, [2]int{me.Line, me.Column})
	require.Contains(t, me.Detail, `unknown field "txt"`)
	require.ErrorContains(t, s.Send(`{"text":`), "invalid message: ")
	require.NoError(t, s.Send(`{"text":"ok"}`))
	require.NoError(t, s.CloseSend())
	msgs, done := drain(t, s)
	require.Equal(t, []core.StreamMessage{
		sent("{\n  \"text\": \"ok\"\n}"), received("{\n  \"text\": \"ok\"\n}"),
	}, withoutTimes(msgs))
	require.Equal(t, "OK", done.GRPC.Code)
}

func TestStreamServerError(t *testing.T) {
	st, err := status.New(codes.NotFound, "gone").WithDetails(&errdetails.ErrorInfo{Reason: "R", Domain: "d"})
	require.NoError(t, err)
	c, target := unaryClient(t, rpctest.WithCallHook(func(ctx context.Context, _ string) error {
		if err := grpc.SendHeader(ctx, metadata.Pairs("x-seen", "1")); err != nil {
			return err
		}
		if err := grpc.SetTrailer(ctx, metadata.Pairs("x-after", "2")); err != nil {
			return err
		}
		return st.Err()
	}))
	s := openStream(t, c, callSpec(target, "Chat", ""))
	msgs, done := drain(t, s)
	require.Empty(t, msgs)
	require.Empty(t, done.Err)
	g := done.GRPC
	require.Equal(t, "NOT_FOUND", g.Code)
	require.Equal(t, 5, g.CodeNumber)
	require.Equal(t, "gone", g.Message)
	require.Equal(t, []string{
		`{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"R","domain":"d","metadata":{}}`,
	}, g.Details)
	require.Contains(t, g.Headers, pair("x-seen", "1"))
	require.Contains(t, g.Trailers, pair("x-after", "2"))
	require.Equal(t, core.OutcomeErrorStatus, done.Outcome())
	require.ErrorIs(t, s.Send(`{"text":"late"}`), rpc.ErrStreamClosed, "the stream has ended")
}

func TestStreamContextCancelled(t *testing.T) {
	c, target := unaryClient(t)
	ctx, cancel := context.WithCancel(t.Context())
	s, err := c.Stream(ctx, callSpec(target, "Chat", ""))
	require.NoError(t, err)
	cancel()
	_, done := drain(t, s)
	require.Equal(t, "cancelled", done.Err)
}

func TestStreamMetadata(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithAPIKey("k"))
	s := openStream(t, c, callSpec(target, "Count", `{"n":1}`, pair("x-api-key", "k"), core.Pair{Name: "x-api-key", Value: "off"}))
	_, done := drain(t, s)
	require.Equal(t, "OK", done.GRPC.Code)

	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method = target, echoService, "Count"
	s = openStream(t, c, spec)
	_, done = drain(t, s)
	require.Equal(t, "UNAUTHENTICATED", done.GRPC.Code)
}

// TestStreamBackPressureLosesNothing reads nothing until the server has
// written every message, so the events back up behind the full channel.
func TestStreamBackPressureLosesNothing(t *testing.T) {
	ended := make(chan struct{})
	c, target := unaryClient(t, rpctest.WithStreamEnd(func(string) { close(ended) }))
	s := openStream(t, c, callSpec(target, "Count", `{"n":500}`))
	select {
	case <-ended:
	case <-time.After(guard):
		t.Fatal("the server did not finish")
	}
	msgs, done := drain(t, s)
	require.Len(t, msgs, 501)
	require.Equal(t, core.DirectionSent, msgs[0].Direction)
	for i, m := range msgs[1:] {
		require.Equal(t, received(number(i+1)), withoutTimes([]core.StreamMessage{m})[0])
	}
	require.Equal(t, "OK", done.GRPC.Code)
}

func TestStreamRefusals(t *testing.T) {
	c, target := unaryClient(t)
	for name, tc := range map[string]struct {
		spec core.GRPCSpec
		want string
	}{
		"unary":          {callSpec(target, "Echo", ""), "pigeon.test.v1.EchoService/Echo is a unary method"},
		"unknown method": {callSpec(target, "Nope", ""), `unknown method "Nope" in pigeon.test.v1.EchoService; available: `},
		"bad message":    {callSpec(target, "Count", `{"n":`), "invalid message: "},
		"discovery":      {func() core.GRPCSpec { s := callSpec(target, "Count", ""); s.TLS = "bogus"; return s }(), `unknown tls mode "bogus"`},
	} {
		t.Run(name, func(t *testing.T) {
			s, err := c.Stream(t.Context(), tc.spec)
			require.ErrorContains(t, err, tc.want)
			require.Nil(t, s)
		})
	}
}

func TestStreamNothingOpenedForBadMessage(t *testing.T) {
	dials := 0
	c := &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		dials++
		return nil, errors.New("boom")
	}}
	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method, spec.Message = "x:1", echoService, "Count", `{"n":"x"}`
	_, err := c.Stream(t.Context(), spec)
	require.ErrorContains(t, err, "invalid message: ")
	require.Zero(t, dials)

	spec.Message = ""
	_, err = c.Stream(t.Context(), spec)
	require.EqualError(t, err, "connect to x:1: boom")
	require.Equal(t, 1, dials)

	spec.TLS = "bogus"
	_, err = c.Stream(t.Context(), spec)
	require.EqualError(t, err, `unknown tls mode "bogus"`)
}

func TestStreamConnectFailure(t *testing.T) {
	c := &rpc.Client{Dial: func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target,
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return nil, errors.New("refused") }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
	}}
	spec := protoSpec([]string{testProto})
	spec.Target, spec.Service, spec.Method = "passthrough:///nowhere", echoService, "Chat"
	s := openStream(t, c, spec)
	msgs, done := drain(t, s)
	require.Empty(t, msgs)
	require.Regexp(t, `^connect to passthrough:///nowhere: .*refused`, done.Err)
	require.Equal(t, core.ReasonConnect, done.Reason)
	require.Nil(t, done.GRPC)
	require.ErrorIs(t, s.Send(`{}`), rpc.ErrStreamClosed)
	require.NoError(t, s.CloseSend())
}

// TestStreamResponseThatCannotBeRendered serves a proto2 message whose string
// is not UTF-8, which parses but cannot be written as JSON.
func TestStreamResponseThatCannotBeRendered(t *testing.T) {
	file := filepath.Join(t.TempDir(), "fake.proto")
	require.NoError(t, os.WriteFile(file, []byte(`syntax = "proto3";
package fake.v1;
import "google/protobuf/descriptor.proto";
service Fake { rpc Watch(google.protobuf.FileDescriptorProto) returns (stream google.protobuf.FileDescriptorProto); }
`), 0o600))
	lis := bufconn.Listen(1 << 20)
	gs := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, st grpc.ServerStream) error {
		if err := st.RecvMsg(&descriptorpb.FileDescriptorProto{}); err != nil {
			return err
		}
		if err := st.SendMsg(&descriptorpb.FileDescriptorProto{Name: proto.String("\xff")}); err != nil {
			return err
		}
		<-st.Context().Done()
		return st.Context().Err()
	}))
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	c := &rpc.Client{Dial: func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target,
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
	}}
	spec := protoSpec([]string{file})
	spec.Target, spec.Service, spec.Method = "passthrough:///fake", "fake.v1.Fake", "Watch"
	s := openStream(t, c, spec)
	msgs, done := drain(t, s)
	require.Len(t, msgs, 1, "only the sent message")
	require.Regexp(t, `^render response: `, done.Err)
	require.Nil(t, done.GRPC)
}

// TestBidiSentAlwaysPrecedesItsReply sends from another goroutine while the
// test reads, with no gate: a reply never comes before its own sent event.
func TestBidiSentAlwaysPrecedesItsReply(t *testing.T) {
	const messages = 30
	c, target := unaryClient(t)
	for iter := range 200 {
		s := openStream(t, c, callSpec(target, "Chat", ""))
		sendErr := make(chan error, 1)
		go func() {
			for n := range messages {
				if err := s.Send(fmt.Sprintf(`{"text":"%d"}`, n)); err != nil {
					sendErr <- err
					return
				}
			}
			sendErr <- s.CloseSend()
		}()
		msgs, done := drain(t, s)
		require.NoError(t, <-sendErr)
		require.Equal(t, "OK", done.GRPC.Code)
		require.Len(t, msgs, 2*messages, "iteration %d", iter)
		sentAt := map[string]int{}
		for i, m := range msgs {
			var text string
			if m.Direction == core.DirectionSent {
				_, err := fmt.Sscanf(m.JSON, "{\n  \"text\": %q\n}", &text)
				require.NoError(t, err)
				sentAt[text] = i
				continue
			}
			_, err := fmt.Sscanf(m.JSON, "{\n  \"text\": %q,", &text)
			require.NoError(t, err)
			at, ok := sentAt[text]
			require.True(t, ok, "iteration %d: the reply to %s came before its sent event", iter, text)
			require.Less(t, at, i)
		}
		require.Len(t, sentAt, messages)
	}
}

// TestSentEventSurvivesServerEndingTheStream has the server end the stream
// as soon as it has read the message: its sent event is still delivered.
func TestSentEventSurvivesServerEndingTheStream(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithChatEndAfterFirst())
	// Hold the sender until the stream has stopped receiving, the latest a
	// sent event can still be on its way.
	rpc.SetAfterSendMsg(c, func(s *rpc.Stream) {
		select {
		case <-rpc.StreamReceiveEnded(s):
		case <-time.After(guard):
		}
	})
	for iter := range 200 {
		s := openStream(t, c, callSpec(target, "Chat", ""))
		require.NoError(t, s.Send(`{"text":"x"}`))
		msgs, done := drain(t, s)
		require.Equal(t, []core.StreamMessage{sent("{\n  \"text\": \"x\"\n}")}, withoutTimes(msgs), "iteration %d", iter)
		require.Equal(t, "OK", done.GRPC.Code)
	}
}

func TestStreamSendAfterTheEnd(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithCallHook(func(context.Context, string) error {
		return status.Error(codes.Aborted, "enough")
	}))
	s := openStream(t, c, callSpec(target, "Chat", ""))
	_, done := drain(t, s)
	require.Equal(t, "ABORTED", done.GRPC.Code)
	require.NotPanics(t, func() {
		require.ErrorIs(t, s.Send(`{"text":"late"}`), rpc.ErrStreamClosed)
		require.ErrorIs(t, s.Send(`{bad`), rpc.ErrStreamClosed, "closed is checked before the message")
		require.NoError(t, s.CloseSend())
	})
}

// TestReplyNeverOvertakesItsSentEvent holds the sender right after SendMsg
// until the test has read the first event, the widest window a fast server
// can open: the sent event must already be ahead of the reply.
func TestReplyNeverOvertakesItsSentEvent(t *testing.T) {
	c, target := unaryClient(t)
	replied := make(chan struct{})
	rpc.SetAfterSendMsg(c, func(*rpc.Stream) {
		select {
		case <-replied:
		case <-time.After(guard):
		}
	})
	s := openStream(t, c, callSpec(target, "Chat", ""))
	sendErr := make(chan error, 1)
	go func() { sendErr <- s.Send(`{"text":"a"}`) }()
	first := nextMessage(t, s)
	close(replied)
	second := nextMessage(t, s)
	require.NoError(t, <-sendErr)
	require.Equal(t, core.DirectionSent, first.Direction, "the reply came first")
	require.Equal(t, core.DirectionReceived, second.Direction)
	require.NoError(t, s.CloseSend())
	drain(t, s)
}

// TestSendBetweenTheEndAndClosing sends after grpc-go has finished the call
// but before the stream is closed: each sent event stays and is delivered
// before Done, and once the consumer cancels with the channel full nothing
// more is accepted.
func TestSendBetweenTheEndAndClosing(t *testing.T) {
	c, target := unaryClient(t, rpctest.WithChatEndAfterFirst())
	var errs []error
	hooked := make(chan struct{})
	rpc.SetBeforeClose(c, func(s *rpc.Stream) {
		defer close(hooked)
		for range 63 { // fills the channel, which the test does not read yet
			errs = append(errs, s.Send(`{"text":"late"}`))
		}
		s.Cancel()
		errs = append(errs, s.Send(`{"text":"dropped"}`))
	})
	s := openStream(t, c, callSpec(target, "Chat", ""))
	require.NoError(t, s.Send(`{"text":"x"}`))
	select {
	case <-hooked:
	case <-time.After(guard):
		t.Fatal("the stream did not end")
	}
	msgs, done := drain(t, s)
	require.Len(t, errs, 64)
	for _, err := range errs {
		require.ErrorIs(t, err, rpc.ErrStreamClosed)
	}
	require.Len(t, msgs, 64, "the first and the 63 late sent events")
	for _, m := range msgs[1:] {
		require.Equal(t, sent("{\n  \"text\": \"late\"\n}"), withoutTimes([]core.StreamMessage{m})[0])
	}
	require.Equal(t, "OK", done.GRPC.Code)
}

func TestStreamOpenedSaysWhetherTheServerWasReached(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	s := openStream(t, &rpc.Client{Dial: dial}, core.GRPCSpec{Target: target, Service: echoService, Method: "Chat",
		TLS: core.TLSPlaintext, Discovery: core.Discovery{Source: core.DiscoveryReflection}})
	require.True(t, s.Opened())
	s.Cancel()
	for range s.Events() {
	}

	// a port nothing listens on: the stream is returned, and its end says why
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := l.Addr().String()
	require.NoError(t, l.Close())
	file, err := filepath.Abs("../../api/proto/pigeon/test/v1/test.proto")
	require.NoError(t, err)
	s = openStream(t, &rpc.Client{}, core.GRPCSpec{Target: closed, Service: echoService, Method: "Chat",
		TLS: core.TLSPlaintext, Discovery: core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{file}}})
	require.False(t, s.Opened(), "known as soon as the stream is returned")
	done := next(t, s).Done
	require.NotNil(t, done)
	require.Equal(t, core.ReasonRefused, done.Reason)
}
