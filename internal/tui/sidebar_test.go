package tui

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// sidebar is the text inside the sidebar's border, one entry per row, with
// trailing spaces removed.
func sidebar(m Model) []string {
	var out []string
	l := m.layout.Sidebar
	for _, r := range lines(m)[l.Y+1 : l.Y+l.H-1] {
		out = append(out, strings.TrimRight(cut(r, 1, l.W-1), " "))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// requestPane is the text inside the request pane's border.
func requestPane(m Model) string {
	var out []string
	l := m.layout.Request
	for _, r := range lines(m)[l.Y+1 : l.Y+l.H-1] {
		out = append(out, strings.TrimRight(cut(r, l.X+1, l.X+l.W-1), " "))
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// cut is the part of s between two screen columns.
func cut(s string, from, to int) string { return ansi.Cut(s, from, to) }

func selectedRef(m Model) store.Ref { return m.sel }

func TestSidebarShowsTree(t *testing.T) {
	m := plain(t, sampleFake())
	assert.Equal(t, []string{
		"> ▾ go-notify",
		"    gRPC Notify",
		"  ▾ orders-api",
		"    ▾ v1",
		"      GET  Get order",
		"    GET  List orders",
		"    POST Create order",
	}, sidebar(m))
	assert.Equal(t, store.Ref("go-notify"), selectedRef(m))
}

func TestMethodLabels(t *testing.T) {
	for in, want := range map[string]string{
		"GET": "GET ", "DELETE": "DEL ", "OPTIONS": "OPT ", "PATCH": "PTCH", "PROPFIND": "PROP", "gRPC": "gRPC", "": "    ",
	} {
		assert.Equal(t, want, methodLabel(in), in)
	}
}

func TestEmptyWorkspace(t *testing.T) {
	m := plain(t, newFake())
	assert.Equal(t, "No collections yet. Press N to create one.", strings.Join(trimAll(sidebar(m)), " "))
	m = press(t, m, "down", "up", "left", "right", "enter")
	assert.Equal(t, store.Ref(""), m.sel)
}

func trimAll(s []string) []string {
	out := make([]string, len(s))
	for i, l := range s {
		out[i] = strings.TrimSpace(l)
	}
	return out
}

func TestWrapWords(t *testing.T) {
	assert.Equal(t, []string{"one two", "three", "abcdefghij", "klm"}, wrapWords("one two three abcdefghijklm", 10))
	assert.Equal(t, []string{""}, wrapWords("", 10))
	assert.Equal(t, []string{"abc"}, wrapWords("abc", 0))
	assert.Equal(t, []string{"長"}, wrapWords("長", 1))
	assert.Equal(t, []string{"ab", "長長", "長"}, wrapWords("ab 長長長", 4))
}

func TestSidebarNavigation(t *testing.T) {
	m := plain(t, sampleFake())
	m = press(t, m, "down")
	assert.Equal(t, store.Ref("go-notify/notify"), m.sel)
	m = press(t, m, "j", "j", "j")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.sel)
	assert.Equal(t, "> ", sidebar(m)[4][:2])
	m = press(t, m, "k")
	assert.Equal(t, store.Ref("orders-api/v1"), m.sel)
	m = press(t, m, "up", "up", "up", "up")
	assert.Equal(t, store.Ref("go-notify"), m.sel)
	m = press(t, m, "j", "j", "j", "j", "j", "j", "j", "j", "j")
	assert.Equal(t, store.Ref("orders-api/create-order"), m.sel)

	// sidebar keys do nothing while another pane has focus
	m = press(t, m, "tab", "k")
	assert.Equal(t, store.Ref("orders-api/create-order"), m.sel)
}

func TestSidebarCollapseExpand(t *testing.T) {
	m := plain(t, sampleFake())
	m = press(t, m, "left")
	assert.Equal(t, []string{"> ▸ go-notify", "  ▾ orders-api", "    ▾ v1", "      GET  Get order",
		"    GET  List orders", "    POST Create order"}, sidebar(m))
	m = press(t, m, "h") // nothing above a collection
	assert.Equal(t, store.Ref("go-notify"), m.sel)
	m = press(t, m, "l")
	assert.Equal(t, "> ▾ go-notify", sidebar(m)[0])
	m = press(t, m, "right") // already open
	assert.Equal(t, "> ▾ go-notify", sidebar(m)[0])

	// left on a request, or on a closed folder, goes to its container
	m = press(t, m, "j", "j", "j", "j")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.sel)
	m = press(t, m, "left")
	assert.Equal(t, store.Ref("orders-api/v1"), m.sel)
	m = press(t, m, "left")
	assert.Equal(t, ">   ▸ v1", sidebar(m)[3])
	m = press(t, m, "left")
	assert.Equal(t, store.Ref("orders-api"), m.sel)
	m = press(t, m, "l") // right on a request does nothing
	assert.Equal(t, store.Ref("orders-api"), m.sel)

	// enter toggles a container
	m = press(t, m, "enter")
	assert.Equal(t, "> ▸ orders-api", sidebar(m)[2])
	assert.Len(t, sidebar(m), 3)
	m = press(t, m, "enter")
	assert.Len(t, sidebar(m), 6)

	// collapse state survives a reload
	m = send(t, m, treeMsg{nodes: sampleFake().nodes}).m
	assert.Equal(t, "    ▸ v1", sidebar(m)[3])
	assert.Equal(t, store.Ref("orders-api"), m.sel)
}

func TestSidebarFilter(t *testing.T) {
	m := plain(t, sampleFake())
	m = press(t, m, "/")
	assert.True(t, m.filtering)
	m = typeText(t, m, "ORDER")
	assert.Equal(t, []string{" /ORDER", "> ▾ orders-api", "    ▾ v1", "      GET  Get order",
		"    GET  List orders", "    POST Create order"}, sidebar(m))
	assertCursorAfter(t, m, " /ORDER", " /ORDER")

	m = press(t, m, "backspace", "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "v1")
	assert.Equal(t, []string{" /v1", "  ▾ orders-api", ">   ▾ v1", "      GET  Get order"}, sidebar(m))
	assertCursorAfter(t, m, " /v1", " /v1")

	// enter keeps the filter and gives the keys back to the sidebar
	m = press(t, m, "enter", "j")
	assert.False(t, m.filtering)
	assert.Equal(t, []string{" /v1  (esc clears)", "  ▾ orders-api", "    ▾ v1", ">     GET  Get order"}, sidebar(m))
	assert.Nil(t, m.View().Cursor)

	// left closes nothing the filter holds open
	m = press(t, m, "/", "backspace", "backspace")
	m = typeText(t, m, "notify")
	m = press(t, m, "enter", "left")
	assert.Equal(t, []string{" /notify  (esc clears)", "> ▾ go-notify", "    gRPC Notify"}, sidebar(m))

	m = press(t, m, "/")
	m = typeText(t, m, "zzz")
	assert.Equal(t, []string{" /notifyzzz", " No matches."}, sidebar(m))
	assertCursorAfter(t, m, " /notifyzzz", " /notifyzzz")

	// esc clears it
	m = press(t, m, "esc")
	assert.False(t, m.filtering)
	assert.Equal(t, "> ▾ go-notify", sidebar(m)[0])
	assert.Len(t, sidebar(m), 7)
}

func TestFilterIsATextField(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "/")
	m = typeText(t, m, "q?jN")
	m = press(t, m, "tab", "space")
	assert.True(t, m.filtering)
	assert.Equal(t, "q?jN ", m.filter)
	assert.Equal(t, PaneSidebar, m.focus)
	assert.False(t, m.help)
	assert.True(t, confirmQuit(t, m, "ctrl+c").quit)
}

func TestBrokenFileMarker(t *testing.T) {
	f := sampleFake()
	bad := &store.FileError{Path: "/ws/orders-api/broken.yaml", Err: errors.New("yaml: line 3: \x1b[31mbad")}
	f.node("orders-api").Children = append(f.node("orders-api").Children,
		store.Node{Ref: "orders-api/broken", Name: "broken", Type: store.NodeRequest, Err: bad})
	f.node("go-notify").Err = &store.FileError{Path: "/ws/go-notify/collection.yaml", Err: errors.New("bad")}
	m := plain(t, f)
	assert.Equal(t, "> ▾ ! go-notify", sidebar(m)[0])
	assert.Contains(t, requestPane(m), "/ws/go-notify/collection.yaml: bad")
	m = press(t, m, "j", "j", "j", "j", "j", "j", "j")
	assert.Equal(t, ">   !    broken", sidebar(m)[7])
	assert.Contains(t, requestPane(m), `/ws/orders-api/broken.yaml: yaml: line 3: \x1b[31mbad`)
	assert.NotContains(t, view(m), "\x1b")

	// opening it shows what loading it says
	f.fail["LoadRequest"] = bad
	m = press(t, m, "enter")
	assert.Contains(t, requestPane(m), "broken.yaml")
}

func TestOpenRequest(t *testing.T) {
	f := sampleFake()
	must(f.CreateRequest("go-notify", grpcReq("Pick", "dns:///api:443", "", "")))
	m := plain(t, f)
	assert.Equal(t, "Press enter on a request to open it.", strings.TrimSpace(requestPane(m)))
	assert.Contains(t, view(m), "No response yet.")

	m = press(t, m, "j", "j", "j", "j", "j", "j", "enter")
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/list-orders"), m.open.ref)
	assert.Equal(t, "List orders", m.open.req.Name)
	assert.Contains(t, lines(m)[1], "Request · List orders")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], " GET ▾       https://example.test/orders "), requestPane(m))

	m = press(t, m, "k", "k", "k", "k", "k", "enter")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], "  localhost:50051 "), requestPane(m))
	assert.Contains(t, lines(m)[1], "Request · Notify")
	m = press(t, m, "j", "enter")
	assert.True(t, strings.HasPrefix(paneLines(m)[0], "  dns:///api:443 "), requestPane(m))
	assert.Contains(t, paneLines(m)[0], "pick a method ctrl+s send")
	assert.Contains(t, lines(m)[1], "Request · Pick")

	// a request that fails to load shows why
	f.fail["LoadRequest"] = errors.New("gone")
	m = press(t, m, "k", "enter")
	assert.Equal(t, " gone", requestPane(m))
	assert.Equal(t, store.Ref("go-notify/notify"), m.open.ref)
}

