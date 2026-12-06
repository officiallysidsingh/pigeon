package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// numbered is the n-th message of Count.
func numbered(n int) core.StreamMessage { return received(n, fmt.Sprintf(`{"number":%d}`, n)) }

// entry is how the n-th message of Count reads in the stream view.
func entry(n int) []string {
	return []string{fmt.Sprintf("#%d  10:00:00.%03d  ↓", n, n), "  {", fmt.Sprintf(`    "number": %d`, n), "  }"}
}

func TestServerStreamAppendsAndFollows(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	f.cfg.Environment = "local"
	withEnvs(f, "local")
	m, read := openStream(t, f)
	assert.Equal(t, 1, count(f.calls, "MethodOf go-notify/notify local"))
	assert.Equal(t, 1, count(f.calls, "OpenStream go-notify/notify local"))
	assert.Zero(t, count(f.calls, "Send"))
	assert.Contains(t, responseTop(m), " streaming · 0 messages ┐")
	assert.Equal(t, []string{" [Messages]", " No messages yet. ctrl+x cancels"}, responsePane(m))

	s.emit(numbered(1))
	m, read = pump(t, m, read, 1)
	assert.Contains(t, responseTop(m), " streaming · 1 messages ┐")
	assert.Equal(t, append([]string{" [Messages]"}, inPane(entry(1))...), responsePane(m))

	s.emit(numbered(2))
	m, read = pump(t, m, read, 1)
	assert.Equal(t, append(append([]string{" [Messages]"}, inPane(entry(1))...), append([]string{""}, inPane(entry(2))...)...),
		responsePane(m))

	// the view follows the newest message
	for i := 3; i <= 20; i++ {
		s.emit(numbered(i))
	}
	m, read = pump(t, m, read, 18)
	rows := responsePane(m)
	assert.Equal(t, inPane(entry(20)), rows[len(rows)-4:])
	assert.Contains(t, responseTop(m), " streaming · 20 messages ┐")
	assert.Equal(t, " [Messages]", rows[0], "only the messages while streaming")
	assert.Equal(t, view(m), view(press(t, m, "]")))

	s.end(core.Result{Kind: core.KindGRPC, Duration: 1500 * time.Millisecond, GRPC: &core.GRPCResult{Code: "OK",
		Headers: []core.Pair{{Name: "h", Value: "1"}}, Trailers: []core.Pair{{Name: "t", Value: "2"}}}})
	m = settle(t, m, read).m
	assert.False(t, m.streaming())
	assert.True(t, s.drained())
	assert.Contains(t, responseTop(m), " OK · 20 messages · 1.5s ┐")
	assert.Equal(t, " [Messages]  Headers (1)   Trailers (1)", responsePane(m)[0])
	assert.Equal(t, []string{"  Messages  [Headers (1)]  Trailers (1)", " h: 1"}, responsePane(press(t, m, "]")))
	assert.Equal(t, []string{"  Messages   Headers (1)  [Trailers (1)]", " t: 2"}, responsePane(press(t, m, "[")))
	assert.Equal(t, inPane(entry(20)), responsePane(m)[len(responsePane(m))-4:], "the messages stay")

	assert.False(t, onRespTabs(press(t, m, "up")), "up scrolls the messages before it reaches the tabs")
	top := press(t, m, "g", "up")
	assert.True(t, onRespTabs(top), "from their top it goes to the tabs")
	assert.Equal(t, 1, press(t, top, "right").resp.tab)
}

// inPane is lines as the response pane shows them, after its gutter.
func inPane(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimRight(" "+l, " ")
	}
	return out
}

