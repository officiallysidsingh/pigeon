package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

// FieldKey is one row of FieldKeys: the keys, what they do, and the short
// hint the help overlay shows for them, one word.
type FieldKey struct {
	Keys   []string
	Action string
	Hint   string
}

// FieldKeys is every editing key of a text field: the name prompts and the
// sidebar filter. Any other key types its text, if it has any; esc, enter
// and ctrl+c keep their meaning in each prompt.
var FieldKeys = []FieldKey{
	{Keys: []string{"left", "right"}, Action: "move the cursor one character", Hint: "move"},
	{Keys: []string{"home"}, Action: "go to the start", Hint: "start"},
	{Keys: []string{"end"}, Action: "go to the end", Hint: "end"},
	{Keys: []string{"backspace", "delete"}, Action: "delete the character before or under the cursor", Hint: "delete"},
	{Keys: []string{"ctrl+w"}, Action: "delete the word before the cursor", Hint: "delete-word"},
	{Keys: []string{"ctrl+u"}, Action: "delete everything before the cursor", Hint: "delete-before"},
	{Keys: []string{"ctrl+k"}, Action: "delete everything after the cursor", Hint: "delete-after"},
}

// fieldKeyMap binds the keys FieldKeys lists and nothing else: the
// component's other default bindings, such as suggestions and word motion,
// are left unbound, and so are ctrl+a and ctrl+e, which other parts of the
// interface keep for themselves. Paste in particular stays unbound on purpose, so that
// Update never reads the system clipboard; terminal pastes still arrive as
// tea.PasteMsg.
func fieldKeyMap() textinput.KeyMap {
	bind := func(keys ...string) key.Binding { return key.NewBinding(key.WithKeys(keys...)) }
	return textinput.KeyMap{
		CharacterForward:        bind("right"),
		CharacterBackward:       bind("left"),
		LineStart:               bind("home"),
		LineEnd:                 bind("end"),
		DeleteCharacterBackward: bind("backspace"),
		DeleteCharacterForward:  bind("delete"),
		DeleteWordBackward:      bind("ctrl+w"),
		DeleteBeforeCursor:      bind("ctrl+u"),
		DeleteAfterCursor:       bind("ctrl+k"),
	}
}

// field is a one-line text field, drawn width cells wide with its prompt.
// It wraps the Bubbles text input, so that nothing else depends on the
// component. Its cursor is the terminal's own, placed by the view.
type field struct {
	in    textinput.Model
	width int
}

// newField returns a focused field showing prompt, holding value, cleaned
// for drawing, with the cursor at its end.
func newField(st styles, prompt, value string, width int) field {
	in := textinput.New()
	in.Prompt = prompt
	in.KeyMap = fieldKeyMap()
	in.SetVirtualCursor(false)
	state := textinput.StyleState{Text: st.text, Placeholder: st.dim, Suggestion: st.dim, Prompt: st.text}
	in.SetStyles(textinput.Styles{Focused: state, Blurred: state, Cursor: textinput.CursorStyle{Shape: tea.CursorBlock, Blink: true}})
	in.SetValue(clean(value))
	// With the terminal's cursor there is no blink to run; the terminal
	// blinks it.
	_ = in.Focus()
	return field{in: in}.resize(width)
}

// withPlaceholder is f showing text, dimmed, while it is empty.
func (f field) withPlaceholder(text string) field {
	f.in.Placeholder = text
	return f
}

// resize makes f width cells wide, keeping the cursor where it is in the
// text and in view.
func (f field) resize(width int) field {
	width = max(width, displayWidth(f.in.Prompt)+2)
	if width == f.width {
		return f
	}
	f.width = width
	f.in.SetWidth(width - displayWidth(f.in.Prompt) - 1)
	pos := f.in.Position()
	f.in.CursorEnd()
	f.in.SetCursor(pos)
	return f
}

// Update handles a key or a paste. Typed and pasted text is made to fit
// one line first: line breaks and tabs become spaces and other control
// characters are dropped. Pasted text also loses the spaces and line
// breaks around it, which a copied line often carries.
func (f field) Update(msg tea.Msg) (field, tea.Cmd) {
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		m.Text = pasted(m.Text)
		msg = m
	case tea.PasteMsg:
		msg = tea.PasteMsg{Content: strings.TrimSpace(pasted(m.Content))}
	}
	var cmd tea.Cmd
	f.in, cmd = f.in.Update(msg)
	return f, cmd
}

// Value is the text in the field.
func (f field) Value() string { return f.in.Value() }

// View draws the field, exactly its width; a longer value scrolls inside it.
func (f field) View() string { return fit(f.in.View(), f.width) }

// Cursor is where the terminal's cursor goes, relative to the field's first
// cell.
func (f field) Cursor() *tea.Cursor { return f.in.Cursor() }

// masked is f echoing a bullet for each character, for a secret.
func (f field) masked() field {
	f.in.EchoMode = textinput.EchoPassword
	f.in.EchoCharacter = '•'
	return f
}

// lineEdit is a one-line text being edited in a field, with the value it
// had before: typing the text back to what the field started with
// restores that value exactly, as the request editor does.
type lineEdit struct {
	on      bool
	f       field
	initial string // the field's text when editing started
	orig    string // the value before editing
}

// startEdit edits value in a field width cells wide, echoing bullets when
// hide is set.
func startEdit(st styles, value string, width int, hide bool) lineEdit {
	f := newField(st, "", value, width)
	if hide {
		f = f.masked()
	}
	return lineEdit{on: true, f: f, initial: f.Value(), orig: value}
}

// value is the text being edited, or the value from before when the text
// is what the field started with.
func (l lineEdit) value() string {
	if l.f.Value() == l.initial {
		return l.orig
	}
	return l.f.Value()
}