func TestOpenRequestClosedWhenItGoes(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "j", "enter")
	require.NotNil(t, m.open)
	require.NoError(t, f.Delete("go-notify/notify"))
	m = send(t, m, reload(f, "", false, m.gen)).m
	assert.Nil(t, m.open)
	assert.Equal(t, "Press enter on a request to open it.", strings.TrimSpace(requestPane(m)))
}

func TestSanitisesNames(t *testing.T) {
	f := newFake()
	must(f.CreateCollection("c\x1b]0;pwned\x07"))
	must(f.CreateRequest("c\x1b]0;pwned\x07", restReq("e\x1b[2J\nn", "GE\x1bT", "https://x.test/\x1b[1m")))
	m := plain(t, f)
	v := view(m)
	assert.NotContains(t, v, "\x1b")
	assert.NotContains(t, v, "\x07")
	assert.Contains(t, v, `c\x1b]0;pwned\x07`)
	assert.Contains(t, v, `GE\x e\x1b[2J\nn`)
	m = press(t, m, "j", "enter")
	assert.Contains(t, lines(m)[1], `Request · e\x1b[2J\nn`)
	assert.Contains(t, requestPane(m), `GE\x1bT ▾   https://x.test/\x1b[1m`)
	assert.NotContains(t, view(m), "\x1b")
}

