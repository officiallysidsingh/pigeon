package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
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
	assert.Equal(t, "List orders (v2)", m.dlg.(promptDialog).field.Value(), "the line break goes, the space stays")

	m = press(t, m, "esc", "n", "enter")
	m = paste(t, m, "Ping\tme")
	assert.Equal(t, "Ping me", m.dlg.(promptDialog).field.Value())
}

func TestPasteKeepsItsSpacesUnlessTheFieldIsEmpty(t *testing.T) {
	st := newStyles(true)
	for _, tt := range []struct{ before, pasted, want string }{
		{"List orders", " (v2)", "List orders (v2)"},
		{"List orders", "\r\n (v2) \n", "List orders (v2) "},
		{"", "  http://x/y \n", "http://x/y"},
		{"", "\n one two \n", "one two"},
		{"a", "b\nc", "ab c"},
		{"", "a\nb", "a b"},
	} {
		f, _ := newField(st, "", tt.before, 40).Update(tea.PasteMsg{Content: tt.pasted})
		assert.Equal(t, tt.want, f.Value(), "%q after %q", tt.pasted, tt.before)
	}
	// in the middle of a field too
	f := newField(st, "", "ac", 40)
	f, _ = f.Update(keyMsg("left"))
	f, _ = f.Update(tea.PasteMsg{Content: " b\nb "})
	assert.Equal(t, "a b b c", f.Value())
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

func TestPasteIsTrimmedInOneLineFields(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	m = press(t, m, "right", "enter", "ctrl+u")
	m = paste(t, m, "  \n https://example.test/a\nb \r\n\t ")
	assert.Equal(t, "https://example.test/a b", work(m).REST.URL)

	// the name prompts and the filter too
	m = press(t, plain(t, sampleFake()), "N")
	m = paste(t, m, "\n My API \n")
	assert.Equal(t, "My API", m.dlg.(promptDialog).field.Value())
	m = press(t, plain(t, sampleFake()), "/")
	assert.Equal(t, "ord", paste(t, m, " ord\n").filter)

	// typed spaces stay
	f := newField(newStyles(true), "", "", 20)
	f = typeInto(t, f, "space", "a", "space")
	assert.Equal(t, " a ", f.Value())
}

func TestPasteNeverRunsACommand(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Headers = []core.Pair{{Name: "X-Trace", Value: "on", Enabled: true}}
	f.reqs["orders-api/create-order"] = r
	m := press(t, openREST(t, f, "orders-api/create-order"), "]", "]", "down", "down")

	// on a row not being edited the text goes in, after what is there
	got := paste(t, m, "qax?")
	assert.True(t, got.editing())
	assert.Equal(t, []core.Pair{{Name: "X-Traceqax?", Value: "on", Enabled: true}}, work(got).REST.Headers)
	assert.Nil(t, got.dlg)
	assert.False(t, got.help)

	// on the URL line too
	got = paste(t, press(t, m, "up", "up", "right"), "/qax?\n")
	assert.Equal(t, "https://example.test/orders/qax?", work(got).REST.URL)

	// a choice, a checkbox, an empty table and the body's text take none
	for _, keys := range [][]string{{"[", "[", "["}, {"]", "]", "down"}, {"[", "["}, {"[", "[", "[", "right", "down"}} {
		at := press(t, m, keys...)
		next, cmd := at.Update(tea.PasteMsg{Content: "qax?"})
		assert.Nil(t, cmd, "%v", keys)
		assert.Equal(t, view(at), view(next.(Model)), "%v", keys)
		assert.False(t, next.(Model).editing(), "%v", keys)
	}

	// nor does a request that cannot be changed, or another pane
	chat, _, _ := chatStream(t, "{}")
	assert.False(t, paste(t, chat, "x").editing())
	assert.False(t, paste(t, press(t, m, "tab"), "x").editing())
	assert.False(t, paste(t, press(t, m, "?"), "x").editing())
	entry := press(t, plain(t, historyFake()), "H", "enter", "tab")
	assert.False(t, paste(t, entry, "x").editing())
}
