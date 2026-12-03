package cli_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
)

const (
	echoService = "pigeon.test.v1.EchoService"
	guard       = 10 * time.Second
)

var t0 = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// steppingClock returns t0 and then moves on 5 ms with every reading.
func steppingClock() func() time.Time {
	var n atomic.Int64
	return func() time.Time { return t0.Add(time.Duration(n.Add(1)-1) * 5 * time.Millisecond) }
}

// streamHarness saves demo/<method> calling method of a test server started
// with opts, and sends gRPC requests to that server.
func streamHarness(t *testing.T, method, message string, opts ...rpctest.Option) *harness {
	t.Helper()
	h := newHarness(t)
	target, dial := rpctest.Start(t, append([]rpctest.Option{rpctest.WithReflection()}, opts...)...)
	h.caller = &rpc.Client{Dial: dial, Now: steppingClock()}
	g := core.NewGRPC(strings.ToLower(method))
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = target, echoService, method, message
	_, err := h.st.CreateRequest("demo", g)
	require.NoError(t, err)
	return h
}

// readCounter counts reads and has nothing to read.
type readCounter struct{ n atomic.Int64 }

func (r *readCounter) Read([]byte) (int, error) {
	r.n.Add(1)
	return 0, io.EOF
}

func TestRunServerStreamPrintsLines(t *testing.T) {
	h := streamHarness(t, "Count", `{"n":3}`)
	in := &readCounter{}
	h.in = in
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count"))
	require.Equal(t, "{\"number\":1}\n{\"number\":2}\n{\"number\":3}\n", h.out.String())
	require.Empty(t, h.err.String())
	require.Zero(t, in.n.Load(), "a server stream does not read standard input")
}

func TestRunServerStreamFull(t *testing.T) {
	h := streamHarness(t, "Count", `{"n":3}`)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count", "-o", "full"))
	require.Equal(t, "{\"number\":1}\n{\"number\":2}\n{\"number\":3}\n", h.out.String())
	require.Equal(t, "gRPC OK\n25ms  sent 1  received 3\n", h.err.String())
}

func TestRunStreamErrorStatus(t *testing.T) {
	gone := rpctest.WithCallHook(func(context.Context, string) error { return status.Error(codes.NotFound, "gone") })
	h := streamHarness(t, "Count", `{"n":3}`, gone)
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/count"))
	require.Empty(t, h.out.String())
	require.Equal(t, "pigeon: NOT_FOUND: gone\n", h.err.String())

	h = streamHarness(t, "Count", `{"n":3}`, gone)
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/count", "-o", "full"))
	require.Empty(t, h.out.String())
	require.Equal(t, "gRPC NOT_FOUND: gone\n10ms  sent 1  received 0\n", h.err.String())

	h = streamHarness(t, "Count", `{"n":3}`, gone)
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/count", "-o", "json"))
	require.Contains(t, h.out.String(), `"code":"NOT_FOUND","message":"gone"`)
	require.Empty(t, h.err.String())
}

