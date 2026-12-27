package tui

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestReorder(t *testing.T) {
	const create = "orders-api/create-order"
	f := sampleFake()
	m := selectRef(t, plain(t, f), create)
	before := sidebar(m)
	for _, keys := range [][2]string{{"K", "J"}, {"shift+up", "shift+down"}} {
		m = press(t, m, keys[0])
		assert.Contains(t, f.calls, "Shift "+create+" -1")
		assert.Equal(t, []string{"  ▾ go-notify", "    gRPC Notify", "  ▾ orders-api", "    ▾ v1", "      GET  Get order",
			">   POST Create order", "    GET  List orders"}, sidebar(m), keys[0])
		assert.False(t, m.busy)
		m = press(t, m, keys[1])
		assert.Contains(t, f.calls, "Shift "+create+" 1")
		assert.Equal(t, before, sidebar(m), keys[1])
	}
}

// TestReorderLeavesTheRestAlone checks that moving an item keeps what is
// collapsed, and the edits of the open request, unsaved.
func TestReorderLeavesTheRestAlone(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1"), "left")
	m = press(t, selectRef(t, m, listOrders), "enter", "tab", "enter")
	m = typeText(t, m, "?a=1")
	m = press(t, m, "enter", "shift+tab")
	require.True(t, m.modified())
	f.calls = nil
	m = press(t, m, "K")
	assert.Equal(t, []string{"Shift " + string(listOrders) + " -1", "Tree"}, f.calls)
	assert.True(t, m.modified())
	assert.Equal(t, store.Ref(listOrders), m.sel)
	assert.True(t, m.collapsed["orders-api/v1"])
}

func TestReorderRefusals(t *testing.T) {
	for _, tt := range []struct {
		sel  store.Ref
		keys []string
		want string
	}{
		{"orders-api/v1", []string{"K"}, "Already first here"},
		{"orders-api/create-order", []string{"J"}, "Already last here"},
		{"orders-api", []string{"J"}, "Collections are in alphabetical order"},
		{"orders-api/create-order", []string{"/", "c", "r", "e", "enter", "K"}, "Clear the filter first (esc)"},
	} {
		m := selectRef(t, plain(t, sampleFake()), tt.sel)
		before := m.nodes
		m = press(t, m, tt.keys...)
		assert.Contains(t, footer(m), tt.want)
		assert.Equal(t, before, m.nodes)
	}
	m := press(t, plain(t, newFake()), "J")
	assert.Contains(t, footer(m), "Nothing is selected.")

	f := sampleFake()
	f.fail["Shift"] = errors.New(`collections/a/collection.yaml, line 3: bad`)
	m = press(t, selectRef(t, plain(t, f), "orders-api/create-order"), "K")
	assert.Contains(t, footer(m), "line 3: bad")
}

// TestOrderKeptIsSaid checks that a change made whose running order could
// not be saved counts as made, and that the footer says what was not.
func TestOrderKeptIsSaid(t *testing.T) {
	for _, tt := range []struct {
		method, did string
		at          store.Ref
		keys        []string
	}{
		{"Rename", "Renamed", "orders-api/create-order", []string{"r", "x", "enter"}},
		{"Move", "Moved", "orders-api/create-order", []string{"m", "down", "enter"}},
		{"Delete", "Deleted", "", []string{"d", "y"}},
		{"Duplicate", "Duplicated", "orders-api/create-order", []string{"c"}},
	} {
		f := sampleFake()
		f.fail[tt.method] = &store.OrderKeptError{Ref: tt.at, Err: errors.New("disk full")}
		m := selectRef(t, plain(t, f), listOrders)
		f.calls = nil
		m = press(t, m, tt.keys...)
		assert.Nil(t, m.dlg, tt.method)
		assert.Contains(t, footer(m), tt.did+", but the order could not be saved: disk full", tt.method)
		assert.Contains(t, f.calls, "Tree", tt.method)
		if tt.at != "" {
			assert.Equal(t, tt.at, m.sel, tt.method)
		}
		assert.False(t, m.busy)
	}
}

// TestSettingsKeepTheOrder saves settings of a collection and a folder of a
// real workspace and checks that their running orders are still there.
func TestSettingsKeepTheOrder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})
	must(b.CreateCollection("api"))
	must(b.CreateFolder("api", "sub"))
	for _, parent := range []store.Ref{"api", "api/sub"} {
		must(b.CreateRequest(parent, core.NewREST("a")))
		must(b.CreateRequest(parent, core.NewREST("b")))
		moved, err := b.Shift(parent+"/b", -1)
		require.NoError(t, err)
		require.True(t, moved)
	}
	m := plain(t, b)
	for _, ref := range []store.Ref{"api", "api/sub"} {
		m = press(t, selectRef(t, m, ref), "e", "down", "right")
		require.True(t, m.dlg.(settingsDialog).modified())
		m = press(t, m, "ctrl+s")
		require.Nil(t, m.dlg)
	}
	c, err := b.LoadCollection("api")
	require.NoError(t, err)
	assert.NotEqual(t, core.AuthInherit, c.Auth.Type)
	assert.Equal(t, []string{"sub", "b", "a"}, c.Order)
	fo, err := b.LoadFolder("api/sub")
	require.NoError(t, err)
	assert.NotEqual(t, core.AuthInherit, fo.Auth.Type)
	assert.Equal(t, []string{"b", "a"}, fo.Order)
}
