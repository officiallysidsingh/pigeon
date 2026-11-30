package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// knownVars is what the open request's {{variables}} can take a value
// from, as load number gen found it: the names of the active environment's
// variables and of its collection's. Until they are loaded, or when they
// could not be, no reference is marked as having no value.
type knownVars struct {
	gen    int
	loaded bool
	names  map[string]bool
}

// knownMsg carries the variables of load number gen, or why they could
// not be loaded.
type knownMsg struct {
	gen  int
	vars []core.Variable
	err  error
}

// loadKnown loads, in a command, the variables the open request can see
// with the active environment; nil when no request is open.
func (m *Model) loadKnown() tea.Cmd {
	m.known.gen++
	m.known.loaded, m.known.names = false, nil
	if _, ok := m.ed(); !ok || m.viewingHistory() {
		return nil
	}
	b, ref, env, gen := m.backend, m.open.ref, m.env, m.known.gen
	return func() tea.Msg {
		vars, err := b.KnownVariables(ref, env)
		return knownMsg{gen: gen, vars: vars, err: err}
	}
}

// gotKnown keeps the variables loaded, unless another load was asked for
// since; a failure is shown in the footer.
func (m Model) gotKnown(msg knownMsg) Model {
	switch {
	case msg.gen != m.known.gen:
		return m
	case msg.err != nil:
		m.fail(msg.err)
		return m
	}
	names := make(map[string]bool, len(msg.vars))
	for _, v := range msg.vars {
		names[v.Name] = true
	}
	m.known.loaded, m.known.names = true, names
	return m
}

// unknown reports whether name is known to have no value.
func (m Model) unknown(name string) bool { return m.known.loaded && !m.known.names[name] }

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

// unresolvedCount says how many variables the open request refers to have
// no value, in the unresolved style; empty when there are none.
func (m Model) unresolvedCount() string {
	e, ok := m.ed()
	if !ok {
		return ""
	}
	n := 0
	for _, name := range e.work.VariableNames() {
		if m.unknown(name) {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return m.st.unresolved.Render("1 unresolved variable")
	}
	return m.st.unresolved.Render(fmt.Sprintf("%d unresolved variables", n))
}
