package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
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
	assert.Equal(t, "│ {", strings.TrimRight(rows[respRow(m, 1)], " │"))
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
	assert.Equal(t, []string{"  Message   Headers (1)  [Trailers]", " No trailers."}, responsePane(m))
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
	assert.Equal(t, " The body is not text, so it cannot be copied", trimRight(footer(m)))
	assert.True(t, m.failed)

	// nor anything when there is no response
	clip = &clipboardFake{}
	m = start(t, Options{Backend: sampleFake(), NoColor: true, Clipboard: clip.copy}, 100, 30)
	next, cmd := press(t, m, "tab", "tab").Update(keyMsg("y"))
	assert.Nil(t, cmd)
	assert.Empty(t, clip.got)
	assert.Equal(t, " Nothing to copy", trimRight(footer(next.(Model))[:40]))
}

// oscFake records what was sent to the terminal's clipboard.
type oscFake struct{ got []string }

func (o *oscFake) send(text string) tea.Cmd {
	return func() tea.Msg {
		o.got = append(o.got, text)
		return nil
	}
}

func TestDefaultClipboard(t *testing.T) {
	small, large := []byte("x"), []byte(strings.Repeat("x", oscLimit+1))
	broken := errors.New("pbcopy: exit status 1")
	for _, tt := range []struct {
		name   string
		body   []byte
		system error
		osc    bool
		want   string
		failed bool
	}{
		{"taken", small, nil, true, " Copied the body", false},
		{"taken, too large for the terminal", large, nil, false, " Copied the body", false},
		{"no system clipboard", small, errNoSystemClipboard, true,
			" Sent the body to the terminal (OSC 52); no system clipboard", false},
		{"the write failed", small, broken, true,
			" Sent the body to the terminal (OSC 52); the system clipboard could not be written", false},
		{"no system clipboard, too large", large, errNoSystemClipboard, false,
			" Too large to send to the terminal's clipboard (100.0 KiB); no system clipboard", true},
		{"the write failed, too large", large, broken, false,
			" Too large to send to the terminal's clipboard (100.0 KiB); the system clipboard could not be written", true},
	} {
		res := created()
		res.REST.Headers = []core.Pair{{Name: "Content-Type", Value: "text/plain"}}
		res.REST.Body = tt.body
		f := sampleFake()
		f.result = res
		m := start(t, Options{Backend: f, NoColor: true}, 120, 30)
		osc, system := &oscFake{}, &clipboardFake{err: tt.system}
		m.copy = defaultClipboard(osc.send, system.copy)
		m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab", "y")
		assert.Equal(t, []string{string(tt.body)}, system.got, "%s: the system clipboard is tried", tt.name)
		assert.Equal(t, tt.osc, len(osc.got) == 1, "%s: sent to the terminal", tt.name)
		assert.Equal(t, tt.want, trimRight(footer(m)), tt.name)
		assert.Equal(t, tt.failed, m.failed, tt.name)
	}

	// the system clipboard there is not is told from one that failed
	assert.Equal(t, errNoSystemClipboard, systemClipboard(func() bool { return true }, nil)("x"))
	var wrote []string
	write := func(s string) error { wrote = append(wrote, s); return nil }
	require.NoError(t, systemClipboard(func() bool { return false }, write)("x"))
	assert.Equal(t, []string{"x"}, wrote)
	assert.Equal(t, clipboard.Unsupported, noSystemClipboard())

	// with no Clipboard the default is used
	m := New(Options{Backend: sampleFake()})
	assert.NotNil(t, m.copy)
}

func TestQuickCopiesKeepTheirLabels(t *testing.T) {
	m := sentWith(t, created(), &clipboardFake{})
	next, body := m.Update(keyMsg("y"))
	next, headers := press(t, next.(Model), "]").Update(keyMsg("y"))
	m = send(t, next.(Model), headers()).m
	assert.Equal(t, " Copied 1 header", trimRight(footer(m)))
	m = send(t, m, body()).m
	assert.Equal(t, " Copied the body", trimRight(footer(m)), "each copy says what it was")
}

