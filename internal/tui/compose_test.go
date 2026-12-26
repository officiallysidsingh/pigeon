package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// chatStream opens a stream of Chat whose message is text, with the
// request pane focused.
func chatStream(t *testing.T, text string) (Model, *fakeStream, *fakeBackend) {
	t.Helper()
	s := newFakeStream()
	f := withMessage(streamFake("Chat", s), text)
	m, _ := openStream(t, f)
	return press(t, m, "shift+tab"), s, f
}

func TestBidiSendAndCloseSend(t *testing.T) {
	m, s, f := chatStream(t, `{"text":"a"}`)
	read := readEvent(s, m.resp.gen)
	f.calls = nil
	next, send := m.Update(keyMsg("ctrl+s"))
	m, _ = drive(t, next.(Model), send)
	assert.Equal(t, []string{`{"text":"a"}`}, s.sent)
	assert.Empty(t, f.calls, "nothing is saved or sent another way")
	m, read = pump(t, m, read, 1)
	assert.Equal(t, " #1  10:00:00.001  ↑", responsePane(m)[1])
	assert.Equal(t, `{"text":"a"}`, work(m).GRPC.Message, "the message stays to be edited")

	// edited and sent again, while editing
	m = press(t, m, "down", "down", "enter", "end")
	m = typeText(t, m, " ")
	next, send = m.Update(keyMsg("ctrl+s"))
	m, _ = drive(t, next.(Model), send)
	assert.True(t, m.editing(), "still editing")
	assert.Equal(t, []string{`{"text":"a"}`, `{"text":"a"} `}, s.sent)
	m, read = pump(t, m, read, 1)
	assert.Contains(t, responseTop(m), "streaming · 2 messages")

	next, closing := m.Update(keyMsg("ctrl+d"))
	m, _ = drive(t, next.(Model), closing)
	assert.True(t, s.closedSend)
	assert.Equal(t, " Sending side closed", trimRight(footer(m)))

	next, send = m.Update(keyMsg("ctrl+s"))
	assert.Nil(t, send, "nothing is sent once the sending side is closed")
	m = next.(Model)
	assert.Equal(t, " Sending side closed", trimRight(footer(m)))
	assert.True(t, m.streaming())

	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m = press(t, settle(t, m, read).m, "esc")
	assert.False(t, m.streaming())
	next, none := m.Update(keyMsg("ctrl+d"))
	assert.Nil(t, none, "no stream, nothing to close")
	assert.Equal(t, view(m), view(next.(Model)))
}

func TestServerStreamTakesOneMessage(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	for _, k := range []string{"ctrl+s", "ctrl+d"} {
		next, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Equal(t, " This method takes a single request message", trimRight(footer(next.(Model))), k)
	}
	assert.Empty(t, s.ops)
	s.Cancel()
	_ = settle(t, m, read)
}

func TestInvalidStreamMessageKeepsStreamOpen(t *testing.T) {
	m, s, _ := chatStream(t, `{"text":`)
	s.sendErr = &rpc.MessageError{Line: 1, Column: 9, Detail: "unexpected end of \x1b[2Jinput"}
	next, send := m.Update(keyMsg("ctrl+s"))
	m, _ = drive(t, next.(Model), send)
	assert.Equal(t, ` The message is not valid JSON for this method (line 1, column 9).`, trimRight(footer(m)),
		"where, and not the parser's words, which quote the text")
	assert.True(t, m.streaming())

	s.sendErr = errors.New("connection reset")
	next, send = m.Update(keyMsg("ctrl+s"))
	m, _ = drive(t, next.(Model), send)
	assert.Equal(t, " connection reset", trimRight(footer(m)))
	s.Cancel()
	_ = settle(t, m, readEvent(s, m.resp.gen))
}

func TestCloseSendFailure(t *testing.T) {
	m, s, _ := chatStream(t, "{}")
	s.closeErr = errors.New("cannot \x07close")
	next, closing := m.Update(keyMsg("ctrl+d"))
	m, _ = drive(t, next.(Model), closing)
	assert.Equal(t, ` cannot \x07close`, trimRight(footer(m)))

	// while closing, sending and closing do nothing
	next, cancel := m.Update(keyMsg("ctrl+x"))
	m, _ = drive(t, next.(Model), cancel)
	for _, k := range []string{"ctrl+s", "ctrl+d"} {
		_, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
	}
	_ = settle(t, m, readEvent(s, m.resp.gen))
}

