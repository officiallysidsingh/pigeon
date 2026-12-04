package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestExpandResponse(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := sendPlain(t, f)
	m = press(t, m, "z")
	assert.True(t, m.expanded)
	assert.Equal(t, PaneResponse, m.focus)
	assert.Equal(t, ComputeLayout(100, 30, true), m.layout)
	rows := lines(m)
	require.Len(t, rows, 30)
	assert.True(t, strings.HasPrefix(rows[1], "┌─ ▶ Response "), rows[1])
	assert.Equal(t, "│ {", strings.TrimRight(rows[3], " │"))
	for i, r := range rows {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}
	assert.Contains(t, footer(m), "z restore")

	// a new window size keeps it expanded
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Equal(t, ComputeLayout(80, 24, true), m.layout)
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}).m

	// z restores it
	back := press(t, m, "z")
	assert.False(t, back.expanded)
	assert.Equal(t, ComputeLayout(100, 30, false), back.layout)
	assert.Equal(t, PaneResponse, back.focus)

	// tab and shift+tab restore it and move on
	next := press(t, m, "tab")
	assert.False(t, next.expanded)
	assert.Equal(t, PaneSidebar, next.focus)
	prev := press(t, m, "shift+tab")
	assert.False(t, prev.expanded)
	assert.Equal(t, PaneRequest, prev.focus)
	assert.Equal(t, ComputeLayout(100, 30, false), prev.layout)

	// with nothing sent it expands too
	empty := press(t, plain(t, sampleFake()), "tab", "tab", "z")
	assert.True(t, empty.expanded)
	assert.Contains(t, view(empty), "No response yet.")
}

// clipboardFake records what was copied and fails with err.
type clipboardFake struct {
	got []string
	err error
}

func (c *clipboardFake) copy(text string) error {
	c.got = append(c.got, text)
	return c.err
}

func sentWith(t *testing.T, res core.Result, clip *clipboardFake) Model {
	t.Helper()
	f := sampleFake()
	f.result = res
	m := start(t, Options{Backend: f, NoColor: true, Clipboard: clip.copy}, 100, 30)
	return press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab")
}

func TestCopyBody(t *testing.T) {
	clip := &clipboardFake{}
	m := sentWith(t, created(), clip)
	m = press(t, m, "y")
	assert.Equal(t, []string{"{\n  \"id\": \"ord_81f2\",\n  \"status\": \"pending\"\n}"}, clip.got, "the formatted JSON")
	assert.Equal(t, " Copied the body", trimRight(footer(m)))
	assert.False(t, m.failed)

	// the raw text, not made safe to draw
	res := created()
	res.REST.Headers = []core.Pair{{Name: "Content-Type", Value: "text/plain"}}
	res.REST.Body = []byte("a\x1b[2Jb\tc")
	clip = &clipboardFake{}
	_ = press(t, sentWith(t, res, clip), "y")
	assert.Equal(t, []string{"a\x1b[2Jb\tc"}, clip.got)
}

// withClipboard is m copying to clip.
func withClipboard(m Model, clip *clipboardFake) Model {
	m.copy = clipboardOf(clip.copy)
	return m
}

// messageLine is how y copies a message of a stream.
func messageLine(msg core.StreamMessage) string {
	return `{"direction":"` + string(msg.Direction) + `","at":"` + msg.At.Format(time.RFC3339Nano) + `","message":` + msg.JSON + `}`
}

func TestCopyFollowsTheTab(t *testing.T) {
	// a REST response: the body, then the headers as the tab shows them
	clip := &clipboardFake{}
	res := created()
	res.REST.Headers = append(res.REST.Headers, core.Pair{Name: "X-\x1bTrace", Value: "a\x07b"})
	m := press(t, sentWith(t, res, clip), "]", "y")
	assert.Equal(t, []string{"Content-Type: application/json\n" + `X-\x1bTrace: a\x07b`}, clip.got)
	assert.Equal(t, " Copied 2 headers", trimRight(footer(m)))
	m = press(t, m, "[", "y")
	assert.Equal(t, " Copied the body", trimRight(footer(m)))

	// a gRPC call: the message, the headers, and no trailers to copy
	f := grpcFake()
	f.result = core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK",
		Messages: []core.StreamMessage{received(1, `{"text":"hi"}`)}, Headers: []core.Pair{{Name: "h", Value: "1"}}}}
	clip = &clipboardFake{}
	m = withClipboard(press(t, openREST(t, f, notifyRef), "ctrl+s", "tab"), clip)
	m = press(t, m, "y")
	assert.Equal(t, []string{`{"text":"hi"}`}, clip.got)
	assert.Equal(t, " Copied the message", trimRight(footer(m)))
	m = press(t, m, "]", "y")
	assert.Equal(t, "h: 1", clip.got[1])
	assert.Equal(t, " Copied 1 header", trimRight(footer(m)))
	m = press(t, m, "]")
	assert.Equal(t, []string{" Message   Headers (1)  [Trailers]", " No trailers."}, responsePane(m))
	assert.NotContains(t, footer(m), "y copy")
	m = press(t, m, "y")
	assert.Len(t, clip.got, 2)
	assert.Equal(t, " Nothing to copy", trimRight(footer(m)))
	assert.False(t, m.failed)
}

