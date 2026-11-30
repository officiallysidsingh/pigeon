package tui

import (
	"fmt"
	"image/color"

	mdansi "charm.land/glamour/v2/ansi"
	"github.com/charmbracelet/x/ansi"
)

// This file builds the styles Glamour renders descriptions with: one from
// the theme, and a plain one for no colour. Glamour's own styles are not
// used.

// hexOf writes c as Glamour takes a colour.
func hexOf(c color.Color) *string {
	r, g, b, _ := c.RGBA()
	s := fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
	return &s
}

// on is a set attribute.
func on() *bool {
	t := true
	return &t
}

// uintOf is n as Glamour takes a size.
func uintOf(n uint) *uint { return &n }

// structure is what both styles share: the prefixes that show headings,
// list items, quotes, code blocks and rules without colour. A list item's
// marker is its styled prefix, so that it takes the marker's colour and
// the item's text keeps its own.
func structure() mdansi.StyleConfig {
	heading := func(prefix string) mdansi.StyleBlock {
		return mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Prefix: prefix}}
	}
	return mdansi.StyleConfig{
		Heading: mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{BlockSuffix: "\n"}},
		H1:      heading("# "), H2: heading("## "), H3: heading("### "),
		H4: heading("#### "), H5: heading("##### "), H6: heading("###### "),
		List:           mdansi.StyleList{LevelIndent: 2},
		Item:           mdansi.StylePrimitive{Prefix: "• "},
		Enumeration:    mdansi.StylePrimitive{Prefix: ". "},
		Task:           mdansi.StyleTask{Ticked: "[x] ", Unticked: "[ ] "},
		BlockQuote:     mdansi.StyleBlock{Indent: uintOf(1), IndentToken: ptr("│ ")},
		CodeBlock:      mdansi.StyleCodeBlock{StyleBlock: mdansi.StyleBlock{Margin: uintOf(2)}},
		HorizontalRule: mdansi.StylePrimitive{Format: "\n--------\n"},
		ImageText:      mdansi.StylePrimitive{Format: "Image: {{.text}} →"},
		Table:          mdansi.StyleTable{CenterSeparator: ptr("┼"), ColumnSeparator: ptr("│"), RowSeparator: ptr("─")},
	}
}

// ptr is a pointer to s.
func ptr(s string) *string { return &s }

// plainMarkdown is the style descriptions are rendered in without colour.
func plainMarkdown() mdansi.StyleConfig { return structure() }

// markdown is the style descriptions are rendered in, from the theme:
// headings mauve and bold, links blue and underlined, inline code peach
// on surface0, code blocks text on mantle, quotes overlay1 and italic
// behind a surface2 bar, list markers lavender, emphasis italic, strong
// text bold, rules surface2, and the rest text.
func (st styles) markdown() mdansi.StyleConfig {
	t := st.theme
	s := structure()
	text := mdansi.StylePrimitive{Color: hexOf(t.Text)}
	s.Document = mdansi.StyleBlock{StylePrimitive: text}
	s.Heading.Color, s.Heading.Bold = hexOf(t.Mauve), on()
	s.Link = mdansi.StylePrimitive{Color: hexOf(t.Blue), Underline: on()}
	s.LinkText = text
	s.Code = mdansi.StyleBlock{StylePrimitive: mdansi.StylePrimitive{Color: hexOf(t.Peach), BackgroundColor: hexOf(t.Surface0)}}
	s.CodeBlock.Color, s.CodeBlock.BackgroundColor = hexOf(t.Text), hexOf(t.Mantle)
	s.BlockQuote.Color, s.BlockQuote.Italic = hexOf(t.Overlay1), on()
	s.BlockQuote.IndentToken = ptr(ansi.NewStyle().ForegroundColor(t.Surface2).Styled("│") + " ")
	s.Item.Color, s.Enumeration.Color = hexOf(t.Lavender), hexOf(t.Lavender)
	s.Emph = mdansi.StylePrimitive{Color: hexOf(t.Text), Italic: on()}
	s.Strong = mdansi.StylePrimitive{Color: hexOf(t.Text), Bold: on()}
	s.HorizontalRule.Color = hexOf(t.Surface2)
	return s
}
