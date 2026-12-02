package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestNewRequestInCollapsedFolder(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1"), "left")
	require.Equal(t, ">   ▸ v1", sidebar(m)[3])
	m = press(t, m, "n", "enter")
	m = typeText(t, m, "X")
	m = press(t, m, "enter")
	assert.Equal(t, store.Ref("orders-api/v1/x"), m.sel)
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/v1/x"), m.open.ref)
	assert.Equal(t, "    ▾ v1", sidebar(m)[3])
	assert.Contains(t, sidebar(m), ">     GET  X")

	// a folder made in a collapsed folder is shown too
	m = press(t, selectRef(t, press(t, m, "enter", "shift+tab"), "orders-api/v1"), "left", "N")
	m = typeText(t, m, "deep")
	m = press(t, m, "enter")
	assert.Equal(t, store.Ref("orders-api/v1/deep"), m.sel)
	assert.Equal(t, store.Ref("orders-api/v1/deep"), m.rows[m.cursor].ref)
}

func TestMoveIntoCollapsedDestination(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1"), "left")
	m = press(t, selectRef(t, m, "orders-api/create-order"), "m", "down", "down", "enter")
	assert.Contains(t, f.calls, "Move orders-api/create-order orders-api/v1")
	assert.Equal(t, store.Ref("orders-api/v1/create-order"), m.sel)
	assert.Equal(t, store.Ref("orders-api/v1/create-order"), m.rows[m.cursor].ref)
	assert.Equal(t, "    ▾ v1", sidebar(m)[3])
}

func TestChangeClearsHidingFilter(t *testing.T) {
	filtered := func(t *testing.T, f *fakeBackend) Model {
		t.Helper()
		m := press(t, plain(t, f), "/")
		m = typeText(t, m, "create")
		m = press(t, m, "enter")
		require.Equal(t, store.Ref("orders-api/create-order"), m.sel, "the filter selects its first match")
		return m
	}

	// a folder that does not match
	f := sampleFake()
	m := press(t, filtered(t, f), "N")
	m = typeText(t, m, "zz")
	m = press(t, m, "enter")
	assert.Empty(t, m.filter)
	assert.Equal(t, store.Ref("orders-api/zz"), m.sel)
	assert.Equal(t, store.Ref("orders-api/zz"), m.rows[m.cursor].ref)

	// a rename that no longer matches
	f = sampleFake()
	m = filtered(t, f)
	require.Equal(t, store.Ref("orders-api/create-order"), m.sel)
	m = press(t, m, "r", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace",
		"backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "Make order")
	m = press(t, m, "enter")
	assert.Empty(t, m.filter)
	assert.Equal(t, store.Ref("orders-api/make-order"), m.sel)
	assert.Equal(t, store.Ref("orders-api/make-order"), m.rows[m.cursor].ref)

	// a duplicate whose name does not match
	f = sampleFake()
	f.dupName = func(string) string { return "Clone" }
	m = press(t, filtered(t, f), "c")
	assert.Empty(t, m.filter)
	assert.Equal(t, store.Ref("orders-api/clone"), m.sel)

	// a change that still matches keeps the filter
	f = sampleFake()
	m = press(t, filtered(t, f), "c")
	assert.Equal(t, "create", m.filter)
	assert.Equal(t, store.Ref("orders-api/create-order-copy"), m.sel)
}
