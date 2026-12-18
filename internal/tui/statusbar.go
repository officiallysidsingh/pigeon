package tui

import (
	"slices"
	"strings"
)

// envKey is the key that picks the environment, as the header names it.
var envKey = keyFor(actEnvPicker)

// headerLine is the top row: the program's name, the environment, or none,
// with the key that changes it, and the help key.
func headerLine(st styles, width int, env string) string {
	shown := clean(env)
	if env == "" {
		shown = noEnvironment
	}
	left := " pigeon"
	right := "env: " + shown + " (" + envKey + ")  ? help "
	gap := width - displayWidth(left) - displayWidth(right)
	if gap < 1 {
		return st.paint(st.bar, fit(left+" "+right, width))
	}
	right = st.dim.Render("env: ") + st.env.Render(shown) + st.dim.Render(" (") + st.key.Render(envKey) + st.dim.Render(")") +
		"  " + st.hint("? help") + " "
	return st.paint(st.bar, st.app.Render(left)+strings.Repeat(" ", gap)+right)
}

// footerLine is the bottom row: message when there is one, in the error
// style when failed is set and as a passing note otherwise, or else as many
// of the key hints as fit whole. The last hint, which is the way out of a
// dialog, is kept: the ones before it go first.
func footerLine(st styles, width int, message string, failed bool, hints []string) string {
	if message == "" {
		for len(hints) > 1 && 1+displayWidth(strings.Join(hints, "  ")) > width {
			hints = slices.Delete(slices.Clone(hints), len(hints)-2, len(hints)-1)
		}
		return st.paint(st.bar, fit(" "+st.hints(hints, "  "), width))
	}
	line := fit(" "+message, width)
	if failed {
		return st.paint(st.bar, st.err.Render(line))
	}
	return st.paint(st.bar, st.busy.Render(line))
}
