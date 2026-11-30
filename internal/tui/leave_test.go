package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// question is the leave question as the dialog asks it.
const question = "A stream is open. Cancel it? y/n"

// streamingIn opens a stream of Count on f's gRPC request and gives the
// sidebar focus, with the gRPC request selected.
func streamingIn(t *testing.T, f *fakeBackend) (Model, tea.Cmd) {
	t.Helper()
	m, read := openStream(t, f)
	m = press(t, m, "tab")
	require.Equal(t, PaneSidebar, m.focus)
	return m, read
}

func TestLeavingOpenStreamAsksFirst(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := streamingIn(t, f)
	s.emit(numbered(1))
	m, read = pump(t, m, read, 1)

	m = press(t, m, "down", "down", "down", "enter")
	require.IsType(t, leaveDialog{}, m.dlg)
	assert.Contains(t, view(m), question)
	assert.Equal(t, " y cancel  n stay", trimRight(footer(m)))
	assert.Equal(t, notifyRef, m.open.ref)

	stay := press(t, m, "n")
	assert.Nil(t, stay.dlg)
	assert.True(t, stay.streaming())
	assert.Equal(t, notifyRef, stay.open.ref)
	assert.False(t, s.wasCancelled())

	next, cancel := m.Update(keyMsg("y"))
	m, _ = drive(t, next.(Model), cancel)
	assert.True(t, s.wasCancelled())
	assert.Contains(t, responseTop(m), "closing…")
	assert.Equal(t, notifyRef, m.open.ref, "the request stays until the stream has closed")

	// while closing, leaving again is ignored
	again := press(t, m, "up", "enter")
	assert.Nil(t, again.dlg)
	assert.Equal(t, notifyRef, again.open.ref)

	m = settle(t, m, read).m
	assert.True(t, s.drained())
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.open.ref, "then the other request opens")
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)))
}

func TestQuitWithAnOpenStream(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		s := newFakeStream()
		f := streamFake("Count", s)
		m, read := streamingIn(t, f)
		res := send(t, m, keyMsg(key))
		require.False(t, res.quit, key)
		m = res.m
		require.IsType(t, leaveDialog{}, m.dlg, key)
		next, cancel := m.Update(keyMsg("y"))
		m, _ = drive(t, next.(Model), cancel)
		res = settle(t, m, read)
		assert.True(t, res.quit, "%s quits once the stream has closed", key)
		assert.True(t, s.drained(), key)
	}
}

func TestQuitAfterAStreamSavesTheMessage(t *testing.T) {
	s := newFakeStream()
	f := withMessage(streamFake("Chat", s), "{}")
	m, read := openStream(t, f)
	m = press(t, m, "shift+tab", "down", "down", "enter", "end")
	m = typeText(t, m, "x")
	m = press(t, m, "esc")
	require.True(t, m.modified())
	m = press(t, m, "q", "y")
	f.calls = nil
	res := settle(t, m, read)
	assert.True(t, res.quit)
	assert.Equal(t, "SaveRequest go-notify/notify", f.calls[0], "saved after the stream, then quit")
	assert.Equal(t, "{}x", f.reqs[notifyRef].GRPC.Message)
}

