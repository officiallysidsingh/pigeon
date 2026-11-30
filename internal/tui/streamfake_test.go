package tui

import (
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// fakeStream is a stream whose events the test emits. Cancel ends it as a
// real stream does, with a Done event saying it was cancelled. Send emits
// the sent event of what it was given.
type fakeStream struct {
	ch chan rpc.Event

	mu         sync.Mutex
	ended      bool
	cancelled  bool
	closedSend bool
	sent       []string
	ops        []string // every Send and CloseSend, in order
	sendErrs   []error  // what each Send returns, in turn, before sendErr
	sendErr    error
	closeErr   error
	recordErr  error
	records    []recording
}

// recording is one call of Record.
type recording struct {
	result   core.Result
	messages []core.StreamMessage
}

func newFakeStream() *fakeStream { return &fakeStream{ch: make(chan rpc.Event, 256)} }

func (s *fakeStream) Events() <-chan rpc.Event { return s.ch }

// emit sends message events.
func (s *fakeStream) emit(msgs ...core.StreamMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range msgs {
		s.ch <- rpc.Event{Message: &msgs[i]}
	}
}

// end sends the Done event with res and closes the channel.
func (s *fakeStream) end(res core.Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finish(&res)
}

// finish ends the stream, with a Done event when res is set; s.mu is held.
func (s *fakeStream) finish(res *core.Result) {
	if s.ended {
		return
	}
	if res != nil {
		s.ch <- rpc.Event{Done: res}
	}
	s.ended = true
	close(s.ch)
}

// closeWithoutDone closes the channel with no Done event.
func (s *fakeStream) closeWithoutDone() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.finish(nil)
}

func (s *fakeStream) Send(text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops = append(s.ops, "send "+text)
	if len(s.sendErrs) > 0 {
		err := s.sendErrs[0]
		s.sendErrs = s.sendErrs[1:]
		if err != nil {
			return err
		}
	}
	if s.sendErr != nil {
		return s.sendErr
	}
	if s.ended || s.closedSend {
		return rpc.ErrStreamClosed
	}
	s.sent = append(s.sent, text)
	s.ch <- rpc.Event{Message: &core.StreamMessage{Direction: core.DirectionSent, At: at(len(s.sent)), JSON: text}}
	return nil
}

func (s *fakeStream) CloseSend() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closedSend = true
	s.ops = append(s.ops, "close")
	return s.closeErr
}

func (s *fakeStream) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelled = true
	s.finish(&core.Result{Kind: core.KindGRPC, Err: "cancelled"})
}

func (s *fakeStream) Record(result core.Result, messages []core.StreamMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, recording{result: result, messages: messages})
	return s.recordErr
}

// drained reports whether the stream ended and every event was read.
func (s *fakeStream) drained() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended && len(s.ch) == 0
}

// wasCancelled reports whether Cancel was called.
func (s *fakeStream) wasCancelled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancelled
}

// at is a fixed time: 10:00:00 UTC and n milliseconds.
func at(n int) time.Time {
	return time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC).Add(time.Duration(n) * time.Millisecond)
}

// received is the message the server sent n-th, at at(n).
func received(n int, json string) core.StreamMessage {
	return core.StreamMessage{Direction: core.DirectionReceived, At: at(n), JSON: json}
}

// streamFake is grpcFake whose request calls a method of kind and whose
// streams are s.
func streamFake(kind string, s *fakeStream) *fakeBackend {
	f := grpcFake()
	f.method = echoMethod(kind)
	f.stream = s
	return f
}

// guard is how long a test waits for a command before failing.
const guard = 10 * time.Second

// drive runs cmd, failing if it does not finish within guard, gives each
// message it brings to m and returns the commands that follow, batched.
func drive(t *testing.T, m Model, cmd tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	require.NotNil(t, cmd)
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-done:
	case <-time.After(guard):
		t.Fatal("the command did not finish")
	}
	if b, ok := msg.(tea.BatchMsg); ok {
		var next []tea.Cmd
		for _, c := range b {
			if c != nil {
				var n tea.Cmd
				m, n = drive(t, m, c)
				next = append(next, n)
			}
		}
		return m, tea.Batch(next...)
	}
	if msg == nil {
		return m, nil
	}
	next, c := m.Update(msg)
	return next.(Model), c
}

// openStream opens the stream of f's gRPC request, in a plain interface
// with the response pane focused, and returns the command that reads its
// first event.
func openStream(t *testing.T, f *fakeBackend) (Model, tea.Cmd) {
	t.Helper()
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, press(t, next.(Model), "tab"), cmd) // the method's kind
	m, cmd = drive(t, m, cmd)                             // the stream opens
	require.True(t, m.streaming())
	return m, cmd
}

// pump reads n events with read, returning the next read.
func pump(t *testing.T, m Model, read tea.Cmd, n int) (Model, tea.Cmd) {
	t.Helper()
	for range n {
		m, read = drive(t, m, read)
	}
	return m, read
}
