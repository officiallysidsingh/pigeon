package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// hostile is a name that would set the window's title, clear the screen
// and start a sequence with a C1 byte if it reached the terminal.
const hostile = "evil\x1b]0;x\x07\x1b[2J\u009b31m"

// assertSafe checks that v carries no escape sequence, BEL or C1 control
// of its own: none at all without colour, and only SGR with colour.
func assertSafe(t *testing.T, v string, colour bool, msg string) {
	t.Helper()
	assert.NotContains(t, v, "\x07", msg)
	assert.NotContains(t, v, "\u009b", msg)
	if !colour {
		assert.NotContains(t, v, "\x1b", msg)
		return
	}
	var state byte
	for s := v; len(s) > 0; {
		seq, _, n, next := ansi.DecodeSequence(s, state, nil)
		state, s = next, s[n:]
		if strings.HasPrefix(seq, "\x1b") {
			require.True(t, strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m"), "%s: %q", msg, seq)
		}
	}
}

// hostileFake is the sample workspace where the collection, the folder, an
// environment and the variables are named hostile.
func hostileFake() *fakeBackend {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: hostile, Description: hostile, Auth: core.Auth{Type: core.AuthInherit},
		Variables: []core.Variable{{Name: hostile, Value: hostile}}}
	f.folders["orders-api/v1"] = core.Folder{Name: hostile, Auth: core.Auth{Type: core.AuthInherit}}
	f.envs = []core.Environment{{Name: hostile, Variables: []core.Variable{{Name: hostile, Value: hostile},
		{Name: "s", Value: hostile, Secret: true}}}}
	return f
}

func TestHostileNamesAreDrawnSafely(t *testing.T) {
	for _, colour := range []bool{false, true} {
		base := start(t, Options{Backend: hostileFake(), NoColor: !colour}, 100, 30)
		for _, keys := range [][]string{
			{"down", "down", "e"},                                      // collection settings
			{"down", "down", "e", "down", "right", "esc"},              // its discard question
			{"down", "down", "e", "down", "right", "ctrl+c"},           // asked when quitting
			{"down", "down", "down", "e"},                              // folder settings
			{"ctrl+e"},                                                 // the picker
			{"ctrl+e", "down", "ctrl+t"},                               // the environment editor
			{"ctrl+e", "down", "ctrl+t", "down", "down", "right", "v"}, // a revealed value
			{"ctrl+e", "down", "ctrl+t", "down", "x", "esc"},           // its discard question
			{"ctrl+e", "down", "ctrl+d"},                               // the delete question
		} {
			assertSafe(t, view(press(t, base, keys...)), colour, strings.Join(keys, " "))
		}
	}
}

func TestBoxTitlesAreCleaned(t *testing.T) {
	for _, st := range []styles{newStyles(true), newStyles(false)} {
		out := strings.Join(box(st, 60, 3, hostile, "", lookDialog, nil), "\n")
		assertSafe(t, out, !st.plain, "box")
		assert.Contains(t, ansi.Strip(out), `evil\x1b]0;x\x07`)
		assertSafe(t, strings.Join(dialogFrame(st, 60, 3, hostile, nil), "\n"), !st.plain, "dialog")
	}
}

func TestCleanIsIdempotent(t *testing.T) {
	for _, s := range []string{"", "plain", hostile, "a\tb\nc", `already \x1b`, "\xff\xfe", "€ ▾ ●"} {
		assert.Equal(t, clean(s), clean(clean(s)), "%q", s)
	}
}
