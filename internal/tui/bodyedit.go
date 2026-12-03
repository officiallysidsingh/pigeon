package tui

import (
	"errors"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// AreaKeys are the editing keys of the body's text area beyond those of
// FieldKeys, which it takes too. Any other key types its text, if it has
// any; esc stops editing.
var AreaKeys = []FieldKey{
	{Keys: []string{"up", "down"}, Action: "move the cursor a line", Hint: "line"},
	{Keys: []string{"enter"}, Action: "start a new line", Hint: "newline"},
	{Keys: []string{"tab"}, Action: "insert two spaces", Hint: "indent"},
}

// indent is what tab inserts in the text area.
const indent = "  "

// areaKeyMap binds the keys of FieldKeys and AreaKeys, but tab, which the
// area handles itself, and ctrl+e, which picks the environment while the
// body is edited, and nothing else. Paste in particular stays unbound, so
// that Update never reads the system clipboard.
func areaKeyMap() textarea.KeyMap {
	bind := func(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }
	return textarea.KeyMap{
		CharacterForward:        bind("right"),
		CharacterBackward:       bind("left"),
		WordForward:             bind("alt+right", "ctrl+right", "alt+f"),
		WordBackward:            bind("alt+left", "ctrl+left", "alt+b"),
		LineStart:               bind("home", "ctrl+a"),
		LineEnd:                 bind("end"),
		DeleteCharacterBackward: bind("backspace"),
		DeleteCharacterForward:  bind("delete"),
		DeleteWordBackward:      bind("ctrl+w", "alt+backspace"),
		DeleteBeforeCursor:      bind("ctrl+u"),
		DeleteAfterCursor:       bind("ctrl+k"),
		LinePrevious:            bind("up"),
		LineNext:                bind("down"),
		InsertNewline:           bind("enter"),
	}
}

// area is the body's text area. It wraps the Bubbles text area, so that
// nothing else depends on the component. Its cursor is the terminal's own,
// placed by the view.
type area struct{ ta textarea.Model }

// newArea returns a focused text area holding value, w by h cells, with the
// cursor at the start.
func newArea(st styles, value string, w, h int) area {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.CharLimit, ta.MaxHeight, ta.MaxWidth = 0, 0, 0
	ta.KeyMap = areaKeyMap()
	ta.SetVirtualCursor(false)
	state := textarea.StyleState{Text: st.text, CursorLine: st.text, EndOfBuffer: st.dim, Placeholder: st.dim,
		Prompt: st.text, LineNumber: st.dim, CursorLineNumber: st.dim, Selection: st.text}
	ta.SetStyles(textarea.Styles{Focused: state, Blurred: state, Cursor: textarea.CursorStyle{Shape: tea.CursorBar}})
	ta.SetValue(value)
	_ = ta.Focus()
	ta.MoveToBegin()
	return area{ta: ta}.resize(w, h)
}

// resize makes a w by h cells.
func (a area) resize(w, h int) area {
	if a.ta.Width() != w {
		a.ta.SetWidth(w)
	}
	if a.ta.Height() != h {
		a.ta.SetHeight(h)
	}
	return a
}

// Update handles a key or a paste; tab inserts two spaces, and typed or
// pasted text is made to fit first, so that the area never rewrites it.
func (a area) Update(msg tea.Msg) (area, tea.Cmd) {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		if m.String() == "tab" {
			a.ta.InsertString(indent)
			return a, nil
		}
		m.Text = areaText(m.Text)
		msg = m
	case tea.PasteMsg:
		msg = tea.PasteMsg{Content: areaText(m.Content)}
	}
	var cmd tea.Cmd
	a.ta, cmd = a.ta.Update(msg)
	return a, cmd
}

// Value is the text in the area.
func (a area) Value() string { return a.ta.Value() }

// View draws the area's lines, each exactly its width.
func (a area) View() []string {
	rows := strings.Split(a.ta.View(), "\n")
	for i, r := range rows {
		rows[i] = fit(r, a.ta.Width())
	}
	return rows
}

// Cursor is where the terminal's cursor goes, relative to the area's first
// cell.
func (a area) Cursor() *tea.Cursor { return a.ta.Cursor() }

// bodyLines draws the text of s, the body or the gRPC message, which is not
// being edited, w cells wide: each line made safe to draw, its tabs as
// spaces. A gRPC message is coloured as JSON unless it is very large.
func (m Model) bodyLines(e editor, s stop, focused bool, w int) []string {
	content := e.value(s, 0)
	if content == "" {
		return []string{gutter(focused) + m.st.dim.Render("Empty. Press enter to type.")}
	}
	// no more lines than the pane can show
	rows := strings.SplitN(content, "\n", max(m.layout.Request.H, 1)+1)
	rows = rows[:min(len(rows), max(m.layout.Request.H, 1))]
	for i, r := range rows {
		rows[i] = displayLine(r)
	}
	if s.what == wMessage && len(content) <= maxDisplayMessage {
		rows = highlight(m.st, jsonType, rows)[:len(rows)]
	} else {
		for i, r := range rows {
			rows[i] = m.vars(r)
		}
	}
	for i, r := range rows {
		rows[i] = gutter(focused && i == 0) + m.st.element(fit(r, w-1), focused)
	}
	return rows
}

// jsonType is the content type of a gRPC message, as JSON.
const jsonType = "application/json"

// displayLine makes one line of text from a file or the network safe to
// draw: control characters become visible text and tabs become spaces.
func displayLine(s string) string {
	return strings.ReplaceAll(rest.Sanitize(s), "\t", "    ")
}

// maxAreaLines is the most lines the text area holds; a longer body is
// edited in the external editor.
const maxAreaLines = 10000

// The reasons the text area refuses a body, which it could not hold
// exactly; the external editor takes it instead.
var (
	errTooLong = errors.New("the body is too long to edit here; ctrl+o opens your editor")
	errSpecial = errors.New("this body has tabs or special characters: press ctrl+o to edit it in your editor")
)

// areaRefusal says why the text area cannot hold content exactly, or nil
// when it can: too many lines, or text the component would change. The
// second is decided by loading content into a text area set up as the
// editor sets one up and reading it back, so the rule follows what the
// component really does; it runs only when editing starts, after the
// cheap line limit.
func areaRefusal(content string) error {
	switch {
	case strings.Count(content, "\n") >= maxAreaLines:
		return errTooLong
	case newArea(styles{plain: true}, content, roundTripWidth, 1).Value() != content:
		return errSpecial
	}
	return nil
}

// roundTripWidth is the width of the text area that checks a body; the
// text it holds does not depend on it.
const roundTripWidth = 80

// special reports whether the text area would rewrite r.
func special(r rune) bool { return r != '\n' && unicode.IsControl(r) }

// areaText makes typed or pasted text fit the text area exactly: line
// breaks become newlines, a tab becomes two spaces as the tab key does, and
// other control characters are dropped.
func areaText(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", indent).Replace(s)
	return strings.Map(func(r rune) rune {
		if special(r) {
			return -1
		}
		return r
	}, s)
}
