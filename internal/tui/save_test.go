package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// setURL edits the URL of the open request to url, leaving the request
// pane focused and not editing.
func setURL(t *testing.T, m Model, url string) Model {
	t.Helper()
	for f := m.open.ed.focus; f != 1; f = m.open.ed.focus {
		if f == 0 {
			m = press(t, m, "right")
		} else {
			m = press(t, m, "up")
		}
	}
	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, url)
	return press(t, m, "enter")
}

// clearMethod empties the method of the open REST request, which then
// cannot be saved, leaving the request pane focused and not editing.
func clearMethod(t *testing.T, m Model) Model {
	t.Helper()
	for m.open.ed.focus != 0 {
		m = press(t, m, "up", "left")
	}
	m = press(t, m, "enter", "ctrl+u", "enter")
	require.Empty(t, work(m).REST.Method)
	return m
}

func TestEditURLMarksModified(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	assert.False(t, m.modified())
	assert.Contains(t, sidebarText(m), "GET  List orders")

	m = setURL(t, m, "https://example.test/other")
	assert.True(t, m.modified())
	assert.Contains(t, sidebarText(m), "GET  ● List orders")
	assert.Contains(t, lines(m)[1], "Request · ● List orders")

	// editing it back clears the marker
	m = setURL(t, m, "https://example.test/orders")
	assert.False(t, m.modified())
	assert.Contains(t, sidebarText(m), "GET  List orders")

	// so does deleting a row added
	m = press(t, m, "]", "down", "a", "n", "enter", "x")
	assert.False(t, m.modified())

	// the marker is peach
	c := start(t, Options{Backend: f}, 100, 30)
	c = press(t, selectRef(t, c, "orders-api/list-orders"), "enter", "tab", "right", "enter")
	c = press(t, typeText(t, c, "x"), "enter")
	assert.Contains(t, lines(c)[1], rgb(Mocha.Peach)+"m●")
	assert.Contains(t, strings.Join(lines(c)[2:9], "\n"), rgb(Mocha.Peach)+"m●")
}

func TestSaveOnSwitchAndQuit(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, typeText(t, press(t, m, "enter", "ctrl+u"), "POST"), "enter")
	m = setURL(t, m, "https://example.test/new")
	f.calls = nil

	// opening another request saves first
	m = press(t, selectRef(t, press(t, m, "shift+tab"), "orders-api/create-order"), "enter")
	require.Equal(t, store.Ref("orders-api/create-order"), m.open.ref)
	saved := f.reqs["orders-api/list-orders"]
	assert.Equal(t, "POST", saved.REST.Method)
	assert.Equal(t, "https://example.test/new", saved.REST.URL)
	assert.Less(t, index(f.calls, "SaveRequest orders-api/list-orders"), index(f.calls, "LoadRequest orders-api/create-order"))
	assert.Contains(t, sidebarText(m), "POST List orders", "the tree is read again after a save")

	// quitting saves
	m = press(t, m, "tab")
	m = setURL(t, m, "https://example.test/q")
	res := send(t, m, keyMsg("q"))
	assert.True(t, res.quit)
	assert.Equal(t, "https://example.test/q", f.reqs["orders-api/create-order"].REST.URL)

	// and so does ctrl+c, even while editing
	m = press(t, m, "enter")
	m = typeText(t, m, "x")
	res = send(t, m, keyMsg("ctrl+c"))
	assert.True(t, res.quit)
	assert.Equal(t, "https://example.test/qx", f.reqs["orders-api/create-order"].REST.URL)

	// with nothing changed nothing is saved
	f.calls = nil
	assert.True(t, send(t, openREST(t, f, "orders-api/list-orders"), keyMsg("q")).quit)
	assert.Zero(t, count(f.calls, "SaveRequest"))
}

// sidebarText is the sidebar's rows on lines.
func sidebarText(m Model) string { return strings.Join(sidebar(m), "\n") }

func index(calls []string, call string) int {
	for i, c := range calls {
		if c == call {
			return i
		}
	}
	return -1
}

func TestInvalidRequestIsNotLost(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = clearMethod(t, m)
	f.calls = nil

	m = press(t, selectRef(t, press(t, m, "shift+tab"), "orders-api/create-order"), "enter")
	assert.Equal(t, store.Ref("orders-api/list-orders"), m.open.ref, "it stays on the request")
	assert.Equal(t, "", work(m).REST.Method)
	assert.Contains(t, footer(m), " The method cannot be empty")
	assert.NotContains(t, footer(m), "more")
	assert.Zero(t, count(f.calls, "SaveRequest"))
	assert.Zero(t, count(f.calls, "LoadRequest"))

	// several problems: the first, and how many more
	e := m.open.ed
	e.work.REST.Body.Type = "x"
	m.setEd(e)
	m = press(t, m, "enter")
	assert.Contains(t, footer(m), "The method cannot be empty (+1 more)")

	// quitting asks before dropping the edits
	m = press(t, m, "q")
	require.NotNil(t, m.dlg)
	assert.Contains(t, view(m), `"List orders" could not be saved: the method cannot be empty (+1 more). Discard it?`)
	assert.Equal(t, " y discard  n cancel", trimRight(footer(m)))
	assert.False(t, m.typing())
	assert.Nil(t, m.View().Cursor)
	m = press(t, m, "n")
	assert.Nil(t, m.dlg)
	assert.True(t, m.modified())
	assert.True(t, send(t, press(t, m, "q"), keyMsg("y")).quit)
	assert.True(t, send(t, press(t, m, "q"), keyMsg("ctrl+c")).quit)
	assert.True(t, send(t, m, keyMsg("ctrl+c")).m.dlg != nil, "ctrl+c asks too")
	assert.Zero(t, count(f.calls, "SaveRequest"))
}