func TestFieldsReadOnlyWhileStreaming(t *testing.T) {
	m, s, f := chatStream(t, "{}")
	const note = " Cancel the stream (ctrl+x) to edit the request"
	for _, keys := range [][]string{{"enter"}, {"ctrl+p"}, {"right", "enter"}, {"]", "down", "down", "a"},
		{"[", "[", "down", "down", "space"}, {"[", "[", "down", "down", "down", "down", "enter"}} {
		next := press(t, m, keys...)
		assert.Equal(t, note, trimRight(footer(next)), "%v", keys)
		assert.False(t, next.modified(), "%v", keys)
		assert.False(t, next.editing(), "%v", keys)
		assert.Nil(t, next.dlg, "%v", keys)
	}
	moved := press(t, m, "]", "down", "down")
	assert.Equal(t, rowStops, moved.open.ed.focus, "moving about still works")

	// the message can be edited without saving; a template waits for the end
	m = press(t, m, "down", "down", "enter", "end")
	m = typeText(t, m, "x")
	m = press(t, m, "esc")
	assert.Equal(t, "{}x", work(m).GRPC.Message)
	f.calls = nil
	m = press(t, m, "ctrl+g")
	assert.Empty(t, f.calls, "nothing is saved or looked up while streaming")
	assert.Equal(t, " ctrl+g works once the stream has ended", trimRight(footer(m)))
	assert.True(t, m.modified())

	// once the stream has ended the edits are saved as usual
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m = settle(t, m, readEvent(s, m.resp.gen)).m
	require.False(t, m.streaming())
	f.calls = nil
	m = press(t, m, "shift+tab", "down", "down", "down", "enter")
	assert.Equal(t, "SaveRequest go-notify/notify", f.calls[0])
	assert.Equal(t, "{}x", f.reqs[notifyRef].GRPC.Message)
}

// TestFieldEditEndsWhenAStreamOpens: while a stream is open only the
// message can be edited. A field or a cell that was being edited when the
// request was sent is left, its text kept, so that neither typing nor tab
// changes the request while the stream is open.
func TestFieldEditEndsWhenAStreamOpens(t *testing.T) {
	f := withMessage(streamFake("Chat", newFakeStream()), "{}")
	r := f.reqs[notifyRef]
	r.GRPC.Metadata = []core.Pair{{Name: "x-a", Value: "1", Enabled: true}, {Name: "x-b", Value: "2", Enabled: true}}
	f.reqs[notifyRef] = r
	m := press(t, openREST(t, f, notifyRef), "]", "down", "down", "enter")
	m = typeText(t, m, "!")
	require.Equal(t, stop{kind: stopRow, what: wMetadata, i: 0}, m.open.ed.edit.at)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd) // saved
	m, cmd = drive(t, m, cmd)            // the method's kind
	require.True(t, m.editing(), "still edited while it is sent")
	m, _ = drive(t, m, cmd) // the stream opens
	require.True(t, m.streaming())
	assert.False(t, m.editing())
	want := []core.Pair{{Name: "x-a!", Value: "1", Enabled: true}, {Name: "x-b", Value: "2", Enabled: true}}
	assert.Equal(t, want, work(m).GRPC.Metadata, "what was typed is kept, and was sent")
	assert.False(t, m.modified())
	assert.Equal(t, stop{kind: stopRow, what: wMetadata, i: 0}, m.open.ed.at(), "the focus stays")

	// typing changes nothing, enter says why, and tab is the panes' again
	typed := typeText(t, m, "zz")
	assert.Equal(t, want, work(typed).GRPC.Metadata)
	refused := press(t, m, "enter")
	assert.False(t, refused.editing())
	assert.Equal(t, readOnlyText, refused.message)
	for _, k := range []string{"tab", "shift+tab"} {
		moved := press(t, m, k)
		assert.NotEqual(t, PaneRequest, moved.focus, k)
		assert.Equal(t, want, work(moved).GRPC.Metadata, k)
		assert.False(t, moved.editing(), k)
	}

	// the message being edited when the stream opens stays so
	g := withMessage(streamFake("Chat", newFakeStream()), "{}")
	a := press(t, openREST(t, g, notifyRef), "down", "down", "enter")
	require.True(t, a.open.ed.edit.multi)
	next, cmd = a.Update(keyMsg("ctrl+s"))
	a, cmd = drive(t, next.(Model), cmd)
	a, _ = drive(t, a, cmd)
	require.True(t, a.streaming())
	assert.True(t, a.editing())
	assert.True(t, a.open.ed.edit.multi)
}