func TestSidebarScrollsToSelection(t *testing.T) {
	f := newFake()
	must(f.CreateCollection("big"))
	for i := range 40 {
		must(f.CreateRequest("big", restReq(fmt.Sprintf("req %02d", i), "GET", "")))
	}
	m := plain(t, f)
	assert.Len(t, sidebar(m), 26) // 28 rows less the border
	for range 30 {
		m = press(t, m, "j")
	}
	rows := sidebar(m)
	assert.Equal(t, ">   GET  req 29", rows[len(rows)-2], "the row under the cue below")
	assert.NotContains(t, rows[0], "big")
	for range 28 {
		m = press(t, m, "k")
	}
	assert.Equal(t, "  ↑ 2 more", sidebar(m)[0])
	assert.Equal(t, ">   GET  req 01", sidebar(m)[1])
	m = press(t, m, "k", "k")
	assert.Equal(t, "> ▾ big", sidebar(m)[0])

	// a smaller window keeps the selection in view
	m = press(t, m, "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j", "j")
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 24}).m
	rows = sidebar(m)
	assert.Equal(t, ">   GET  req 19", rows[len(rows)-2])
	assert.Len(t, rows, 20)
}

func TestScroll(t *testing.T) {
	for _, tt := range []struct{ offset, cursor, n, h, want int }{
		{0, 0, 10, 5, 0},
		{0, 7, 10, 5, 3},
		{4, 2, 10, 5, 2},
		{8, 9, 10, 5, 5},
		{3, 0, 2, 5, 0},
		{3, 3, 10, 0, 0},
	} {
		assert.Equal(t, tt.want, scroll(tt.offset, tt.cursor, tt.n, tt.h), "%+v", tt)
	}
}

