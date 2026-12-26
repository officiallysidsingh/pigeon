package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// knownVars is what the open request's {{variables}} can take a value
// from, as load number gen read it for the request at at with the
// environment env: an engine.Resolver. The names with no value are worked
// out from it, without touching the disk, each time the request as edited
// changes. Until a load has answered, or when it failed, no reference is
// marked as having no value; a failed load is not tried again until what it
// depends on changes.
type knownVars struct {
	gen    int
	asked  bool // a load was asked for at and env
	at     store.Ref
	env    string
	loaded bool
	res    engine.Resolver
	req    core.Request // the request names was worked out for
	names  map[string]bool
}

// knownMsg carries the resolver of load number gen, or why it could not be
// read.
type knownMsg struct {
	gen int
	res engine.Resolver
	err error
}

// refreshKnown keeps the names with no value up to date after an update:
// it reads the resolver again, in a command, when the open request, the
// environment or what they depend on (forgetKnown) changed since it last
// asked; otherwise it works the names out again, in memory, when the
// request as edited changed. Nothing is done with no request open or a
// history entry shown.
func (m *Model) refreshKnown() tea.Cmd {
	e, ok := m.ed()
	switch {
	case !ok || m.viewingHistory():
		return nil
	case !m.known.asked || m.known.at != m.open.ref || m.known.env != m.env:
		return m.loadResolver()
	case m.known.loaded && !sameRequest(m.known.req, e.work):
		m.known = m.known.with(e.work)
	}
	return nil
}

// loadResolver reads the resolver of the open request with the active
// environment, in a command, as load number gen.
func (m *Model) loadResolver() tea.Cmd {
	m.known.gen++
	m.known.asked, m.known.at, m.known.env = true, m.open.ref, m.env
	b, ref, env, gen := m.backend, m.open.ref, m.env, m.known.gen
	return func() tea.Msg {
		res, err := b.Resolver(ref, env)
		return knownMsg{gen: gen, res: res, err: err}
	}
}

// with is k with the names that have no value in req.
func (k knownVars) with(req core.Request) knownVars {
	k.req = cloneRequest(req)
	k.names = map[string]bool{}
	for _, n := range k.res.Unresolved(req) {
		k.names[n] = true
	}
	return k
}

// forgetKnown makes the next update read the resolver again: what the
// variables can take a value from has changed.
func (m *Model) forgetKnown() { m.known.asked = false }

// gotKnown keeps the resolver read, unless another load was asked for
// since, and works out the names with no value; a failure is shown in the
// footer, once, and marks nothing.
func (m Model) gotKnown(msg knownMsg) Model {
	switch {
	case msg.gen != m.known.gen:
		return m
	case msg.err != nil:
		m.known.loaded, m.known.names = false, nil
		m.fail(msg.err)
		return m
	}
	m.known.loaded, m.known.res = true, msg.res
	if e, ok := m.ed(); ok {
		m.known = m.known.with(e.work)
	}
	return m
}

// unknown reports whether name is known to have no value.
func (m Model) unknown(name string) bool { return m.known.loaded && m.known.names[name] }

// vars draws s, already made safe to draw, with each {{name}} the engine
// would expand in the variable style, or in the unresolved colour and
// underlined when it has no value. Other text in braces is left as it is.
func (m Model) vars(s string) string {
	var b strings.Builder
	at := 0
	for _, r := range core.References(s) {
		ref := m.st.variable.Render(s[r.Start:r.End])
		if m.unknown(r.Name) {
			ref = m.st.missing(s[r.Start:r.End])
		}
		b.WriteString(s[at:r.Start])
		b.WriteString(ref)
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
		return m.st.unresolved.Render("1 variable with no value")
	}
	return m.st.unresolved.Render(fmt.Sprintf("%d variables with no value", n))
}

// withVariable is vars with v: in the place of the variable of its name,
// secret when that was, or last.
func withVariable(vars []core.Variable, v core.Variable) []core.Variable {
	out := slices.Clone(vars)
	i := slices.IndexFunc(out, func(have core.Variable) bool { return have.Name == v.Name })
	if i < 0 {
		return append(out, v)
	}
	v.Secret = v.Secret || out[i].Secret
	out[i] = v
	return out
}

// changedNames are the names of the variables that are not the same in was
// and now, those added and removed included.
func changedNames(was, now []core.Variable) []string {
	var out []string
	missing := func(from, in []core.Variable) {
		for _, v := range from {
			if !slices.Contains(in, v) {
				out = append(out, v.Name)
			}
		}
	}
	missing(was, now)
	missing(now, was)
	return out
}

// forgetKnownAfter is forgetKnown when res captured a value.
func (m *Model) forgetKnownAfter(res core.Result) {
	if slices.ContainsFunc(res.Captures, func(c core.CaptureResult) bool { return c.State == core.CheckPassed }) {
		m.forgetKnown()
	}
}
