package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestAuthInheritShowsSource(t *testing.T) {
	f := sampleFake()
	f.sources["orders-api/list-orders"] = store.AuthSource{Kind: "collection", Name: "orders-api", Type: core.AuthBearer}
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "[", "[", "down", "down")
	assert.Equal(t, []string{
		">Type             ‹ inherit ›",
		`                  inherits bearer auth from collection "orders-api"`,
	}, paneLines(m)[2:4])

	// each type shows its fields
	m = press(t, m, "right")
	assert.Equal(t, core.AuthNone, work(m).Auth.Type)
	assert.Equal(t, ">Type             ‹ none ›", paneLines(m)[2])
	assert.Len(t, paneLines(m), 3)
	m = press(t, m, "right", "down", "enter")
	m = typeText(t, m, "s3cret")
	m = press(t, m, "enter")
	assert.Equal(t, core.Auth{Type: core.AuthBearer, Token: "s3cret"}, work(m).Auth)
	assert.Equal(t, ">Token            ••••••••", paneLines(m)[3], "secrets are masked")

	m = press(t, m, "up", "right", "down", "enter")
	m = typeText(t, m, "ann")
	m = press(t, m, "enter", "down", "enter")
	m = typeText(t, m, "pw")
	m = press(t, m, "enter")
	assert.Equal(t, []string{" Type             basic", " Username         ann", ">Password         ••••••••"}, paneLines(m)[2:5])

	m = press(t, m, "up", "up", "right", "down", "enter")
	m = typeText(t, m, "X-Key")
	m = press(t, m, "enter", "down", "enter")
	m = typeText(t, m, "k1")
	m = press(t, m, "enter")
	assert.Equal(t, []string{" Type             api key", " Header           X-Key", ">Value            ••••••••"}, paneLines(m)[2:5])
	assert.Equal(t, core.Auth{Type: core.AuthAPIKey, Token: "s3cret", Username: "ann", Password: "pw",
		HeaderName: "X-Key", HeaderValue: "k1"}, work(m).Auth)

	// back to inherit asks again where it comes from
	f.sources["orders-api/list-orders"] = store.AuthSource{Kind: "folder", Name: "v\x1b[2J", Type: core.AuthAPIKey}
	m = press(t, m, "up", "up", "enter")
	assert.Equal(t, core.AuthInherit, work(m).Auth.Type)
	assert.Equal(t, `                  inherits api key auth from folder "v\x1b[2J"`, paneLines(m)[3])
	assert.Equal(t, 2, count(f.calls, "AuthSource"))
}

func TestAuthSourceStates(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "[", "[")
	assert.Equal(t, "                  none set above", paneLines(m)[3])

	f.sources["orders-api/list-orders"] = store.AuthSource{Kind: "collection", Name: "orders-api", Type: core.AuthNone}
	m = openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "[", "[")
	assert.Equal(t, `                  inherits no auth from collection "orders-api"`, paneLines(m)[3])

	f.fail["AuthSource"] = errors.New("collection.yaml: \x1b[31mbad")
	m = openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "[", "[")
	assert.Equal(t, `                  collection.yaml: \x1b[31mbad`, paneLines(m)[3])
	assert.NotContains(t, view(m), "\x1b")

	// while it is being looked up
	m = press(t, m, "down", "down")
	next, _ := m.Update(keyMsg("right"))
	next, cmd := next.(Model).Update(keyMsg("left"))
	assert.NotNil(t, cmd)
	assert.Equal(t, "                  looking up…", paneLines(next.(Model))[3])

	// an answer for another request is dropped
	next, _ = next.(Model).Update(authSourceMsg{ref: "orders-api/create-order", src: store.AuthSource{Kind: "folder", Name: "x"}})
	assert.Equal(t, "                  looking up…", paneLines(next.(Model))[3])
}

