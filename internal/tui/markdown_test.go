package tui

import (
	"errors"
	"strings"
	"testing"

	mdansi "charm.land/glamour/v2/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const sampleMarkdown = "# Orders API\n\nSome *em* and **strong** text with `code` and a [link](https://example.test/docs).\n\n" +
	"- one\n- two\n  - nested\n\n1. first\n2. second\n\n> quoted\n\n```\nfunc x() {\n    y()\n}\n```\n\n---\n\nend"

func TestDescriptionRenderedAsMarkdown(t *testing.T) {
	st := newStyles(false)
	out := strings.Join(renderDescription(st, sampleMarkdown, 60), "\n")
	plainOut := ansiStrip(out)
	for _, want := range []string{"# Orders API", "link", "https://example.test/docs", "• one", "  • nested", "1. first",
		"    y()", "│ quoted", "end"} {
		assert.Contains(t, plainOut, want)
	}
	assert.NotContains(t, out, "\x1b]", "no terminal hyperlinks")
	assert.NotContains(t, plainOut, "**", "emphasis is styled, not spelled")
	for name, seq := range map[string]string{
		"heading mauve bold":     rgb(Mocha.Mauve) + ";1m",
		"link blue underlined":   rgb(Mocha.Blue) + ";4m",
		"code peach on surface0": rgb(Mocha.Peach) + ";48;" + rgb(Mocha.Surface0),
		"block on mantle":        rgb(Mocha.Text) + ";48;" + rgb(Mocha.Mantle),
		"quote subtext0 italic":  rgb(Mocha.Subtext0) + ";3m",
		"quote bar surface2":     rgb(Mocha.Surface2) + "m│",
		"list marker lavender":   rgb(Mocha.Lavender) + "m",
		"emphasis italic":        rgb(Mocha.Text) + ";3m",
		"strong bold":            rgb(Mocha.Text) + ";1m",
		"rule surface2":          rgb(Mocha.Surface2) + "m",
	} {
		assert.Contains(t, out, seq, name)
	}
	for _, l := range strings.Split(out, "\n") {
		assert.LessOrEqual(t, displayWidth(l), 60)
	}
}

func TestDescriptionWithoutColourHasNoEscapes(t *testing.T) {
	out := strings.Join(renderDescription(newStyles(true), sampleMarkdown, 60), "\n")
	assert.NotContains(t, out, "\x1b")
	for _, want := range []string{"# Orders API", "Some em and strong text with code", "link", "https://example.test/docs",
		"• one", "  • nested", "1. first", "2. second", "│ quoted", "  func x() {", "      y()", "--------", "end"} {
		assert.Contains(t, out, want)
	}
}

func TestDescriptionCannotInjectEscapes(t *testing.T) {
	for _, noColor := range []bool{false, true} {
		out := strings.Join(renderDescription(newStyles(noColor), "a \x1b[2J b \x1b]8;;http://x\x07c\x07\n\x9b31m", 60), "\n")
		assert.Contains(t, ansiStrip(out), `\x1b[2J`)
		assert.Contains(t, ansiStrip(out), `\x1b]8;;http://x\x07c\x07`)
		assert.NotContains(t, out, "\x1b[2J")
		assert.NotContains(t, out, "\x1b]")
		assert.NotContains(t, out, "\x07")
		assert.NotContains(t, out, "\u009b")
	}
	assert.Empty(t, renderDescription(newStyles(false), "", 60))
	assert.Equal(t, []string{"a    b"}, trimLines(renderDescription(newStyles(true), "a\tb", 60)), "tabs become spaces")
}

func TestDescriptionFallsBackWhenItCannotBeRendered(t *testing.T) {
	real := renderMarkdown
	t.Cleanup(func() { renderMarkdown = real })
	renderMarkdown = func(mdansi.StyleConfig, int, string) (string, error) { return "", errors.New("boom") }
	assert.Equal(t, []string{"# T", "x\\x1b"}, renderDescription(newStyles(false), "# T\nx\x1b", 60))
}

func TestOnlySGRKept(t *testing.T) {
	in := "\x1b[31ma\x1b[m\x1b]8;id=1;http://x\x07b\x1b]8;;\x07\x1b[2Jc\n\x1b[1md"
	assert.Equal(t, "\x1b[31ma\x1b[mbc\n\x1b[1md", onlySGR(in))
}

func TestSettingsShowTheDescriptionRendered(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "# Orders\n\n- **one**",
		Auth: core.Auth{Type: core.AuthInherit}}
	m := openSettings(t, plain(t, f), "orders-api")
	box := dialogText(m)
	assert.Contains(t, box, "# Orders")
	assert.Contains(t, box, "• one")
	assert.NotContains(t, box, "**one**")
	m = press(t, m, "enter")
	assert.Contains(t, dialogText(m), "**one**", "edited as it is written")
	m = press(t, m, "esc")
	require.NotContains(t, dialogText(m), "**one**")
}

// trimLines is lines with their trailing spaces cut, and the empty ones
// dropped.
func trimLines(lines []string) []string {
	var out []string
	for _, l := range lines {
		if l = strings.TrimRight(l, " "); l != "" {
			out = append(out, l)
		}
	}
	return out
}
