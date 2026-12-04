package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rest"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// errPickMethod is why a gRPC request with no method is not sent, and
// errNoTarget why one with no server address is not.
var (
	errPickMethod = errors.New("pick a method first (ctrl+p)")
	errNoTarget   = errors.New("no server address")
)

// discoveringText is what the response pane says while the kind of a
// gRPC method is found out.
const discoveringText = "Discovering…"

// methodMsg carries the kind of the method of send number gen, found out
// with ctx, which the send goes on with; or why it could not be.
type methodMsg struct {
	gen  int
	ctx  context.Context
	kind rpc.MethodKind
	err  error
	spec core.Request // the request as it would be sent, when err is set
}

// startCall finds out, in a command, what kind of method the saved gRPC
// request calls, which may discover it; a request with no method is not
// sent.
func (m Model) startCall() (Model, tea.Cmd) {
	g := m.open.ed.work.GRPC
	if err := missingPart(g); err != nil {
		m, _ = m.setResponse(response{gen: m.resp.gen + 1, shown: true, err: err})
		return m, nil
	}
	m, ctx, gen, ok := m.begin(discoveringText)
	if !ok {
		return m, nil
	}
	b, ref, env := m.backend, m.open.ref, m.env
	call := func() tea.Msg {
		msg := methodMsg{gen: gen, ctx: ctx}
		mt, err := b.MethodOf(ctx, ref, env)
		if msg.kind, msg.err = mt.Kind, err; err != nil {
			msg.spec = b.Sent(ref, env)
			// A call that was attempted is in the history, as the command
			// line records it; failing to write it changes nothing else.
			_ = b.RecordFailure(ref, env, err)
		}
		return msg
	}
	return m, tea.Batch(call, m.tick(gen))
}

// missingPart is why the gRPC request g cannot be sent yet, if it cannot:
// the server address comes first, then the method.
func missingPart(g *core.GRPCSpec) error {
	switch {
	case strings.TrimSpace(g.Target) == "":
		return errNoTarget
	case g.Service == "" || g.Method == "":
		return errPickMethod
	}
	return nil
}

// gotMethod goes on with send number gen: a unary method is sent as a
// REST request is, and a stream of a streaming one is opened. A method
// that could not be found means nothing was sent.
func (m Model) gotMethod(msg methodMsg) (Model, tea.Cmd) {
	if !m.resp.sending || msg.gen != m.resp.gen {
		return m, nil
	}
	if msg.err != nil {
		return m.gotSent(sentMsg{gen: msg.gen, err: msg.err, spec: msg.spec}), nil
	}
	if msg.kind != rpc.Unary {
		m.resp.doing = openingText
		return m, m.openCmd(msg.ctx, msg.gen, msg.kind)
	}
	m.resp.doing = sendingText
	return m, m.sendCmd(msg.ctx, msg.gen)
}

// presentGRPC makes the gRPC status of res ready to show: the message, or
// the status's message and details, then the headers and the trailers.
func presentGRPC(st styles, res core.Result) respView {
	g := res.GRPC
	lines, raw := messageLines(st, g)
	if res.Outcome() == core.OutcomeErrorStatus {
		lines, raw = statusLines(st, g)
	}
	return respView{pages: []bodyView{newBody(lines), pairsPage(st, "headers", g.Headers), pairsPage(st, "trailers", g.Trailers)},
		labels: []string{"Message", counted("Headers", len(g.Headers)), counted("Trailers", len(g.Trailers))},
		raw:    raw, text: true}
}

// messageLines is the last message received, indented and coloured, and
// its JSON as it came.
func messageLines(st styles, g *core.GRPCResult) ([]string, string) {
	var last *core.StreamMessage
	for i := range g.Messages {
		if g.Messages[i].Direction == core.DirectionReceived {
			last = &g.Messages[i]
		}
	}
	if last == nil {
		return []string{st.dim.Render("Empty message.")}, ""
	}
	return jsonLines(st, last.JSON), last.JSON
}

// jsonLines is text indented when it is JSON, made safe to draw and, unless
// it is very large, coloured.
func jsonLines(st styles, text string) []string {
	text, _ = rest.Format(jsonType, []byte(text))
	lines := bodyText(text)
	if len(text) > maxColoured {
		return lines
	}
	return highlight(st, jsonType, lines)[:len(lines)]
}

// statusLines is the status's message, then each detail, indented when it
// is JSON, after a blank line; and the same text, not made safe to draw,
// for copying.
func statusLines(st styles, g *core.GRPCResult) ([]string, string) {
	message := g.Message
	if message == "" {
		message = "(no message)"
	}
	lines, raw := []string{st.err.Render(clean(message))}, []string{message}
	for _, d := range g.Details {
		text, _ := rest.Format(jsonType, []byte(d))
		lines = append(append(lines, ""), jsonLines(st, d)...)
		raw = append(raw, text)
	}
	return lines, strings.Join(raw, "\n")
}

// codeStyle is the style of a gRPC result's status: OK, or any other.
func (st styles) codeStyle(res core.Result) lipgloss.Style {
	if res.Outcome() == core.OutcomeOK {
		return st.codeOK
	}
	return st.codeErr
}
