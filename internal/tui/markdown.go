package tui

import (
	"strings"

	"charm.land/glamour/v2"
	mdansi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// renderMarkdown renders text as Markdown with style, wrapped at w cells.
// It is Glamour, behind one name so that its failure can be tested.
var renderMarkdown = func(style mdansi.StyleConfig, w int, text string) (string, error) {
	r, err := glamour.NewTermRenderer(glamour.WithStyles(style), glamour.WithWordWrap(w))
	out := ""
	if err == nil {
		out, err = r.Render(text)
	}
	return out, err
}

// renderDescription makes a description ready to show w cells wide: made
// safe to draw first, so that it cannot carry escape sequences of its own,
// then rendered as Markdown in the theme's style, or in a plain style that
// keeps the structure without colour. Glamour marks links as terminal
// hyperlinks; those, and any other sequence but colour, are dropped, so a
// link shows as its text and its address. Without colour nothing but text
// is left. Text that cannot be rendered is shown as it is written.
func renderDescription(st styles, text string, w int) []string {
	if text == "" {
		return nil
	}
	text = rest.Sanitize(text)
	style := plainMarkdown()
	if !st.plain {
		style = st.markdown()
	}
	out, err := renderMarkdown(style, max(w, 1), text)
	if err != nil {
		return bodyText(text)
	}
	out = strings.ReplaceAll(out, "\t", "    ")
	if st.plain {
		out = ansi.Strip(out)
	} else {
		out = onlySGR(out)
	}
	return strings.Split(strings.TrimRight(out, "\n"), "\n")
}

// onlySGR is s with every escape sequence and control character dropped
// but SGR sequences, which only set colours and attributes, and newlines.
func onlySGR(s string) string {
	var b strings.Builder
	var state byte
	for len(s) > 0 {
		seq, width, n, next := ansi.DecodeSequence(s, state, nil)
		state, s = next, s[n:]
		sgr := strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m")
		if width > 0 || sgr || seq == "\n" {
			b.WriteString(seq)
		}
	}
	return b.String()
}