func TestLongNamesTruncated(t *testing.T) {
	f := newFake()
	must(f.CreateCollection("c"))
	must(f.CreateRequest("c", restReq(strings.Repeat("長い名前", 10), "GET", "")))
	must(f.CreateRequest("c", restReq(strings.Repeat("x", 60), "GET", "")))
	m := plain(t, f)
	rows := sidebar(m)
	for _, r := range rows[1:] {
		assert.True(t, strings.HasSuffix(r, "…"), r)
		assert.LessOrEqual(t, displayWidth(r), m.layout.Sidebar.W-2)
	}
	for i, r := range lines(m) {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}
}

func TestTreeLoadError(t *testing.T) {
	f := sampleFake()
	f.fail["Tree"] = errors.New("cannot read /ws")
	m := plain(t, f)
	assert.Contains(t, footer(m), "cannot read /ws")
	assert.Contains(t, strings.Join(sidebar(m), " "), "No collections yet.")

	// a failed reload keeps what was there
	delete(f.fail, "Tree")
	m = plain(t, f)
	f.fail["Tree"] = errors.New("again")
	m = send(t, m, reload(f, "", false, m.gen)).m
	assert.Len(t, sidebar(m), 7)
	assert.Contains(t, footer(m), "again")
}

func TestSelectionColoured(t *testing.T) {
	m := start(t, Options{Backend: sampleFake()}, 100, 30)
	row := lines(m)[2]
	assert.Contains(t, row, "\x1b[")
	assert.Contains(t, row, ">")
}

// waitFor waits until the program has drawn want.
func waitFor(t *testing.T, tm *teatest.TestModel, want string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool { return bytes.Contains(b, []byte(want)) },
		teatest.WithDuration(10*time.Second), teatest.WithCheckInterval(5*time.Millisecond))
}

// finalView quits the program and returns its last view.
func finalView(t *testing.T, tm *teatest.TestModel) []byte {
	t.Helper()
	require.NoError(t, tm.Quit())
	m := tm.FinalModel(t, teatest.WithFinalTimeout(10*time.Second))
	return []byte(m.(Model).View().Content)
}

