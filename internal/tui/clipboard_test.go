package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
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
	assert.Equal(t, "│ {", strings.TrimRight(rows[3], " │"))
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
	assert.Equal(t, " copied", trimRight(footer(m)))

	// the raw text, not made safe to draw
	res := created()
	res.REST.Headers = []core.Pair{{Name: "Content-Type", Value: "text/plain"}}
	res.REST.Body = []byte("a\x1b[2Jb\tc")
	clip = &clipboardFake{}
	_ = press(t, sentWith(t, res, clip), "y")
	assert.Equal(t, []string{"a\x1b[2Jb\tc"}, clip.got)
}

func TestCopyFailureShown(t *testing.T) {
	clip := &clipboardFake{err: errors.New("no \x1b clipboard")}
	m := press(t, sentWith(t, created(), clip), "y")
	assert.Equal(t, ` no \x1b clipboard`, trimRight(footer(m)))
	assert.True(t, m.failed)

	// a binary body is not copied
	res := created()
	res.REST.Headers = nil
	res.REST.Body = []byte{0xff}
	clip = &clipboardFake{}
	m = press(t, sentWith(t, res, clip), "y")
	assert.Empty(t, clip.got)
	assert.Equal(t, " the body is not text", trimRight(footer(m)))

	// nor anything when there is no response
	clip = &clipboardFake{}
	m = start(t, Options{Backend: sampleFake(), NoColor: true, Clipboard: clip.copy}, 100, 30)
	next, cmd := press(t, m, "tab", "tab").Update(keyMsg("y"))
	assert.Nil(t, cmd)
	assert.Empty(t, clip.got)
	assert.NotContains(t, footer(next.(Model)), "copied")
}

func TestDefaultClipboard(t *testing.T) {
	type osc string
	for _, systemErr := range []error{nil, errors.New("no xclip")} {
		var system []string
		cp := defaultClipboard(func(s string) tea.Cmd { return func() tea.Msg { return osc(s) } },
			func(s string) error { system = append(system, s); return systemErr })
		batch, ok := cp("body")().(tea.BatchMsg)
		require.True(t, ok)
		var msgs []tea.Msg
		for _, c := range batch {
			msgs = append(msgs, c())
		}
		assert.Contains(t, msgs, tea.Msg(osc("body")), "sent with OSC 52")
		assert.Contains(t, msgs, tea.Msg(copiedMsg{}), "copied either way")
		assert.Equal(t, []string{"body"}, system, "and tried on the system clipboard")
	}

	// with no Clipboard the default is used
	m := New(Options{Backend: sampleFake()})
	assert.NotNil(t, m.copy)
}
