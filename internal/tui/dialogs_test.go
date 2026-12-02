package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// selectRef moves the selection down until ref is selected.
func selectRef(t *testing.T, m Model, ref store.Ref) Model {
	t.Helper()
	m = press(t, m, "up", "up", "up", "up", "up", "up", "up", "up", "up", "up")
	for range 20 {
		if m.sel == ref {
			return m
		}
		m = press(t, m, "down")
	}
	t.Fatalf("%s not in the sidebar", ref)
	return m
}

func TestNewRequestFlow(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	m = press(t, m, "n")
	require.IsType(t, kindDialog{}, m.dlg)
	assert.Contains(t, view(m), "[ REST ]")
	m = press(t, m, "right")
	assert.Contains(t, view(m), "[ gRPC ]")
	m = press(t, m, "left")
	assert.Contains(t, view(m), "[ REST ]")
	m = press(t, m, "g", "r", "x", "enter")
	require.IsType(t, promptDialog{}, m.dlg)
	assert.Contains(t, view(m), "New REST request")
	m = typeText(t, m, "New one")
	m = press(t, m, "enter")

	assert.Nil(t, m.dlg)
	assert.Contains(t, f.calls, "CreateRequest orders-api New one rest")
	assert.Equal(t, store.Ref("orders-api/new-one"), m.sel)
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/new-one"), m.open.ref)

	// inside the selected folder, as gRPC
	m = selectRef(t, press(t, m, "enter", "shift+tab"), "orders-api/v1")
	m = press(t, m, "n", "g", "enter")
	assert.Contains(t, view(m), "New gRPC request")
	m = typeText(t, m, "Ping")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateRequest orders-api/v1 Ping grpc")
	assert.Equal(t, store.Ref("orders-api/v1/ping"), m.sel)

	// esc cancels either step, and an empty name is not sent
	f.calls = nil
	m = press(t, m, "enter", "shift+tab", "n", "esc")
	assert.Nil(t, m.dlg)
	m = press(t, m, "n", "enter", "enter", "space", "enter", "esc")
	assert.Nil(t, m.dlg)
	assert.Empty(t, f.calls)
}

func TestNewRequestNeedsACollection(t *testing.T) {
	m := press(t, plain(t, newFake()), "n")
	assert.Nil(t, m.dlg)
	assert.Contains(t, footer(m), "create a collection first (N)")
}

func TestNewFolderAndCollection(t *testing.T) {
	f := newFake()
	m := plain(t, f)
	f.calls = nil
	m = press(t, m, "N")
	assert.Contains(t, view(m), "New collection")
	m = typeText(t, m, "My API")
	m = press(t, m, "enter")
	assert.Equal(t, []string{"CreateCollection My API", "Tree"}, f.calls)
	assert.Equal(t, store.Ref("my-api"), m.sel)

	m = press(t, m, "N")
	assert.Contains(t, view(m), "New folder")
	assert.Contains(t, view(m), "start with / for a collection")
	m = typeText(t, m, "v2")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateFolder my-api v2")
	assert.Equal(t, store.Ref("my-api/v2"), m.sel)

	// with a request selected the folder goes in its container
	must(f.CreateRequest("my-api", restReq("R", "GET", "")))
	m = send(t, m, reload(f, "my-api/r", false, m.gen)).m
	m = press(t, m, "N")
	m = typeText(t, m, "v3")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateFolder my-api v3")

	// a leading / makes a collection
	m = press(t, m, "N")
	m = typeText(t, m, "/Other")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateCollection Other")
	assert.Equal(t, store.Ref("other"), m.sel)
}

func TestRenameFlow(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	m = press(t, m, "enter", "r")
	assert.Contains(t, view(m), "> List orders ")
	assertCursorAfter(t, m, "> List orders", "List orders")
	m = press(t, m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "all")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "Rename orders-api/list-orders List all")
	assert.Equal(t, store.Ref("orders-api/list-all"), m.sel)
	// the open request follows
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/list-all"), m.open.ref)
	assert.Equal(t, "List all", m.open.req.Name)

	// a container keeps its children
	m = selectRef(t, m, "orders-api/v1")
	m = press(t, m, "r", "backspace", "backspace")
	m = typeText(t, m, "Version 1")
	m = press(t, m, "enter")
	assert.Equal(t, store.Ref("orders-api/version-1"), m.sel)
	assert.Contains(t, sidebar(m), "      GET  Get order")
	assert.NotNil(t, m.open, "a request outside the renamed folder stays open")

	f.calls = nil
	m = press(t, m, "r", "esc")
	assert.Nil(t, m.dlg)
	assert.Empty(t, f.calls)
}

