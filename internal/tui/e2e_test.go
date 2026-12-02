package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// realBackend is a workspace with one gRPC request, rpc, calling method of
// the test service with message, and a backend over the real engine that
// calls a test server started with opts.
func realBackend(t *testing.T, method, message string, opts ...rpctest.Option) (Backend, *store.Store) {
	t.Helper()
	target, dial := rpctest.Start(t, append([]rpctest.Option{rpctest.WithReflection()}, opts...)...)
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{Dial: dial}})
	col, err := b.CreateCollection("api")
	require.NoError(t, err)
	g := core.NewGRPC("rpc")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = target, echoService, method, message
	_, err = b.CreateRequest(col, g)
	require.NoError(t, err)
	return b, st
}

// until drives cmd and those that follow until done holds or nothing is
// left to run.
func until(t *testing.T, m Model, cmd tea.Cmd, done func(Model) bool) (Model, tea.Cmd) {
	t.Helper()
	for cmd != nil && !done(m) {
		m, cmd = drive(t, m, cmd)
	}
	require.True(t, done(m), "the interface did not get there:\n%s", view(m))
	return m, cmd
}

// titled reports whether the response pane's title holds s.
func titled(s string) func(Model) bool {
	return func(m Model) bool { return strings.Contains(responseTop(m), s) }
}

func TestGRPCEndToEndThroughInterface(t *testing.T) {
	gate := make(chan struct{})
	b, st := realBackend(t, "Count", `{"n": 2}`, rpctest.WithStreamEnd(func(string) { <-gate }))
	m := plain(t, b)
	m = press(t, m, "down")
	next, cmd := m.Update(keyMsg("enter"))
	m, _ = until(t, next.(Model), cmd, func(m Model) bool { return m.open != nil })

	next, cmd = m.Update(keyMsg("ctrl+s"))
	m, cmd = until(t, next.(Model), cmd, titled("streaming · 3 messages"))
	assert.Contains(t, strings.Join(responsePane(m), "\n"), `"number": 2`, "the newest is shown")
	top := strings.Join(responsePane(press(t, m, "tab", "tab", "g")), "\n")
	assert.Contains(t, top, "#1  ", "the request sent comes first")
	assert.Contains(t, top, "↑")

	close(gate)
	m, record := until(t, m, cmd, titled("OK · 3 messages"))
	_, _ = drive(t, m, record)
	h, err := st.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1, "recorded once")
	assert.Equal(t, "OK", h[0].Result.GRPC.Code)
	assert.Len(t, h[0].Result.GRPC.Messages, 3)
}

func TestGRPCChatEndToEnd(t *testing.T) {
	b, st := realBackend(t, "Chat", `{"text": "hi"}`)
	m := plain(t, b)
	m = press(t, m, "down")
	next, cmd := m.Update(keyMsg("enter"))
	m, _ = until(t, next.(Model), cmd, func(m Model) bool { return m.open != nil })
	next, cmd = m.Update(keyMsg("ctrl+s"))
	m, read := until(t, next.(Model), cmd, titled("streaming · 0 messages"))

	next, send := m.Update(keyMsg("ctrl+s"))
	m, _ = drive(t, next.(Model), send)
	m, read = until(t, m, read, titled("streaming · 2 messages"))
	assert.Contains(t, strings.Join(responsePane(m), "\n"), `"text": "hi"`)

	next, closing := m.Update(keyMsg("ctrl+d"))
	m, _ = drive(t, next.(Model), closing)
	m, record := until(t, m, read, titled("OK · 2 messages"))
	_, _ = drive(t, m, record)
	h, err := st.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1)
	assert.Equal(t, core.DirectionSent, h[0].Result.GRPC.Messages[0].Direction)
}

func TestGoldenGRPCStream(t *testing.T) {
	s := newFakeStream()
	f := withMessage(streamFake("Chat", s), "{\n  \"text\": \"hello\"\n}")
	f.cfg.Environment = "local"
	withEnvs(f, "local")
	m, read := openStream(t, f)
	s.emit(core.StreamMessage{Direction: core.DirectionSent, At: at(120), JSON: `{"text":"hello"}`},
		received(245, `{"text":"hello","metadataKeys":["user-agent"]}`),
		core.StreamMessage{Direction: core.DirectionSent, At: at(1310), JSON: `{"text":"again"}`},
		received(1402, `{"text":"again"}`))
	m, read = pump(t, m, read, 4)
	m = press(t, m, "g", "shift+tab", "down", "down")
	teatest.RequireEqualOutput(t, []byte(view(m)))
	s.Cancel()
	_ = settle(t, m, read)
}

func TestGRPCCancelEndToEnd(t *testing.T) {
	b, st := realBackend(t, "Count", `{"n": 0, "intervalMs": 1}`)
	m := plain(t, b)
	m = press(t, m, "down")
	next, cmd := m.Update(keyMsg("enter"))
	m, _ = until(t, next.(Model), cmd, func(m Model) bool { return m.open != nil })
	next, cmd = m.Update(keyMsg("ctrl+s"))
	m, read := until(t, next.(Model), cmd, titled("streaming · 3 messages"))
	next, cancel := m.Update(keyMsg("ctrl+x"))
	m, _ = drive(t, next.(Model), cancel)
	m, record := until(t, m, read, titled("cancelled · "))
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "Cancelled after ")
	_, _ = drive(t, m, record)
	h, err := st.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1)
	assert.Equal(t, "cancelled", h[0].Result.Err)
}