func TestScrollUpStopsFollowing(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	for i := 1; i <= 10; i++ {
		s.emit(numbered(i))
	}
	m, read = pump(t, m, read, 10)
	m = press(t, m, "up")
	shown := responsePane(m)
	assert.NotEqual(t, inPane(entry(10)), shown[len(shown)-4:], "scrolled up")
	s.emit(numbered(11))
	m, read = pump(t, m, read, 1)
	assert.Equal(t, shown, responsePane(m), "a new message does not move the view")

	rows := responsePane(press(t, m, "end"))
	assert.Equal(t, inPane(entry(11)), rows[len(rows)-4:], "end goes to the newest")
	m = press(t, m, "G")
	rows = responsePane(m)
	assert.Equal(t, inPane(entry(11)), rows[len(rows)-4:], "so does G")
	s.emit(numbered(12))
	m, read = pump(t, m, read, 1)
	rows = responsePane(m)
	assert.Equal(t, inPane(entry(12)), rows[len(rows)-4:], "and follows again")

	top := press(t, m, "g")
	assert.Equal(t, inPane(entry(1)), responsePane(top)[1:5])
	assert.Equal(t, responsePane(top), responsePane(press(t, top, "up")), "the top stays")
	assert.Equal(t, inPane(entry(1))[1:], responsePane(press(t, top, "down"))[1:4])
	assert.Equal(t, responsePane(top), responsePane(press(t, top, "pgdown", "pgup")))
	m = top
	for range 9 {
		m = press(t, m, "pgdown")
	}
	rows = responsePane(m)
	assert.Equal(t, inPane(entry(12)), rows[len(rows)-4:])
	s.emit(numbered(13))
	m, read = pump(t, m, read, 1)
	rows = responsePane(m)
	assert.Equal(t, inPane(entry(13)), rows[len(rows)-4:], "down to the end follows again")
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamScrollsSideways(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(received(1, `{"text":"`+strings.Repeat("x", 200)+`"}`))
	m, read = pump(t, m, read, 1)
	m = press(t, m, "w", "right")
	assert.True(t, strings.HasPrefix(responsePane(m)[3], ` …": "xxx`), responsePane(m)[3])
	m = press(t, m, "left")
	assert.True(t, strings.HasPrefix(responsePane(m)[3], `     "text": "xxx`), responsePane(m)[3])
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamViewShowsDroppedCount(t *testing.T) {
	s := newFakeStream()
	m, _ := openStream(t, streamFake("Count", s))
	for i := 1; i <= engine.MaxStreamMessages+3; i++ {
		msg := numbered(i)
		next, _ := m.Update(streamEventMsg{gen: m.resp.gen, ev: rpc.Event{Message: &msg}, ok: true})
		m = next.(Model)
	}
	assert.Equal(t, engine.MaxStreamMessages, len(m.resp.stream.win.Messages()))
	m = press(t, m, "g")
	rows := responsePane(m)
	assert.Equal(t, " 3 earlier messages dropped", rows[1])
	assert.Equal(t, "", rows[2])
	assert.Equal(t, " #4  10:00:00.004  ↓", rows[3], "numbering goes on from the true count")
	m = press(t, m, "G")
	rows = responsePane(m)
	assert.Equal(t, fmt.Sprintf(" #%d  10:00:10.003  ↓", engine.MaxStreamMessages+3), rows[len(rows)-4])
	assert.Contains(t, responseTop(m), fmt.Sprintf("streaming · %d messages", engine.MaxStreamMessages+3))
	assert.Len(t, m.resp.stream.view.counts, engine.MaxStreamMessages, "the dropped messages' lines are dropped too")
}

func TestStreamMessagesAreSanitized(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(received(1, `{"text":"a\u001b[2Jb"}`), received(2, "not\x1b[31m json\x07"))
	m, _ = pump(t, m, read, 2)
	v := view(m)
	assert.NotContains(t, v, "\x1b")
	assert.Contains(t, v, `"text": "a\u001b[2Jb"`)
	assert.Contains(t, v, `not\x1b[31m json\x07`)
}

func TestStreamColours(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Chat", s)
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, notifyRef), "enter")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd)
	m, read := drive(t, m, cmd)
	s.emit(core.StreamMessage{Direction: core.DirectionSent, At: at(1), JSON: `{"text":"a"}`}, received(2, `{"text":"a"}`))
	m, read = pump(t, m, read, 2)
	v := view(m)
	assert.Contains(t, v, rgb(Mocha.Sapphire)+"m#1")
	assert.Contains(t, v, rgb(Mocha.Sapphire)+"m↑")
	assert.Contains(t, v, rgb(Mocha.Green)+"m#2")
	assert.Contains(t, v, rgb(Mocha.Green)+"m↓")
	assert.Contains(t, v, rgb(Mocha.Overlay2)+"m10:00:00.001")
	assert.Contains(t, v, rgb(Mocha.Green)+`m"a"`, "the JSON is coloured")
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamTimesAreLocal(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	m.zone = time.FixedZone("IST", 5*3600+1800)
	s.emit(numbered(7))
	m, read = pump(t, m, read, 1)
	assert.Equal(t, " #1  15:30:00.007  ↓", responsePane(m)[1])
	assert.Equal(t, time.Local, New(Options{Backend: newFake()}).zone)
	s.Cancel()
	_ = settle(t, m, read)
}