func TestDuplicate(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	m = press(t, m, "c")
	assert.Contains(t, f.calls, "Duplicate orders-api/list-orders")
	assert.Equal(t, store.Ref("orders-api/list-orders-copy"), m.sel)
	assert.Contains(t, sidebar(m), ">   GET  List orders c…")

	f.calls = nil
	m = press(t, selectRef(t, m, "orders-api"), "c")
	assert.Empty(t, f.calls)
	assert.Contains(t, footer(m), "only requests can be duplicated")
}

func TestMoveFlow(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	m = press(t, m, "enter", "m")
	require.IsType(t, moveDialog{}, m.dlg)
	v := view(m)
	assert.Contains(t, v, `Move "List orders" to`)
	assert.Contains(t, v, "> go-notify")
	assert.Contains(t, v, "  orders-api / v1")
	m = press(t, m, "down", "j", "j", "up", "k", "k")
	assert.Contains(t, view(m), "> go-notify")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "Move orders-api/list-orders go-notify")
	assert.Equal(t, store.Ref("go-notify/list-orders"), m.sel)
	assert.Equal(t, store.Ref("go-notify/list-orders"), m.open.ref)

	// a folder cannot go inside itself
	m = press(t, selectRef(t, m, "orders-api/v1"), "m")
	assert.Equal(t, []dest{{ref: "go-notify", label: "go-notify"}, {ref: "orders-api", label: "orders-api"}},
		m.dlg.(moveDialog).dests)
	m = press(t, m, "down", "enter")
	assert.Contains(t, f.calls, "Move orders-api/v1 orders-api")

	f.calls = nil
	m = press(t, m, "m", "esc")
	assert.Nil(t, m.dlg)
	assert.Empty(t, f.calls)

	m = press(t, selectRef(t, m, "go-notify"), "m")
	assert.Nil(t, m.dlg)
	assert.Contains(t, footer(m), "collections cannot be moved")
}

func TestMoveListScrolls(t *testing.T) {
	f := newFake()
	must(f.CreateCollection("c"))
	must(f.CreateRequest("c", restReq("r", "GET", "")))
	for _, n := range []string{"a", "b", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n"} {
		must(f.CreateFolder("c", n))
	}
	m := press(t, selectRef(t, plain(t, f), "c/r"), "m")
	for range 13 {
		m = press(t, m, "down")
	}
	v := view(m)
	assert.Contains(t, v, "> c / n")
	assert.NotContains(t, v, "  c / a")
}

func TestDeleteNeedsConfirmation(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	before := view(m)
	m = press(t, m, "d")
	assert.Contains(t, view(m), `Delete "List orders"? y/n`)
	m = press(t, m, "n")
	assert.Nil(t, m.dlg)
	assert.Equal(t, before, view(m))
	m = press(t, m, "d", "esc", "d", "enter")
	assert.Equal(t, before, view(m))
	assert.NotContains(t, strings.Join(f.calls, ","), "Delete")

	m = press(t, m, "d", "y")
	assert.Contains(t, f.calls, "Delete orders-api/list-orders")
	assert.Equal(t, store.Ref("orders-api/create-order"), m.sel, "the next row is selected")

	m = press(t, m, "d", "y")
	assert.Equal(t, store.Ref("orders-api/v1/get-order"), m.sel, "the last row selects the one above")

	m = press(t, selectRef(t, m, "orders-api"), "d")
	assert.Contains(t, view(m), `Delete "orders-api" and everything in it? y/n`)
	m = press(t, m, "y")
	assert.Equal(t, []string{"  ▾ go-notify", ">   gRPC Notify"}, sidebar(m))
}

func TestOpenRequestDeleted(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "go-notify/notify"), "enter", "d", "y")
	assert.Nil(t, m.open)
}