func TestGoldenEmptyWorkspace(t *testing.T) {
	tm := teatest.NewTestModel(t, New(Options{Backend: newFake(), NoColor: true}), teatest.WithInitialTermSize(100, 30))
	waitFor(t, tm, "collections")
	teatest.RequireEqualOutput(t, finalView(t, tm))
}

func TestGoldenTreeWithSelection(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	f.cfg.Environment = "local"
	tm := teatest.NewTestModel(t, New(Options{Backend: f, NoColor: true}), teatest.WithInitialTermSize(100, 30))
	waitFor(t, tm, "orders-api")
	tm.Type("jjjj")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	waitFor(t, tm, "https://example.test/orders/1")
	teatest.RequireEqualOutput(t, finalView(t, tm))
}

func TestReloadSelects(t *testing.T) {
	f := sampleFake()
	m := plain(t, f)
	m = send(t, m, reload(f, "orders-api/v1", false, m.gen)).m
	assert.Equal(t, store.Ref("orders-api/v1"), m.sel)
	assert.Nil(t, m.open)
	m = send(t, m, reload(f, "orders-api/list-orders", true, m.gen)).m
	assert.Equal(t, store.Ref("orders-api/list-orders"), m.sel)
	require.NotNil(t, m.open)
	assert.Equal(t, "List orders", m.open.req.Name)
}

func TestStaleOpenIgnored(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "go-notify/notify")
	next, first := m.Update(keyMsg("enter"))
	m = press(t, next.(Model), "down", "down", "down", "down", "enter")
	require.Equal(t, store.Ref("orders-api/list-orders"), m.open.ref)
	// the first load finishes last
	m = settle(t, m, first).m
	assert.Equal(t, store.Ref("orders-api/list-orders"), m.open.ref)
}

func TestEscClearsAKeptFilter(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "/")
	m = typeText(t, m, "get")
	m = press(t, m, "enter")
	require.False(t, m.filtering)
	require.Equal(t, store.Ref("orders-api/v1/get-order"), selectedRef(m))
	assert.Equal(t, " esc clear filter  enter open  n new  N new folder  / filter  H history  tab pane  ? help  q quit",
		trimRight(footer(m)))

	m = press(t, m, "esc")
	assert.Empty(t, m.filter)
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), selectedRef(m), "the selection stays on the same item")
	assert.Equal(t, []string{"  ▾ go-notify", "    gRPC Notify", "  ▾ orders-api", "    ▾ v1", ">     GET  Get order",
		"    GET  List orders", "    POST Create order"}, sidebar(m))
	assert.NotContains(t, footer(m), "esc clear filter")

	// the item stays selected and shown when its folder was collapsed
	m = press(t, m, "left", "left", "/")
	m = typeText(t, m, "get")
	m = press(t, m, "enter", "esc")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), selectedRef(m))
	assert.Contains(t, sidebar(m), ">     GET  Get order")

	// with no filter kept esc does nothing in the tree
	next, cmd := m.Update(keyMsg("esc"))
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))

	// at 80 columns the filter's key and help both stay
	narrow := press(t, start(t, Options{Backend: sampleFake(), NoColor: true}, 80, 24), "/", "g", "e", "t", "enter")
	assert.True(t, strings.HasPrefix(footer(narrow), " esc clear filter  enter open  "), footer(narrow))
	assert.Contains(t, footer(narrow), "  ? help")
}

func TestEscStopsALookUpBeforeItClearsTheFilter(t *testing.T) {
	m := openREST(t, grpcFake(), notifyRef)
	m = press(t, m, "shift+tab", "/", "n", "enter", "tab")
	next, _ := m.Update(keyMsg("ctrl+g"))
	m = press(t, next.(Model), "shift+tab")
	require.True(t, m.tmpl.on)
	m = press(t, m, "esc")
	assert.False(t, m.tmpl.on, "the look-up stops first")
	assert.Equal(t, "n", m.filter)
	m = press(t, m, "esc")
	assert.Empty(t, m.filter)

	// in the history esc still goes back to the collections
	h := press(t, plain(t, historyFake()), "/", "o", "enter", "H", "esc")
	assert.False(t, h.hist.on)
	assert.Equal(t, "o", h.filter, "the tree's filter is kept")
}

