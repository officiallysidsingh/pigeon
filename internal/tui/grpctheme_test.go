package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// grpcStates are the interface in each gRPC state, in a w by h window, in
// colour or not.
func grpcStates(t *testing.T, noColor bool, w, h int) map[string]Model {
	t.Helper()
	open := func(f *fakeBackend, keys ...string) Model {
		m := start(t, Options{Backend: f, NoColor: noColor}, w, h)
		return press(t, selectRef(t, m, notifyRef), append([]string{"enter", "tab"}, keys...)...)
	}
	out := map[string]Model{
		"picker":            open(grpcFake(), "ctrl+p"),
		"picker selected":   open(grpcFake(), "ctrl+p", "down"),
		"picker no matches": open(grpcFake(), "ctrl+p", "z", "z"),
		"picker empty":      open(sampleFake(), "ctrl+p"),
	}
	failing := grpcFake()
	failing.catalogErr = assert.AnError
	out["picker failed"] = open(failing, "ctrl+p")
	discovering := open(grpcFake())
	next, _ := discovering.Update(keyMsg("ctrl+p"))
	out["picker discovering"] = next.(Model)
	next, _ = discovering.Update(keyMsg("ctrl+s"))
	out["call discovering"] = next.(Model)
	out["template question"] = open(withMessage(grpcFake(), "{}"), "ctrl+g")
	next, _ = open(grpcFake()).Update(keyMsg("ctrl+g"))
	out["looking up the method"] = next.(Model)

	ok := grpcFake()
	ok.result = grpcOK()
	out["unary"] = open(ok, "ctrl+s", "tab")
	out["unary headers"] = open(ok, "ctrl+s", "tab", "]")
	bad := grpcFake()
	bad.result = grpcNotFound()
	out["error status"] = open(bad, "ctrl+s", "tab")
	out["error status trailers"] = open(bad, "ctrl+s", "tab", "[")
	out["error status expanded"] = open(bad, "ctrl+s", "tab", "z")
	failed := grpcFake()
	failed.result = core.Result{Kind: core.KindGRPC, Err: "refused"}
	out["unary failed"] = open(failed, "ctrl+s")
	for name, m := range streamStates(t, open) {
		out[name] = m
	}
	return out
}

// streamStates are the interface with a stream in each state, opened by
// open.
func streamStates(t *testing.T, open func(*fakeBackend, ...string) Model) map[string]Model {
	t.Helper()
	streamed := func(n int, end *core.Result) Model {
		s := newFakeStream()
		m := open(streamFake("Count", s))
		next, cmd := m.Update(keyMsg("ctrl+s"))
		m, cmd = drive(t, next.(Model), cmd)
		m, read := drive(t, m, cmd)
		for i := 1; i <= n; i++ {
			s.emit(numbered(i))
		}
		m, read = pump(t, m, read, n)
		if end != nil {
			s.end(*end)
			m = settle(t, m, read).m
		}
		return press(t, m, "tab")
	}
	out := map[string]Model{
		"streaming":        streamed(3, nil),
		"streaming empty":  streamed(0, nil),
		"stream ended":     streamed(3, &core.Result{Kind: core.KindGRPC, GRPC: grpcOK().GRPC}),
		"stream error":     streamed(3, &core.Result{Kind: core.KindGRPC, GRPC: grpcNotFound().GRPC}),
		"stream failed":    streamed(1, &core.Result{Kind: core.KindGRPC, Err: "refused"}),
		"stream ended top": press(t, streamed(3, &core.Result{Kind: core.KindGRPC, GRPC: grpcNotFound().GRPC}), "g"),
	}
	out["stream headers"] = press(t, out["stream ended"], "]")
	out["stream closing"] = press(t, out["streaming"], "ctrl+x")
	out["leave question"] = press(t, out["streaming"], "q")
	out["finishing the stream"] = press(t, out["stream closing"], "q")
	dropped := out["streaming"]
	dropped.resp.stream.view = dropped.resp.stream.view.push(dropped.st, entryLines(dropped.st, time.UTC, 9, numbered(9)), 1, 6)
	out["stream dropped"] = press(t, dropped, "g")
	opening := open(streamFake("Count", newFakeStream()))
	next, cmd := opening.Update(keyMsg("ctrl+s"))
	out["stream opening"], _ = drive(t, next.(Model), cmd)
	return out
}

func TestGRPCStatesArePainted(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for name, m := range grpcStates(t, false, size[0], size[1]) {
			assertPainted(t, name, m, size[0], size[1])
		}
	}
}

func TestGRPCStatesWithoutColour(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for name, m := range grpcStates(t, true, size[0], size[1]) {
			assert.NotContains(t, view(m), "\x1b", name)
		}
	}
}

// tabRows are the tab rows of the request and the response panes as drawn,
// without colour.
func tabRows(m Model) [2]string {
	return [2]string{strings.TrimRight(ansi.Strip(paneLines(m)[1]), " "), strings.TrimRight(ansi.Strip(responsePane(m)[0]), " ")}
}

// TestTabRowsAt80 checks every set of tabs in the narrowest window: the
// REST and gRPC request's, and the response's for REST, gRPC and a stream.
// Without colour the active tab is in brackets; with colour the row is the
// same text with blanks where the brackets were, and nothing of it is cut.
func TestTabRowsAt80(t *testing.T) {
	rows := map[bool]map[string][2]string{}
	for _, noColor := range []bool{true, false} {
		rows[noColor] = map[string][2]string{}
		states := grpcStates(t, noColor, 80, 24)
		for _, name := range []string{"unary", "unary headers", "error status trailers", "streaming", "stream ended",
			"stream headers"} {
			rows[noColor]["gRPC "+name] = tabRows(states[name])
		}
		f := sampleFake()
		f.result = created()
		for name, keys := range map[string][]string{"body": nil, "headers": {"]"}, "request params": {"shift+tab", "]"},
			"request settings": {"shift+tab", "[", "["}} {
			m := start(t, Options{Backend: f, NoColor: noColor}, 80, 24)
			m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab")
			rows[noColor]["REST "+name] = tabRows(press(t, m, keys...))
		}
	}
	require.Len(t, rows[true], 10)
	for name, plain := range rows[true] {
		for i, row := range plain {
			assert.Equal(t, strings.TrimRight(strings.NewReplacer("[", " ", "]", " ").Replace(row), " ")[1:], rows[false][name][i], name)
			assert.Regexp(t, `\[[A-Z][a-z]+( \(\d+\))?\]`, row, "%s: the active tab is in brackets", name)
			assert.NotContains(t, row, "…", name)
			assert.LessOrEqual(t, displayWidth(row), 80-24-2-margin, name)
		}
	}
	assert.Equal(t, [2]string{"  Body  [Params]  Headers   Auth   Settings   Tests", " [Body]  Headers (1)"}, rows[true]["REST request params"])
	assert.Equal(t, [2]string{" [Message]  Metadata   Auth   Settings   Tests", "  Message   Headers  [Trailers (2)]"},
		rows[true]["gRPC error status trailers"])
}
