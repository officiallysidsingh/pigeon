package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// openREST opens ref in a plain 100×30 interface over f and gives the
// request pane focus, on its first stop: the method of a REST request. A
// request opens on its URL (TestARequestOpensOnItsURL); the tests that
// start here count their keys from the first stop.
func openREST(t *testing.T, f *fakeBackend, ref store.Ref) Model {
	t.Helper()
	m := press(t, selectRef(t, plain(t, f), ref), "enter", "tab")
	require.NotNil(t, m.open)
	require.Equal(t, ref, m.open.ref)
	return onFirstStop(t, m)
}

// onFirstStop is m with the focus of the request pane on its first stop.
func onFirstStop(t *testing.T, m Model) Model {
	t.Helper()
	e, ok := m.ed()
	require.True(t, ok)
	e.focus = 0
	m.setEd(e)
	return m
}

// rawPaneLines is the request pane's text, one row each, as drawn.
func rawPaneLines(m Model) []string { return strings.Split(requestPane(m), "\n") }

// paneLines is what the request pane says, one row each: its text without
// the margin and without the blank lines a roomy pane puts around the first
// line and the tabs. The first row is the first line, the second the tabs
// and the rest the tab's content, whatever the window's height.
// TestRequestPaneRoomy and TestRequestPaneCompactKeepsSevenRows check where
// those rows are drawn.
func paneLines(m Model) []string {
	rows := rawPaneLines(m)
	if _, ok := m.ed(); !ok || m.open.err != nil {
		return rows
	}
	var out []string
	for i, r := range rows {
		if m.layout.Roomy && (i == 0 || i == 2 || i == 4) {
			continue
		}
		out = append(out, ansi.Cut(r, margin, max(displayWidth(r), margin)))
	}
	return out
}

// paneRow is the row of the screen that row i of paneLines is drawn on.
func paneRow(m Model, i int) int {
	if i < 2 {
		return m.layout.Request.Y + 1 + m.spaced(i)
	}
	return m.layout.Request.Y + 1 + m.paneContent() + i - 2
}

// work is the open request's working copy.
func work(m Model) core.Request { return m.open.ed.work }

func TestOpenRequestPopulatesEditor(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/create-order")
	assert.Equal(t, f.reqs["orders-api/create-order"], work(m))
	assert.Equal(t, f.reqs["orders-api/create-order"], m.open.ed.saved)
	rows := paneLines(m)
	assert.Equal(t, ">POST ▾      https://example.test/orders"+strings.Repeat(" ", 20)+"ctrl+s send", rows[0])
	assert.Equal(t, " [Body]  Params   Headers   Auth   Settings   Tests", rows[1])
	assert.Equal(t, " Type             none", rows[2])
	assert.Contains(t, lines(m)[1], "▶ Request · Create order")
	assert.Contains(t, footer(m), "enter change")
}

func TestRequestPaneKeysWithNothingOpen(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "tab")
	for _, k := range []string{"enter", "down", "]", "space", "a", "ctrl+o"} {
		next, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Equal(t, view(m), view(next.(Model)), k)
	}
}

func TestEditURL(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "right")
	assert.Contains(t, paneLines(m)[0], " > https://example.test/orders")
	assert.Nil(t, m.View().Cursor)

	m = press(t, m, "i")
	assert.Contains(t, footer(m), "enter done  esc cancel")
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

	// enter keeps the text
	m = press(t, m, "enter")
	assert.False(t, m.typing())
	assert.Nil(t, m.View().Cursor)
	assert.Equal(t, "{{base}}/q?x=1]aq", work(m).REST.URL)

	// esc stops editing too, without the edit
	m = press(t, m, "enter", "backspace", "backspace", "esc")
	assert.Equal(t, "{{base}}/q?x=1]aq", work(m).REST.URL)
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
	m = press(t, m, "right", "enter", "end")
	assert.Equal(t, "https://x.test/\tq", work(m).REST.URL, "moving the cursor changes nothing")
	m = typeText(t, m, "z")
	assert.Equal(t, `https://x.test/\tqz`, work(m).REST.URL)
	m = press(t, m, "backspace", "esc")
	assert.Equal(t, "https://x.test/\tq", work(m).REST.URL, "typing it back restores the original")
}

func TestRequestTabs(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	for _, want := range []string{
		"  Body  [Params]  Headers   Auth   Settings   Tests",
		"  Body   Params  [Headers]  Auth   Settings   Tests",
		"  Body   Params   Headers  [Auth]  Settings   Tests",
		"  Body   Params   Headers   Auth  [Settings]  Tests",
		"  Body   Params   Headers   Auth   Settings  [Tests]",
		" [Body]  Params   Headers   Auth   Settings   Tests",
	} {
		m = press(t, m, "]")
		assert.Equal(t, want, paneLines(m)[1])
	}
	m = press(t, m, "[", "[")
	assert.Equal(t, "  Body   Params   Headers   Auth  [Settings]  Tests", paneLines(m)[1])

	// changing tab from a row of a tab goes to the first row of the next
	m = press(t, m, "down", "down", "down", "]", "]")
	assert.Equal(t, ">Type             ‹ none ›", paneLines(m)[2])
}