func TestSidebarChangesToTheStreamingRequestAsk(t *testing.T) {
	for _, tt := range []struct {
		name string
		keys []string
		then func(t *testing.T, m Model, f *fakeBackend)
	}{
		{"rename", []string{"r", "ctrl+u", "N", "enter"}, func(t *testing.T, m Model, f *fakeBackend) {
			assert.Equal(t, store.Ref("go-notify/n"), m.open.ref)
		}},
		{"delete", []string{"d", "y"}, func(t *testing.T, m Model, f *fakeBackend) {
			assert.Nil(t, m.open)
		}},
		{"delete the collection", []string{"up", "d", "y"}, func(t *testing.T, m Model, f *fakeBackend) {
			assert.Nil(t, m.open)
		}},
		{"move", []string{"m", "down", "enter"}, func(t *testing.T, m Model, f *fakeBackend) {
			assert.Equal(t, store.Ref("orders-api/notify"), m.open.ref)
		}},
	} {
		s := newFakeStream()
		f := streamFake("Count", s)
		m, read := streamingIn(t, f)
		m = press(t, m, tt.keys...)
		require.IsType(t, leaveDialog{}, m.dlg, tt.name)
		next, cancel := m.Update(keyMsg("y"))
		m, _ = drive(t, next.(Model), cancel)
		m = settle(t, m, read).m
		assert.True(t, s.drained(), tt.name)
		tt.then(t, m, f)
	}

	// a change to something else does not ask
	s := newFakeStream()
	m, read := streamingIn(t, streamFake("Count", s))
	m = press(t, m, "down", "down", "down", "c")
	assert.Nil(t, m.dlg)
	assert.True(t, m.streaming())
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamEndingWhileAsked(t *testing.T) {
	s := newFakeStream()
	m, read := streamingIn(t, streamFake("Count", s))
	m = press(t, m, "down", "down", "down", "enter")
	require.IsType(t, leaveDialog{}, m.dlg)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m = settle(t, m, read).m
	assert.False(t, m.streaming())
	m = press(t, m, "y")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.open.ref, "nothing to cancel: it goes on at once")
}

func TestLeaveQuestionInASmallWindow(t *testing.T) {
	s := newFakeStream()
	m, read := streamingIn(t, streamFake("Count", s))
	m = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
	m = press(t, m, "q")
	assert.Contains(t, view(m), question)
	assert.Contains(t, view(m), "y cancel")
	m = press(t, m, "x")
	require.IsType(t, leaveDialog{}, m.dlg, "other keys do nothing")
	assert.False(t, m.dlg.typing())
	m = press(t, m, "n")
	assert.Nil(t, m.dlg)
	m = press(t, m, "q")
	next, cancel := m.Update(keyMsg("y"))
	m, _ = drive(t, next.(Model), cancel)
	assert.True(t, settle(t, m, read).quit)
}

func TestDuplicateDuringAStream(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := streamingIn(t, f)
	f.calls = nil
	m = press(t, m, "c")
	assert.Nil(t, m.dlg, "nothing to ask")
	assert.Equal(t, 1, count(f.calls, "Duplicate go-notify/notify"))
	assert.Zero(t, count(f.calls, "SaveRequest"))
	assert.True(t, m.streaming())
	assert.False(t, s.wasCancelled())
	assert.Equal(t, notifyRef, m.open.ref)
	s.Cancel()
	_ = settle(t, m, read)
}

func TestLeaveQuestionForARemovedRequest(t *testing.T) {
	removed := func(t *testing.T, keys ...string) (result, *fakeStream, *fakeBackend) {
		t.Helper()
		s := newFakeStream()
		f := streamFake("Count", s)
		m, _ := streamingIn(t, f)
		m = press(t, m, keys...)
		require.IsType(t, leaveDialog{}, m.dlg)
		must("", f.Delete(notifyRef))
		f.calls = nil
		res := send(t, m, reload(f, "", false, m.gen+1))
		assert.True(t, s.wasCancelled())
		assert.True(t, s.drained())
		assert.Empty(t, s.records, "an abandoned stream is not recorded")
		return res, s, f
	}

	// a change to the removed request is dropped, and the question closed
	res, _, f := removed(t, "r", "x", "enter")
	assert.False(t, res.quit)
	assert.Nil(t, res.m.dlg)
	assert.Zero(t, count(f.calls, "Rename"))
	assert.Equal(t, " the request was removed, so what waited for its stream was dropped", trimRight(footer(res.m)))

	// quitting goes on without asking
	res, _, _ = removed(t, "q")
	assert.True(t, res.quit)

	// so does opening another request
	res, _, _ = removed(t, "down", "down", "down", "enter")
	assert.Nil(t, res.m.dlg)
	require.NotNil(t, res.m.open)
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), res.m.open.ref)
}
