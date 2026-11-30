package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// authSourceMsg carries where a request's inherited auth comes from.
type authSourceMsg struct {
	ref store.Ref
	src store.AuthSource
	err error
}

// source is where the open request's inherited auth comes from, once it
// is known.
type source struct {
	loaded bool
	src    store.AuthSource
	err    error
}

// loadSource asks where ref's inherited auth comes from.
func loadSource(b Backend, ref store.Ref) tea.Cmd {
	return func() tea.Msg {
		src, err := b.AuthSource(ref)
		return authSourceMsg{ref: ref, src: src, err: err}
	}
}

// sourceCmd asks again where the open request's inherited auth comes
// from, forgetting the last answer; nil when no REST request is open.
func (m *Model) sourceCmd() tea.Cmd {
	e, ok := m.ed()
	if !ok || m.viewingHistory() {
		return nil
	}
	e.source = source{}
	m.setEd(e)
	return loadSource(m.backend, m.open.ref)
}

// gotSource shows where the open request's inherited auth comes from.
func (m Model) gotSource(msg authSourceMsg) Model {
	if e, ok := m.ed(); ok && m.open.ref == msg.ref {
		e.source = source{loaded: true, src: msg.src, err: msg.err}
		m.setEd(e)
	}
	return m
}

// sourceLine says where inherited auth comes from, under the auth type.
func (m Model) sourceLine(s source) string { return sourceText(m.st, s) }

// sourceText says where inherited auth comes from, under the auth type.
func sourceText(st styles, s source) string {
	text := ""
	switch {
	case !s.loaded:
		text = st.dim.Render("looking up…")
	case s.err != nil:
		text = st.err.Render(friendly(s.err))
	case s.src.Kind == "":
		text = st.dim.Render("none set above")
	default:
		typ := strings.ReplaceAll(string(s.src.Type), "_", " ")
		if s.src.Type == core.AuthNone {
			typ = "no"
		}
		text = st.dim.Render("inherits " + clean(typ) + " auth from " + s.src.Kind + ` "` + clean(s.src.Name) + `"`)
	}
	return pad("", valueX) + text
}

// inherits reports whether r takes its auth from above.
func inherits(r core.Request) bool { return r.Auth.Type == core.AuthInherit }