func TestSettingsTab(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "[", "[", "down", "down")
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
	m = press(t, m, "enter")
	assert.Equal(t, 65*time.Second, work(m).REST.Timeout)
	assert.Equal(t, ">Timeout          1m5s", paneLines(m)[2])

	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "soon")
	m = press(t, m, "enter")
	assert.Equal(t, 65*time.Second, work(m).REST.Timeout)
	assert.Contains(t, footer(m), "Not a duration. Examples: 30s, 2m, 500ms")
	assert.Contains(t, paneLines(m)[2], ">Timeout          soon", "still being edited")
	m = press(t, m, "esc")
	assert.Equal(t, ">Timeout          1m5s", paneLines(m)[2])

	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "-1s")
	m = press(t, m, "enter", "esc")
	assert.Equal(t, 65*time.Second, work(m).REST.Timeout)
}

func TestFocusStaysInsideThePane(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "up", "k")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">GET ▾       https://"), paneLines(m)[0])
	m = press(t, m, "j", "j", "j", "j")
	assert.Equal(t, ">Type             ‹ none ›", paneLines(m)[2])
	// the method takes no space
	m = press(t, m, "k", "k", "space")
	assert.Equal(t, "GET", work(m).REST.Method)
}

func TestVariablesColoured(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.URL = "{{base}}/orders"
	f.reqs["orders-api/list-orders"] = r
	f.collections["orders-api"] = core.Collection{Variables: []core.Variable{{Name: "base"}}}
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter")
	row := lines(m)[paneRow(m, 0)]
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
				{"[", "[", "down"}, {"[", "[", "down", "enter"}} {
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
	m = press(t, m, "right", "enter")
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assertCursorAfter(t, m, "example.test/orders", "example.test/orders")
	assert.Equal(t, 80, displayWidth(lines(m)[1]))
}

// draftFake is the sample workspace with a REST request that has no URL
// and a gRPC request that has no target.
func draftFake() *fakeBackend {
	f := sampleFake()
	must(f.CreateRequest("orders-api", restReq("Draft", "GET", "")))
	must(f.CreateRequest("go-notify", grpcReq("Blank", "", "", "")))
	f.calls = nil
	return f
}

// The placeholders of the first line.
const (
	urlPlaceholder    = "Type a URL, e.g. https://api.example.com/users"
	targetPlaceholder = "host:port, e.g. localhost:50051"
)

func TestEmptyURLShowsAPlaceholder(t *testing.T) {
	f := draftFake()
	m := openREST(t, f, "orders-api/draft")
	assert.Equal(t, ">GET ▾       "+urlPlaceholder+strings.Repeat(" ", 1)+"ctrl+s send", paneLines(m)[0])
	assert.Empty(t, work(m).REST.URL, "the placeholder is not the value")
	assert.False(t, m.modified())

	colour := press(t, selectRef(t, start(t, Options{Backend: draftFake()}, 100, 30), "orders-api/draft"), "enter")
	assert.Contains(t, view(colour), colour.st.dim.Render(urlPlaceholder), "it is dimmed")

	// while the empty field is edited the placeholder stays, dimmed, behind
	// the cursor, and goes with the first character
	m = press(t, m, "right", "enter")
	require.True(t, m.typing())
	assert.Contains(t, paneLines(m)[0], urlPlaceholder)
	assert.Empty(t, work(m).REST.URL)
	m = typeText(t, m, "h")
	assert.NotContains(t, paneLines(m)[0], urlPlaceholder)
	m = press(t, m, "backspace", "esc")
	assert.Contains(t, paneLines(m)[0], urlPlaceholder)
	assert.Empty(t, work(m).REST.URL)
	assert.False(t, m.modified())

	// it is never saved, and goes once there is a value
	press(t, typeMethod(t, press(t, m, "left"), "POST"), "ctrl+s")
	assert.Equal(t, "POST", f.reqs["orders-api/draft"].REST.Method, "the draft was saved")
	assert.Empty(t, f.reqs["orders-api/draft"].REST.URL)
	assert.NotContains(t, requestPane(openREST(t, sampleFake(), "orders-api/create-order")), "Type a URL")
}

