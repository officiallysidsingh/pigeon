package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestEnvironmentWritesAreOneAtATime(t *testing.T) {
	f := withEnvs(sampleFake(), "local", "staging")
	m := press(t, plain(t, f), "ctrl+e", "down")
	next, choose := m.Update(keyMsg("enter"))
	m = next.(Model)
	assert.True(t, m.busy)
	assert.Equal(t, " "+working, trimRight(footer(m)))

	m = press(t, m, "ctrl+e", "down", "down", "ctrl+d", "y")
	assert.Len(t, f.envs, 2, "a delete waits for the choice")
	assert.NotContains(t, f.calls, "DeleteEnvironment staging")
	assert.IsType(t, envDeleteDialog{}, m.dlg, "the question stays, to be answered again")
	m = press(t, m, "n", "ctrl+e", "down", "ctrl+t", "down", "a")
	m = typeText(t, m, "v")
	m = press(t, m, "enter", "ctrl+s")
	assert.NotContains(t, f.calls, "SaveEnvironment local local", "so does a save")
	assert.False(t, m.dlg.(envEditor).saving)
	m = press(t, m, "esc", "d")

	m = settle(t, m, choose).m
	assert.False(t, m.busy)
	assert.Equal(t, "local", m.env)
	m = press(t, m, "ctrl+e", "down", "down", "ctrl+d", "y")
	assert.Len(t, f.envs, 1, "once the choice is written the delete goes ahead")

	// a delete and a save count as changes too
	m = press(t, m, "ctrl+e", "down")
	next, _ = press(t, m, "ctrl+d").Update(keyMsg("y"))
	assert.True(t, next.(Model).busy)
	next, _ = press(t, m, "ctrl+t", "down", "x").Update(keyMsg("ctrl+s"))
	assert.True(t, next.(Model).busy)
}

func TestSettingsSaveWaitsForARename(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), listOrders), "r", "ctrl+u")
	m = typeText(t, m, "All orders")
	next, rename := m.Update(keyMsg("enter"))
	m = press(t, next.(Model), "up", "up", "up", "e", "down", "right")
	require.IsType(t, settingsDialog{}, m.dlg)
	m = press(t, m, "ctrl+s")
	assert.NotContains(t, f.calls, "SaveCollection orders-api", "the save waits for the rename")
	assert.False(t, m.dlg.(settingsDialog).saving)

	m = settle(t, m, rename).m
	assert.Equal(t, store.Ref("orders-api/all-orders"), m.sel)
	m = press(t, m, "ctrl+s")
	assert.Contains(t, f.calls, "SaveCollection orders-api")
	assert.Nil(t, m.dlg)
	assert.False(t, m.busy)
	assert.Equal(t, store.Ref("orders-api/all-orders"), m.sel, "the renamed item stays selected")
}
