package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// mask is what a secret value is drawn as until it is revealed: eight
// bullets, however long the value is.
const mask = "••••••••"

// revealsNothing reports whether v, a secret value, is a single variable
// reference such as {{token}}, which shows nothing secret and is drawn as
// it is, so that the user sees which variable it is.
func revealsNothing(v string) bool {
	refs := core.References(v)
	return len(refs) == 1 && refs[0].Start == 0 && refs[0].End == len(v)
}

// hides reports whether a secret value v is drawn masked: one with a
// value that is not a single reference, and not revealed.
func hides(v string, revealed bool) bool { return !revealed && v != "" && !revealsNothing(v) }

// typedHidden reports whether a field is edited with a bullet for each
// character: it holds a secret and was not revealed before editing began.
// Its value does not matter: whatever is typed over a single reference may
// be a secret. The request's Auth tab, the settings and the variable
// tables all ask this.
func typedHidden(secret, revealed bool) bool { return secret && !revealed }

// masked draws a secret value: the mask, or v drawn by show when it is
// revealed, empty or a single reference.
func masked(st styles, v string, revealed bool, show func(string) string) string {
	if hides(v, revealed) {
		return st.secret.Render(mask)
	}
	return show(v)
}

// secretFields are the fields of a request that hold credentials, masked
// until revealed.
var secretFields = map[what]bool{wToken: true, wPassword: true, wKeyValue: true}

// shows reports whether the stop s of e is revealed: it has the focus and
// was revealed with v.
func (e editor) shows(s stop) bool {
	return e.revealed && e.focus >= 0 && e.focus < len(e.stops()) && e.at() == s
}

// toggleReveal shows or hides the focused field when it holds a secret.
func (e editor) toggleReveal() editor {
	if s := e.at(); s.kind == stopField && secretFields[s.what] {
		e.revealed = !e.revealed
	}
	return e
}

// revealSecret is v: it shows or hides the focused secret field.
func (m Model) revealSecret() (Model, tea.Cmd) { return m.withEditor(editor.toggleReveal) }

// hideSecret hides the revealed field, when the focus leaves the pane.
func (m *Model) hideSecret() {
	if e, ok := m.ed(); ok {
		e.revealed = false
		m.setEd(e)
	}
}