func TestEmptyTargetShowsAPlaceholder(t *testing.T) {
	f := draftFake()
	m := openREST(t, f, "go-notify/blank")
	assert.Equal(t, "> "+targetPlaceholder+strings.Repeat(" ", 13)+"pick a method ctrl+s send", paneLines(m)[0])
	assert.Empty(t, work(m).GRPC.Target)
	assert.False(t, m.modified())

	colour := press(t, selectRef(t, start(t, Options{Backend: draftFake()}, 100, 30), "go-notify/blank"), "enter")
	assert.Contains(t, view(colour), colour.st.dim.Render(targetPlaceholder), "it is dimmed")

	m = press(t, m, "enter")
	assert.Contains(t, paneLines(m)[0], targetPlaceholder)
	m = typeText(t, m, "h")
	assert.NotContains(t, paneLines(m)[0], targetPlaceholder)
	press(t, m, "enter", "ctrl+s")
	assert.Equal(t, "h", f.reqs["go-notify/blank"].GRPC.Target)
	assert.NotContains(t, requestPane(openREST(t, sampleFake(), notifyRef)), "host:port")
}

func TestHeadLineShowsTheSendKey(t *testing.T) {
	for _, noColor := range []bool{true, false} {
		for _, ref := range []store.Ref{"orders-api/create-order", notifyRef} {
			m := start(t, Options{Backend: sampleFake(), NoColor: noColor}, 100, 30)
			m = press(t, selectRef(t, m, ref), "enter")
			head := paneLines(m)[0]
			assert.True(t, strings.HasSuffix(strings.TrimRight(ansi.Strip(head), " "), " ctrl+s send"), "%v %s: %q", noColor, ref, head)
			assert.NotContains(t, view(m), "[ Send ]", "%v %s", noColor, ref)
			if !noColor {
				assert.Contains(t, view(m), m.st.dim.Render("ctrl+s send"), "%s: it is dimmed", ref)
			}
		}
	}
}

// TestBadTimeoutStaysEditable: a timeout that is not a duration is not
// thrown away: the field stays open with what was typed, the footer says
// what a duration looks like, and the request keeps the timeout it had
// until the text is one. esc gives the old value back.
func TestBadTimeoutStaysEditable(t *testing.T) {
	const said = "Not a duration. Examples: 30s, 2m, 500ms"
	for name, open := range map[string]func() Model{
		"rest": func() Model {
			return press(t, openREST(t, sampleFake(), "orders-api/list-orders"), "down", "down", "[", "[")
		},
		"grpc": func() Model {
			m := press(t, openREST(t, sampleFake(), "go-notify/notify"), "down", "down", "[", "[", "down", "down", "enter")
			return press(t, typeText(t, m, "30s"), "enter")
		},
	} {
		m := open()
		row := slices.IndexFunc(paneLines(m), func(l string) bool { return strings.HasPrefix(l, ">Timeout") })
		require.GreaterOrEqual(t, row, 0, name)
		require.Equal(t, ">Timeout          30s", paneLines(m)[row], name)
		for _, bad := range []string{"soon", "-1s", "30"} {
			e := press(t, typeText(t, press(t, m, "enter", "ctrl+u"), bad), "enter")
			require.True(t, e.editing(), "%s %q: still being edited", name, bad)
			assert.Equal(t, bad, e.open.ed.edit.line.Value(), name)
			assert.Contains(t, paneLines(e)[row], ">Timeout          "+bad, name)
			assert.Contains(t, footer(e), said, name)
			assert.True(t, e.failed, name)
			assert.Equal(t, work(m), work(e), "%s: the request is as it was", name)

			// the next key types, and the message goes
			fixed := press(t, typeText(t, press(t, e, "ctrl+u"), "2m"), "enter")
			assert.False(t, fixed.editing(), name)
			assert.Equal(t, ">Timeout          2m0s", paneLines(fixed)[row], name)
			assert.NotContains(t, footer(fixed), said, name)

			back := press(t, e, "esc")
			assert.False(t, back.editing(), name)
			assert.Equal(t, ">Timeout          30s", paneLines(back)[row], name)
			assert.Equal(t, work(m), work(back), name)
		}
	}
}

// TestACommandLeavingABadTimeoutPutsItBack: a command that takes the keys
// away from a timeout that is not a duration, as the method picker does,
// ends the editing with the timeout from before, and says why.
func TestACommandLeavingABadTimeoutPutsItBack(t *testing.T) {
	f := sampleFake()
	m := press(t, openREST(t, f, "go-notify/notify"), "down", "down", "[", "[", "down", "down", "enter")
	m = press(t, typeText(t, m, "5s"), "enter", "enter", "ctrl+u")
	m = typeText(t, m, "later")
	next, _ := m.Update(keyMsg("ctrl+p"))
	after := next.(Model)
	assert.False(t, after.editing())
	assert.Equal(t, 5*time.Second, work(after).GRPC.Timeout)
	assert.Contains(t, footer(after), "Not a duration. Examples: 30s, 2m, 500ms")
}

