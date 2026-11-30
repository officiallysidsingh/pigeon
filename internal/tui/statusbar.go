package tui

import "strings"

// headerLine is the top row: the program's name, the environment, with a
// ▾ saying it can be changed, or none, and the help key.
func headerLine(st styles, width int, env string) string {
	shown := clean(env) + " ▾"
	if env == "" {
		shown = noEnvironment
	}
	left := " pigeon"
	right := "env: " + shown + "  ? help "
	gap := width - displayWidth(left) - displayWidth(right)
	if gap < 1 {
		return st.paint(st.bar, fit(left+" "+right, width))
	}
	right = st.dim.Render("env: ") + st.env.Render(shown) + "  " + st.hint("? help") + " "
	return st.paint(st.bar, st.app.Render(left)+strings.Repeat(" ", gap)+right)
}

// footerLine is the bottom row: message when there is one, in the error
// style when failed is set and as a passing note otherwise, or else as many
// of the key hints as fit whole.
func footerLine(st styles, width int, message string, failed bool, hints []string) string {
	if message == "" {
		n := len(hints)
		for n > 1 && 1+displayWidth(strings.Join(hints[:n], "  ")) > width {
			n--
		}
		return st.paint(st.bar, fit(" "+st.hints(hints[:n], "  "), width))
	}
	line := fit(" "+message, width)
	if failed {
		return st.paint(st.bar, st.err.Render(line))
	}
	return st.paint(st.bar, st.busy.Render(line))
}
