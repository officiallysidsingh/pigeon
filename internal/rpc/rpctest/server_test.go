package rpctest_test

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
	testv1 "github.com/officiallysidsingh/pigeon/internal/rpc/rpctest/testpb/pigeon/test/v1"
)

func client(t *testing.T, opts ...rpctest.Option) testv1.EchoServiceClient {
	t.Helper()
	target, dial := rpctest.Start(t, opts...)
	conn, err := dial(target)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return testv1.NewEchoServiceClient(conn)
}

func TestEchoCopiesMetadata(t *testing.T) {
	c := client(t)
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-api-key", "k")
	var header metadata.MD
	resp, err := c.Echo(ctx, &testv1.EchoRequest{Text: "hi"}, grpc.Header(&header))
	require.NoError(t, err)
	require.Equal(t, "hi", resp.GetText())
	require.Contains(t, resp.GetMetadataKeys(), "x-api-key")
	require.Equal(t, "k", resp.GetMetadata()["x-api-key"])
	require.Equal(t, []string{"k"}, header.Get("echo-x-api-key"))
}

func TestCount(t *testing.T) {
	st, err := client(t).Count(t.Context(), &testv1.CountRequest{N: 3, IntervalMs: 1})
	require.NoError(t, err)
	var got []int32
	for {
		m, err := st.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		got = append(got, m.GetNumber())
	}
	require.Equal(t, []int32{1, 2, 3}, got)
}

func TestCountForeverStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	st, err := client(t).Count(ctx, &testv1.CountRequest{IntervalMs: 1})
	require.NoError(t, err)
	for i := int32(1); i <= 5; i++ {
		m, err := st.Recv()
		require.NoError(t, err)
		require.Equal(t, i, m.GetNumber())
	}
	cancel()
	for {
		if _, err := st.Recv(); err != nil {
			require.Equal(t, codes.Canceled, status.Code(err))
			return
		}
	}
}

func TestCollectAndChat(t *testing.T) {
	c := client(t)
	cs, err := c.Collect(t.Context())
	require.NoError(t, err)
	for _, s := range []string{"a", "b", "c"} {
		require.NoError(t, cs.Send(&testv1.EchoRequest{Text: s}))
	}
	resp, err := cs.CloseAndRecv()
	require.NoError(t, err)
	require.Equal(t, "a,b,c", resp.GetText())

	chat, err := c.Chat(t.Context())
	require.NoError(t, err)
	for _, s := range []string{"x", "y"} {
		require.NoError(t, chat.Send(&testv1.EchoRequest{Text: s}))
		m, err := chat.Recv()
		require.NoError(t, err)
		require.Equal(t, s, m.GetText())
	}
	require.NoError(t, chat.CloseSend())
	_, err = chat.Recv()
	require.ErrorIs(t, err, io.EOF)
}

func TestFail(t *testing.T) {
	_, err := client(t).Fail(t.Context(), &testv1.FailRequest{Code: int32(codes.NotFound), Message: "gone"})
	st := status.Convert(err)
	require.Equal(t, codes.NotFound, st.Code())
	require.Equal(t, "gone", st.Message())
	require.Len(t, st.Details(), 1)
	_, ok := st.Details()[0].(*errdetails.ErrorInfo)
	require.True(t, ok)
}

func TestShape(t *testing.T) {
	in := &testv1.Everything{Name: "n", Child: &testv1.Everything{Count: 2}}
	out, err := client(t).Shape(t.Context(), in)
	require.NoError(t, err)
	require.True(t, proto.Equal(in, out))
}

func TestAPIKey(t *testing.T) {
	c := client(t, rpctest.WithAPIKey("k"))
	_, err := c.Echo(t.Context(), &testv1.EchoRequest{})
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	st, err := c.Chat(t.Context())
	require.NoError(t, err)
	_, err = st.Recv()
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	ctx := metadata.AppendToOutgoingContext(t.Context(), "x-api-key", "k")
	_, err = c.Echo(ctx, &testv1.EchoRequest{})
	require.NoError(t, err)
}

func TestCallHookRunsForStreams(t *testing.T) {
	var methods []string
	c := client(t, rpctest.WithReflection(), rpctest.WithCallHook(func(_ context.Context, m string) error {
		methods = append(methods, m)
		return status.Error(codes.Aborted, "stop")
	}))
	st, err := c.Count(t.Context(), &testv1.CountRequest{N: 1})
	require.NoError(t, err)
	_, err = st.Recv()
	require.Equal(t, codes.Aborted, status.Code(err))
	require.Equal(t, []string{"/pigeon.test.v1.EchoService/Count"}, methods)
}

func TestStreamEndAndEchoGate(t *testing.T) {
	ended := make(chan string, 1)
	gate := make(chan struct{})
	c := client(t, rpctest.WithStreamEnd(func(m string) { ended <- m }), rpctest.WithEchoGate(gate))
	chat, err := c.Chat(t.Context())
	require.NoError(t, err)
	require.NoError(t, chat.Send(&testv1.EchoRequest{Text: "x"}))
	gate <- struct{}{}
	m, err := chat.Recv()
	require.NoError(t, err)
	require.Equal(t, "x", m.GetText())
	require.NoError(t, chat.CloseSend())
	_, err = chat.Recv()
	require.ErrorIs(t, err, io.EOF)
	require.Equal(t, "/pigeon.test.v1.EchoService/Chat", <-ended)
}

func TestEchoGateStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	c := client(t, rpctest.WithEchoGate(make(chan struct{})))
	chat, err := c.Chat(ctx)
	require.NoError(t, err)
	require.NoError(t, chat.Send(&testv1.EchoRequest{Text: "x"}))
	cancel()
	_, err = chat.Recv()
	require.Equal(t, codes.Canceled, status.Code(err))
}

func TestChatEndAfterFirst(t *testing.T) {
	chat, err := client(t, rpctest.WithChatEndAfterFirst()).Chat(t.Context())
	require.NoError(t, err)
	require.NoError(t, chat.Send(&testv1.EchoRequest{Text: "x"}))
	_, err = chat.Recv()
	require.ErrorIs(t, err, io.EOF)
}