func TestFilterSelectsTheFirstMatch(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "/")
	m = typeText(t, m, "li")
	assert.Equal(t, store.Ref("orders-api/list-orders"), selectedRef(m), "while typing")
	assert.Equal(t, []string{" /li", "  ▾ orders-api", ">   GET  List orders"}, sidebar(m))
	m = press(t, m, "backspace", "backspace")
	m = typeText(t, m, "ORDER")
	assert.Equal(t, store.Ref("orders-api"), selectedRef(m), "the first row that matches itself")
	m = press(t, m, "backspace", "backspace", "backspace", "backspace", "backspace")
	assert.Equal(t, store.Ref("go-notify"), selectedRef(m), "it followed the text down to o; an empty filter moves nothing")
	m = typeText(t, m, "get")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), selectedRef(m))
	m = typeText(t, m, "zzz")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), selectedRef(m), "no match leaves the selection")
	m = press(t, m, "backspace", "backspace", "backspace", "enter")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), selectedRef(m), "after enter")
	assert.Equal(t, ">     GET  Get order", sidebar(m)[3])

	// a match inside a collapsed folder is selected too
	c := press(t, selectRef(t, plain(t, sampleFake()), "orders-api"), "left", "/")
	c = typeText(t, c, "create")
	assert.Equal(t, store.Ref("orders-api/create-order"), selectedRef(c))

	// and so is the match of pasted text
	p := paste(t, press(t, plain(t, sampleFake()), "/"), "create")
	assert.Equal(t, store.Ref("orders-api/create-order"), selectedRef(p))
}

func TestFolderMatchShowsItsContents(t *testing.T) {
	f := sampleFake()
	must(f.CreateFolder("orders-api", "errors"))
	must(f.CreateRequest("orders-api/errors", restReq("Boom", "GET", "https://example.test/boom")))
	must(f.CreateFolder("orders-api/errors", "deep"))
	must(f.CreateRequest("orders-api/errors/deep", restReq("Timeout", "GET", "https://example.test/slow")))
	m := press(t, plain(t, f), "/")
	m = typeText(t, m, "errors")
	assert.Equal(t, []string{" /errors", "  ▾ orders-api", ">   ▾ errors", "      ▾ deep", "        GET  Timeout",
		"      GET  Boom"}, sidebar(m))
	assert.Equal(t, store.Ref("orders-api/errors"), selectedRef(m))

	// what is not in the matching folder is still filtered
	m = press(t, m, "enter")
	assert.NotContains(t, strings.Join(sidebar(m), "\n"), "List orders")
}

func TestKeptFilterSaysHowToClear(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "/")
	m = typeText(t, m, "missing")
	assert.Equal(t, " /missing", sidebar(m)[0], "while typing the footer says it")
	m = press(t, m, "enter")
	assert.Equal(t, []string{" /missing  (esc clears)", " No matches."}, sidebar(m))
	assert.True(t, strings.HasPrefix(footer(m), " esc clear filter  N new collection  "), footer(m))
	assert.Equal(t, "> ▾ go-notify", sidebar(press(t, m, "esc"))[0])

	// a long filter is cut, not the way to clear it
	long := press(t, plain(t, sampleFake()), "/")
	long = press(t, typeText(t, long, "a very long filter indeed"), "enter")

	colour := press(t, start(t, Options{Backend: sampleFake()}, 100, 30), "/", "o", "enter")
	assert.Contains(t, view(colour), colour.st.dim.Render("  (esc clears)"))

	// where that would leave fewer than 12 cells of the text, the way to
	// clear it is said shorter
	assert.Equal(t, " /a very long f…  (esc)", sidebar(long)[0])
	wide := press(t, start(t, Options{Backend: sampleFake(), NoColor: true}, 160, 30), "/")
	wide = press(t, typeText(t, wide, "a very long filter indeed, longer than this"), "enter")
	assert.True(t, strings.HasSuffix(sidebar(wide)[0], "…  (esc clears)"), sidebar(wide)[0])
}

