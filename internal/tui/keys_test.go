package tui

import (
	"reflect"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func isBackgroundRequest(c tea.Cmd) bool {
	return reflect.TypeOf(c()) == reflect.TypeOf(tea.RequestBackgroundColor())
}

// TestKeysTableMatchesHandlers checks that Keys and the handlers agree: every
// row has a handler, every handler has a row, and no key means two things.
func TestKeysTableMatchesHandlers(t *testing.T) {
	panes := []string{paneAnywhere, paneName(PaneSidebar), paneName(PaneRequest), paneName(PaneResponse),
		paneName(PaneHistory)}
	used := map[string]bool{}
	seen := map[string]string{}
	for _, b := range Keys {
		require.Contains(t, panes, b.Pane, "%v", b)
		require.NotEmpty(t, b.Keys)
		require.NotEmpty(t, b.Action)
		_, ok := actions[b.Action]
		assert.True(t, ok, "no handler for %q", b.Action)
		assert.False(t, used[b.Action], "action %q listed twice", b.Action)
		used[b.Action] = true
		for _, k := range b.Keys {
			for _, scope := range []string{b.Pane, paneAnywhere} {
				prev, dup := seen[scope+" "+k]
				assert.False(t, dup, "key %q in %s for %q and %q", k, b.Pane, prev, b.Action)
			}
			seen[b.Pane+" "+k] = b.Action
		}
	}
	for a := range actions {
		assert.True(t, used[a], "handler %q is not in Keys", a)
	}
}

// candidateKeys is every key a user might try.
func candidateKeys() []string {
	keys := []string{"enter", "esc", "tab", "shift+tab", "up", "down", "left", "right",
		"backspace", "space", "ctrl+c", "ctrl+s", "home", "pgdown", "f1"}
	for r := '!'; r <= '~'; r++ {
		keys = append(keys, string(r))
	}
	return keys
}

func boundIn(p Pane, k string) bool {
	for _, b := range Keys {
		if (b.Pane == paneAnywhere || b.Pane == paneName(p)) && slices.Contains(b.Keys, k) {
			return true
		}
	}
	return false
}

// TestUnboundKeysDoNothing presses every key that Keys does not list for
// the focused pane and checks that nothing changes.
func TestUnboundKeysDoNothing(t *testing.T) {
	base := plain(t, sampleFake())
	base = press(t, base, "down", "down")
	for range paneCount {
		for _, k := range candidateKeys() {
			if boundIn(base.focus, k) {
				continue
			}
			next, cmd := base.Update(keyMsg(k))
			assert.Nil(t, cmd, "pane %d key %q", base.focus, k)
			assert.Equal(t, view(base), view(next.(Model)), "pane %d key %q", base.focus, k)
		}
		base = press(t, base, "tab")
	}
	hist := press(t, plain(t, historyFake()), "H")
	for _, k := range candidateKeys() {
		if boundIn(PaneHistory, k) {
			continue
		}
		next, cmd := hist.Update(keyMsg(k))
		assert.Nil(t, cmd, "history key %q", k)
		assert.Equal(t, view(hist), view(next.(Model)), "history key %q", k)
	}
}

func TestHintsForPane(t *testing.T) {
	for _, p := range []Pane{PaneSidebar, PaneRequest, PaneResponse, PaneHistory} {
		hints := hintsFor(p)
		var want []string
		for _, b := range Keys {
			if b.Pane == paneName(p) && b.Hint != "" {
				want = append(want, b.Keys[0]+" "+b.Hint)
			}
		}
		for _, b := range Keys {
			if b.Pane == paneAnywhere && b.Hint != "" {
				want = append(want, b.Keys[0]+" "+b.Hint)
			}
		}
		assert.Equal(t, want, hints)
	}
}

// TestReservedKeysAreFree checks that the keys of the environment picker,
// streams and the method picker are where they belong.
func TestReservedKeysAreFree(t *testing.T) {
	for k, pane := range map[string]string{"ctrl+p": paneRequest, "ctrl+g": paneRequest, "ctrl+d": paneAnywhere,
		"ctrl+s": paneAnywhere, "ctrl+x": paneAnywhere, "ctrl+e": paneAnywhere} {
		found := false
		for _, b := range Keys {
			if slices.Contains(b.Keys, k) {
				found = true
				assert.Equal(t, pane, b.Pane, k)
			}
		}
		assert.True(t, found, k)
	}
	for _, k := range []string{"ctrl+p", "ctrl+g", "ctrl+d", "ctrl+s", "ctrl+x", "ctrl+e"} {
		assert.Contains(t, editCommands, k, "%s works while editing", k)
	}
}

// TestEditCommandsAreACopy checks that EditCommands lists the keys that act
// while typing and that changing what it returns changes nothing.
func TestEditCommandsAreACopy(t *testing.T) {
	got := EditCommands()
	assert.Equal(t, editCommands, got)
	got[0] = "x"
	assert.NotEqual(t, "x", editCommands[0])
}
