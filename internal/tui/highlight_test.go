package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// coloured reports whether s holds text drawn in the colour c.
func coloured(s, text string, c string) bool { return strings.Contains(s, c+"m"+text) }

func TestHighlightJSON(t *testing.T) {
	st := newStyles(false)
	lines := bodyText("{\n  \"name\": \"book\",\n  \"qty\": 2,\n  \"ok\": true,\n  \"none\": null\n}")
	out := highlight(st, "application/json; charset=utf-8", lines)
	require.Len(t, out, len(lines))
	all := strings.Join(out, "\n")
	assert.True(t, coloured(all, `"book"`, rgb(Mocha.Green)), "strings green")
	assert.True(t, coloured(all, "2", rgb(Mocha.Peach)), "numbers peach")
	assert.True(t, coloured(all, "true", rgb(Mocha.Peach)), "booleans peach")
	assert.True(t, coloured(all, "null", rgb(Mocha.Peach)), "null peach")
	assert.True(t, coloured(all, `"name"`, rgb(Mocha.Blue)), "keys blue")
	assert.True(t, coloured(all, "{", rgb(Mocha.Overlay2)), "punctuation overlay2")
	for i, l := range out {
		assert.Equal(t, displayWidth(lines[i]), displayWidth(l), "line %d keeps its width", i)
	}
	assert.True(t, coloured(strings.Join(highlight(st, "application/problem+json", lines), "\n"), `"book"`,
		rgb(Mocha.Green)))
}

func TestHighlightMarkup(t *testing.T) {
	st := newStyles(false)
	xml := strings.Join(highlight(st, "application/atom+xml", bodyText("<a b=\"c\"><!-- note\nmore --></a>")), "\n")
	assert.True(t, coloured(xml, "<a", rgb(Mocha.Blue)), "tags blue")
	assert.True(t, coloured(xml, "<!-- note", rgb(Mocha.Overlay2)), "comments overlay2")
	assert.True(t, coloured(xml, "more -->", rgb(Mocha.Overlay2)), "on each line")

	js := strings.Join(highlight(st, "application/javascript", bodyText("var a = 1; // c")), "\n")
	assert.True(t, coloured(js, "var", rgb(Mocha.Mauve)), "keywords mauve")
	assert.True(t, coloured(js, "a", rgb(Mocha.Text)), "everything else text")
}

func TestHighlightLeavesOtherBodiesAlone(t *testing.T) {
	lines := bodyText("plain words\n{\"a\": 1}")
	for _, ct := range []string{"", "text/plain", "application/x-unknown", ";;bad"} {
		assert.Equal(t, lines, highlight(newStyles(false), ct, lines), ct)
	}
	assert.Equal(t, lines, highlight(newStyles(true), "application/json", lines), "no colour without colour")
}

// brokenLexer fails to tokenise.
type brokenLexer struct{ chroma.Lexer }

func (brokenLexer) Tokenise(*chroma.TokeniseOptions, string) (chroma.Iterator, error) {
	return nil, errors.New("broken")
}

func TestHighlightFailureLeavesTheText(t *testing.T) {
	lines := []string{"a", "b"}
	assert.Equal(t, lines, colourLines(newStyles(false), brokenLexer{}, lines))
}

func TestLargeBodiesAreNotColoured(t *testing.T) {
	big := `{"a": "` + strings.Repeat("x", maxColoured) + `"}`
	res := core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Body: []byte(big),
		Headers: []core.Pair{{Name: "Content-Type", Value: "application/json"}}}}
	v := present(newStyles(false), failure{res: res}, 80)
	v.pages[0] = v.pages[0].resize(80, 5)
	assert.NotContains(t, strings.Join(v.pages[0].View(), ""), "\x1b")

	res.REST.Body = []byte(`{"a": "x"}`)
	v = present(newStyles(false), failure{res: res}, 80)
	v.pages[0] = v.pages[0].resize(80, 5)
	assert.Contains(t, strings.Join(v.pages[0].View(), ""), "\x1b")
}

func TestResponseBodyColoured(t *testing.T) {
	m := openAndSend(t, created())
	assert.Contains(t, view(m), "38;2;166;227;161m\"ord_81f2\"")
}