func TestFailedSaveKeepsTheEdits(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = setURL(t, m, "https://example.test/x")
	f.fail["SaveRequest"] = errors.New("disk \x1b[2Jfull")

	m = press(t, selectRef(t, press(t, m, "shift+tab"), "orders-api/create-order"), "enter")
	assert.Equal(t, store.Ref("orders-api/list-orders"), m.open.ref)
	assert.Contains(t, footer(m), `disk \x1b[2Jfull`)
	assert.True(t, m.modified())
	assert.False(t, m.busy)

	// quitting asks
	res := send(t, m, keyMsg("q"))
	assert.False(t, res.quit)
	assert.Contains(t, view(res.m), `"List orders" could not be saved: disk \x1b[2Jfull. Discard it?`)
}

func TestSaveIsAChange(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = setURL(t, m, "https://example.test/x")
	m = selectRef(t, press(t, m, "shift+tab"), "orders-api/create-order")
	next, save := m.Update(keyMsg("enter"))
	require.NotNil(t, save)
	m = next.(Model)
	assert.Contains(t, footer(m), "working…")
	for _, k := range []string{"n", "N", "r", "c", "m", "d"} {
		next, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Nil(t, next.(Model).dlg, k)
	}
	// opening it again waits too
	_, cmd := m.Update(keyMsg("enter"))
	assert.Nil(t, cmd)
	// and quitting asks rather than waits
	res := send(t, m, keyMsg("q"))
	assert.False(t, res.quit)
	assert.NotNil(t, res.m.dlg)

	m = settle(t, m, save).m
	assert.Equal(t, store.Ref("orders-api/create-order"), m.open.ref)
	assert.False(t, m.busy)
}

func TestSidebarChangesSaveFirst(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = setURL(t, m, "https://example.test/dup")
	m = press(t, m, "shift+tab")
	f.calls = nil

	m = press(t, m, "c")
	assert.Less(t, index(f.calls, "SaveRequest orders-api/list-orders"), index(f.calls, "Duplicate orders-api/list-orders"))
	assert.Equal(t, "https://example.test/dup", f.reqs["orders-api/list-orders-copy"].REST.URL)

	m = press(t, selectRef(t, m, "orders-api/list-orders"), "tab")
	m = setURL(t, m, "https://example.test/renamed")
	m = press(t, m, "shift+tab", "r", "ctrl+u")
	m = typeText(t, m, "All orders")
	m = press(t, m, "enter")
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/all-orders"), m.open.ref)
	assert.Equal(t, "https://example.test/renamed", f.reqs["orders-api/all-orders"].REST.URL)
	assert.Equal(t, "All orders", work(m).Name)
	assert.False(t, m.modified())

	m = press(t, m, "tab")
	m = setURL(t, m, "https://example.test/moved")
	m = press(t, m, "shift+tab", "m", "down", "enter")
	assert.Equal(t, store.Ref("go-notify/all-orders"), m.open.ref)
	assert.Equal(t, "https://example.test/moved", f.reqs["go-notify/all-orders"].REST.URL)

	// a request that cannot be saved is not renamed
	m = press(t, m, "tab")
	m = clearMethod(t, m)
	m = press(t, m, "shift+tab", "r")
	m = typeText(t, m, "2")
	m = press(t, m, "enter")
	assert.Contains(t, footer(m), " The method cannot be empty")
	assert.Equal(t, store.Ref("go-notify/all-orders"), m.open.ref)

	// deleting it drops the edits without saving them
	f.calls = nil
	m = press(t, m, "d", "y")
	assert.Nil(t, m.open)
	assert.Zero(t, count(f.calls, "SaveRequest"))
}

func TestRenameKeepsTheWorkingCopy(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/v1/get-order")
	m = setURL(t, m, "https://example.test/edited")
	m = press(t, m, "]")
	m = press(t, selectRef(t, press(t, m, "shift+tab"), "orders-api/v1"), "r", "ctrl+u")
	m = typeText(t, m, "Version 1")
	m = press(t, m, "enter")
	assert.Equal(t, store.Ref("orders-api/version-1/get-order"), m.open.ref)
	assert.Equal(t, "https://example.test/edited", work(m).REST.URL)
	assert.True(t, m.modified())
	assert.Equal(t, tab(1), m.open.ed.tab, "Params")

	m = press(t, selectRef(t, m, "orders-api"), "m")
	assert.Nil(t, m.dlg, "collections cannot be moved")
	m = press(t, selectRef(t, m, "orders-api/version-1"), "m", "down", "enter")
	assert.Equal(t, store.Ref("go-notify/version-1/get-order"), m.open.ref)
	assert.Equal(t, "https://example.test/edited", work(m).REST.URL)
}