func TestLargeStreamMessageIsCut(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	big := `{"text":"` + strings.Repeat("é", maxDisplayMessage) + `"}`
	s.emit(received(1, big))
	m, read = pump(t, m, read, 1)
	m = press(t, m, "G")
	rows := responsePane(m)
	assert.Equal(t, "   … message truncated for display (128.0 KiB)", rows[len(rows)-1])
	assert.LessOrEqual(t, len(m.resp.stream.view.lines[2]), maxDisplayMessage+2)
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamEndedWithAnErrorStatus(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(numbered(1))
	s.end(core.Result{Kind: core.KindGRPC, Duration: 40 * time.Millisecond, GRPC: grpcNotFound().GRPC})
	m = press(t, settle(t, m, read).m, "g")
	assert.Contains(t, responseTop(m), " NOT_FOUND · 1 messages · 40ms ┐")
	rows := responsePane(m)
	assert.Equal(t, inPane(entry(1)), rows[1:5])
	assert.Equal(t, []string{"", ` order \x1b[2J1 missing`, "", " {"}, rows[5:9])
}

func TestStreamEndedLocally(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.end(core.Result{Kind: core.KindGRPC, Err: "connect to localhost:50051: \x1b[31mrefused"})
	m = settle(t, m, read).m
	assert.Contains(t, responseTop(m), " ended · 0 messages ┐")
	assert.Equal(t, []string{" [Messages]", " Failed:", ` connect to localhost:50051: \x1b[31mrefused`}, responsePane(m))
	assert.Equal(t, view(m), view(press(t, m, "]")), "no other tabs")
	assert.Equal(t, " Nothing to copy", trimRight(footer(press(t, m, "y"))))

	s = newFakeStream()
	m, read = openStream(t, streamFake("Count", s))
	s.closeWithoutDone()
	m = settle(t, m, read).m
	assert.Equal(t, []string{" [Messages]", " Failed:", " the stream ended without a status"}, responsePane(m))
}

func TestCancelStream(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(numbered(1))
	m, read = pump(t, m, read, 1)
	next, cancel := m.Update(keyMsg("ctrl+x"))
	m = next.(Model)
	assert.Contains(t, responseTop(m), " closing… ┐")
	m, _ = drive(t, m, cancel)
	assert.True(t, s.wasCancelled())
	next, none := m.Update(keyMsg("ctrl+x"))
	assert.Nil(t, none, "once is enough")
	m = settle(t, next.(Model), read).m
	assert.True(t, s.drained())
	assert.Contains(t, responseTop(m), " cancelled · 1 messages ┐")
	assert.Equal(t, []string{"", " Cancelled after 0ms."}, responsePane(m)[5:])

	// a new send starts afresh
	s2 := newFakeStream()
	m.backend.(*fakeBackend).stream = s2
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd)
	m, read = drive(t, m, cmd)
	assert.Contains(t, responseTop(m), " streaming · 0 messages ┐")
	s2.Cancel()
	_ = settle(t, m, read)
}

