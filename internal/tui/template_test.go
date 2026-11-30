package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// skeleton is the template of notifySend's input.
func skeleton() string { return rpc.Skeleton(notifySend().Input) }

func TestTemplateAsksBeforeReplacing(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Message = `{"text": "mine"}`
	m := openREST(t, f, notifyRef)
	f.calls = nil
	m = press(t, m, "ctrl+g")
	assert.Equal(t, []string{"MethodOf go-notify/notify "}, f.calls)
	require.IsType(t, templateDialog{}, m.dlg)
	assert.Contains(t, view(m), "Replace the message with a template? y/n")
	assert.Equal(t, " y replace  n keep", trimRight(footer(m)))

	kept := press(t, m, "n")
	assert.Nil(t, kept.dlg)
	assert.Equal(t, `{"text": "mine"}`, work(kept).GRPC.Message)

	m = press(t, m, "y")
	assert.Nil(t, m.dlg)
	assert.Equal(t, skeleton(), work(m).GRPC.Message)
	assert.True(t, m.modified())

	// the message is the template already: nothing to ask
	m = press(t, m, "ctrl+g")
	assert.Nil(t, m.dlg)
	assert.Equal(t, skeleton(), work(m).GRPC.Message)
}

func TestTemplateFillsABlankMessage(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Message = " \n"
	m := press(t, openREST(t, f, notifyRef), "ctrl+g")
	assert.Nil(t, m.dlg)
	assert.Equal(t, skeleton(), work(m).GRPC.Message)
}

func TestTemplateNeedsAMethod(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Method = ""
	m := openREST(t, f, notifyRef)
	f.calls = nil
	m = press(t, m, "ctrl+g")
	assert.Empty(t, f.calls)
	assert.Equal(t, " pick a method first (ctrl+p)", trimRight(footer(m)))
}

func TestTemplateFailure(t *testing.T) {
	f := grpcFake()
	f.methodErr = errors.New("unknown method \x1b[2J")
	m := press(t, openREST(t, f, notifyRef), "ctrl+g")
	assert.Nil(t, m.dlg)
	assert.Equal(t, ` unknown method \x1b[2J`, trimRight(footer(m)))
	assert.Empty(t, work(m).GRPC.Message)
}

func TestTemplateSavesFirstAndStopsEditing(t *testing.T) {
	f := grpcFake()
	m := openREST(t, f, notifyRef)
	m = press(t, m, "down", "down", "enter")
	m = typeText(t, m, "x")
	f.calls = nil
	m = press(t, m, "ctrl+g")
	assert.Equal(t, []string{"SaveRequest go-notify/notify", "Tree", "MethodOf go-notify/notify "}, f.calls)
	assert.False(t, m.open.ed.edit.on)
	assert.Equal(t, "x", f.reqs[notifyRef].GRPC.Message)
	m = press(t, m, "y")
	assert.Equal(t, skeleton(), work(m).GRPC.Message)
}

func TestTemplateForAnotherRequestIsDropped(t *testing.T) {
	f := grpcFake()
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+g"))
	m = press(t, next.(Model), "shift+tab", "down", "down", "down", "enter")
	require.Equal(t, "Get order", m.open.req.Name)
	m = settle(t, m, cmd).m
	assert.Nil(t, m.dlg)
	assert.Equal(t, core.KindREST, work(m).Kind)

	// and so is an answer for a request closed after asking
	m = openREST(t, withMessage(grpcFake(), "{}"), notifyRef)
	m = press(t, m, "ctrl+g")
	require.IsType(t, templateDialog{}, m.dlg)
	m.open = nil
	m = press(t, m, "y")
	assert.Nil(t, m.dlg)
}

func TestTemplateOnlyForGRPC(t *testing.T) {
	m := openREST(t, grpcFake(), "orders-api/list-orders")
	next, cmd := m.Update(keyMsg("ctrl+g"))
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))
}

// withMessage is f with the gRPC request's message set to s.
func withMessage(f *fakeBackend, s string) *fakeBackend {
	f.reqs[notifyRef].GRPC.Message = s
	return f
}

func TestTemplateArrivingWhileEditing(t *testing.T) {
	m := openREST(t, grpcFake(), notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+g"))
	m = press(t, next.(Model), "down", "down", "enter")
	require.True(t, m.editing())
	m = settle(t, m, cmd).m
	assert.False(t, m.editing(), "editing stops")
	assert.Equal(t, skeleton(), work(m).GRPC.Message)
	assert.False(t, templateDialog{}.typing())
}
