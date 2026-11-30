package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// knownVars is what the engine said of the open request's {{variables}},
// as load number gen found it: the names that have no value with the
// active environment, for the request as it was then (at, env, req).
// Until a load has answered, or when one failed, no reference is marked
// as having no value.
type knownVars struct {
	gen    int
	loaded bool
	names  map[string]bool
	asked  bool // a load was asked for the request below
	at     store.Ref
	env    string
	req    core.Request
}

// knownMsg carries the names with no value of load number gen, or why
// they could not be had.
type knownMsg struct {
	gen   int
	names []string
	err   error
}

// refreshKnown asks the engine again, in a command, which variables of the
// open request have no value, whenever the request, as edited, or the
// active environment changed since it last asked, or what they can take a
// value from changed (forgetKnown); nil otherwise, and with no request
// open or a history entry shown.
func (m *Model) refreshKnown() tea.Cmd {
	e, ok := m.ed()
	k := m.known
	if !ok || m.viewingHistory() || (k.asked && k.at == m.open.ref && k.env == m.env && sameRequest(k.req, e.work)) {
		return nil
	}
	m.known.gen++
	m.known.asked, m.known.at, m.known.env, m.known.req = true, m.open.ref, m.env, cloneRequest(e.work)
	b, ref, env, req, gen := m.backend, m.open.ref, m.env, cloneRequest(e.work), m.known.gen
	return func() tea.Msg {
		names, err := b.Unresolved(ref, req, env)
		return knownMsg{gen: gen, names: names, err: err}
	}
}

// forgetKnown makes the next update ask the engine again: what variables
// can take a value from has changed.
func (m *Model) forgetKnown() { m.known.asked = false }

// gotKnown keeps the names with no value, unless another load was asked
// for since; a failure is shown in the footer and marks nothing.
func (m Model) gotKnown(msg knownMsg) Model {
	switch {
	case msg.gen != m.known.gen:
		return m
	case msg.err != nil:
		m.known.loaded, m.known.names = false, nil
		m.fail(msg.err)
		return m
	}
	names := make(map[string]bool, len(msg.names))
	for _, n := range msg.names {
		names[n] = true
	}
	m.known.loaded, m.known.names = true, names
	return m
}

// unknown reports whether name is known to have no value.
func (m Model) unknown(name string) bool { return m.known.loaded && m.known.names[name] }

// vars draws s, already made safe to draw, with each {{name}} the engine
// would expand in the variable style, or in the unresolved style when it
// has no value. Other text in braces is left as it is.
func (m Model) vars(s string) string {
	var b strings.Builder
	at := 0
	for _, r := range core.References(s) {
		style := m.st.variable
		if m.unknown(r.Name) {
			style = m.st.unresolved
		}
		b.WriteString(s[at:r.Start])
		b.WriteString(style.Render(s[r.Start:r.End]))
		at = r.End
	}
	b.WriteString(s[at:])
	return b.String()
}

// unresolvedCount says how many variables the open request needs have no
// value, in the unresolved style, as the engine counted them, inherited
// auth included; empty when there are none.
func (m Model) unresolvedCount() string {
	n := 0
	if m.known.loaded && !m.viewingHistory() {
		n = len(m.known.names)
	}
	switch n {
	case 0:
		return ""
	case 1:
		return m.st.unresolved.Render("1 unresolved variable")
	}
	return m.st.unresolved.Render(fmt.Sprintf("%d unresolved variables", n))
}