func TestCancelWhileOpening(t *testing.T) {
	f := streamFake("Count", nil)
	f.openHook = func(ctx context.Context) (Stream, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd)
	assert.Contains(t, responseTop(m), " opening… ┐")
	assert.Equal(t, []string{"Opening… 0ms"}, trimAll(responsePane(m)))
	m = press(t, m, "ctrl+x")
	m = settle(t, m, cmd).m
	assert.Equal(t, []string{"Cancelled after 0ms."}, trimAll(responsePane(m)))
}

func TestOpenStreamFails(t *testing.T) {
	f := streamFake("Chat", nil)
	f.openErr = errors.New("missing variable \x1b[2Jtoken")
	m := press(t, openREST(t, f, notifyRef), "ctrl+s")
	assert.Equal(t, []string{"Not sent:", `missing variable \x1b[2Jtoken`}, trimAll(responsePane(m)))
}

func TestStreamOpenedTooLateIsDropped(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd)
	m = press(t, m, "shift+tab", "down", "down", "down", "enter")
	m, drain := drive(t, m, cmd)
	assert.False(t, m.streaming())
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)))
	_, _ = drive(t, m, drain)
	assert.True(t, s.wasCancelled())
	assert.True(t, s.drained())
}

func TestStreamOfADeletedRequestIsDrained(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := openStream(t, f)
	s.emit(numbered(1))
	m, read = pump(t, m, read, 1)
	must("", f.Delete(notifyRef))
	next, drain := m.Update(reload(f, "", false, m.gen+1))
	m = next.(Model)
	assert.Nil(t, m.open)
	assert.False(t, m.streaming())
	m, _ = drive(t, m, drain)
	assert.True(t, s.wasCancelled())
	assert.True(t, s.drained())
	m, _ = drive(t, m, read)
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)), "the old read is dropped")
	assert.Empty(t, s.records, "nothing is recorded")
}

func TestKeysWhileStreaming(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(numbered(1))
	m, read = pump(t, m, read, 1)
	// response keys on another tab, and keys that do nothing here
	for _, k := range []string{"z", "y"} {
		next, _ := m.Update(keyMsg(k))
		assert.NotPanics(t, func() { view(next.(Model)) }, k)
	}
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamEndedWithNoMessages(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Collect", s))
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}})
	m = settle(t, m, read).m
	assert.Equal(t, []string{" [Messages]  Headers   Trailers", " No messages."}, responsePane(m))
}

func TestFailedOpenTooLateIsDropped(t *testing.T) {
	f := streamFake("Count", nil)
	f.openErr = errors.New("late")
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd)
	m = press(t, m, "shift+tab", "down", "down", "down", "enter")
	m, drain := drive(t, m, cmd)
	assert.Nil(t, drain)
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)))
}

func TestStreamFailureIsWrappedToThePaneAsItIsNow(t *testing.T) {
	const said = "Timed out: No complete response after 30s. The timeout is in the Settings tab."
	// the label has a line of its own, so the words follow it
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(numbered(1))
	m, read = pump(t, m, read, 1)
	s.end(core.Result{Kind: core.KindGRPC, Reason: core.ReasonTimeout, Err: "timed out"})
	m = settle(t, m, read).m
	whole := func(m Model) string {
		return strings.Join(strings.Fields(strings.Join(responsePane(m), " ")), " ")
	}
	assert.Contains(t, strings.Join(responsePane(m), "\n"), " No complete response after 30s. The timeout is in the Settings tab.")
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 30}).m
	assert.Contains(t, whole(m), said, "the whole sentence, on wrapped lines")
	for _, row := range responsePane(m) {
		assert.LessOrEqual(t, displayWidth(row), m.layout.Response.W-2)
	}
}
