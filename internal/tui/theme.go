package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme is the single colour set of the interface: Catppuccin Mocha.
type Theme struct {
	Rosewater, Flamingo, Pink, Mauve, Red, Maroon, Peach, Yellow, Green, Teal,
	Sky, Sapphire, Blue, Lavender, Text, Subtext1, Subtext0, Overlay2, Overlay1,
	Overlay0, Surface2, Surface1, Surface0, Base, Mantle, Crust color.Color
}

// Mocha is Catppuccin Mocha, the theme the interface is drawn in. Its
// colours are 24-bit; the program downsamples them for terminals that show
// fewer.
var Mocha = Theme{
	Rosewater: lipgloss.Color("#f5e0dc"),
	Flamingo:  lipgloss.Color("#f2cdcd"),
	Pink:      lipgloss.Color("#f5c2e7"),
	Mauve:     lipgloss.Color("#cba6f7"),
	Red:       lipgloss.Color("#f38ba8"),
	Maroon:    lipgloss.Color("#eba0ac"),
	Peach:     lipgloss.Color("#fab387"),
	Yellow:    lipgloss.Color("#f9e2af"),
	Green:     lipgloss.Color("#a6e3a1"),
	Teal:      lipgloss.Color("#94e2d5"),
	Sky:       lipgloss.Color("#89dceb"),
	Sapphire:  lipgloss.Color("#74c7ec"),
	Blue:      lipgloss.Color("#89b4fa"),
	Lavender:  lipgloss.Color("#b4befe"),
	Text:      lipgloss.Color("#cdd6f4"),
	Subtext1:  lipgloss.Color("#bac2de"),
	Subtext0:  lipgloss.Color("#a6adc8"),
	Overlay2:  lipgloss.Color("#9399b2"),
	Overlay1:  lipgloss.Color("#7f849c"),
	Overlay0:  lipgloss.Color("#6c7086"),
	Surface2:  lipgloss.Color("#585b70"),
	Surface1:  lipgloss.Color("#45475a"),
	Surface0:  lipgloss.Color("#313244"),
	Base:      lipgloss.Color("#1e1e2e"),
	Mantle:    lipgloss.Color("#181825"),
	Crust:     lipgloss.Color("#11111b"),
}

// MethodColor is the colour of a request's label in t: its HTTP method, or
// gRPC. Any other label is drawn in the text colour.
func MethodColor(t Theme, label string) color.Color {
	switch label {
	case "GET":
		return t.Green
	case "POST":
		return t.Yellow
	case "PUT":
		return t.Blue
	case "PATCH":
		return t.Mauve
	case "DELETE":
		return t.Red
	case "HEAD", "OPTIONS":
		return t.Teal
	case "gRPC":
		return t.Sapphire
	}
	return t.Text
}