func TestReopenKeepsTheEditor(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "]", "]")
	m = setURL(t, m, "https://example.test/kept")
	// a reload of the same request, as after a rename, keeps the edits
	m = send(t, m, reload(f, "orders-api/list-orders", true, m.gen+1)).m
	assert.Equal(t, "https://example.test/kept", work(m).REST.URL)
	assert.Equal(t, tab(2), m.open.ed.tab, "Headers")
}

func TestProblems(t *testing.T) {
	assert.Equal(t, "boom", friendly(errors.New("boom")))
	assert.Equal(t, "A", friendly(&core.ValidationError{Problems: []string{"a"}}))
	assert.Equal(t, "A (+2 more)", friendly(&core.ValidationError{Problems: []string{"a", "b", "c"}}))
	assert.Equal(t, `X\x1b`, friendly(&core.ValidationError{Problems: []string{"x\x1b"}}))
	// the section of the file the engine names a problem by is not shown,
	// wherever the error reaches the footer from
	wrapped := fmt.Errorf("save: %w", &core.ValidationError{Problems: []string{"grpc: target is required", "rest: url is required"}})
	assert.Equal(t, "Target is required (+1 more)", friendly(wrapped))
	m := plain(t, sampleFake())
	m.fail(wrapped)
	assert.Equal(t, " Target is required (+1 more)", trimRight(footer(m)))
}

// TestNewRowWithNoNameIsNeverSaved sends, and quits, while the name of a
// row just added is still being typed and is empty, over a workspace on
// disk: the row is not in the file, in a headers table or in metadata.
func TestNewRowWithNoNameIsNeverSaved(t *testing.T) {
	rows := func(r core.Request) []core.Pair {
		if r.Kind == core.KindGRPC {
			return r.GRPC.Metadata
		}
		return r.REST.Headers
	}
	rest := func(t *testing.T) (Model, *store.Store, store.Ref) {
		st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
		require.NoError(t, err)
		_, err = st.CreateCollection("c")
		require.NoError(t, err)
		_, err = st.CreateRequest("c", restReq("Get", "GET", "https://example.test/x"))
		require.NoError(t, err)
		m := plain(t, NewBackend(&engine.Engine{Store: st, REST: &urlSender{}}))
		return press(t, selectRef(t, m, "c/get"), "enter", "tab", "]", "]", "down", "down"), st, "c/get"
	}
	grpc := func(t *testing.T) (Model, *store.Store, store.Ref) {
		b, st := realBackend(t, "Echo", `{}`)
		m := press(t, plain(t, b), "down")
		next, cmd := m.Update(keyMsg("enter"))
		m, _ = until(t, next.(Model), cmd, func(m Model) bool { return m.open != nil })
		return press(t, m, "tab", "]", "down", "down"), st, "api/rpc"
	}
	for name, open := range map[string]func(*testing.T) (Model, *store.Store, store.Ref){"headers": rest, "metadata": grpc} {
		t.Run(name+", sent while the name is typed", func(t *testing.T) {
			m, st, ref := open(t)
			// a named row first, so that there is something to save
			m = press(t, typeText(t, press(t, m, "a"), "x-a"), "enter", "a")
			require.Len(t, rows(work(m)), 2)
			m = press(t, m, "ctrl+s")
			saved, err := st.LoadRequest(ref)
			require.NoError(t, err)
			assert.Equal(t, []core.Pair{{Name: "x-a", Enabled: true}}, rows(saved))
			assert.Equal(t, []core.Pair{{Name: "x-a", Enabled: true}}, rows(work(m)), "nor is it in the editor")
			assert.False(t, m.editing())
			assert.False(t, m.modified())
		})
		t.Run(name+", quit while the name is typed", func(t *testing.T) {
			m, st, ref := open(t)
			m = press(t, typeText(t, press(t, m, "a"), "x-a"), "enter", "a")
			res := send(t, m, keyMsg("ctrl+c"))
			require.True(t, res.quit)
			saved, err := st.LoadRequest(ref)
			require.NoError(t, err)
			assert.Equal(t, []core.Pair{{Name: "x-a", Enabled: true}}, rows(saved))
		})
		t.Run(name+", quit with nothing else changed", func(t *testing.T) {
			m, st, ref := open(t)
			res := send(t, press(t, m, "a"), keyMsg("ctrl+c"))
			require.True(t, res.quit, "there is nothing to save, and nothing to ask about")
			saved, err := st.LoadRequest(ref)
			require.NoError(t, err)
			assert.Empty(t, rows(saved))
		})
	}
}