func TestRequestPaneCompactKeepsSevenRows(t *testing.T) {
	m := start(t, Options{Backend: sampleFake(), NoColor: true}, 80, 24)
	m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "tab")
	assert.Equal(t, 7, m.contentHeight())
	rows := rawPaneLines(m)
	assert.Contains(t, rows[0], "> https://example.test/orders", "the first line, the mark on the URL")
	assert.Contains(t, rows[1], "Params")
	assert.Contains(t, rows[2], "Type")
}

func TestRequestPaneRoomy(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	rows := rawPaneLines(m)
	assert.Empty(t, rows[0])
	assert.True(t, strings.HasPrefix(rows[1], " >"), rows[1])
	assert.Contains(t, rows[1], "https://example.test/orders")
	assert.Empty(t, rows[2])
	assert.Contains(t, rows[3], "Params")
	assert.Empty(t, rows[4])
	assert.Contains(t, rows[5], "Type")
	assert.Equal(t, 7, m.contentHeight())
}

func TestRoomyCursorFollowsTheField(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	m = press(t, m, "right", "enter")
	assertCursorAfter(t, m, "example.test/orders", "example.test/orders")
	assert.Equal(t, m.layout.Request.Y+2, m.View().Cursor.Y)
}

func TestResizeAcrossRoomyWhileEditingTheBody(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	m = press(t, m, "down", "down", "right", "down", "enter")
	require.True(t, m.open.ed.edit.multi)
	m = typeText(t, m, "{}")
	for _, h := range []int{24, 30} {
		m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: h}).m
		e := m.open.ed
		require.True(t, e.edit.multi, "height %d", h)
		_, y, _ := m.place(e, e.edit.at, 0)
		assert.Equal(t, m.layout.Request.H-2-y, e.edit.area.ta.Height(), "height %d", h)
		assertCursorAfter(t, m, "{}", "{}")
	}
}

func TestARequestOpensOnItsURL(t *testing.T) {
	m := press(t, selectRef(t, plain(t, sampleFake()), "orders-api/list-orders"), "enter", "tab")
	s, _ := focusedStop(m)
	assert.Equal(t, wURL, s.what, "what is changed most is one key away from the list")
	left, _ := focusedStop(press(t, m, "left"))
	assert.Equal(t, wMethod, left.what, "and the method is one to the left")
}

func TestAGRPCRequestOpensOnItsTarget(t *testing.T) {
	m := press(t, selectRef(t, plain(t, sampleFake()), "go-notify/notify"), "enter", "tab")
	s, _ := focusedStop(m)
	assert.Equal(t, wTarget, s.what)
}

func TestTargetPlaceholderKeepsThePort(t *testing.T) {
	for w := 15; w <= 40; w++ {
		p := placeholderFor(wTarget, w)
		assert.LessOrEqual(t, displayWidth(p), w, "width %d", w)
		assert.True(t, strings.HasSuffix(p, "localhost:50051"), "width %d: %q", w, p)
	}
	assert.Equal(t, targetPlaceholder, placeholderFor(wTarget, 31))
	assert.Equal(t, "e.g. localhost:50051", placeholderFor(wTarget, 30))
	assert.Equal(t, "e.g. localhost:50051", placeholderFor(wTarget, 20))
	assert.Equal(t, "localhost:50051", placeholderFor(wTarget, 19))
	assert.Equal(t, "localhost:50051", placeholderFor(wTarget, 3), "nothing shorter: the line cuts it")
	assert.Equal(t, urlPlaceholder, placeholderFor(wURL, 46))
	assert.Equal(t, "e.g. https://api.example.com/users", placeholderFor(wURL, 45))
	assert.Equal(t, "https://api.example.com/users", placeholderFor(wURL, 5))
	assert.Equal(t, placeholders[wGRPCTimeout], placeholderFor(wGRPCTimeout, 5), "the others have one form")

	small := send(t, openREST(t, draftFake(), "go-notify/blank"), tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Contains(t, paneLines(small)[0], ":50051")
	assert.NotContains(t, paneLines(small)[0], "…")
	small = press(t, small, "enter")
	require.True(t, small.typing())
	assert.Contains(t, paneLines(small)[0], ":50051", "while it is edited too")
}

func TestEditingALongMethodKeepsItsFirstLetter(t *testing.T) {
	m := send(t, onMethod(t), tea.WindowSizeMsg{Width: 80, Height: 24}).m
	m = typeText(t, press(t, customMethod(t, m), "ctrl+u"), "OPTIONS")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], ">OPTIONS"), paneLines(m)[0])
	assert.Equal(t, "OPTIONS", work(press(t, m, "enter")).REST.Method)
}
