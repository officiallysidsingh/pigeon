package cli_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

type fakeRPC struct {
	res   core.Result
	got   core.GRPCSpec
	calls int
}

// Discover describes the method spec names as a unary method.
func (f *fakeRPC) Discover(_ context.Context, spec core.GRPCSpec) (*rpc.Catalog, error) {
	return &rpc.Catalog{Services: []rpc.Service{{Name: spec.Service, Methods: []rpc.Method{
		{Service: spec.Service, Name: spec.Method, Kind: rpc.Unary},
	}}}}, nil
}

func (f *fakeRPC) Stream(context.Context, core.GRPCSpec) (*rpc.Stream, error) {
	return nil, errors.New("not used")
}

func (f *fakeRPC) Forget(core.GRPCSpec) {}

func (f *fakeRPC) Unary(_ context.Context, spec core.GRPCSpec) core.Result {
	f.calls++
	f.got = spec
	return f.res
}

func (h *harness) addGRPC(name string) {
	h.t.Helper()
	g := core.NewGRPC(name)
	g.GRPC.Target = "localhost:50051"
	g.GRPC.Service, g.GRPC.Method = "pkg.Svc", "Get"
	_, err := h.st.CreateRequest("demo", g)
	require.NoError(h.t, err)
}

func grpcHarness(t *testing.T, res core.Result) *harness {
	t.Helper()
	h := newHarness(t)
	h.addGRPC("rpc")
	h.rpc.res = res
	return h
}

const (
	msgJSON = "{\n  \"text\": \"hi\"\n}"
	detail  = `{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"R","domain":"d","metadata":{}}`
)

var at = time.Date(2026, 11, 29, 10, 0, 0, 123, time.UTC)

func grpcPair(n, v string) core.Pair { return core.Pair{Name: n, Value: v, Enabled: true} }

func grpcOK() core.Result {
	return core.Result{Kind: core.KindGRPC, Duration: 48*time.Millisecond + 400*time.Microsecond, GRPC: &core.GRPCResult{
		Code:     "OK",
		Headers:  []core.Pair{grpcPair("content-type", "application/grpc"), grpcPair("echo-a", "1")},
		Trailers: []core.Pair{grpcPair("t-one", "1")},
		Messages: []core.StreamMessage{{Direction: core.DirectionReceived, At: at, JSON: msgJSON}},
	}}
}

func grpcNotFound() core.Result {
	return core.Result{Kind: core.KindGRPC, Duration: 3 * time.Millisecond, GRPC: &core.GRPCResult{
		Code: "NOT_FOUND", CodeNumber: 5, Message: "no such thing", Details: []string{detail},
		Headers: []core.Pair{grpcPair("content-type", "application/grpc")},
	}}
}

func TestRunGRPCBody(t *testing.T) {
	h := grpcHarness(t, grpcOK())
	require.Equal(t, cli.ExitOK, h.run("run", "demo/rpc"))
	require.Equal(t, msgJSON+"\n", h.out.String())
	require.Empty(t, h.err.String())
	require.Equal(t, 1, h.rpc.calls)
	require.Equal(t, "localhost:50051", h.rpc.got.Target)
}

func TestRunGRPCFull(t *testing.T) {
	h := grpcHarness(t, grpcOK())
	require.Equal(t, cli.ExitOK, h.run("run", "demo/rpc", "--output", "full"))
	require.Equal(t, "gRPC OK\ncontent-type: application/grpc\necho-a: 1\ntrailers:\nt-one: 1\n\n"+msgJSON+"\n", h.out.String())
	require.Equal(t, "48ms\n", h.err.String())
}

func TestRunGRPCFullWithoutTrailers(t *testing.T) {
	res := grpcOK()
	res.GRPC.Trailers = nil
	h := grpcHarness(t, res)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/rpc", "-o", "full"))
	require.Equal(t, "gRPC OK\ncontent-type: application/grpc\necho-a: 1\n\n"+msgJSON+"\n", h.out.String())
}

func TestRunGRPCFullErrorStatus(t *testing.T) {
	h := grpcHarness(t, grpcNotFound())
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc", "-o", "full"))
	require.Equal(t, "gRPC NOT_FOUND: no such thing\ncontent-type: application/grpc\n\ndetail: "+detail+"\n", h.out.String())
	require.Equal(t, "3ms\n", h.err.String())
}

