package tui

import "strings"

// headerLine is the top row: the program's name, the environment and the
// help key.
func headerLine(st styles, width int, env string) string {
	if env == "" {
		env = "none"
	}
	left := " pigeon"
	right := "env: " + clean(env) + "  ? help "
	gap := width - displayWidth(left) - displayWidth(right)
	if gap < 1 {
		return fit(left+" "+right, width)
	}
	return st.title.Render(left) + strings.Repeat(" ", gap) + st.dim.Render(right)
}

// footerLine is the bottom row: message when there is one, in the error
// style when failed is set, or else the key hints.
func footerLine(st styles, width int, message string, failed bool, hints []string) string {
	if message == "" {
		return st.dim.Render(fit(" "+strings.Join(hints, "  "), width))
	}
	line := fit(" "+message, width)
	if failed {
		return st.err.Render(line)
	}
	return line
}