func TestCopyFollowsTheTabOfAStream(t *testing.T) {
	// a running stream: the messages kept, one JSON line each
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	clip := &clipboardFake{}
	m = withClipboard(m, clip)
	next, cmd := m.Update(keyMsg("y"))
	assert.Nil(t, cmd)
	assert.Equal(t, " Nothing to copy", trimRight(footer(next.(Model))[:40]))
	s.emit(numbered(1), core.StreamMessage{Direction: core.DirectionSent, At: at(2), JSON: "not json"})
	m, read = pump(t, m, read, 2)
	assert.Contains(t, footer(m), "y copy")
	next, cmd = m.Update(keyMsg("y"))
	shown := settle(t, next.(Model), cmd).m
	assert.Equal(t, []string{messageLine(numbered(1)) + "\n" +
		`{"direction":"sent","at":"2026-11-30T10:00:00.002Z","message":"not json"}`}, clip.got)
	assert.Equal(t, " Copied 2 messages", trimRight(footer(shown)[:40]))

	// once it has ended, its trailers and headers too
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK", Trailers: []core.Pair{{Name: "t", Value: "2"}}}})
	m = settle(t, m, read).m
	m = press(t, m, "[", "y")
	assert.Equal(t, "t: 2", clip.got[1])
	assert.Equal(t, " Copied 1 trailer", trimRight(footer(m)))
	m = press(t, m, "[")
	assert.Equal(t, " No headers.", responsePane(m)[1])
	_ = press(t, m, "[", "y")
	assert.Equal(t, clip.got[0], clip.got[2])

	// a stream in the history: the messages recorded
	f := sampleFake()
	e := grpcEntry("1", "chat.v1.Chat", "Talk", at(0), "OK")
	e.Result.GRPC.Messages = []core.StreamMessage{received(1, `{"a":1}`), received(2, "{\n  \"a\": 2\n}")}
	f.history = []core.HistoryEntry{e}
	clip = &clipboardFake{}
	m = press(t, withClipboard(press(t, viewing(t, f), "tab", "tab"), clip), "y")
	assert.Equal(t, []string{messageLine(received(1, `{"a":1}`)) + "\n" + messageLine(received(2, `{"a":2}`))}, clip.got)
	assert.Equal(t, " Copied 2 messages", trimRight(footer(m)))
}

func TestCopyReportsFailure(t *testing.T) {
	clip := &clipboardFake{err: errors.New("no \x1b clipboard")}
	m := press(t, sentWith(t, created(), clip), "y")
	assert.Equal(t, ` Could not copy: no \x1b clipboard`, trimRight(footer(m)))
	assert.True(t, m.failed)

	// a binary body is not copied
	res := created()
	res.REST.Headers = nil
	res.REST.Body = []byte{0xff}
	clip = &clipboardFake{}
	m = press(t, sentWith(t, res, clip), "y")
	assert.Empty(t, clip.got)
	assert.Equal(t, " the body is not text", trimRight(footer(m)))

	// nor anything when there is no response
	clip = &clipboardFake{}
	m = start(t, Options{Backend: sampleFake(), NoColor: true, Clipboard: clip.copy}, 100, 30)
	next, cmd := press(t, m, "tab", "tab").Update(keyMsg("y"))
	assert.Nil(t, cmd)
	assert.Empty(t, clip.got)
	assert.Equal(t, " Nothing to copy", trimRight(footer(next.(Model))[:40]))

	// with no system clipboard the terminal was still asked: that is all
	// the footer claims
	m = sentWith(t, created(), &clipboardFake{})
	m.copy = defaultClipboard(func(string) tea.Cmd { return nil }, func(string) error { return errors.New("no xclip") })
	m = press(t, m, "y")
	assert.Equal(t, " Sent the body to the terminal (OSC 52); no system clipboard", trimRight(footer(m)))
	assert.False(t, m.failed)
}

func TestDefaultClipboard(t *testing.T) {
	type osc string
	for _, systemErr := range []error{nil, errors.New("no xclip")} {
		var system []string
		cp := defaultClipboard(func(s string) tea.Cmd { return func() tea.Msg { return osc(s) } },
			func(s string) error { system = append(system, s); return systemErr })
		batch, ok := cp("body")().(tea.BatchMsg)
		require.True(t, ok)
		var msgs []tea.Msg
		for _, c := range batch {
			msgs = append(msgs, c())
		}
		assert.Contains(t, msgs, tea.Msg(osc("body")), "sent with OSC 52")
		assert.Contains(t, msgs, tea.Msg(copiedMsg{unsure: systemErr != nil}), "sure only with the system clipboard")
		assert.Equal(t, []string{"body"}, system, "and tried on the system clipboard")
	}

	// with no Clipboard the default is used
	m := New(Options{Backend: sampleFake()})
	assert.NotNil(t, m.copy)
}
