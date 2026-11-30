package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// templateMsg carries the template of the input of the method the request
// at ref calls, or why it could not be had.
type templateMsg struct {
	ref      store.Ref
	skeleton string
	err      error
}

// template saves the open gRPC request, stopping any editing first, then
// asks for the template of its method's input. With no method chosen the
// footer says to pick one.
func (m Model) template() (Model, tea.Cmd) {
	e, ok := m.ed()
	switch {
	case !ok || !e.grpc():
		return m, nil
	case e.work.GRPC.Service == "" || e.work.GRPC.Method == "":
		m.message = "pick a method first (ctrl+p)"
		return m, nil
	}
	if e.edit.on {
		m = m.stopEdit()
	}
	return m.save(Model.fetchTemplate)
}

// fetchTemplate asks for the template of the saved request's method.
func (m Model) fetchTemplate() (Model, tea.Cmd) {
	b, ref, env := m.backend, m.open.ref, m.env
	return m, func() tea.Msg {
		mt, err := b.MethodOf(context.Background(), ref, env)
		if err != nil {
			return templateMsg{ref: ref, err: err}
		}
		return templateMsg{ref: ref, skeleton: rpc.Skeleton(mt.Input)}
	}
}

// gotTemplate puts the template in a blank message, or asks before
// replacing another one; a message that is the template already stays.
func (m Model) gotTemplate(msg templateMsg) Model {
	e, ok := m.ed()
	switch {
	case msg.err != nil:
		m.fail(msg.err)
	case !ok || m.open.ref != msg.ref, e.work.GRPC.Message == msg.skeleton:
	case strings.TrimSpace(e.work.GRPC.Message) == "":
		m = m.replaceMessage(msg.skeleton)
	default:
		m.dlg = templateDialog{ref: msg.ref, skeleton: msg.skeleton}
	}
	return m
}

// replaceMessage makes text the open request's message, stopping any
// editing first.
func (m Model) replaceMessage(text string) Model {
	if m.editing() {
		m = m.stopEdit()
	}
	e, _ := m.ed()
	m.setEd(e.change(func(r *core.Request) { r.GRPC.Message = text }))
	return m
}

// templateDialog asks before replacing the message of the request at ref
// with a template.
type templateDialog struct {
	ref      store.Ref
	skeleton string
}

func (d templateDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m.dlg = nil
	if msg.String() == "y" && m.isOpen(d.ref) {
		m = m.replaceMessage(d.skeleton)
	}
	return m, nil
}

func (templateDialog) view(st styles, _ int) (string, []string) {
	return "Template", []string{"", " Replace the message with a template? y/n", "", hintLine(st, "template", "   ")}
}

func (templateDialog) typing() bool { return false }

func (templateDialog) context() string { return "template" }

func (templateDialog) caret() *tea.Cursor { return nil }
