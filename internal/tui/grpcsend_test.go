package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// grpcOK is a unary call answered with OK.
func grpcOK() core.Result {
	return core.Result{Kind: core.KindGRPC, Duration: 12 * time.Millisecond, GRPC: &core.GRPCResult{
		Code: "OK", Headers: []core.Pair{{Name: "content-type", Value: "application/grpc", Enabled: true}},
		Messages: []core.StreamMessage{{Direction: core.DirectionReceived, JSON: `{"text":"hi"}`}},
	}}
}

// grpcNotFound is a unary call answered with NOT_FOUND and two details.
func grpcNotFound() core.Result {
	return core.Result{Kind: core.KindGRPC, Duration: 3 * time.Millisecond, GRPC: &core.GRPCResult{
		Code: "NOT_FOUND", CodeNumber: 5, Message: "order \x1b[2J1 missing",
		Details:  []string{`{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"GONE"}`, "not \x07json"},
		Trailers: []core.Pair{{Name: "x-trace", Value: "t\x1b1", Enabled: true}, {Name: "x-b", Value: "2", Enabled: true}},
	}}
}

// callPlain opens the gRPC request of f in a plain interface, sends it
// and gives the response pane focus.
func callPlain(t *testing.T, f *fakeBackend) Model {
	t.Helper()
	return press(t, openREST(t, f, notifyRef), "ctrl+s", "tab")
}

func TestUnaryResultTabs(t *testing.T) {
	f := grpcFake()
	f.cfg.Environment = "local"
	withEnvs(f, "local")
	f.result = grpcOK()
	m := openREST(t, f, notifyRef)
	f.calls = nil
	m = press(t, m, "ctrl+s", "tab")
	assert.Equal(t, []string{"MethodOf go-notify/notify local", "Send go-notify/notify local"}, f.calls)
	assert.Equal(t, "┌─ ▶ Response "+strings.Repeat("─", 49)+" OK · 12ms ┐", responseTop(m))
	assert.Equal(t, []string{" [Message]  Headers (1)   Trailers", " {", `   "text": "hi"`, " }"}, responsePane(m))
	m = press(t, m, "]")
	assert.Equal(t, []string{"  Message  [Headers (1)]  Trailers", " content-type: application/grpc"}, responsePane(m))
	m = press(t, m, "]")
	assert.Equal(t, []string{"  Message   Headers (1)  [Trailers]", " No trailers."}, responsePane(m))
	m = press(t, m, "]")
	assert.Equal(t, " [Message]  Headers (1)   Trailers", responsePane(m)[0])
	m = press(t, m, "[")
	assert.Equal(t, "  Message   Headers (1)  [Trailers]", responsePane(m)[0])

	c := start(t, Options{Backend: f}, 100, 30)
	c = press(t, selectRef(t, c, notifyRef), "enter", "ctrl+s")
	assert.Contains(t, responseTop(c), rgb(Mocha.Green)+"mOK")
	assert.Contains(t, view(c), rgb(Mocha.Green)+`m"hi"`, "the message is coloured")
}

func TestErrorStatusShowsDetails(t *testing.T) {
	f := grpcFake()
	f.result = grpcNotFound()
	m := callPlain(t, f)
	assert.Contains(t, responseTop(m), " NOT_FOUND · 3ms ┐")
	assert.Equal(t, []string{
		" [Message]  Headers   Trailers (2)",
		` order \x1b[2J1 missing`,
		"",
		" {",
		`   "@type": "type.googleapis.com/google.rpc.ErrorInfo",`,
		`   "reason": "GONE"`,
		" }",
		"",
		` not \x07json`,
	}, responsePane(m))
	m = press(t, m, "[")
	assert.Equal(t, []string{"  Message   Headers  [Trailers (2)]", ` x-trace: t\x1b1`, " x-b: 2"}, responsePane(m))
	assert.NotContains(t, view(m), "\x1b")

	c := start(t, Options{Backend: f}, 100, 30)
	c = press(t, selectRef(t, c, notifyRef), "enter", "ctrl+s")
	assert.Contains(t, responseTop(c), rgb(Mocha.Red)+"mNOT_FOUND")

	// a status with no message says so
	f.result.GRPC.Message, f.result.GRPC.Details = "", nil
	m = callPlain(t, f)
	assert.Equal(t, " (no message)", responsePane(m)[1])
}

func TestCopyUnaryResult(t *testing.T) {
	clip := &clipboardFake{}
	f := grpcFake()
	f.result = grpcOK()
	m := start(t, Options{Backend: f, NoColor: true, Clipboard: clip.copy}, 100, 30)
	m = press(t, selectRef(t, m, notifyRef), "enter", "ctrl+s", "tab", "tab", "y")
	f.result = grpcNotFound()
	m = press(t, m, "shift+tab", "ctrl+s", "tab", "y")
	assert.Equal(t, []string{`{"text":"hi"}`, "order \x1b[2J1 missing\n{\n  \"@type\": " +
		"\"type.googleapis.com/google.rpc.ErrorInfo\",\n  \"reason\": \"GONE\"\n}\nnot \x07json"}, clip.got)
	assert.Equal(t, " Copied the message", trimRight(footer(m)))
}

func TestUnaryWithoutAMessage(t *testing.T) {
	f := grpcFake()
	f.result = grpcOK()
	f.result.GRPC.Messages = nil
	m := callPlain(t, f)
	assert.Equal(t, " Empty message.", responsePane(m)[1])
}

