package tui

import "github.com/officiallysidsingh/pigeon/internal/core"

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

// masked draws a secret value: the mask, or v drawn by show when it is
// revealed, empty or a single reference.
func masked(st styles, v string, revealed bool, show func(string) string) string {
	if hides(v, revealed) {
		return st.secret.Render(mask)
	}
	return show(v)
}
