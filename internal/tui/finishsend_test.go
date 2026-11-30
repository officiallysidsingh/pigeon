package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestSendRefusedWhileFinishing(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := streamingIn(t, f)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, record := ended(t, m, read)
	m = press(t, m, "q") // waits for the record
	f.calls = nil
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	assert.Nil(t, cmd)
	assert.Empty(t, f.calls, "nothing is saved or sent")
	assert.Equal(t, finishing, trimRight(footer(m)))
	assert.True(t, m.resp.stream.recording)

	m, quit := drive(t, m, record)
	assert.Len(t, s.records, 1)
	assert.True(t, settle(t, m, quit).quit, "the waiting quit still runs")
}

func TestSendWorksAgainAfterTheRecord(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := streamingIn(t, f)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, record := ended(t, m, read)
	m, _ = drive(t, m, record)
	f.stream = newFakeStream()
	next, cmd := m.Update(keyMsg("ctrl+s"))
	require.NotNil(t, cmd)
	_, _ = drive(t, next.(Model), cmd)
	assert.Equal(t, 1, count(f.calls, "OpenStream"), "ctrl+s works again")
	assert.Len(t, s.records, 1)
}

func TestSaveContinuationWhileFinishing(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := streamingIn(t, f)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, record := ended(t, m, read)
	m = press(t, m, "q")
	f.calls = nil
	// a save that started before the stream ended, sending once it is done
	saved := savedMsg{ref: notifyRef, req: f.reqs[notifyRef], tree: reload(f, "", false, m.gen+1),
		then: Model.startCall}
	m = send(t, m, saved).m
	saved.then = Model.startSend
	m = send(t, m, saved).m
	assert.Zero(t, count(f.calls, "MethodOf"))
	assert.Zero(t, count(f.calls, "Send "))
	assert.True(t, m.resp.stream.recording, "the recording and what waits are kept")
	m, quit := drive(t, m, record)
	assert.Len(t, s.records, 1)
	assert.True(t, settle(t, m, quit).quit)
}
