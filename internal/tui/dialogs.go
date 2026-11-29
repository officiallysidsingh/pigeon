package tui

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// box draws a bordered box w by h cells with title in its top border. The
// body is cut and padded to fit inside.
func box(st styles, w, h int, title string, focused bool, body []string) []string {
	border, heading := st.border, st.dim
	if focused {
		border, heading = st.accent, st.title
		if st.plain {
			title = "▶ " + title
		}
	}
	title = truncate(title, w-6)
	top := border.Render("┌─ ") + heading.Render(title) +
		border.Render(" "+strings.Repeat("─", w-5-displayWidth(title))+"┐")
	out := []string{top}
	side := border.Render("│")
	for i := range h - 2 {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		out = append(out, side+fit(line, w-2)+side)
	}
	return append(out, border.Render("└"+strings.Repeat("─", w-2)+"┘"))
}

// overlay draws box centred on frame, a window width cells wide.
func overlay(frame string, width int, box []string) string {
	rows := strings.Split(frame, "\n")
	bw := displayWidth(box[0])
	x := (width - bw) / 2
	y := (len(rows) - len(box)) / 2
	for i, b := range box {
		r := rows[y+i]
		rows[y+i] = ansi.Truncate(r, x, "") + b + ansi.TruncateLeft(r, x+bw, "")
	}
	return strings.Join(rows, "\n")
}

// helpBox is the help overlay for the focused pane.
func (m Model) helpBox() []string {
	body := append(helpLines(m.focus), "", "? or esc closes help")
	w := 0
	for _, l := range body {
		w = max(w, displayWidth(l))
	}
	w = min(w+4, m.width-4)
	h := min(len(body)+2, m.height-2)
	padded := make([]string, len(body))
	for i, l := range body {
		padded[i] = " " + l
	}
	return box(m.st, w, h, "Help · "+paneTitle(m.focus), true, padded)
}

// paneTitle is the title shown on p.
func paneTitle(p Pane) string {
	return [...]string{"Collections", "Request", "Response"}[p]
}

// edit applies a key to the text of a field: backspace removes the last
// character, and a printable key adds its text.
func edit(s string, msg tea.KeyPressMsg) string {
	if msg.String() == "backspace" {
		_, size := utf8.DecodeLastRuneInString(s)
		return s[:len(s)-size]
	}
	return s + msg.Text
}
