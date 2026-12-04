package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// TestKeysThatCannotActSayWhy checks that a key with nothing to act on
// says so in the footer, where it used to do nothing.
func TestKeysThatCannotActSayWhy(t *testing.T) {
	const nothing = " Nothing is selected. Press N to create a collection."
	empty := sampleFake()
	empty.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204}}
	for name, tt := range map[string]struct {
		m    Model
		key  string
		want string
	}{
		"a new collection with no name":  {press(t, plain(t, newFake()), "N"), "enter", " Type a name first"},
		"a new folder named with spaces": {typeText(t, press(t, plain(t, sampleFake()), "N"), "  "), "enter", " Type a name first"},
		"a new request with no name":     {press(t, plain(t, sampleFake()), "n", "enter"), "enter", " Type a name first"},
		"a rename to nothing":            {press(t, plain(t, sampleFake()), "r", "ctrl+u"), "enter", " Type a name first"},
		"an environment with no name": {press(t, plain(t, withEnvs(sampleFake(), "local")), "ctrl+e", "ctrl+n"), "enter",
			" Type a name first"},
		"rename on an empty tree":    {plain(t, newFake()), "r", nothing},
		"delete on an empty tree":    {plain(t, newFake()), "d", nothing},
		"open on an empty tree":      {plain(t, newFake()), "enter", nothing},
		"duplicate on an empty tree": {plain(t, newFake()), "c", nothing},
		"move on an empty tree":      {plain(t, newFake()), "m", nothing},
		"a filter that hides everything": {press(t, typeText(t, press(t, plain(t, sampleFake()), "/"), "zzz"), "enter"), "d",
			" Nothing is selected."},
		"the editor on the method":    {openREST(t, sampleFake(), "orders-api/create-order"), "ctrl+o", " Only text can be opened in the editor"},
		"copy with no response":       {press(t, plain(t, sampleFake()), "tab", "tab"), "y", " Nothing to copy"},
		"copy of an empty body":       {sendPlain(t, empty), "y", " Nothing to copy"},
		"copy of no headers":          {press(t, sendPlain(t, empty), "]"), "y", " Nothing to copy"},
		"copy before a request opens": {press(t, plain(t, newFake()), "tab", "tab"), "y", " Nothing to copy"},
	} {
		dlg := tt.m.dlg
		next, cmd := tt.m.Update(keyMsg(tt.key))
		after := next.(Model)
		assert.Nil(t, cmd, name)
		assert.Equal(t, tt.want, trimRight(footer(after)[:60]), name)
		assert.False(t, after.failed, name)
		assert.IsType(t, dlg, after.dlg, "%s: what was open stays open", name)
	}
}

func TestSidebarShowsTheUnsavedMethod(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/list-orders")
	assert.Contains(t, sidebarText(m), "GET  List orders")
	m = press(t, m, "enter", "ctrl+u")
	m = press(t, typeText(t, m, "POST"), "enter")
	assert.Contains(t, sidebarText(m), "POST ● List orders", "the method typed, before it is saved")
	assert.NotContains(t, sidebarText(m), "GET  ● List orders")
	assert.Contains(t, sidebarText(m), "POST Create order", "other rows keep theirs")

	// a method that cannot be drawn as it is typed is made safe
	m = press(t, m, "enter", "ctrl+u")
	m = press(t, typeText(t, m, "a\x1bb"), "enter")
	assert.NotContains(t, view(m), "\x1b")

	// the label of the file comes back with the file's method
	m = press(t, m, "enter", "ctrl+u")
	m = press(t, typeText(t, m, "GET"), "enter")
	assert.Contains(t, sidebarText(m), "GET  List orders")

	// a gRPC request keeps its label
	g := openREST(t, sampleFake(), notifyRef)
	assert.Contains(t, sidebarText(g), "gRPC Notify")
}
