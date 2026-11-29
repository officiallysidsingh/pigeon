package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func paste(t *testing.T, m Model, s string) Model {
	t.Helper()
	res := send(t, m, tea.PasteMsg{Content: s})
	require.False(t, res.quit)
	return res.m
}

func TestPasteIntoFilter(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "/")
	m = paste(t, m, "or\nder\x1b[31m\tx")
	assert.Equal(t, "or der[31m x", m.filter)
	assert.NotContains(t, view(m), "\x1b")
}

func TestPasteIntoNamePrompts(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "N")
	m = paste(t, m, "My\r\nAPI\x07\u009b\x1b")
	require.IsType(t, promptDialog{}, m.dlg)
	assert.Equal(t, "My API", m.dlg.(promptDialog).field.Value())
	m = press(t, m, "enter")
	assert.Contains(t, f.calls, "CreateFolder go-notify My API")

	m = press(t, selectRef(t, m, "orders-api/list-orders"), "r")
	m = paste(t, m, " (v2)\n")
	assert.Equal(t, "List orders (v2) ", m.dlg.(promptDialog).field.Value())

	m = press(t, m, "esc", "n", "enter")
	m = paste(t, m, "Ping\tme")
	assert.Equal(t, "Ping me", m.dlg.(promptDialog).field.Value())
}

func TestPasteIgnoredWithoutAField(t *testing.T) {
	m := selectRef(t, plain(t, sampleFake()), "orders-api/list-orders")
	for _, keys := range [][]string{nil, {"n"}, {"m"}, {"d"}, {"?"}} {
		m := press(t, m, keys...)
		next, cmd := m.Update(tea.PasteMsg{Content: "x"})
		assert.Nil(t, cmd, "%v", keys)
		assert.Equal(t, view(m), view(next.(Model)), "%v", keys)
	}
}