func TestSidebarActionsNeedASelection(t *testing.T) {
	f := newFake()
	m := plain(t, f)
	for _, k := range []string{"r", "c", "m", "d"} {
		next, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Nil(t, next.(Model).dlg, k)
	}
}

func TestFailedChangeLeavesStateUnchanged(t *testing.T) {
	for _, tt := range []struct {
		method string
		keys   []string
		err    error
		want   string
	}{
		{"CreateRequest", []string{"n", "enter", "x", "enter"}, store.ErrExists, "something with that name already exists here"},
		{"CreateFolder", []string{"N", "x", "enter"}, store.ErrReservedName, "that name is reserved"},
		{"CreateCollection", []string{"N", "/", "x", "enter"}, store.ErrInvalidRef, "that name cannot be used"},
		{"Rename", []string{"r", "x", "enter"}, errors.New("disk \x1b[5mfull"), `disk \x1b[5mfull`},
		{"Duplicate", []string{"c"}, errors.New("nope"), "nope"},
		{"Move", []string{"m", "enter"}, store.ErrExists, "something with that name already exists here"},
		{"Delete", []string{"d", "y"}, errors.New("busy"), "busy"},
	} {
		f := sampleFake()
		f.fail[tt.method] = tt.err
		m := selectRef(t, plain(t, f), "orders-api/list-orders")
		f.calls = nil
		before := sidebar(m)
		m = press(t, m, tt.keys...)
		assert.Nil(t, m.dlg, tt.method)
		assert.Equal(t, before, sidebar(m), tt.method)
		assert.Equal(t, store.Ref("orders-api/list-orders"), m.sel, tt.method)
		assert.Contains(t, footer(m), tt.want, tt.method)
		assert.NotContains(t, view(m), "\x1b", tt.method)
		assert.NotContains(t, f.calls, "Tree", tt.method)
	}
}

func TestLetterKeysIgnoredWhileEditing(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "N")
	m = typeText(t, m, "qnNrcmd?/jkhl")
	m = press(t, m, "tab", "shift+tab", "up", "down")
	require.IsType(t, promptDialog{}, m.dlg)
	assert.Equal(t, "qnNrcmd?/jkhl", m.dlg.(promptDialog).field.Value())
	assert.Equal(t, PaneSidebar, m.focus)
	assert.False(t, m.help)
	assert.Equal(t, store.Ref("go-notify"), m.sel)
	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit)

	// a window too small ignores q while a field is being edited
	small := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.False(t, send(t, small, keyMsg("q")).quit)
	assert.True(t, send(t, send(t, plain(t, f), tea.WindowSizeMsg{Width: 60, Height: 20}).m, keyMsg("q")).quit)
	filtering := send(t, press(t, plain(t, f), "/"), tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.False(t, send(t, filtering, keyMsg("q")).quit)
	for _, k := range []string{"n", "m", "d"} {
		m := press(t, selectRef(t, plain(t, f), "orders-api/list-orders"), k)
		require.NotNil(t, m.dlg)
		small := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
		assert.True(t, send(t, small, keyMsg("q")).quit, "%s dialog", k)
	}
}

func TestLongPromptShowsItsEnd(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "N")
	m = typeText(t, m, strings.Repeat("a", 80)+"END")
	v := view(m)
	assert.Contains(t, v, "aEND ")
	assert.Contains(t, v, "> aaaa")
	assertCursorAfter(t, m, "> aaaa", "aEND")
	for i, r := range lines(m) {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}
}

func TestResizeWhileDialogOpenDoesNotPanic(t *testing.T) {
	for _, keys := range [][]string{{"n"}, {"n", "enter"}, {"N"}, {"r"}, {"m"}, {"d"}, {"?"}} {
		m := selectRef(t, plain(t, sampleFake()), "orders-api/list-orders")
		m = press(t, m, keys...)
		for _, size := range [][2]int{{0, 0}, {1, 1}, {80, 24}, {79, 30}, {200, 60}, {100, 30}} {
			m = send(t, m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}).m
			v := view(m)
			if size[0] >= 80 {
				rows := strings.Split(v, "\n")
				require.Len(t, rows, size[1])
				for i, r := range rows {
					assert.Equal(t, size[0], displayWidth(r), "%v row %d", keys, i)
				}
				assertCentred(t, rows, size[0])
			}
		}
		assert.True(t, m.dlg != nil || m.help, "%v", keys)
	}
}

