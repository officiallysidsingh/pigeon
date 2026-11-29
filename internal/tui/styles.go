package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// palette is the set of colours for one kind of terminal background.
type palette struct {
	accent, border, dim, err, selection color.Color
}

// The two palettes.
var (
	darkPalette = palette{
		accent:    lipgloss.Color("#B48EFF"),
		border:    lipgloss.Color("#5F5F5F"),
		dim:       lipgloss.Color("#8A8A8A"),
		err:       lipgloss.Color("#FF6B81"),
		selection: lipgloss.Color("#3A3A4A"),
	}
	lightPalette = palette{
		accent:    lipgloss.Color("#6236D6"),
		border:    lipgloss.Color("#A8A8A8"),
		dim:       lipgloss.Color("#6C6C6C"),
		err:       lipgloss.Color("#C4002B"),
		selection: lipgloss.Color("#E2DCF5"),
	}
)

// styles is how each part of the interface is drawn. With plain set no
// colour or attribute is ever applied, and focus is shown with a marker.
type styles struct {
	plain bool
	pal   palette

	accent, title, border, dim, err, selected lipgloss.Style
}

// newStyles returns the styles for a terminal: plain ones when noColor is
// set, otherwise the dark or light palette.
func newStyles(noColor, dark bool) styles {
	none := lipgloss.NewStyle()
	if noColor {
		return styles{plain: true, accent: none, title: none, border: none, dim: none, err: none, selected: none}
	}
	p := lightPalette
	if dark {
		p = darkPalette
	}
	return styles{
		pal:      p,
		accent:   none.Foreground(p.accent),
		title:    none.Foreground(p.accent).Bold(true),
		border:   none.Foreground(p.border),
		dim:      none.Foreground(p.dim),
		err:      none.Foreground(p.err).Bold(true),
		selected: none.Background(p.selection).Bold(true),
	}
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
