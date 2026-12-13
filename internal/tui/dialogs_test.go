package tui

import (
	"errors"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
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
	assert.Contains(t, footer(m), "Nothing is selected. Press N to create a collection.")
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
	assert.Contains(t, view(m), `New folder in "My API"`)
	assert.Contains(t, view(m), "start the name with / to make a collection instead")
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
	assert.Contains(t, v, "> orders-api (current)")
	assert.Contains(t, v, "  go-notify")
	assert.Contains(t, v, "  orders-api / v1")
	m = press(t, m, "down", "j", "j", "up", "k", "k", "down")
	assert.Contains(t, view(m), "> go-notify")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "Move orders-api/list-orders go-notify")
	assert.Equal(t, store.Ref("go-notify/list-orders"), m.sel)
	assert.Equal(t, store.Ref("go-notify/list-orders"), m.open.ref)

	// a folder cannot go inside itself
	m = press(t, selectRef(t, m, "orders-api/v1"), "m")
	assert.Equal(t, []dest{{ref: "orders-api", label: "orders-api", current: true}, {ref: "go-notify", label: "go-notify"}},
		m.dlg.(moveDialog).dests)
	m = press(t, m, "down", "enter")
	assert.Contains(t, f.calls, "Move orders-api/v1 go-notify")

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
	assert.Contains(t, view(m), `Delete request "List orders"? This cannot be undone.`)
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
	assert.Contains(t, view(m), `Delete collection "orders-api" with its 1 folder and 1 request?`)
	m = press(t, m, "Y")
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
		{"CreateRequest", []string{"n", "enter", "x", "enter"}, store.ErrInvalidRef, "that name cannot be used"},
		{"CreateFolder", []string{"N", "x", "enter"}, store.ErrReservedName, "that name is reserved"},
		{"CreateCollection", []string{"N", "/", "x", "enter"}, store.ErrInvalidRef, "that name cannot be used"},
		{"Rename", []string{"r", "x", "enter"}, errors.New("disk \x1b[5mfull"), `disk \x1b[5mfull`},
		{"Duplicate", []string{"c"}, errors.New("nope"), "nope"},
		{"Move", []string{"m", "down", "enter"}, store.ErrExists, "something with that name already exists here"},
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

// TestATakenNameKeepsThePromptOpen: a name that is refused because another
// item has it leaves the prompt open with what was typed, as a blank name
// does, so that it can be changed.
func TestATakenNameKeepsThePromptOpen(t *testing.T) {
	for _, tt := range []struct {
		method string
		keys   []string
		typed  string
	}{
		{"CreateRequest", []string{"n", "enter", "x", "enter"}, "x"},
		{"CreateFolder", []string{"N", "x", "enter"}, "x"},
		{"CreateCollection", []string{"N", "/", "x", "enter"}, "x"},
		{"Rename", []string{"r", "ctrl+u", "x", "enter"}, "x"},
	} {
		f := sampleFake()
		f.fail[tt.method] = &store.TakenError{Name: "x"}
		m := selectRef(t, plain(t, f), "orders-api/list-orders")
		m = press(t, m, tt.keys...)
		require.IsType(t, promptDialog{}, m.dlg, tt.method)
		assert.Contains(t, m.dlg.(promptDialog).field.Value(), tt.typed, tt.method)
		assert.Contains(t, footer(m), `"x" already exists here`, tt.method)
		assert.False(t, m.busy, tt.method)
		// another name goes through
		delete(f.fail, tt.method)
		m = press(t, m, "y", "enter")
		assert.Nil(t, m.dlg, tt.method)
	}
	// a name another kind of failure refuses closes the prompt, as before
	f := sampleFake()
	f.fail["Rename"] = errors.New("disk full")
	m := press(t, selectRef(t, plain(t, f), "orders-api/list-orders"), "r", "x", "enter")
	assert.Nil(t, m.dlg)
}