func TestPartialCopiesSaySo(t *testing.T) {
	// a body cut at the limit
	res := created()
	res.REST.Truncated, res.REST.Size = true, 11<<20
	clip := &clipboardFake{}
	m := press(t, sentWith(t, res, clip), "y")
	assert.Equal(t, " Copied the first 10 MiB of the body", trimRight(footer(m)))

	// a stream that no longer holds its first messages, in UTC whatever
	// zone the times are in
	s := newFakeStream()
	m, _ = openStream(t, streamFake("Count", s))
	clip = &clipboardFake{}
	m = withClipboard(m, clip)
	st := m.resp.stream
	local := time.FixedZone("IST", 5*3600+1800)
	for i := range engine.MaxStreamMessages + 345 {
		st.win.Add(core.StreamMessage{Direction: core.DirectionReceived, At: at(i).In(local), JSON: "{}"})
	}
	m.resp.stream = st
	next, cmd := m.Update(keyMsg("y"))
	m = settle(t, next.(Model), cmd).m
	assert.Equal(t, fmt.Sprintf(" Copied the last %d of %d messages", engine.MaxStreamMessages, engine.MaxStreamMessages+345),
		trimRight(footer(m)[:60]))
	require.Len(t, clip.got, 1)
	first, _, _ := strings.Cut(clip.got[0], "\n")
	assert.Equal(t, `{"direction":"received","at":"2026-11-30T10:00:00.345Z","message":{}}`, first)
}

// TestHintCheckBuildsNoCopy checks that asking whether y has something to
// copy, which every frame does for the footer, builds nothing however
// many messages are held, and that the hint and the key agree in every
// state of every tab.
func TestHintCheckBuildsNoCopy(t *testing.T) {
	s := newFakeStream()
	full, _ := openStream(t, streamFake("Count", s))
	st := full.resp.stream
	for i := range 5000 {
		st.win.Add(numbered(i))
	}
	full.resp.stream = st
	allocs := testing.AllocsPerRun(5, func() { _ = canCopy(full) })
	assert.Less(t, allocs, 10.0, "the hint check copies or encodes the messages")
	allocs = testing.AllocsPerRun(5, func() { _ = full.hints() })
	assert.Less(t, allocs, 500.0, "drawing the hints copies or encodes the messages")

	empty := sampleFake()
	empty.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204}}
	binary := sampleFake()
	binary.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Body: []byte{0xff}, Size: 1}}
	unary := grpcFake()
	unary.result = core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK",
		Messages: []core.StreamMessage{received(1, `{"text":"hi"}`)}, Headers: []core.Pair{{Name: "h", Value: "1"}}}}
	sentUnary := press(t, openREST(t, unary, notifyRef), "ctrl+s", "tab")
	idle, _ := openStream(t, streamFake("Count", newFakeStream()))
	hist := sampleFake()
	e := grpcEntry("1", "chat.v1.Chat", "Talk", at(0), "OK")
	e.Result.GRPC.Messages = []core.StreamMessage{received(1, `{"a":1}`), received(2, `{"a":2}`)}
	hist.history = []core.HistoryEntry{e}
	recorded := press(t, viewing(t, hist), "tab", "tab")
	for name, tt := range map[string]struct {
		m    Model
		want bool
	}{
		"no response":           {press(t, plain(t, sampleFake()), "tab", "tab"), false},
		"a body":                {sentWith(t, created(), &clipboardFake{}), true},
		"its headers":           {press(t, sentWith(t, created(), &clipboardFake{}), "]"), true},
		"an empty body":         {sendPlain(t, empty), false},
		"no headers":            {press(t, sendPlain(t, empty), "]"), false},
		"a binary body":         {sendPlain(t, binary), false},
		"a message":             {sentUnary, true},
		"its headers, gRPC":     {press(t, sentUnary, "]"), true},
		"no trailers":           {press(t, sentUnary, "["), false},
		"a stream, nothing yet": {idle, false},
		"a stream of messages":  {full, true},
		"a recorded stream":     {recorded, true},
		"its trailers, none":    {press(t, recorded, "["), false},
	} {
		assert.Equal(t, tt.want, canCopy(tt.m), name)
		next, cmd := tt.m.Update(keyMsg("y"))
		assert.Equal(t, tt.want, cmd != nil, "%s: the key and its hint agree", name)
		assert.Equal(t, !tt.want, next.(Model).message != "", "%s: a key that cannot act says why", name)
	}
}