func TestAuthSourceFollowsARename(t *testing.T) {
	f := sampleFake()
	f.sources["orders-api/v1/get-order"] = store.AuthSource{Kind: "folder", Name: "v1", Type: core.AuthBearer}
	m := openREST(t, f, "orders-api/v1/get-order")
	f.sources["orders-api/version-1/get-order"] = store.AuthSource{Kind: "folder", Name: "Version 1", Type: core.AuthBearer}
	m = press(t, m, "tab", "tab")
	m = press(t, selectRef(t, m, "orders-api/v1"), "r", "ctrl+u")
	m = typeText(t, m, "Version 1")
	m = press(t, m, "enter", "tab", "[", "[")
	assert.Equal(t, `                  inherits bearer auth from folder "Version 1"`, paneLines(m)[3])
}

// TestFocusedChoiceHasArrows: a setting picked from a list is drawn
// between ‹ and › while it has the focus, in the request pane and in the
// settings of a collection or folder; without the focus it is as before.
func TestFocusedChoiceHasArrows(t *testing.T) {
	m := press(t, openREST(t, sampleFake(), "orders-api/create-order"), "down", "down")
	assert.Equal(t, ">Type             ‹ none ›", paneLines(m)[2])
	assert.Equal(t, " Type             none", paneLines(press(t, m, "up"))[2], "not focused")
	assert.Equal(t, " Type             none", paneLines(press(t, m, "tab"))[2], "nor in a pane without the focus")
	assert.Equal(t, ">Type             ‹ json ›", paneLines(press(t, m, "right"))[2])
	assert.Equal(t, ">Type             ‹ file ›", paneLines(press(t, m, "left"))[2])

	auth := press(t, m, "]", "]", "]")
	assert.Equal(t, ">Type             ‹ inherit ›", paneLines(auth)[2])
	assert.Equal(t, ">Type             ‹ api key ›", paneLines(press(t, auth, "left"))[2])

	g := press(t, openREST(t, sampleFake(), "go-notify/notify"), "down", "down", "]", "]", "]")
	assert.Equal(t, ">TLS              ‹ plaintext ›", paneLines(g)[2])
	assert.Equal(t, " Discovery        reflection", paneLines(g)[3])
	assert.Equal(t, ">Discovery        ‹ reflection ›", paneLines(press(t, g, "down"))[3])

	d := press(t, openSettings(t, plain(t, sampleFake()), "orders-api/v1"), "down")
	assert.Contains(t, dialogText(d), ">Auth             ‹ inherit ›")
	assert.Contains(t, dialogText(press(t, d, "up")), " Auth             inherit ")
	assert.Contains(t, dialogText(press(t, d, "right")), ">Auth             ‹ none ›")

	colour := press(t, start(t, Options{Backend: sampleFake()}, 100, 30), "j", "j", "j", "j", "j", "enter", "tab", "down", "down")
	assert.Contains(t, ansi.Strip(requestPane(colour)), ">Type             ‹ none ›")
}

func TestFocusedMethodHasArrows(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	head := func(m Model) string { return cut(paneLines(m)[0], 0, 28) }
	assert.Equal(t, ">‹ POST › https://example.te", head(m))
	assert.Equal(t, " POST    >https://example.te", head(press(t, m, "down")), "not focused")
	assert.Equal(t, " POST     https://example.te", head(press(t, m, "tab")), "nor in a pane without the focus")
	assert.Equal(t, ">‹ PUT ›  https://example.te", head(press(t, m, "right")))
	assert.Equal(t, ">‹ PATCH ›https://example.te", head(press(t, m, "right", "right")))
	assert.Equal(t, ">‹DELETE› https://example.te", head(press(t, m, "right", "right", "right")), "a long one has no room for the spaces")
	for range 5 {
		m = press(t, m, "right")
	}
	assert.Equal(t, ">‹OPTIONS›https://example.te", head(m))
	for i, r := range lines(m) {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}

	// while it is typed it is a field, as before
	typing := press(t, m, "enter")
	assert.NotContains(t, paneLines(typing)[0], "‹")
	// a method typed that is longer still is cut, arrows kept
	typing = press(t, typeText(t, press(t, typing, "ctrl+u"), "PROPFINDER"), "enter")
	assert.True(t, strings.HasPrefix(paneLines(typing)[0], ">‹PROPFI…›https://"), paneLines(typing)[0])
}