// TestLeftUnderAKeptFilterGoesToTheContainer checks that left on a folder
// the filter holds open selects its container, and records no collapse
// that would only show once the filter is cleared.
func TestLeftUnderAKeptFilterGoesToTheContainer(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "/", "g", "e", "t", "enter", "up")
	require.Equal(t, store.Ref("orders-api/v1"), selectedRef(m))
	m = press(t, m, "left")
	assert.Equal(t, store.Ref("orders-api"), selectedRef(m))
	m = press(t, m, "h")
	assert.Equal(t, store.Ref("orders-api"), selectedRef(m), "a collection has no container")
	before := view(m)
	assert.Equal(t, before, view(press(t, m, "enter")), "enter cannot close what the filter holds open")
	m = press(t, m, "esc")
	assert.Equal(t, []string{"  ▾ go-notify", "    gRPC Notify", "> ▾ orders-api", "    ▾ v1", "      GET  Get order",
		"    GET  List orders", "    POST Create order"}, sidebar(m), "nothing was collapsed")

	// inside a folder that matches, folders open and close as usual
	f := sampleFake()
	must(f.CreateFolder("orders-api/v1", "deep"))
	in := press(t, plain(t, f), "/", "v", "1", "enter", "down")
	require.Equal(t, store.Ref("orders-api/v1/deep"), selectedRef(in))
	assert.Contains(t, sidebar(press(t, in, "left")), ">     ▸ deep")
	assert.Contains(t, sidebar(press(t, in, "enter")), ">     ▸ deep")
}

func TestNewRequestStartsEditingTheURL(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api"), "n", "enter")
	m = typeText(t, m, "Fresh")
	m = press(t, m, "enter")
	require.NotNil(t, m.open)
	assert.Equal(t, PaneRequest, m.focus)
	assert.True(t, m.editing())
	m = typeText(t, m, "qax?")
	assert.Equal(t, "qax?", work(m).REST.URL)
	assert.Nil(t, m.dlg)
	assert.False(t, m.help)

	// a request opened from the sidebar is not put in edit mode
	m = press(t, m, "enter", "shift+tab")
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter")
	assert.False(t, m.editing())
	assert.Equal(t, PaneSidebar, m.focus)
}

func TestNewRequestStartsEditingTheTarget(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api"), "n", "g", "enter")
	m = typeText(t, m, "Fresh")
	m = press(t, m, "enter")
	assert.Equal(t, PaneRequest, m.focus)
	assert.True(t, m.editing())
	m = typeText(t, m, "qax?:1")
	assert.Equal(t, "qax?:1", work(m).GRPC.Target)
}

func TestNewRequestOpeningBehindTheExpandedResponse(t *testing.T) {
	m := press(t, selectRef(t, plain(t, sampleFake()), "orders-api"), "n", "enter")
	m = typeText(t, m, "Fresh")
	next, created := m.Update(keyMsg("enter"))
	m = press(t, next.(Model), "tab", "tab", "z")
	require.True(t, m.expanded)
	m = settle(t, m, created).m
	assert.False(t, m.expanded, "the request pane is shown again")
	assert.Equal(t, PaneRequest, m.focus)
	assert.True(t, m.editing())
}

func TestNewRequestThatCannotBeReadIsNotEdited(t *testing.T) {
	f := sampleFake()
	f.fail["LoadRequest"] = assert.AnError
	m := press(t, selectRef(t, plain(t, f), "orders-api"), "n", "enter")
	m = typeText(t, m, "Fresh")
	m = press(t, m, "enter")
	assert.False(t, m.editing())
	assert.Equal(t, PaneSidebar, m.focus)
}

