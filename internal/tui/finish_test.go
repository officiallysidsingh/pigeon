package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// finishing is the footer while a stream is finishing.
const finishing = " finishing the stream…"

// cancelled opens a stream in the sidebar, cancels it, and returns the
// read that has not yet seen its end.
func cancelledStream(t *testing.T, f *fakeBackend, s *fakeStream) (Model, tea.Cmd) {
	t.Helper()
	m, read := streamingIn(t, f)
	m = press(t, m, "ctrl+x")
	require.True(t, s.wasCancelled())
	return m, read
}

// ended reads a stream that ended up to its record, which it returns
// unrun.
func ended(t *testing.T, m Model, read tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	m, read = drive(t, m, read) // Done
	m, record := drive(t, m, read)
	require.Equal(t, streamEnded, m.resp.stream.phase)
	return m, record
}

func TestQuitWhileClosingWaitsForTheRecord(t *testing.T) {
	s := newFakeStream()
	m, read := cancelledStream(t, streamFake("Count", s), s)
	for _, key := range []string{"q", "ctrl+c", "q"} {
		res := send(t, m, keyMsg(key))
		require.False(t, res.quit, key)
		m = res.m
		assert.Nil(t, m.dlg, key)
		assert.Equal(t, finishing, trimRight(footer(m)), key)
	}
	m, record := ended(t, m, read)
	assert.Empty(t, s.records)
	res := send(t, m, nil)
	assert.False(t, res.quit, "not before the record")
	m, quit := drive(t, m, record)
	assert.Len(t, s.records, 1)
	assert.True(t, settle(t, m, quit).quit)
	assert.True(t, s.drained())
}

func TestQuitBetweenDoneAndRecord(t *testing.T) {
	s := newFakeStream()
	m, read := streamingIn(t, streamFake("Count", s))
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, record := ended(t, m, read)
	res := send(t, m, keyMsg("q"))
	require.False(t, res.quit)
	m = res.m
	assert.Nil(t, m.dlg, "nothing to ask: the stream has ended")
	assert.Equal(t, finishing, trimRight(footer(m)))
	m, quit := drive(t, m, record)
	assert.Len(t, s.records, 1)
	assert.True(t, settle(t, m, quit).quit)

	// a failed record does not hold the quit back
	s = newFakeStream()
	s.recordErr = errors.New("disk full")
	m, read = streamingIn(t, streamFake("Count", s))
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, record = ended(t, m, read)
	m = press(t, m, "q")
	m, quit = drive(t, m, record)
	assert.Len(t, s.records, 1)
	assert.True(t, settle(t, m, quit).quit)
}

func TestOpeningAnotherWhileFinishing(t *testing.T) {
	for _, closing := range []bool{true, false} {
		s := newFakeStream()
		f := streamFake("Count", s)
		var m Model
		var read tea.Cmd
		if closing {
			m, read = cancelledStream(t, f, s)
		} else {
			m, read = streamingIn(t, f)
			s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
			m, read = ended(t, m, read)
		}
		m = press(t, m, "down", "down", "down", "enter")
		assert.Nil(t, m.dlg)
		assert.Equal(t, notifyRef, m.open.ref, "waits")
		assert.Equal(t, finishing, trimRight(footer(m)))
		m = settle(t, m, read).m
		assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.open.ref)
		assert.Len(t, s.records, 1)
		assert.True(t, s.drained())
	}
}

func TestLeaveAnsweredAfterTheStreamEnded(t *testing.T) {
	s := newFakeStream()
	m, read := streamingIn(t, streamFake("Count", s))
	m = press(t, m, "down", "down", "down", "enter")
	require.IsType(t, leaveDialog{}, m.dlg)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, record := ended(t, m, read)
	m = press(t, m, "y")
	assert.Equal(t, notifyRef, m.open.ref, "waits for the record")
	m = settle(t, m, record).m
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.open.ref)
	assert.Len(t, s.records, 1)
}

func TestRemovedWhileClosing(t *testing.T) {
	// a pending quit still runs
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := cancelledStream(t, f, s)
	m = press(t, m, "q")
	must("", f.Delete(notifyRef))
	next, drop := m.Update(reload(f, "", false, m.gen+1))
	m = next.(Model)
	assert.Nil(t, drop)
	assert.Nil(t, m.open)
	res := settle(t, m, read)
	assert.True(t, res.quit)
	assert.Len(t, s.records, 1)
	assert.True(t, s.drained())

	// a pending change to the removed request is dropped, and says so
	s = newFakeStream()
	f = streamFake("Count", s)
	m, read = cancelledStream(t, f, s)
	m = press(t, m, "r", "x", "enter")
	assert.Nil(t, m.dlg)
	must("", f.Delete(notifyRef))
	m = send(t, m, reload(f, "", false, m.gen+1)).m
	assert.Equal(t, " the request was removed, so what waited for its stream was dropped", trimRight(footer(m)))
	f.calls = nil
	m = settle(t, m, read).m
	assert.Zero(t, count(f.calls, "Rename"))
	assert.Len(t, s.records, 1)
	assert.True(t, s.drained())
}

func TestWaitingQuitClosesAnotherDialog(t *testing.T) {
	s := newFakeStream()
	m, read := cancelledStream(t, streamFake("Count", s), s)
	m = press(t, m, "q", "down", "down", "r")
	require.IsType(t, promptDialog{}, m.dlg, "a rename prompt on another item")
	m, read = drive(t, m, read) // Done
	m, record := drive(t, m, read)
	res := settle(t, m, record)
	assert.True(t, res.quit, "the prompt is closed and the quit goes on")
	assert.Nil(t, res.m.dlg)
	assert.Len(t, s.records, 1)
}

func TestRefusedQuestionIsSaid(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "d")
	m = m.ask(kindDialog{})
	assert.IsType(t, confirmDialog{}, m.dlg)
	assert.Equal(t, " answer the open question first", trimRight(footer(m)))
}
