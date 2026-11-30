package tui

import (
	"errors"
	"testing"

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
		">Type             inherit",
		`                  inherits bearer auth from collection "orders-api"`,
	}, paneLines(m)[2:4])

	// each type shows its fields
	m = press(t, m, "right")
	assert.Equal(t, core.AuthNone, work(m).Auth.Type)
	assert.Equal(t, ">Type             none", paneLines(m)[2])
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