func TestRunBidiReadsStdin(t *testing.T) {
	h := streamHarness(t, "Chat", `{"text":"ignored"}`)
	h.in = strings.NewReader("  {\"text\":\"a\"}  \n\n\t\n{\"text\":\"b\"}\r\n")
	require.Equal(t, cli.ExitOK, h.run("run", "demo/chat"))
	require.Equal(t, `{"text":"a","metadataKeys":[],"metadata":{}}`+"\n"+
		`{"text":"b","metadataKeys":[],"metadata":{}}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunClientStreamReadsStdin(t *testing.T) {
	h := streamHarness(t, "Collect", "")
	h.in = strings.NewReader("{\"text\":\"a\"}\n{\"text\":\"b\"}\n{\"text\":\"c\"}")
	require.Equal(t, cli.ExitOK, h.run("run", "demo/collect", "--output", "full"))
	require.Equal(t, `{"text":"a,b,c"}`+"\n", h.out.String())
	require.Equal(t, "gRPC OK\n25ms  sent 3  received 1\n", h.err.String())
}

func TestRunClientStreamWithoutStdin(t *testing.T) {
	h := streamHarness(t, "Collect", "")
	require.Equal(t, cli.ExitOK, h.run("run", "demo/collect"))
	require.Equal(t, `{"text":""}`+"\n", h.out.String())
}

func TestRunStreamRejectedLines(t *testing.T) {
	h := streamHarness(t, "Collect", "")
	h.in = strings.NewReader("{\"text\":\"a\"}\n{\"nope\":\"s3cr3t\"}\n  {bad\n{\"text\":\"b\"}\n{\"text\":\n")
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/collect"))
	require.Equal(t, `{"text":"a,b"}`+"\n", h.out.String())
	require.Equal(t, "pigeon: line 2: invalid message at column 2\n"+
		"pigeon: line 3: invalid message at column 2\n"+
		"pigeon: line 5: invalid message\n", h.err.String())
	for _, token := range []string{"nope", "s3cr3t", "bad"} {
		require.NotContains(t, h.out.String()+h.err.String(), token)
	}
}

func TestRunStreamLineTooLong(t *testing.T) {
	h := streamHarness(t, "Collect", "")
	fits := `{"text":"` + strings.Repeat("x", 1<<20-len(`{"text":""}`)) + `"}`
	require.Len(t, fits, 1<<20)
	h.in = strings.NewReader("{\"text\":\"a\"}\n" + strings.Repeat("y", 1<<20+1) + "\n" + fits + "\n{\"text\":\"b\"}\n")
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/collect"))
	require.Equal(t, "pigeon: line 2: line too long\n", h.err.String())
	require.Equal(t, `{"text":"a,`+strings.Repeat("x", 1<<20-len(`{"text":""}`))+`,b"}`+"\n", h.out.String())
}

func TestRunStreamReadError(t *testing.T) {
	h := streamHarness(t, "Collect", "")
	h.in = io.MultiReader(strings.NewReader("{\"text\":\"a\"}\n"), iotest.ErrReader(errors.New("broken")))
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/collect"))
	require.Equal(t, `{"text":"a"}`+"\n", h.out.String())
	require.Equal(t, "pigeon: read standard input: broken\n", h.err.String())
}

// endless never runs out of lines.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	line := "{\"text\":\"x\"}\n"
	n := 0
	for n+len(line) <= len(p) {
		n += copy(p[n:], line)
	}
	return n, nil
}

func TestRunStreamEndsBeforeInput(t *testing.T) {
	h := streamHarness(t, "Chat", "", rpctest.WithCallHook(func(context.Context, string) error {
		return status.Error(codes.Aborted, "enough")
	}))
	h.in = endless{}
	fed := make(chan struct{})
	d := cli.WithFeedDone(h.deps(), func() { close(fed) })
	require.Equal(t, cli.ExitFailed, cli.Execute(context.Background(), d, []string{"run", "demo/chat", "-o", "full"}))
	require.Equal(t, "gRPC ABORTED: enough\n", strings.SplitAfter(h.err.String(), "\n")[0])
	select {
	case <-fed:
	case <-time.After(guard):
		t.Fatal("standard input is still being read after the stream ended")
	}
}

func TestRunStreamDoesNotWaitForBlockedInput(t *testing.T) {
	h := streamHarness(t, "Chat", "", rpctest.WithCallHook(func(context.Context, string) error {
		return status.Error(codes.Aborted, "enough")
	}))
	pr, pw := io.Pipe()
	h.in = pr
	fed := make(chan struct{})
	d := cli.WithFeedDone(h.deps(), func() { close(fed) })
	code := make(chan int, 1)
	go func() { code <- cli.Execute(context.Background(), d, []string{"run", "demo/chat"}) }()
	select {
	case c := <-code:
		require.Equal(t, cli.ExitFailed, c)
	case <-time.After(guard):
		t.Fatal("Execute waits for standard input")
	}
	require.Equal(t, "pigeon: ABORTED: enough\n", h.err.String())
	// A line rejected after the end is not reported.
	_, err := pw.Write([]byte(strings.Repeat("y", 1<<20+1) + "\n"))
	require.NoError(t, err)
	require.NoError(t, pw.Close())
	select {
	case <-fed:
	case <-time.After(guard):
		t.Fatal("standard input is still being read")
	}
	require.Equal(t, "pigeon: ABORTED: enough\n", h.err.String())
}

// cancelOnWrite cancels a context on its first write.
type cancelOnWrite struct {
	w      io.Writer
	cancel context.CancelFunc
}

func (c cancelOnWrite) Write(p []byte) (int, error) {
	c.cancel()
	return c.w.Write(p)
}

func TestRunStreamCancelled(t *testing.T) {
	h := streamHarness(t, "Count", `{"n":0}`)
	ctx, cancel := context.WithCancel(context.Background())
	d := h.deps()
	d.Stdout = cancelOnWrite{w: d.Stdout, cancel: cancel}
	require.Equal(t, cli.ExitTransport, cli.Execute(ctx, d, []string{"run", "demo/count"}))
	require.True(t, strings.HasPrefix(h.out.String(), "{\"number\":1}\n"))
	require.Equal(t, "pigeon: cancelled\n", h.err.String())
}

func TestRunStreamJSONOutput(t *testing.T) {
	h := streamHarness(t, "Collect", "")
	h.in = strings.NewReader("{\"text\":\"a\"}\n{\"text\":\"b\"}\n")
	require.Equal(t, cli.ExitOK, h.run("run", "demo/collect", "-o", "json"))
	require.Equal(t, `{"kind":"grpc","headers":[{"name":"content-type","value":"application/grpc"}],`+
		`"code":"OK","message":"","details":[],"trailers":[],"messages":[`+
		`{"direction":"sent","at":"2026-11-29T10:00:00.005Z","json":{"text":"a"}},`+
		`{"direction":"sent","at":"2026-11-29T10:00:00.01Z","json":{"text":"b"}},`+
		`{"direction":"received","at":"2026-11-29T10:00:00.015Z","json":{"text":"a,b"}}],`+
		`"dropped":0,"duration_ms":20,"error":""}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunStreamJSONIsCapped(t *testing.T) {
	h := streamHarness(t, "Count", `{"n":10050}`)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count", "-o", "json"))
	out := h.out.String()
	require.Contains(t, out, `"dropped":51,`)
	require.Equal(t, 10000, strings.Count(out, `"direction":`))
	require.Contains(t, out, `"messages":[{"direction":"received","at":"2026-11-29T10:00:00.26Z","json":{"number":51}}`)
	require.Contains(t, out, `"json":{"number":10050}}],`)
}

func TestRunStreamWriteError(t *testing.T) {
	h := streamHarness(t, "Count", `{"n":1}`)
	d := h.deps()
	d.Stdout = failWriter{}
	require.Equal(t, cli.ExitUsage, cli.Execute(context.Background(), d, []string{"run", "demo/count", "-o", "json"}))
	require.Equal(t, "pigeon: disk full\n", h.err.String())
}

// protoHarness saves demo/chat, found from test.proto, whose connection
// cannot be dialled.
func protoHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t)
	h.caller = &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		return nil, errors.New("no route")
	}}
	file, err := filepath.Abs("../../api/proto/pigeon/test/v1/test.proto")
	require.NoError(t, err)
	g := core.NewGRPC("chat")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "x:1", echoService, "Chat"
	g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{file}}
	_, err = h.st.CreateRequest("demo", g)
	require.NoError(t, err)
	return h
}

