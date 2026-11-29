package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// styles is how each part of the interface is drawn, by role, from one
// Theme. With plain set no colour or attribute is ever applied, and focus is
// shown with a marker.
type styles struct {
	plain bool
	theme Theme

	// The grounds a line is painted on: the window, the header and footer
	// bar, a dialog, the selected sidebar row and the choice in a dialog. Each
	// is the SGR sequence paint applies; empty when plain.
	window, bar, dialog, selection, choice string

	text, dim, key, app, env, err, busy lipgloss.Style
	// The border and title of a pane without focus, of the pane with focus,
	// and of a dialog.
	border, title, focusBorder, focusTitle, dialogBorder, dialogTitle lipgloss.Style
}

// newStyles returns the styles for a terminal: plain ones when noColor is
// set, otherwise those of the Mocha theme.
func newStyles(noColor bool) styles {
	none := lipgloss.NewStyle()
	if noColor {
		return styles{plain: true, text: none, dim: none, key: none, app: none, env: none, err: none, busy: none,
			border: none, title: none, focusBorder: none, focusTitle: none, dialogBorder: none, dialogTitle: none}
	}
	t := Mocha
	fg := none.Foreground
	ground := func(bg color.Color) ansi.Style { return ansi.NewStyle().BackgroundColor(bg).ForegroundColor(t.Text) }
	return styles{
		theme:        t,
		window:       ground(t.Base).String(),
		bar:          ground(t.Mantle).String(),
		dialog:       ground(t.Surface0).String(),
		selection:    ground(t.Surface0).Bold().String(),
		choice:       ground(t.Surface1).Bold().String(),
		text:         fg(t.Text),
		dim:          fg(t.Overlay1),
		key:          fg(t.Lavender),
		app:          fg(t.Mauve).Bold(true),
		env:          fg(t.Green),
		err:          fg(t.Red).Bold(true),
		busy:         fg(t.Peach),
		border:       fg(t.Surface2),
		title:        fg(t.Surface2),
		focusBorder:  fg(t.Mauve),
		focusTitle:   fg(t.Mauve).Bold(true),
		dialogBorder: fg(t.Lavender),
		dialogTitle:  fg(t.Lavender).Bold(true),
	}
}

// paint puts s on ground, one of the grounds in st: every cell of s that
// its own styles leave without a background gets the ground's background,
// and text without a colour gets the text colour. Without colour s is
// returned as it is.
func (st styles) paint(ground, s string) string {
	if st.plain {
		return s
	}
	// Lip Gloss ends every styled segment with exactly ansi.ResetStyle, so
	// matching it exactly finds every place the ground must come back;
	// TestEveryCellHasABackground fails if Lip Gloss ever resets otherwise.
	return ground + strings.ReplaceAll(s, ansi.ResetStyle, ansi.ResetStyle+ground) + ansi.ResetStyle
}

// method is the style of a request's label.
func (st styles) method(label string) lipgloss.Style {
	if st.plain {
		return st.text
	}
	return st.text.Foreground(MethodColor(st.theme, label))
}

// splitHint splits a hint into its keys and its action. A hint is its keys,
// a space and a one-word action, except "type to filter", which names no
// key and is all action.
func splitHint(h string) (keys, action string) {
	i := strings.LastIndex(h, " ")
	if i < 0 || strings.HasPrefix(h, "type ") {
		return "", h
	}
	return h[:i], h[i+1:]
}

// hint draws one hint of the footer, a dialog or help: its keys in the key
// style and what they do dimmed.
func (st styles) hint(h string) string {
	keys, action := splitHint(h)
	if keys == "" {
		return st.dim.Render(action)
	}
	return st.key.Render(keys) + st.dim.Render(" "+action)
}

// hints draws hints separated by sep.
func (st styles) hints(hints []string, sep string) string {
	out := make([]string, len(hints))
	for i, h := range hints {
		out[i] = st.hint(h)
	}
	return strings.Join(out, st.dim.Render(sep))
}

// displayWidth is how many cells s takes on screen.
func displayWidth(s string) int { return lipgloss.Width(s) }

// pad fills s with spaces to width cells.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-displayWidth(s), 0))
}

// truncate cuts s to width cells, ending it with … when anything was cut.
func truncate(s string, width int) string { return ansi.Truncate(s, width, "…") }

// fit makes s exactly width cells wide.
func fit(s string, width int) string { return pad(truncate(s, width), width) }

// clean makes text from a file or an error safe to draw: control and escape
// characters become visible text, and so do newlines and tabs.
func clean(s string) string {
	s = rest.Sanitize(s)
	return strings.NewReplacer("\n", `\n`, "\t", `\t`).Replace(s)
}
