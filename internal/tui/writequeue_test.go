package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// keys gives each key to m without running what it asks for, and returns
// the commands, in order, that are not nil.
func keys(t *testing.T, m Model, ks ...string) (Model, []tea.Cmd) {
	t.Helper()
	var cmds []tea.Cmd
	for _, k := range ks {
		next, cmd := m.Update(keyMsg(k))
		m = next.(Model)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return m, cmds
}

func TestStreamWritesInOrder(t *testing.T) {
	m, s, _ := chatStream(t, `{"text":"a"}`)
	read := readEvent(s, m.resp.gen)
	m, cmds := keys(t, m, "ctrl+s", "ctrl+s", "ctrl+d")
	require.Len(t, cmds, 1, "one write at a time")
	m, next := drive(t, m, cmds[0])
	m, next = drive(t, m, next)
	m, next = drive(t, m, next)
	assert.Nil(t, next)
	assert.Equal(t, []string{`send {"text":"a"}`, `send {"text":"a"}`, "close"}, s.ops)
	assert.Equal(t, " Sending side closed", trimRight(footer(m)))

	// once closing is asked for, sending is refused
	m, cmds = keys(t, m, "ctrl+s")
	assert.Empty(t, cmds)
	assert.Equal(t, " Sending side closed", trimRight(footer(m)))
	assert.Len(t, s.ops, 3)
	s.Cancel()
	_ = settle(t, m, read)
}

func TestInvalidMessageInTheQueue(t *testing.T) {
	m, s, _ := chatStream(t, `{}`)
	s.sendErrs = []error{&rpc.MessageError{Detail: "bad"}}
	m, cmds := keys(t, m, "ctrl+s", "ctrl+s", "ctrl+d")
	m, next := drive(t, m, cmds[0])
	assert.Equal(t, " The message is not valid JSON for this method.", trimRight(footer(m)), "no position known")
	m, next = drive(t, m, next)
	m, _ = drive(t, m, next)
	assert.Equal(t, []string{"send {}", "send {}", "close"}, s.ops, "the queue goes on")
	s.Cancel()
	_ = settle(t, m, readEvent(s, m.resp.gen))
}

func TestCancelClearsTheQueue(t *testing.T) {
	m, s, _ := chatStream(t, `{}`)
	m, cmds := keys(t, m, "ctrl+s", "ctrl+s", "ctrl+d", "ctrl+x")
	require.Len(t, cmds, 2, "the first write and the cancel")
	m, _ = drive(t, m, cmds[1])
	assert.True(t, s.wasCancelled())
	m, next := drive(t, m, cmds[0])
	assert.Nil(t, next, "nothing more is written")
	assert.Equal(t, []string{"send {}"}, s.ops)
	m = settle(t, m, readEvent(s, m.resp.gen)).m
	assert.True(t, s.drained())
	assert.False(t, m.streaming())
}

func TestLateWriteResultIsDropped(t *testing.T) {
	m, s, _ := chatStream(t, `{}`)
	m, cmds := keys(t, m, "ctrl+s")
	s.Cancel()
	m = settle(t, m, readEvent(s, m.resp.gen)).m
	m = press(t, m, "esc")
	next, cmd := m.Update(writtenMsg{gen: m.resp.gen - 1})
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))
	_ = cmds
}

func TestStreamEndingDropsQueuedWrites(t *testing.T) {
	m, s, _ := chatStream(t, `{}`)
	read := readEvent(s, m.resp.gen)
	m, cmds := keys(t, m, "ctrl+s", "ctrl+s")
	require.Len(t, cmds, 1)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m, read = drive(t, m, read) // Done
	m, record := drive(t, m, read)
	require.Equal(t, streamEnded, m.resp.stream.phase)
	assert.Empty(t, m.resp.stream.writes, "the queue is dropped")
	m, next := drive(t, m, cmds[0]) // the send that was running
	assert.Nil(t, next, "nothing more is written")
	assert.Equal(t, []string{"send {}"}, s.ops)
	assert.NotContains(t, footer(m), "the stream has ended", "quietly")
	_, _ = drive(t, m, record)
}