func TestRunStreamCannotOpen(t *testing.T) {
	for _, mode := range []string{"body", "full"} {
		h := protoHarness(t)
		require.Equal(t, cli.ExitTransport, h.run("run", "demo/chat", "-o", mode))
		require.Empty(t, h.out.String())
		require.Equal(t, "pigeon: could not connect to x:1: no route\n", h.err.String())
	}
	h := protoHarness(t)
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/chat", "-o", "json"))
	require.Equal(t, `{"kind":"grpc","headers":[],"code":"","message":"","details":[],"trailers":[],`+
		`"messages":[],"dropped":0,"duration_ms":0,"error":"could not connect to x:1: no route"}`+"\n", h.out.String())
}

func TestRunDiscoveryFailureIsReportedOnce(t *testing.T) {
	for _, mode := range []string{"body", "full", "json"} {
		h := newHarness(t)
		dials := 0
		h.caller = &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
			dials++
			return nil, errors.New("no route")
		}}
		h.addGRPC("rpc")
		require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc", "-o", mode), mode)
		require.Equal(t, 1, dials, "%s: discovery is attempted once", mode)
		if mode == "json" {
			require.Equal(t, `{"kind":"grpc","headers":[],"code":"","message":"","details":[],"trailers":[],"messages":[],`+
				`"duration_ms":0,"error":"could not connect to localhost:50051: no route"}`+"\n", h.out.String())
			continue
		}
		require.Empty(t, h.out.String())
		require.Equal(t, "pigeon: could not connect to localhost:50051: no route\n", h.err.String())
	}
}

func TestRunGRPCDiscoversOnce(t *testing.T) {
	for method, msg := range map[string]string{"Echo": `{"text":"hi"}`, "Count": `{"n":1}`} {
		h := newHarness(t)
		srv, target, dial := rpctest.StartServer(t, rpctest.WithReflection())
		h.caller = &rpc.Client{Dial: dial}
		g := core.NewGRPC("rpc")
		g.GRPC.Target, g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = target, echoService, method, msg
		_, err := h.st.CreateRequest("demo", g)
		require.NoError(t, err)
		require.Equal(t, cli.ExitOK, h.run("run", "demo/rpc"), method)
		require.Equal(t, 1, srv.ReflectionCalls(), "%s: one reflection stream per run", method)
	}
}