// TestNamesAreTrimmed: white space around a name is not part of it, and a
// name of nothing else is no name.
func TestNamesAreTrimmed(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "N")
	m = typeText(t, m, "   ")
	m = press(t, m, "enter")
	assert.Contains(t, footer(m), typeAName)
	m = typeText(t, m, "q?  ")
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateFolder go-notify q?")
	f.calls = nil

	m = press(t, selectRef(t, m, "orders-api/list-orders"), "r", "ctrl+u")
	m = typeText(t, m, "  Fetch  ")
	_ = press(t, m, "enter")
	assert.Contains(t, f.calls, "Rename orders-api/list-orders Fetch")

	m = press(t, plain(t, withEnvs(sampleFake(), "local")), "ctrl+e", "ctrl+n")
	m = typeText(t, m, "  staging ")
	m = press(t, m, "enter")
	require.IsType(t, envEditor{}, m.dlg)
	assert.Equal(t, "staging", m.dlg.(envEditor).name)
}

// TestCollectionNameAfterASlashIsTrimmed: spaces around the name of the
// collection a folder prompt asks for are not part of it, and a name of
// nothing else is no name.
func TestCollectionNameAfterASlashIsTrimmed(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "N")
	m = typeText(t, m, "/   ")
	m = press(t, m, "enter")
	assert.Contains(t, footer(m), typeAName)
	m = typeText(t, m, "spaced  ")
	_ = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateCollection spaced")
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
	assert.True(t, confirmQuit(t, m, "ctrl+c").quit)

	// a window too small ignores q while a field is being edited
	small := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.False(t, send(t, small, keyMsg("q")).quit)
	assert.True(t, confirmQuit(t, send(t, plain(t, f), tea.WindowSizeMsg{Width: 60, Height: 20}).m, "q").quit)
	filtering := send(t, press(t, plain(t, f), "/"), tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.False(t, send(t, filtering, keyMsg("q")).quit)
	for _, k := range []string{"n", "m", "d"} {
		m := press(t, selectRef(t, plain(t, f), "orders-api/list-orders"), k)
		require.NotNil(t, m.dlg)
		small := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
		assert.True(t, confirmQuit(t, small, "q").quit, "%s dialog", k)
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
			assert.Contains(t, v, "Delete "+typ+` "nnn`, "%v %s", size, typ)
			assert.Contains(t, v, `n…"? `, "%v %s: the name is cut to keep the question mark in view", size, typ)
			assert.Contains(t, v, "│ This cannot be undone.", "%v %s", size, typ)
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

// fullFake is a workspace whose collection api holds 2 folders and 18
// requests, some of them in the folders, after an empty collection and one
// with a folder that holds a request.
func fullFake() *fakeBackend {
	f := newFake()
	must(f.CreateCollection("empty"))
	must(f.CreateCollection("one"))
	must(f.CreateFolder("one", "only"))
	must(f.CreateRequest("one/only", restReq("Get order", "GET", "https://x")))
	must(f.CreateCollection("api"))
	must(f.CreateFolder("api", "v1"))
	must(f.CreateFolder("api/v1", "admin"))
	for i := range 18 {
		parent := []store.Ref{"api", "api/v1", "api/v1/admin"}[i%3]
		must(f.CreateRequest(parent, restReq(fmt.Sprintf("r%d", i), "GET", "https://x")))
	}
	f.calls = nil
	return f
}

func TestDeleteQuestionCountsContents(t *testing.T) {
	m := start(t, Options{Backend: fullFake(), NoColor: true}, 120, 30)
	for ref, want := range map[store.Ref]string{
		"api":                `Delete collection "api" with its 2 folders and 18 requests? This cannot be undone.`,
		"api/v1":             `Delete folder "v1" with its 1 folder and 12 requests? This cannot be undone.`,
		"api/v1/admin":       `Delete folder "admin" with its 6 requests? This cannot be undone.`,
		"one":                `Delete collection "one" with its 1 folder and 1 request? This cannot be undone.`,
		"one/only":           `Delete folder "only" with its 1 request? This cannot be undone.`,
		"empty":              `Delete collection "empty"? This cannot be undone.`,
		"one/only/get-order": `Delete request "Get order"? This cannot be undone.`,
	} {
		asked := press(t, selectRef(t, m, ref), "d")
		assert.Contains(t, view(asked), "│ "+want, "%s: on one line when there is room", ref)
	}

	// a folder that holds only folders
	f := fullFake()
	must(f.CreateFolder("empty", "a"))
	must(f.CreateFolder("empty", "b"))
	m = press(t, selectRef(t, plain(t, f), "empty"), "d")
	assert.Contains(t, view(m), `Delete collection "empty" with its 2 folders? This cannot be undone.`)

	// in a narrower window the question takes more lines, breaking between its parts
	m = press(t, selectRef(t, start(t, Options{Backend: fullFake(), NoColor: true}, 80, 24), "api"), "d")
	_, body := m.dlg.view(m.st, m.dialogBoxWidth()-2)
	assert.Equal(t, []string{"", ` Delete collection "api" with its 2 folders and 18 requests?`, " This cannot be undone.", "",
		" Y delete everything   n cancel"}, body)
	_, body = m.dlg.view(m.st, 40)
	assert.Equal(t, []string{"", ` Delete collection "api"`, " with its 2 folders and 18 requests?", " This cannot be undone.", "",
		" Y delete everything   n cancel"}, body)
}

func TestNonEmptyContainerNeedsCapitalY(t *testing.T) {
	f := fullFake()
	m := press(t, selectRef(t, plain(t, f), "api"), "d")
	assert.Equal(t, " Y delete everything  n cancel", trimRight(footer(m)))
	assert.Contains(t, view(m), "│ Y delete everything   n cancel")
	assert.NotContains(t, view(m), "shift+y")
	still := press(t, m, "y")
	require.NotNil(t, still.dlg, "y does not delete, and the dialog stays")
	assert.Contains(t, view(still), "│ Press Y (shift+y) to delete everything.")
	assert.Equal(t, view(still), view(press(t, still, "y")), "however often")
	assert.Zero(t, count(f.calls, "Delete"))
	assert.Nil(t, press(t, still, "n").dlg)
	assert.Nil(t, press(t, still, "esc").dlg, "any other key cancels")
	assert.Zero(t, count(f.calls, "Delete"))
	gone := press(t, still, "Y")
	assert.Nil(t, gone.dlg)
	assert.Contains(t, f.calls, "Delete api")

	// an empty container, like a request, takes y; Y is any other key there
	for _, ref := range []store.Ref{"empty", "one/only/get-order"} {
		f := fullFake()
		m := press(t, selectRef(t, plain(t, f), ref), "d")
		assert.Equal(t, " y delete  n cancel", trimRight(footer(m)), ref)
		assert.Nil(t, press(t, m, "Y").dlg)
		assert.Zero(t, count(f.calls, "Delete"), ref)
		press(t, m, "y")
		assert.Contains(t, f.calls, "Delete "+string(ref))
	}
}

// TestMoveMarksTheCurrentFolder: the move dialog lists where the item is
// now first, says so, and starts on it; choosing it closes the dialog and
// changes nothing.
func TestMoveMarksTheCurrentFolder(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/v1/get-order")
	before := sidebar(m)
	m = press(t, m, "m")
	d := m.dlg.(moveDialog)
	assert.Equal(t, []dest{{ref: "orders-api/v1", label: "orders-api / v1", current: true}, {ref: "go-notify", label: "go-notify"},
		{ref: "orders-api", label: "orders-api"}}, d.dests)
	assert.Zero(t, d.cursor)
	box := trimAll(m.dialogBox())
	assert.Equal(t, "│ > orders-api / v1 (current)", strings.TrimRight(strings.TrimSuffix(box[2], "│"), " "))
	assert.Equal(t, "│   go-notify", strings.TrimRight(strings.TrimSuffix(box[3], "│"), " "))
	assert.Equal(t, 1, strings.Count(dialogText(m), "(current)"))

	f.calls = nil
	m = press(t, m, "enter")
	assert.Nil(t, m.dlg)
	assert.Empty(t, f.calls, "nothing is moved, and nothing read again")
	assert.Equal(t, before, sidebar(m))
	assert.Empty(t, m.message)
	assert.False(t, m.busy)

	// the mark is there with colour too, dimmed, and a long path keeps it
	colour := press(t, selectRef(t, start(t, Options{Backend: f}, 100, 30), "orders-api/v1/get-order"), "m")
	assert.Contains(t, ansi.Strip(dialogText(colour)), "> orders-api / v1 (current)")
	assert.NotContains(t, dialogText(colour), "v1 (current)", "the mark is in another colour than the name")
	long := newFake()
	must(long.CreateCollection(strings.Repeat("collection ", 8)))
	must(long.CreateRequest(store.Ref(fakeSlug(strings.Repeat("collection ", 8))), restReq("R", "GET", "")))
	wide := press(t, press(t, plain(t, long), "down"), "m")
	require.IsType(t, moveDialog{}, wide.dlg)
	row := wide.dialogBox()[2]
	assert.True(t, strings.HasSuffix(strings.TrimRight(strings.TrimSuffix(row, "│"), " "), "… (current)"), row)
	assert.Equal(t, displayWidth(wide.dialogBox()[0]), displayWidth(row))

	// something whose container is not listed has no current destination
	assert.Equal(t, []dest{{ref: "a"}}, currentFirst([]dest{{ref: "a"}}, "gone"))
}

// TestFolderPromptExplainsCollections: the prompt for a new folder names
// the collection or folder it goes in and says how to make a collection
// instead; with nothing selected it is the prompt for a collection.
func TestFolderPromptExplainsCollections(t *testing.T) {
	m := press(t, selectRef(t, plain(t, sampleFake()), "orders-api/v1/get-order"), "N")
	box := trimAll(m.dialogBox())
	assert.True(t, strings.HasPrefix(box[0], `┌─ New folder in "v1" ─`), box[0])
	assert.Equal(t, []string{"│ start the name with / to make a collection instead   │", "│ enter create · esc cancel                            │"},
		box[len(box)-3:len(box)-1])
	assert.Equal(t, " enter create  esc cancel", trimRight(footer(m)))
	assert.True(t, strings.HasPrefix(press(t, selectRef(t, plain(t, sampleFake()), "orders-api"), "N").dialogBox()[0],
		`┌─ New folder in "orders-api" ─`))

	empty := press(t, plain(t, newFake()), "N")
	box = trimAll(empty.dialogBox())
	assert.True(t, strings.HasPrefix(box[0], "┌─ New collection ─"), box[0])
	assert.NotContains(t, dialogText(empty), "start the name with")
	assert.Equal(t, " enter create  esc cancel", trimRight(footer(empty)))

	// the footer's hint for N says what it makes
	assert.Contains(t, plain(t, sampleFake()).hints(), "N new folder")
	assert.Contains(t, plain(t, newFake()).hints(), "N new collection")

	// a new request is created too; a rename is confirmed
	assert.Equal(t, " enter create  esc cancel", trimRight(footer(press(t, plain(t, sampleFake()), "n", "enter"))))
	assert.Equal(t, " enter confirm  esc cancel", trimRight(footer(press(t, plain(t, sampleFake()), "r"))))

	// what follows the slash is the collection's name: with none, nothing
	// is created
	for typed, call := range map[string]string{"/": "", "/   ": "", " / ": "", "//x": "CreateCollection /x", " /x": "CreateCollection x",
		"/ y": "CreateCollection y"} {
		for _, fake := range []*fakeBackend{sampleFake(), newFake()} {
			m = press(t, typeText(t, press(t, plain(t, fake), "N"), typed), "enter")
			if call == "" {
				assert.Equal(t, " Type a name first", trimRight(footer(m))[:18], "%q", typed)
				assert.NotNil(t, m.dlg, "%q: the prompt stays", typed)
				assert.NotContains(t, strings.Join(fake.calls, "\n"), "Create", "%q: nothing is created", typed)
				continue
			}
			assert.Contains(t, fake.calls, call, "%q", typed)
		}
	}

	// a name that could carry a sequence to the terminal is made safe
	f := newFake()
	must(f.CreateCollection("a\x1b[2Jb"))
	assert.NotContains(t, view(press(t, plain(t, f), "N")), "\x1b[2J")
}

// withHistory is the sample workspace with history of orders-api only.
func withHistory() *fakeBackend {
	f := sampleFake()
	f.history = []core.HistoryEntry{restEntry("1", "List orders", "GET", "https://example.test/orders", time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC), 200)}
	return f
}

// TestDeleteCollectionSaysItsHistory: a collection takes its history with
// it, and the question says so when it has any.
func TestDeleteCollectionSaysItsHistory(t *testing.T) {
	for _, c := range []struct {
		folders, requests int
		want              []string
	}{
		{2, 5, []string{`Delete collection "x"`, "with its 2 folders, 5 requests and its history?", cannotUndo}},
		{0, 5, []string{`Delete collection "x"`, "with its 5 requests and its history?", cannotUndo}},
		{1, 0, []string{`Delete collection "x"`, "with its 1 folder and its history?", cannotUndo}},
		{0, 0, []string{`Delete collection "x" and its history?`, cannotUndo}},
	} {
		d := confirmDialog{name: "x", typ: store.NodeCollection, folders: c.folders, requests: c.requests, history: true}
		assert.Equal(t, c.want, d.sentences("x"))
		assert.True(t, d.full())
	}

	f := withHistory()
	m := start(t, Options{Backend: f, NoColor: true}, 120, 30)
	m = press(t, selectRef(t, m, "orders-api"), "d")
	assert.Contains(t, f.calls, "CollectionHistoryCount orders-api")
	assert.Contains(t, view(m), `│ Delete collection "orders-api" with its 1 folder, 3 requests and its history? This cannot be undone.`)

	m = press(t, selectRef(t, press(t, m, "n"), "go-notify"), "d")
	assert.Contains(t, view(m), `│ Delete collection "go-notify" with its 1 request? This cannot be undone.`, "it has no history")
}

func TestDeleteEmptyCollectionWithHistoryNeedsY(t *testing.T) {
	f := withHistory()
	f.history[0].Ref = "empty/gone"
	must(f.CreateCollection("empty"))
	m := press(t, selectRef(t, plain(t, f), "empty"), "d")
	assert.Contains(t, view(m), `Delete collection "empty" and its history? This cannot be undone.`)
	assert.Equal(t, dialogHints("delete-all"), m.footerHints())
	m = press(t, m, "y")
	assert.Contains(t, view(m), needCapital)
	assert.Zero(t, count(f.calls, "Delete empty"))
	m = press(t, m, "Y")
	assert.Equal(t, 1, count(f.calls, "Delete empty"))
}

// TestDeleteCollectionCountFails: when the history cannot be counted the
// question says it goes, so that it never says less than is deleted.
func TestDeleteCollectionCountFails(t *testing.T) {
	f := sampleFake()
	f.fail["CollectionHistoryCount"] = errors.New("boom")
	m := press(t, selectRef(t, start(t, Options{Backend: f, NoColor: true}, 120, 30), "go-notify"), "d")
	assert.Contains(t, view(m), `Delete collection "go-notify" with its 1 request and its history?`)
}

// TestDeleteCollectionCountArrivesLate: the count asks nothing when the
// selection has moved or another question is open, and d does nothing
// while it is counted.
func TestDeleteCollectionCountArrivesLate(t *testing.T) {
	f := withHistory()
	m := selectRef(t, plain(t, f), "orders-api")
	next, counting := m.Update(keyMsg("d"))
	m = next.(Model)
	require.Nil(t, m.dlg, "asked once it is counted")

	again, cmd := m.Update(keyMsg("d"))
	assert.Nil(t, cmd, "already counting")
	assert.Nil(t, again.(Model).dlg)

	moved := settle(t, press(t, m, "down"), counting).m
	assert.Nil(t, moved.dlg)
	moved = press(t, moved, "d")
	assert.NotNil(t, moved.dlg, "d works again")

	asked := settle(t, m.ask(quitDialog{}), counting).m
	assert.IsType(t, quitDialog{}, asked.dlg)

	m = settle(t, m, counting).m
	assert.IsType(t, confirmDialog{}, m.dlg)
}

func TestDeleteFolderDoesNotCount(t *testing.T) {
	f := withHistory()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1"), "d")
	assert.IsType(t, confirmDialog{}, m.dlg)
	assert.Zero(t, count(f.calls, "CollectionHistoryCount"))
	assert.NotContains(t, view(m), "history?")
}

// TestDeleteCollectionHistoryKept: when the collection is deleted and its
// history cannot be, the collection is gone from the tree and the bottom
// line says what stayed.
func TestDeleteCollectionHistoryKept(t *testing.T) {
	f := withHistory()
	f.deleteErr = &store.HistoryKeptError{Err: errors.New("history/2026-11-29.jsonl: permission denied")}
	m := press(t, selectRef(t, plain(t, f), "orders-api"), "d", "Y")
	assert.Equal(t, []string{"  ▾ go-notify", ">   gRPC Notify"}, sidebar(m))
	assert.Equal(t, `Collection "orders-api" was deleted, but its history could not be: history/2026-11-29.jsonl: permission denied`, m.passing)
	assert.Contains(t, footerNote(m), `Collection "orders-api" was deleted, but its history could not be: `)
}