// TestSidebarJumpKeys: g and home select the first row, G and end the
// last, and the page keys move a page of the list, in the tree and in the
// history; none of them is hinted in the footer.
func TestSidebarJumpKeys(t *testing.T) {
	f := newFake()
	must(f.CreateCollection("big"))
	for i := range 60 {
		must(f.CreateRequest("big", restReq(fmt.Sprintf("req %02d", i), "GET", "")))
	}
	m := plain(t, f)
	page := m.listHeight()
	require.Equal(t, 26, page)
	at := func(m Model) int { return m.cursor }
	for _, k := range []string{"G", "end"} {
		assert.Equal(t, 60, at(press(t, m, k)), k)
	}
	last := press(t, m, "G")
	rows := sidebar(last)
	assert.Equal(t, ">   GET  req 59", rows[len(rows)-1], "the last row is in view")
	for _, k := range []string{"g", "home"} {
		assert.Equal(t, 0, at(press(t, last, k)), k)
	}
	assert.Equal(t, "> ▾ big", sidebar(press(t, last, "g"))[0])
	assert.Equal(t, page, at(press(t, m, "pgdown")))
	assert.Equal(t, 2*page, at(press(t, m, "pgdown", "pgdown")))
	assert.Equal(t, 60, at(press(t, m, "pgdown", "pgdown", "pgdown")), "a page past the end stops at the last row")
	assert.Equal(t, 60-page, at(press(t, last, "pgup")))
	assert.Equal(t, 0, at(press(t, m, "pgdown", "pgup", "pgup")), "and at the first")

	empty := plain(t, newFake())
	for _, k := range []string{"g", "G", "home", "end", "pgup", "pgdown"} {
		assert.Equal(t, view(empty), view(press(t, empty, k)), "%s with no rows", k)
		for _, h := range m.hints() {
			assert.NotContains(t, hintKeys(t, h), k, "not hinted")
		}
	}
}

// TestHistoryJumpKeys: the same keys move in the history, over its entries.
func TestHistoryJumpKeys(t *testing.T) {
	f := sampleFake()
	for i := range 70 {
		at := time.Date(2026, 11, 30-i/40, 12, 59-i%40, 0, 0, time.UTC)
		f.history = append(f.history, restEntry(fmt.Sprint(i), "", "GET", fmt.Sprintf("https://example.test/%02d", i), at, 200))
	}
	m := press(t, plain(t, f), "H")
	page := m.historyHeight()
	for _, k := range []string{"G", "end"} {
		assert.Equal(t, 69, press(t, m, k).hist.cursor, k)
	}
	last := press(t, m, "G")
	assert.Contains(t, sidebar(last)[len(sidebar(last))-1], "/69")
	for _, k := range []string{"g", "home"} {
		assert.Equal(t, 0, press(t, last, k).hist.cursor, k)
	}
	assert.Contains(t, sidebar(press(t, last, "g"))[0], "2026-11-30", "the first entry's date is in view")
	assert.Equal(t, page, press(t, m, "pgdown").hist.cursor)
	assert.Equal(t, 69, press(t, m, "pgdown", "pgdown", "pgdown").hist.cursor)
	assert.Equal(t, 69-page, press(t, last, "pgup").hist.cursor)
	assert.Equal(t, 0, press(t, m, "pgdown", "pgup", "pgup").hist.cursor)

	// under a filter the keys keep to the entries shown
	few := press(t, typeText(t, press(t, m, "/"), "/0"), "enter")
	assert.Equal(t, 9, press(t, few, "G").hist.cursor, "/00 to /09")
	assert.Equal(t, 0, press(t, few, "G", "g").hist.cursor)

	// esc goes back to the collections
	assert.False(t, press(t, m, "esc").hist.on)
}
