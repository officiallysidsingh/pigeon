package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// openREST opens ref in a plain 100×30 interface over f and gives the
// request pane focus.
func openREST(t *testing.T, f *fakeBackend, ref store.Ref) Model {
	t.Helper()
	m := press(t, selectRef(t, plain(t, f), ref), "enter", "tab")
	require.NotNil(t, m.open)
	require.Equal(t, ref, m.open.ref)
	return m
}

// paneLines is the request pane's text, one row each.
func paneLines(m Model) []string { return strings.Split(requestPane(m), "\n") }

// work is the open request's working copy.
func work(m Model) core.Request { return m.open.ed.work }

func TestOpenRequestPopulatesEditor(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/create-order")
	assert.Equal(t, f.reqs["orders-api/create-order"], work(m))
	assert.Equal(t, f.reqs["orders-api/create-order"], m.open.ed.saved)
	rows := paneLines(m)
	assert.Equal(t, ">POST     https://example.test/orders"+strings.Repeat(" ", 27)+"[ Send ]", rows[0])
	assert.Equal(t, "[Body]  Params   Headers   Auth   Settings", rows[1])
	assert.Equal(t, " Type             none", rows[2])
	assert.Contains(t, lines(m)[1], "▶ Request · Create order")
	assert.Contains(t, footer(m), "enter edit")
}

func TestGRPCKeepsTheSummary(t *testing.T) {
	m := openGRPC(t)
	assert.Equal(t, " Notify\n localhost:50051  notify.v1.Notifier/Send\n gRPC editing arrives in the next update.",
		requestPane(m))
	// the editing keys do nothing
	for _, k := range []string{"down", "]", "enter", "space", "left", "right", "[", "up"} {
		next, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Equal(t, view(m), view(next.(Model)), k)
	}
}

func openGRPC(t *testing.T) Model {
	t.Helper()
	return press(t, selectRef(t, plain(t, sampleFake()), "go-notify/notify"), "enter", "tab")
}

func TestMethodCycle(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "right")
	assert.Equal(t, "POST", work(m).REST.Method)
	m = press(t, m, "right", "right", "right", "right", "right")
	assert.Equal(t, "OPTIONS", work(m).REST.Method)
	m = press(t, m, "right")
	assert.Equal(t, "GET", work(m).REST.Method)
	m = press(t, m, "left")
	assert.Equal(t, "OPTIONS", work(m).REST.Method)
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">OPTIONS "), paneLines(m)[0])

	// a method typed by hand is kept, and cycling from it starts over
	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "PROPFIND")
	m = press(t, m, "enter")
	assert.Equal(t, "PROPFIND", work(m).REST.Method)
	m = press(t, m, "right")
	assert.Equal(t, "GET", work(m).REST.Method)
	m = press(t, m, "enter", "ctrl+u", "enter", "left")
	assert.Equal(t, "GET", work(m).REST.Method)
}

func TestEditURL(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "down")
	assert.Contains(t, paneLines(m)[0], " >https://example.test/orders")
	assert.Nil(t, m.View().Cursor)

	m = press(t, m, "i")
	assert.Contains(t, footer(m), "esc done")
	m = press(t, m, "ctrl+u")
	m = typeText(t, m, "{{base}}/q?x=1")
	assertCursorAfter(t, m, "{{base}}/q?x=1", "{{base}}/q?x=1")
	assert.Equal(t, "{{base}}/q?x=1", work(m).REST.URL)

	// single letters type, tab is ignored, and keys of the panes do nothing
	m = press(t, m, "tab", "]", "a")
	assert.Equal(t, "{{base}}/q?x=1]a", work(m).REST.URL)
	assert.Equal(t, PaneRequest, m.focus)
	assert.True(t, m.typing())

	// q types too
	res := send(t, m, keyMsg("q"))
	require.False(t, res.quit)
	m = res.m
	assert.Equal(t, "{{base}}/q?x=1]aq", work(m).REST.URL)

	// esc keeps the text
	m = press(t, m, "esc")
	assert.False(t, m.typing())
	assert.Nil(t, m.View().Cursor)
	assert.Equal(t, "{{base}}/q?x=1]aq", work(m).REST.URL)

	// enter also stops editing
	m = press(t, m, "enter", "backspace", "enter")
	assert.Equal(t, "{{base}}/q?x=1]a", work(m).REST.URL)
	assert.False(t, m.typing())

	// pasted text goes in at the cursor, on one line
	m = press(t, m, "enter", "home")
	m = paste(t, m, "http://\nhost")
	assert.Equal(t, "http:// host{{base}}/q?x=1]a", work(m).REST.URL)
}

