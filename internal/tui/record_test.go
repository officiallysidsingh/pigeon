package tui

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestStreamRecordedOnceAtEnd(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(numbered(1), numbered(2))
	m, read = pump(t, m, read, 2)
	done := core.Result{Kind: core.KindGRPC, Duration: time.Second, GRPC: &core.GRPCResult{Code: "OK"}}
	s.end(done)
	m, read = pump(t, m, read, 1) // the Done event
	assert.Empty(t, s.records, "not before the channel closes")
	m, record := drive(t, m, read)
	assert.Empty(t, s.records, "in a command")
	shown := responsePane(m)
	assert.Equal(t, " finishing the stream…", trimRight(footer(m)))
	m, _ = drive(t, m, record)
	require.Len(t, s.records, 1)
	assert.Equal(t, done, s.records[0].result)
	assert.Equal(t, []core.StreamMessage{numbered(1), numbered(2)}, s.records[0].messages)
	assert.Equal(t, shown, responsePane(m), "nothing else changes")
	assert.NotContains(t, footer(m), "finishing")
	press(t, m, "ctrl+x", "y")
	assert.Len(t, s.records, 1)
}

func TestStreamRecordFailureShown(t *testing.T) {
	s := newFakeStream()
	s.recordErr = errors.New("history: disk \x1b full")
	m, read := openStream(t, streamFake("Count", s))
	s.Cancel()
	m = settle(t, m, read).m
	require.Len(t, s.records, 1)
	assert.Equal(t, "cancelled", s.records[0].result.Err)
	assert.Equal(t, ` history: disk \x1b full`, trimRight(footer(m)))
	assert.Contains(t, responseTop(m), "ended · 0 messages")
}

func TestLeavingRecordsFirst(t *testing.T) {
	s := newFakeStream()
	m, read := streamingIn(t, streamFake("Count", s))
	m = press(t, m, "q", "y")
	m, read = pump(t, m, read, 1) // Done
	m, record := drive(t, m, read)
	assert.Equal(t, PaneSidebar, m.focus)
	res := send(t, m, nil)
	assert.False(t, res.quit, "not before the stream is recorded")
	m, quit := drive(t, m, record)
	require.Len(t, s.records, 1)
	assert.True(t, settle(t, m, quit).quit)

	// a record for a stream no longer shown changes nothing more
	s = newFakeStream()
	m, read = streamingIn(t, streamFake("Count", s))
	s.Cancel()
	m, read = pump(t, m, read, 1)
	m, record = drive(t, m, read)
	m = press(t, m, "down", "down", "down", "enter")
	next, cmd := m.Update(streamRecordedMsg{gen: m.resp.gen - 1})
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))
	_, _ = drive(t, m, record)
}