func TestRunGRPCFullErrorStatusWithoutMessage(t *testing.T) {
	res := grpcNotFound()
	res.GRPC.Message, res.GRPC.Details = "", nil
	h := grpcHarness(t, res)
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc", "-o", "full"))
	require.Equal(t, "gRPC NOT_FOUND\ncontent-type: application/grpc\n\n", h.out.String())
}

func TestRunGRPCJSON(t *testing.T) {
	h := grpcHarness(t, grpcOK())
	require.Equal(t, cli.ExitOK, h.run("run", "demo/rpc", "--output", "json"))
	require.Equal(t, `{"kind":"grpc","headers":[{"name":"content-type","value":"application/grpc"},{"name":"echo-a","value":"1"}],`+
		`"code":"OK","message":"","details":[],"trailers":[{"name":"t-one","value":"1"}],`+
		`"messages":[{"direction":"received","at":"2026-11-29T10:00:00.000000123Z","json":{"text":"hi"}}],`+
		`"duration_ms":48,"error":""}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunGRPCJSONErrorStatus(t *testing.T) {
	h := grpcHarness(t, grpcNotFound())
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc", "-o", "json"))
	require.Equal(t, `{"kind":"grpc","headers":[{"name":"content-type","value":"application/grpc"}],`+
		`"code":"NOT_FOUND","message":"no such thing","details":["{\"@type\":\"type.googleapis.com/google.rpc.ErrorInfo\",`+
		`\"reason\":\"R\",\"domain\":\"d\",\"metadata\":{}}"],"trailers":[],"messages":[],`+
		`"duration_ms":3,"error":""}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunGRPCErrorStatusExitsOne(t *testing.T) {
	h := grpcHarness(t, grpcNotFound())
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc"))
	require.Empty(t, h.out.String())
	require.Equal(t, "pigeon: NOT_FOUND: no such thing\n", h.err.String())

	res := grpcNotFound()
	res.GRPC.Message = ""
	h = grpcHarness(t, res)
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc"))
	require.Equal(t, "pigeon: NOT_FOUND\n", h.err.String())
}

func TestRunGRPCTransportFailure(t *testing.T) {
	res := core.Result{Kind: core.KindGRPC, Duration: 2 * time.Millisecond, Err: "connect to localhost:50051: refused"}
	for _, mode := range []string{"body", "full"} {
		h := grpcHarness(t, res)
		require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc", "-o", mode))
		require.Empty(t, h.out.String())
		require.Equal(t, "pigeon: connect to localhost:50051: refused\n", h.err.String())
	}
	h := grpcHarness(t, res)
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc", "-o", "json"))
	require.Equal(t, `{"kind":"grpc","headers":[],"code":"","message":"","details":[],"trailers":[],"messages":[],`+
		`"duration_ms":2,"error":"connect to localhost:50051: refused"}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

// TestRunGRPCInvalidMessageIsAFailedCall: a message is checked against the
// method's input type, which is only known once the server has been asked
// for the method, so a message that is not valid is a call that was
// attempted: exit 3, and in the history.
func TestRunGRPCInvalidMessageIsAFailedCall(t *testing.T) {
	h := grpcHarness(t, core.Result{Kind: core.KindGRPC, Err: "invalid message: proto: syntax error (line 1:2)"})
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc"))
	entries, err := h.st.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestRunGRPCNoResponseIsTransport(t *testing.T) {
	h := grpcHarness(t, core.Result{Kind: core.KindGRPC})
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc"))
	require.Equal(t, "pigeon: no response\n", h.err.String())
}

func TestRunGRPCNotConfigured(t *testing.T) {
	h := grpcHarness(t, grpcOK())
	d := h.deps()
	d.NewEngine = func(string, bool) (*engine.Engine, error) { return &engine.Engine{Store: h.st}, nil }
	require.Equal(t, cli.ExitUsage, cli.Execute(context.Background(), d, []string{"run", "demo/rpc"}))
	require.Equal(t, "pigeon: gRPC is not configured\n", h.err.String())
}

func (f *fakeRPC) CheckMessages(context.Context, core.GRPCSpec) error { return errors.New("not used") }