func TestEditingAFieldBackKeepsTheOriginal(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.URL = "https://x.test/\tq"
	f.reqs["orders-api/list-orders"] = r
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "down", "enter", "end")
	assert.Equal(t, "https://x.test/\tq", work(m).REST.URL, "moving the cursor changes nothing")
	m = typeText(t, m, "z")
	assert.Equal(t, `https://x.test/\tqz`, work(m).REST.URL)
	m = press(t, m, "backspace", "esc")
	assert.Equal(t, "https://x.test/\tq", work(m).REST.URL, "typing it back restores the original")
}

func TestRequestTabs(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	for _, want := range []string{
		" Body  [Params]  Headers   Auth   Settings",
		" Body   Params  [Headers]  Auth   Settings",
		" Body   Params   Headers  [Auth]  Settings",
		" Body   Params   Headers   Auth  [Settings]",
		"[Body]  Params   Headers   Auth   Settings",
	} {
		m = press(t, m, "]")
		assert.Equal(t, want, paneLines(m)[1])
	}
	m = press(t, m, "[")
	assert.Equal(t, " Body   Params   Headers   Auth  [Settings]", paneLines(m)[1])

	// changing tab from a row of a tab goes to the first row of the next
	m = press(t, m, "down", "down", "down", "]")
	assert.Equal(t, ">Type             none", paneLines(m)[2])
}

func TestSettingsTab(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "[", "down", "down")
	assert.Equal(t, []string{
		">Timeout          30s",
		" Follow redirects [x]",
		" Verify TLS       [x]",
	}, paneLines(m)[2:5])

	m = press(t, m, "down", "space")
	assert.False(t, work(m).REST.FollowRedirects)
	m = press(t, m, "down", "enter")
	assert.False(t, work(m).REST.VerifyTLS)
	m = press(t, m, "down", "space", "left", "right")
	assert.True(t, work(m).REST.VerifyTLS, "down at the end stays; left and right do nothing")
	assert.Equal(t, " Follow redirects [ ]", paneLines(m)[3])

	m = press(t, m, "up", "up", "enter", "ctrl+u")
	m = typeText(t, m, "1m5s")
	m = press(t, m, "esc")
	assert.Equal(t, 65*time.Second, work(m).REST.Timeout)
	assert.Equal(t, ">Timeout          1m5s", paneLines(m)[2])

	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "soon")
	m = press(t, m, "enter")
	assert.Equal(t, 65*time.Second, work(m).REST.Timeout)
	assert.Contains(t, footer(m), "timeout: use a duration such as 30s")
	assert.Equal(t, ">Timeout          1m5s", paneLines(m)[2])

	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "-1s")
	m = press(t, m, "enter")
	assert.Equal(t, 65*time.Second, work(m).REST.Timeout)
}

func TestFocusStaysInsideThePane(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "up", "k")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">GET"))
	m = press(t, m, "j", "j", "j", "j")
	assert.Equal(t, ">Type             none", paneLines(m)[2])
	// the method takes no space
	m = press(t, m, "k", "k", "space")
	assert.Equal(t, "GET", work(m).REST.Method)
}

func TestVariablesColoured(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.URL = "{{base}}/orders"
	f.reqs["orders-api/list-orders"] = r
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter")
	row := lines(m)[2]
	assert.Contains(t, row, rgb(Mocha.Flamingo)+"m{{base}}")
	assert.NotContains(t, row, rgb(Mocha.Flamingo)+"m/orders")
}

func TestRequestPaneFits(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.URL = strings.Repeat("長", 80)
	f.reqs["orders-api/list-orders"] = r
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, noColor := range []bool{true, false} {
			m := start(t, Options{Backend: f, NoColor: noColor}, size[0], size[1])
			m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab")
			for _, keys := range [][]string{nil, {"down"}, {"down", "enter"}, {"]"}, {"]", "]"}, {"]", "]", "]"},
				{"[", "down"}, {"[", "down", "enter"}} {
				m := press(t, m, keys...)
				rows := lines(m)
				require.Len(t, rows, size[1])
				for i, row := range rows {
					assert.Equal(t, size[0], displayWidth(row), "%v %v %v row %d: %q", size, noColor, keys, i, row)
				}
			}
		}
	}
}

func TestEditorFollowsTheWindow(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "down", "enter")
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assertCursorAfter(t, m, "https://example.test/orders", "https://example.test/orders")
	assert.Equal(t, 80, displayWidth(lines(m)[1]))
}
