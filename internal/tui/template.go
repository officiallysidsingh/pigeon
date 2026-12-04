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
	gen      int
	ref      store.Ref
	skeleton string
	err      error
}

// lookingUpText is what the footer says while the method is looked up.
const lookingUpText = "looking up the method…"

// methodLookup is a running look-up, number gen, of the method the request
// at ref calls, started while service/method were chosen. cancel stops it.
type methodLookup struct {
	on              bool
	gen             int
	cancel          context.CancelFunc
	ref             store.Ref
	service, method string
}

// template saves the open gRPC request, stopping any editing first, then
// looks up the template of its method's input. With no method chosen the
// footer says to pick one; while a look-up runs another is not started.
func (m Model) template() (Model, tea.Cmd) {
	e, ok := m.ed()
	switch {
	case !ok || !e.grpc() || m.tmpl.on || (m.viewingHistory() && m.readOnly()):
		return m, nil
	case e.work.GRPC.Service == "" || e.work.GRPC.Method == "":
		m.message = "pick a method first (ctrl+p)"
		return m, nil
	case m.streaming():
		m.message = "ctrl+g works once the stream has ended"
		return m, nil
	}
	if e.edit.on {
		m = m.stopEdit()
	}
	return m.save(Model.fetchTemplate)
}

// fetchTemplate looks up, in a command, the template of the saved
// request's method, with a context ctrl+x and esc cancel.
func (m Model) fetchTemplate() (Model, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	g := m.open.ed.work.GRPC
	m.lookupGen++
	m.tmpl = methodLookup{on: true, gen: m.lookupGen, cancel: cancel, ref: m.open.ref, service: g.Service, method: g.Method}
	b, ref, env, gen := m.backend, m.open.ref, m.env, m.lookupGen
	return m, func() tea.Msg {
		mt, err := b.MethodOf(ctx, ref, env)
		if err != nil {
			return templateMsg{gen: gen, ref: ref, err: err}
		}
		return templateMsg{gen: gen, ref: ref, skeleton: rpc.Skeleton(mt.Input)}
	}
}

// unchangedSince reports whether the result of the look-up l may be used:
// the same request is open with the same method, and no dialog, stream or
// send is in the way.
func (m Model) unchangedSince(l methodLookup) bool {
	e, ok := m.ed()
	if !ok || m.open.ref != l.ref || m.dlg != nil || m.streaming() || m.resp.sending {
		return false
	}
	return e.work.GRPC.Service == l.service && e.work.GRPC.Method == l.method
}

// cancelLookup stops the running look-up, if any; its result is dropped.
func (m Model) cancelLookup() Model {
	if m.tmpl.on {
		m.tmpl.cancel()
		m.tmpl.on = false
	}
	return m
}

// stopLookup is esc outside a field or dialog: it cancels the look-up.
func (m Model) stopLookup() (Model, tea.Cmd) { return m.cancelLookup(), nil }

// leaveHistory is esc in the history: it cancels the look-up, as esc does
// in every pane, and goes back to the collections.
func (m Model) leaveHistory() (Model, tea.Cmd) { return m.cancelLookup().hideHistory() }

// gotTemplate ends the look-up and uses its result, but only when nothing
// has changed since it started: it is the latest, the same request is
// open with the same method, and no dialog or stream is open. Then the
// template fills a blank message, or a question asks before replacing
// another; a message that is the template already stays. Otherwise the
// result is dropped.
func (m Model) gotTemplate(msg templateMsg) Model {
	l := m.tmpl
	if !l.on || msg.gen != l.gen {
		return m
	}
	m = m.cancelLookup()
	e, _ := m.ed()
	switch {
	case !m.unchangedSince(l):
	case msg.err != nil:
		m.fail(msg.err)
	case e.work.GRPC.Message == msg.skeleton:
	case strings.TrimSpace(e.work.GRPC.Message) == "":
		m = m.replaceMessage(msg.skeleton)
	default:
		m, _ = m.openDialog(templateDialog{ref: msg.ref, skeleton: msg.skeleton}) // unchangedSince: none open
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
	m = m.closeDialog()
	if msg.String() == "y" && m.isOpen(d.ref) {
		m = m.replaceMessage(d.skeleton)
	}
	return m, nil
}

func (templateDialog) view(st styles, _ int) (string, []string) {
	return "Template", []string{"", " Replace the message with a template? y/n", "", hintLine(st, "template", "   ")}
}

func (templateDialog) typing() bool { return false }

// request is the request whose message the question is about.
func (d templateDialog) request() store.Ref { return d.ref }

func (templateDialog) context() string { return "template" }

func (templateDialog) caret() *tea.Cursor { return nil }
