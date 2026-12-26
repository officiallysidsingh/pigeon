package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// shown is the editor of the request shown.
func shown(t *testing.T, m Model) editor {
	t.Helper()
	e, ok := m.ed()
	require.True(t, ok)
	return e
}

func TestRequestPaneArrows(t *testing.T) {
	const head, url, tabs, row = 0, 1, tabsStop, rowStops
	for _, ref := range []store.Ref{"orders-api/create-order", notifyRef} {
		base := openREST(t, sampleFake(), ref)
		last := len(shown(t, base).tabs()) - 1
		for _, tt := range []struct {
			keys  string
			focus int
			tab   int
		}{
			{"", head, 0},
			{"right", url, 0},
			{"right left", head, 0},
			{"left", head, 0},
			{"up", head, 0},
			{"right right", url, 0},
			{"right up", url, 0},
			{"down", tabs, 0},
			{"j", tabs, 0},
			{"right down", tabs, 0},
			{"right down up", url, 0},
			{"down up", head, 0},
			{"right down up left down k", head, 0},
			{"down right", tabs, 1},
			{"down left", tabs, last},
			{"down left right", tabs, 0},
			{"down down", row, 0},
			{"down enter", row, 0},
			{"down down up", tabs, 0},
			{"down down ]", row, 1},
			{"down ]", tabs, 1},
			{"right ]", url, 1},
			{"]", head, 1},
			{"down down [", row, last},
		} {
			m := press(t, base, strings.Fields(tt.keys)...)
			e := shown(t, m)
			name := fmt.Sprintf("%s after %q", ref, tt.keys)
			assert.Equal(t, tt.focus, e.focus, name)
			assert.Equal(t, tt.tab, int(e.tab), name)
			assert.Equal(t, shown(t, base).work, e.work, "%s: moving changes nothing", name)
			assert.False(t, m.typing(), name)
		}
	}
}

func TestArrowsNoLongerCycleTheMethod(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">GET ▾       https://"), paneLines(m)[0])
	m = press(t, m, "right", "left", "left")
	assert.Equal(t, "GET", work(m).REST.Method)
	assert.False(t, m.modified())

	// a method typed by hand is kept
	m = typeMethod(t, m, "PURGE")
	assert.Equal(t, "PURGE", work(m).REST.Method)
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">PURGE ▾     https://"), paneLines(m)[0])
}

func TestTabBarShowsItsFocus(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	assert.Equal(t, " [Body]  Params   Headers   Auth   Settings   Tests", paneLines(m)[1])
	m = press(t, m, "down")
	assert.Equal(t, ">[Body]  Params   Headers   Auth   Settings   Tests", paneLines(m)[1])
	assert.True(t, strings.HasPrefix(paneLines(m)[0], " POST "), "the first line no longer has the focus: %q", paneLines(m)[0])
	m = press(t, m, "right")
	assert.Equal(t, "> Body  [Params]  Headers   Auth   Settings   Tests", paneLines(m)[1])
	assert.Equal(t, " No rows. Press a to add one.", paneLines(m)[3], "the tab's content follows the tab bar")
	m = press(t, m, "tab")
	assert.Equal(t, "  Body  [Params]  Headers   Auth   Settings   Tests", paneLines(m)[1], "nothing is marked in a pane without the focus")
}