func TestUnaryLargeMessageNotColoured(t *testing.T) {
	f := grpcFake()
	f.result = grpcOK()
	f.result.GRPC.Messages[0].JSON = `{"text":"` + strings.Repeat("x", maxColoured) + `"}`
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, notifyRef), "enter", "ctrl+s")
	assert.NotContains(t, view(m), rgb(Mocha.Green)+`m"text"`)
}

func TestUnaryShowsDiscovering(t *testing.T) {
	f := grpcFake()
	f.methodHook = func(ctx context.Context) (rpc.Method, error) {
		<-ctx.Done()
		return rpc.Method{}, ctx.Err()
	}
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	assert.Equal(t, []string{"Discovering… 0ms"}, trimAll(responsePane(m)))
	m = send(t, m, tickMsg{gen: m.resp.gen}).m
	assert.Equal(t, []string{"Discovering… 100ms"}, trimAll(responsePane(m)))
	next, again := m.Update(keyMsg("ctrl+s"))
	assert.Nil(t, again, "a second ctrl+s does nothing")
	m = press(t, next.(Model), "ctrl+x")
	m = settle(t, m, cmd).m
	assert.Equal(t, []string{"Cancelled after 100ms."}, trimAll(responsePane(m)))
	assert.Zero(t, count(f.calls, "Send"))
}

func TestUnaryNeedsAMethod(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Service = ""
	m := openREST(t, f, notifyRef)
	f.calls = nil
	m = press(t, m, "ctrl+s")
	assert.Empty(t, f.calls)
	assert.Equal(t, []string{"Not sent:", "Pick a method first (ctrl+p)."}, trimAll(responsePane(m)))
}

// TestSendAsksForTheAddressBeforeTheMethod: a gRPC request with nothing
// filled in needs its server address first, then a method.
func TestSendAsksForTheAddressBeforeTheMethod(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Service, f.reqs[notifyRef].GRPC.Target = "", ""
	m := openREST(t, f, notifyRef)
	f.calls = nil
	m = press(t, m, "ctrl+s")
	assert.Empty(t, f.calls)
	assert.Equal(t, []string{"Not sent:", "The request has no server address. Select the target line and press", "enter."},
		trimAll(responsePane(m)))
	g := f.reqs[notifyRef].GRPC
	g.Target = "localhost:50051"
	m = press(t, openREST(t, f, notifyRef), "ctrl+s")
	assert.Equal(t, []string{"Not sent:", "Pick a method first (ctrl+p)."}, trimAll(responsePane(m)))
}

func TestUnaryDiscoveryFailure(t *testing.T) {
	f := grpcFake()
	f.methodErr = errors.New(`unknown method "\x1b[2JNope"`)
	m := callPlain(t, f)
	assert.Equal(t, []string{"Not sent:", `unknown method "\x1b[2JNope"`}, trimAll(responsePane(m)))
	assert.Zero(t, count(f.calls, "Send"))
}

// TestUnaryFailureToConnectIsRecorded: a call that was attempted and could
// not connect is in the history, as the command line records it.
func TestUnaryFailureToConnectIsRecorded(t *testing.T) {
	f := grpcFake()
	f.methodErr = core.WithReason(core.ReasonRefused, errors.New("connect to 127.0.0.1:1: refused"))
	m := callPlain(t, f)
	assert.Equal(t, 1, count(f.calls, "RecordFailure go-notify/notify"))
	assert.Contains(t, f.calls, "RecordFailure go-notify/notify  connect to 127.0.0.1:1: refused")
	assert.Zero(t, count(f.calls, "Send"))
	assert.Equal(t, "Failed:", strings.TrimSpace(responsePane(m)[0]), "as the pane says it")
}

func TestUnaryTransportFailure(t *testing.T) {
	f := grpcFake()
	f.result = core.Result{Kind: core.KindGRPC, Err: "connect to localhost:50051: refused"}
	m := callPlain(t, f)
	assert.Equal(t, []string{"Failed:", "connect to localhost:50051: refused"}, trimAll(responsePane(m)))
	assert.Equal(t, "┌─ ▶ Response "+strings.Repeat("─", 60)+"┐", responseTop(m))
}

func TestUnarySavesFirst(t *testing.T) {
	f := grpcFake()
	f.result = grpcOK()
	m := openREST(t, f, notifyRef)
	m = press(t, m, "enter", "end")
	m = typeText(t, m, "1")
	f.calls = nil
	m = press(t, m, "ctrl+s")
	assert.Equal(t, []string{"SaveRequest go-notify/notify", "Tree", "MethodOf go-notify/notify ", "Send go-notify/notify "},
		f.calls)
	assert.True(t, m.typing(), "still editing")
	assert.Contains(t, responseTop(m), "OK · 12ms")
}

func TestDiscoveryForAnotherRequestIsDropped(t *testing.T) {
	f := grpcFake()
	f.result = grpcOK()
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = press(t, next.(Model), "shift+tab", "down", "down", "down", "enter")
	m = settle(t, m, cmd).m
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)))
	assert.Zero(t, count(f.calls, "Send"))
}

// TestOpeningAnotherRequestForgetsTheTab checks that the response of the
// next request opens on its first tab, not on the one the last was left on.
func TestOpeningAnotherRequestForgetsTheTab(t *testing.T) {
	f := grpcFake()
	f.result = grpcOK()
	m := press(t, callPlain(t, f), "[")
	require.Equal(t, "  Message   Headers (1)  [Trailers]", responsePane(m)[0])
	f.result = created()
	m = press(t, m, "tab", "tab", "down", "down", "down", "down", "down", "enter", "ctrl+s", "tab")
	assert.Equal(t, " [Body]  Headers (1)", responsePane(m)[0])
}
