package tui

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The escape sequences that enter and leave the alternate screen.
const (
	altScreenOn  = "\x1b[?1049h"
	altScreenOff = "\x1b[?1049l"
)

func TestRunQuits(t *testing.T) {
	var out bytes.Buffer
	err := Run(context.Background(), Options{Backend: sampleFake(), NoColor: true}, strings.NewReader("qy"), &out)
	require.NoError(t, err)
	assert.Contains(t, out.String(), altScreenOn)
	assert.Contains(t, out.String(), altScreenOff)
}

func TestRunEndsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pr, pw := io.Pipe()
	defer pw.Close()
	var out bytes.Buffer
	assert.NoError(t, Run(ctx, Options{Backend: newFake()}, pr, &out))
}

// panicky panics on the key "x".
type panicky struct{}

func (panicky) Init() tea.Cmd { return nil }

func (p panicky) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "x" {
		panic("boom")
	}
	return p, nil
}

func (panicky) View() tea.View {
	v := tea.NewView("panicky")
	v.AltScreen = true
	return v
}

// output collects what a program writes, safely for concurrent use. Read
// returns what was written since the last Read; all keeps everything.
type output struct {
	mu        sync.Mutex
	all, next bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.all.Write(p)
	return o.next.Write(p)
}

func (o *output) Read(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.next.Len() == 0 {
		return 0, io.EOF
	}
	return o.next.Read(p)
}

func TestRunRestoresTerminalAfterPanic(t *testing.T) {
	in, keys := io.Pipe()
	out := &output{}
	done := make(chan error, 1)
	go func() { done <- run(context.Background(), panicky{}, in, out) }()

	teatest.WaitFor(t, out, func(b []byte) bool { return bytes.Contains(b, []byte(altScreenOn)) },
		teatest.WithDuration(10*time.Second), teatest.WithCheckInterval(10*time.Millisecond))
	_, err := keys.Write([]byte("x"))
	require.NoError(t, err)

	require.ErrorIs(t, <-done, tea.ErrProgramPanic)
	s := out.all.String()
	assert.Contains(t, s[strings.LastIndex(s, altScreenOn):], altScreenOff)
}