func TestTabBarStaysWhenTheTabScrolls(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	for i := range 30 {
		r.REST.Headers = append(r.REST.Headers, core.Pair{Name: fmt.Sprintf("H%02d", i), Enabled: true})
	}
	f.reqs["orders-api/list-orders"] = r
	m := start(t, Options{Backend: f, NoColor: true}, 80, 24)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab", "]", "]", "down")
	for range 30 {
		m = press(t, m, "down")
	}
	require.Positive(t, shown(t, m).offset)
	assert.Contains(t, rawPaneLines(m)[m.tabsY()], "[Headers (30)]", "the tabs stay where they are")
	assert.Contains(t, paneLines(m)[len(paneLines(m))-1], "H29")
	for range 30 {
		m = press(t, m, "up")
	}
	assert.Equal(t, tabsStop, shown(t, m).focus)
	assert.Zero(t, shown(t, m).offset)
	m = press(t, m, "down")
	assert.Equal(t, rowStops, shown(t, m).focus)
	assert.Equal(t, []string{"Name", "Value"}, strings.Fields(paneLines(m)[2]))
	assert.Equal(t, "[x] >H00", strings.TrimSpace(paneLines(m)[3]))
}

func TestTurningFromTheTabBarForgetsTheUndo(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	m = press(t, m, "down", "right", "a", "n", "enter", "x")
	require.Empty(t, work(m).REST.Params)
	require.NotNil(t, shown(t, m).undo)
	m = press(t, m, "up")
	require.Equal(t, tabsStop, shown(t, m).focus)
	assert.NotNil(t, shown(t, m).undo, "moving to the tab bar keeps it")
	m = press(t, m, "right", "left", "u")
	assert.Empty(t, work(m).REST.Params)
}

func TestTabBarInAHistoryEntryAndAStream(t *testing.T) {
	chat, _, _ := chatStream(t, "{}")
	for name, m := range map[string]Model{"history": press(t, viewing(t, historyFake()), "tab"), "stream": chat} {
		require.Equal(t, PaneRequest, m.focus, name)
		before := shown(t, m).work
		m = press(t, m, "right", "left", "down")
		require.Equal(t, tabsStop, shown(t, m).focus, name)
		assert.Contains(t, footer(m), "←/→ tabs", name)
		assert.Contains(t, footer(m), "enter open", name)
		m = press(t, m, "right")
		assert.Equal(t, 1, int(shown(t, m).tab), name)
		m = press(t, m, "enter")
		assert.Equal(t, rowStops, shown(t, m).focus, name)
		assert.False(t, m.typing(), name)
		assert.Equal(t, before, shown(t, m).work, name)
	}
}

func TestPasteOnTheTabBarIsIgnored(t *testing.T) {
	m := press(t, openREST(t, sampleFake(), "orders-api/create-order"), "down")
	before := work(m)
	m = send(t, m, tea.PasteMsg{Content: "x"}).m
	assert.False(t, m.typing())
	assert.Equal(t, before, work(m))
	assert.Equal(t, tabsStop, shown(t, m).focus)
}

func TestMethodIsDrawnWithAnArrowWhereItCanBeChanged(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">POST ▾      https://"), paneLines(m)[0])
	e := shown(t, m)
	x, _, w := m.place(e, stop{kind: stopField, what: wURL}, 0)
	assert.Equal(t, margin+13, x)
	assert.Equal(t, m.layout.Request.W-2-margin-headSpare, w)
	x, _, w = m.place(e, e.stops()[0], 0)
	assert.Equal(t, margin+1, x)
	assert.Equal(t, methodW+1, w, "the field of a custom method opens over the method and the cell for its cursor, not over its arrow")

	hist := press(t, viewing(t, historyFake()), "tab")
	require.Equal(t, PaneRequest, hist.focus)
	assert.NotContains(t, paneLines(hist)[0], "▾")
	col := func(m Model) int { return displayWidth(strings.SplitN(paneLines(m)[0], "https://", 2)[0]) }
	assert.Equal(t, col(m), col(hist), "the URL does not move")
}

func TestMethodStopIsNotAField(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	s, _ := focusedStop(m)
	assert.Equal(t, stop{kind: stopMethod, what: wMethod}, s)
	assert.Contains(t, footer(m), "enter change")
	before := work(m)
	m = send(t, m, tea.PasteMsg{Content: "x"}).m
	assert.False(t, m.typing(), "a paste onto the method is ignored")
	assert.Equal(t, before, work(m))
}
