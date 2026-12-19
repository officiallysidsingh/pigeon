package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestRenameFolderKeepsOpenRequest(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1/get-order"), "enter")
	m = press(t, selectRef(t, m, "orders-api/v1"), "r", "backspace", "backspace")
	m = typeText(t, m, "Version 1")
	m = press(t, m, "enter")
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/version-1/get-order"), m.open.ref)
	assert.Contains(t, lines(m)[1], "Request · Get order")
	assert.Contains(t, requestPane(m), " GET ▾       https://example.test/orders/1 ")
}

func TestMoveFolderKeepsOpenRequest(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1/get-order"), "enter")
	m = press(t, selectRef(t, m, "orders-api/v1"), "m", "down", "enter")
	assert.Contains(t, f.calls, "Move orders-api/v1 go-notify")
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("go-notify/v1/get-order"), m.open.ref)
	assert.Contains(t, lines(m)[1], "Request · Get order")
}

func TestRenameKeepsCollapseState(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1"), "left", "r", "backspace", "backspace")
	m = typeText(t, m, "Version 1")
	m = press(t, m, "enter")
	assert.Equal(t, ">   ▸ Version 1", sidebar(m)[3])
	assert.True(t, m.collapsed["orders-api/version-1"])
	assert.False(t, m.collapsed["orders-api/v1"])

	// and a collapsed folder inside a renamed collection
	m = press(t, selectRef(t, m, "orders-api"), "r")
	m = typeText(t, m, "2")
	m = press(t, m, "enter")
	assert.True(t, m.collapsed["orders-api2/version-1"])
	assert.Equal(t, "    ▸ Version 1", sidebar(m)[3])
}

func TestPendingOpenFollowsRename(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/v1/get-order")
	next, load := m.Update(keyMsg("enter"))
	msg := load()
	m = press(t, selectRef(t, next.(Model), "orders-api/v1"), "r", "backspace", "backspace")
	m = typeText(t, m, "w")
	m = press(t, m, "enter")
	assert.Equal(t, store.Ref("orders-api/w/get-order"), m.opening)
	m = send(t, m, msg).m
	require.NotNil(t, m.open)
	assert.Equal(t, store.Ref("orders-api/w/get-order"), m.open.ref)
}

func TestDeleteContainerClosesOpenRequest(t *testing.T) {
	f := sampleFake()
	m := press(t, selectRef(t, plain(t, f), "orders-api/v1/get-order"), "enter")
	m = press(t, selectRef(t, m, "orders-api"), "d", "Y")
	assert.Nil(t, m.open)
}
