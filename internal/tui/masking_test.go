package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// withAuth gives the request at ref the auth a.
func withAuth(f *fakeBackend, ref store.Ref, a core.Auth) *fakeBackend {
	r := f.reqs[ref]
	r.Auth = a
	f.reqs[ref] = r
	return f
}

const listOrders store.Ref = "orders-api/list-orders"

func TestAuthSecretsMaskedAndRevealed(t *testing.T) {
	f := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthBearer, Token: "t0ken-value"})
	m := press(t, openREST(t, f, listOrders), "[", "[", "[")
	assert.Equal(t, " Token            ••••••••", paneLines(m)[3])
	assert.NotContains(t, view(m), "t0ken")

	m = press(t, m, "down", "down", "down", "v")
	assert.Equal(t, ">Token            t0ken-value", paneLines(m)[3])
	m = press(t, m, "up", "down")
	assert.Equal(t, ">Token            ••••••••", paneLines(m)[3], "moving away hides it again")
	m = press(t, m, "v", "tab", "shift+tab")
	assert.Equal(t, ">Token            ••••••••", paneLines(m)[3], "so does leaving the pane")
	m = press(t, m, "v", "]", "[", "down")
	assert.Equal(t, ">Token            ••••••••", paneLines(m)[3], "and turning the tab")
	m = press(t, m, "v", "v")
	assert.Equal(t, ">Token            ••••••••", paneLines(m)[3], "v hides it")

	// editing a hidden secret echoes bullets, a revealed one shows its text
	m = press(t, m, "enter", "end")
	m = typeText(t, m, "2")
	assert.Contains(t, paneLines(m)[3], "••••••••••••")
	assert.NotContains(t, view(m), "t0ken")
	m = press(t, m, "enter", "v", "enter")
	assert.Contains(t, paneLines(m)[3], "t0ken-value2")
	m = press(t, m, "esc")
	assert.Equal(t, "t0ken-value2", work(m).Auth.Token)
	assert.Equal(t, PaneRequest, press(t, m, "ctrl+o").focus)
	_, cmd := m.Update(keyMsg("ctrl+o"))
	assert.Nil(t, cmd, "a secret is never written to a file for the external editor")

	// v does nothing elsewhere
	m = press(t, m, "up", "v")
	assert.Equal(t, " Token            ••••••••", paneLines(m)[3])
	assert.False(t, m.open.ed.revealed)
}

func TestAuthSecretsThatShowNothing(t *testing.T) {
	f := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthBasic, Username: "ann", Password: "{{pass}}"})
	m := press(t, openREST(t, f, listOrders), "[", "[", "[")
	assert.Equal(t, []string{" Username         ann", " Password         {{pass}}"}, paneLines(m)[3:5],
		"a single reference is not masked")
	m = press(t, m, "down", "down", "down", "down", "enter")
	assert.NotContains(t, paneLines(m)[4], "{{pass}}", "but edited masked: what is typed over it may be a secret")
	m = press(t, m, "ctrl+u")
	m = typeText(t, m, "pw")
	assert.NotContains(t, view(m), "pw")
	m = press(t, m, "enter")
	assert.Equal(t, ">Password         ••••••••", strings.TrimRight(paneLines(m)[4], " "), "once typed, it is masked")
	m = press(t, m, "enter")
	m = typeText(t, m, "x")
	assert.Contains(t, paneLines(m)[4], "•••", "and edited masked")
	m = press(t, m, "ctrl+u", "enter")
	assert.Equal(t, ">Password", strings.TrimRight(paneLines(m)[4], " "), "an empty secret shows nothing")

	g := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthAPIKey, HeaderName: "X-Key", HeaderValue: "k3y"})
	m = press(t, openREST(t, g, listOrders), "[", "[", "[")
	assert.Equal(t, []string{" Header           X-Key", " Value            ••••••••"}, paneLines(m)[3:5])
	m = send(t, press(t, m, "down", "down", "down", "down", "enter"), tea.PasteMsg{Content: "x"}).m
	assert.NotContains(t, view(m), "k3yx")
}

func TestMaskedFieldsWithoutColour(t *testing.T) {
	f := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthBearer, Token: "t0k"})
	m := press(t, openREST(t, f, listOrders), "[", "[", "[", "down", "down", "down")
	for _, keys := range [][]string{nil, {"v"}, {"enter"}, {"v", "enter"}} {
		assert.NotContains(t, view(press(t, m, keys...)), "\x1b", "after %v", keys)
	}
}

func TestSecretTypedOverAReferenceIsHidden(t *testing.T) {
	f := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthBearer, Token: "{{token}}"})
	m := press(t, openREST(t, f, listOrders), "[", "[", "[", "down", "down", "down")
	assert.Contains(t, paneLines(m)[3], "{{token}}", "shown while not edited")
	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "L1teral")
	assert.NotContains(t, view(m), "L1teral")
	m = press(t, m, "enter", "v", "enter", "end")
	m = typeText(t, m, "2")
	assert.Contains(t, view(m), "L1teral2", "revealed first, it is typed in clear")

	g := sampleFake()
	g.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthBearer, Token: "{{tok}}"},
		Variables: []core.Variable{{Name: "s", Value: "{{x}}", Secret: true}}}
	s := openSettings(t, plain(t, g), "orders-api")
	assert.Contains(t, dialogText(s), "{{tok}}")
	s = press(t, s, "down", "down", "enter", "ctrl+u")
	s = typeText(t, s, "L1teral")
	assert.NotContains(t, view(s), "L1teral", "settings auth")
	s = press(t, s, "enter", "down", "right", "enter", "ctrl+u")
	s = typeText(t, s, "V4lue")
	assert.NotContains(t, view(s), "V4lue", "a secret variable")
	s = press(t, s, "enter", "v", "enter", "end")
	s = typeText(t, s, "!")
	assert.Contains(t, view(s), "V4lue!")
}