// assertCentred checks that the overlay's top-left corner is in the middle
// of the window. The panes' own corners, at the left of the sidebar and of
// the request pane, are not the overlay's.
func assertCentred(t *testing.T, rows []string, width int) {
	t.Helper()
	panes := ComputeLayout(width, len(rows), false)
	for y, r := range rows {
		for x := 0; x < width; x++ {
			if cut(r, x, x+1) != "┌" || x == panes.Sidebar.X || x == panes.Request.X {
				continue
			}
			rest := cut(r, x, width)
			boxW := displayWidth(rest[:strings.Index(rest, "┐")+len("┐")])
			assert.InDelta(t, (width-boxW)/2, x, 1)
			assert.InDelta(t, len(rows)/2, y+countBoxRows(rows, y, x)/2, 1)
			return
		}
	}
	t.Fatal("no overlay")
}

func countBoxRows(rows []string, y, col int) int {
	n := 0
	for ; y+n < len(rows); n++ {
		if strings.HasPrefix(cut(rows[y+n], col, col+1), "└") {
			return n + 1
		}
	}
	return n
}

func TestDialogsInColour(t *testing.T) {
	m := selectRef(t, start(t, Options{Backend: sampleFake()}, 100, 30), "orders-api/list-orders")
	for _, keys := range [][]string{{"n"}, {"n", "enter"}, {"m"}, {"d"}} {
		v := view(press(t, m, keys...))
		assert.Contains(t, v, "\x1b[", "%v", keys)
	}
}

func TestDeleteChoiceVisibleForLongNames(t *testing.T) {
	long := strings.Repeat("n", 300)
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, typ := range []string{"request", "folder"} {
			f := newFake()
			must(f.CreateCollection("c"))
			ref := store.Ref("c/" + long)
			if typ == "request" {
				must(f.CreateRequest("c", restReq(long, "GET", "")))
			} else {
				must(f.CreateFolder("c", long))
			}
			m := start(t, Options{Backend: f, NoColor: true}, size[0], size[1])
			m = press(t, selectRef(t, m, ref), "d")
			v := view(m)
			assert.Contains(t, v, "│ y delete   n cancel", "%v %s", size, typ)
			want := `"? y/n`
			if typ == "folder" {
				want = `" and everything in it? y/n`
			}
			assert.Contains(t, v, `Delete "nnn`, "%v %s", size, typ)
			assert.Contains(t, v, `n…`+want, "%v %s", size, typ)
			for i, r := range lines(m) {
				assert.Equal(t, size[0], displayWidth(r), "row %d", i)
			}
			assert.Equal(t, 0, count(f.calls, "Delete"))
			press(t, m, "y")
			assert.Equal(t, 1, count(f.calls, "Delete"))
		}
	}
}

func TestRenameConfirmedUnchangedDoesNothing(t *testing.T) {
	for _, name := range []string{"c\x1b]0;pwned\x07", "Plain name"} {
		f := newFake()
		must(f.CreateCollection(name))
		m := selectRef(t, plain(t, f), store.Ref(fakeSlug(name)))
		f.calls = nil
		before := view(m)
		next, cmd := press(t, m, "r").Update(keyMsg("enter"))
		m = next.(Model)
		assert.Nil(t, cmd, "%q", name)
		assert.Nil(t, m.dlg, "%q", name)
		assert.False(t, m.busy, "%q", name)
		assert.Empty(t, f.calls, "%q", name)
		assert.Equal(t, store.Ref(fakeSlug(name)), m.sel, "%q", name)
		assert.Equal(t, before, view(m), "%q", name)
	}
}

func TestRenameSubmitsTheEditedText(t *testing.T) {
	f := newFake()
	must(f.CreateCollection("c\x1b]0;pwned\x07"))
	m := selectRef(t, plain(t, f), "c\x1b]0;pwned\x07")
	f.calls = nil
	press(t, m, "r", "backspace", "enter")
	assert.Equal(t, []string{`Rename c` + "\x1b" + `]0;pwned` + "\x07" + ` c\x1b]0;pwned\x0`, "Tree"}, f.calls)
}
