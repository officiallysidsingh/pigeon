package tui

import (
	"mime"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// maxColoured is the largest body that is coloured; a larger one is shown
// as it is.
const maxColoured = 1 << 20

// lexerFor is the lexer for a body of contentType, or nil to leave it as
// it is.
func lexerFor(contentType string) chroma.Lexer {
	mt, _, _ := mime.ParseMediaType(contentType)
	switch {
	case mt == "application/json" || strings.HasSuffix(mt, "+json"):
		return lexers.Get("json")
	case strings.HasSuffix(mt, "+xml"):
		return lexers.Get("xml")
	case mt == "" || mt == "text/plain":
		return nil
	}
	return lexers.MatchMimeType(mt)
}

// highlight colours the lines of a body of contentType, already made safe
// to draw, with the theme's syntax styles. Without colour, or for a type
// it does not know, the lines are returned as they are.
func highlight(st styles, contentType string, lines []string) []string {
	if st.plain {
		return lines
	}
	l := lexerFor(contentType)
	if l == nil {
		return lines
	}
	return colourLines(st, l, lines)
}

// colourLines colours lines with l, each token in the style for its type.
// A token that runs over several lines is coloured on each.
func colourLines(st styles, l chroma.Lexer, lines []string) []string {
	it, err := chroma.Coalesce(l).Tokenise(nil, strings.Join(lines, "\n"))
	if err != nil {
		return lines
	}
	out := []string{""}
	for _, tok := range it.Tokens() {
		style := st.token(tok.Type)
		for i, part := range strings.Split(tok.Value, "\n") {
			if i > 0 {
				out = append(out, "")
			}
			if part != "" {
				out[len(out)-1] += style.Render(part)
			}
		}
	}
	return out
}

// token is the style of a token of type t.
func (st styles) token(t chroma.TokenType) lipgloss.Style {
	switch {
	case t == chroma.KeywordConstant:
		return st.synConst
	case t.InCategory(chroma.Keyword):
		return st.synKeyword
	case t.InSubCategory(chroma.LiteralString):
		return st.synString
	case t.InSubCategory(chroma.LiteralNumber):
		return st.synNumber
	case t == chroma.NameTag || t == chroma.NameAttribute:
		return st.synName
	case t.InCategory(chroma.Punctuation):
		return st.synPunct
	case t.InCategory(chroma.Comment):
		return st.synComment
	}
	return st.text
}
