package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// typeInto types each key into f.
func typeInto(t *testing.T, f field, keys ...string) field {
	t.Helper()
	for _, k := range keys {
		var cmd tea.Cmd
		f, cmd = f.Update(keyMsg(k))
		require.Nil(t, cmd, "key %q", k)
	}
	return f
}

// caret is where f's cursor is, in cells from the start of its text.
func caret(t *testing.T, f field) int {
	t.Helper()
	c := f.Cursor()
	require.NotNil(t, c)
	assert.Equal(t, 0, c.Y)
	return c.X
}

// fieldKeyNames is every key FieldKeys lists.
func fieldKeyNames() []string {
	var out []string
	for _, k := range FieldKeys {
		out = append(out, k.Keys...)
	}
	return out
}

func TestFieldEditingKeys(t *testing.T) {
	plainSt := newStyles(true)
	// Each case starts from "one two three" with the cursor after "two".
	for _, tt := range []struct {
		key   string
		value string
		caret int
	}{
		{"left", "one two three", 6},
		{"right", "one two three", 8},
		{"home", "one two three", 0},
		{"ctrl+a", "one two three", 0},
		{"end", "one two three", 13},
		{"ctrl+e", "one two three", 13},
		{"backspace", "one tw three", 6},
		{"delete", "one twothree", 7},
		{"ctrl+w", "one  three", 4},
		{"ctrl+u", " three", 0},
		{"ctrl+k", "one two", 7},
	} {
		f := newField(plainSt, "", "one two three", 40)
		f = typeInto(t, f, "home", "right", "right", "right", "right", "right", "right", "right")
		require.Equal(t, 7, caret(t, f))
		f = typeInto(t, f, tt.key)
		assert.Equal(t, tt.value, f.Value(), tt.key)
		assert.Equal(t, tt.caret, caret(t, f), tt.key)
	}
	// every key the table lists is one of those checked above
	for _, k := range fieldKeyNames() {
		assert.Contains(t, []string{"left", "right", "home", "ctrl+a", "end", "ctrl+e", "backspace", "delete",
			"ctrl+w", "ctrl+u", "ctrl+k"}, k)
	}
}

func TestFieldKeysAreTheComponentsOnly(t *testing.T) {
	// every binding the component has enabled is in FieldKeys, and every
	// key in FieldKeys is bound
	f := newField(newStyles(true), "", "", 20)
	km := reflect.ValueOf(f.in.KeyMap)
	var bound []string
	for i := range km.NumField() {
		b := km.Field(i).Interface().(key.Binding)
		if b.Enabled() {
			for _, k := range b.Keys() {
				assert.Contains(t, fieldKeyNames(), k, "%s", km.Type().Field(i).Name)
				bound = append(bound, k)
			}
		}
	}
	for _, k := range fieldKeyNames() {
		assert.Contains(t, bound, k)
	}
	assert.False(t, f.in.ShowSuggestions)

	// keys the component binds by default do nothing here
	for _, k := range []string{"ctrl+b", "ctrl+f", "ctrl+d", "ctrl+h", "ctrl+v", "ctrl+n", "ctrl+p",
		"alt+left", "alt+right", "ctrl+left", "alt+b", "alt+f", "alt+d", "alt+backspace", "ctrl+delete",
		"tab", "up", "down", "ctrl+c", "esc", "enter"} {
		f := newField(newStyles(true), "", "one two", 20)
		f = typeInto(t, f, "left", "left")
		got := typeInto(t, f, k)
		assert.Equal(t, "one two", got.Value(), k)
		assert.Equal(t, 5, caret(t, got), k)
	}
}

func TestFieldKeysTable(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range FieldKeys {
		require.NotEmpty(t, k.Keys)
		assert.NotEmpty(t, k.Action)
		assert.NotEmpty(t, k.Hint)
		for _, name := range k.Keys {
			assert.False(t, seen[name], name)
			seen[name] = true
		}
	}
}

func TestFieldView(t *testing.T) {
	f := newField(newStyles(true), "> ", "ab", 10)
	assert.Equal(t, "> ab      ", f.View())
	assert.Equal(t, 4, caret(t, f))
	f = typeInto(t, f, "home")
	assert.Equal(t, "> ab      ", f.View())
	assert.Equal(t, 2, caret(t, f))

	// the styles come from st
	colour := newField(newStyles(false), "> ", "ab", 10)
	assert.Contains(t, colour.View(), rgb(Mocha.Text))
	assert.Equal(t, 10, displayWidth(colour.View()))
}

func TestFieldScrollsLongValues(t *testing.T) {
	st := newStyles(true)
	long := strings.Repeat("abcdefghij", 5) + "END"
	f := newField(st, "> ", long, 20)
	assert.Equal(t, 20, displayWidth(f.View()))
	assert.Contains(t, f.View(), "END")
	assert.NotContains(t, f.View(), "abcdefghijabcdefghij")
	assert.Equal(t, 19, caret(t, f), "the cursor is on the last cell of the field")

	f = typeInto(t, f, "home")
	assert.True(t, strings.HasPrefix(f.View(), "> abcdefghij"), f.View())
	assert.NotContains(t, f.View(), "END")
	assert.Equal(t, 2, caret(t, f))
	assert.Equal(t, 20, displayWidth(f.View()))

	// in a prompt the dialog keeps its width and its end shows
	m := press(t, plain(t, sampleFake()), "N")
	m = typeText(t, m, strings.Repeat("a", 80)+"END")
	for i, r := range lines(m) {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}
	assert.Contains(t, view(m), "aEND")
}

func TestFieldWideRunes(t *testing.T) {
	st := newStyles(true)
	for _, value := range []string{strings.Repeat("長い名前", 10), strings.Repeat("é", 40), "ab長cd", "🙂x"} {
		f := newField(st, "> ", value, 20)
		assert.Equal(t, 20, displayWidth(f.View()), "%q", value)
		assert.LessOrEqual(t, caret(t, f), 20, "%q", value)
		f = typeInto(t, f, "home")
		assert.Equal(t, 20, displayWidth(f.View()), "%q", value)
		assert.Equal(t, 2, caret(t, f), "%q", value)
		f = typeInto(t, f, "right")
		assert.Equal(t, 2+displayWidth(string([]rune(value)[0])), caret(t, f), "%q", value)
	}

	f := newField(st, "> ", "", 20)
	f = typeInto(t, f, "長", "い")
	assert.Equal(t, 6, caret(t, f), "a wide character takes two cells")

	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		m := start(t, Options{Backend: sampleFake(), NoColor: true}, size[0], size[1])
		m = press(t, m, "N")
		m = typeText(t, m, strings.Repeat("長い", 30))
		rows := lines(m)
		for i, r := range rows {
			assert.Equal(t, size[0], displayWidth(r), "row %d", i)
		}
		assertCursorAfter(t, m, "> 長", "長い")
	}
}

// assertCursorAfter checks that the view's cursor is on the row that shows
// row, on the cell just after the last place before is drawn in it.
func assertCursorAfter(t *testing.T, m Model, row, before string) {
	t.Helper()
	c := m.View().Cursor
	require.NotNil(t, c)
	rows := lines(m)
	y := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, row) })
	require.GreaterOrEqual(t, y, 0, "%q not drawn", row)
	i := strings.LastIndex(rows[y], before)
	require.GreaterOrEqual(t, i, 0, "%q not in %q", before, rows[y])
	assert.Equal(t, displayWidth(rows[y][:i+len(before)]), c.X, "after %q in %q", before, rows[y])
	assert.Equal(t, y, c.Y, "on %q", rows[y])
}

func TestFieldCursorIsTheTerminalCursor(t *testing.T) {
	base := selectRef(t, plain(t, sampleFake()), "orders-api/list-orders")
	assert.Nil(t, base.View().Cursor, "no field, no cursor")
	for _, keys := range [][]string{{"n"}, {"m"}, {"d"}, {"?"}, {"tab"}} {
		assert.Nil(t, press(t, base, keys...).View().Cursor, "%v", keys)
	}

	for _, size := range [][2]int{{80, 24}, {100, 30}, {137, 41}} {
		m := send(t, base, tea.WindowSizeMsg{Width: size[0], Height: size[1]}).m
		for _, keys := range [][]string{{"N"}, {"r"}, {"n", "enter"}} {
			p := press(t, m, keys...)
			p = typeText(t, p, "xyz")
			assertCursorAfter(t, p, "xyz", "xyz")
			p = press(t, p, "left", "left")
			assertCursorAfter(t, p, "xyz", "x")
			assert.NotContains(t, view(p), "█")
			assert.NotContains(t, view(p), "\x1b")
			assert.Nil(t, press(t, p, "esc").View().Cursor, "%v", keys)
		}

		// the filter
		f := press(t, m, "/")
		f = typeText(t, f, "ord")
		assertCursorAfter(t, f, " /ord", "/ord")
		f = press(t, f, "home")
		assertCursorAfter(t, f, " /ord", " /")
		assert.Nil(t, press(t, f, "enter").View().Cursor)
		assert.Nil(t, press(t, f, "esc").View().Cursor)
	}

	// a window too small shows no cursor
	m := press(t, base, "N")
	assert.Nil(t, send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m.View().Cursor)

	// a resize keeps the cursor on the field
	m = typeText(t, m, strings.Repeat("w", 70))
	for _, size := range [][2]int{{80, 24}, {200, 50}, {100, 30}} {
		m = send(t, m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}).m
		assertCursorAfter(t, m, "> w", "w")
		for i, r := range lines(m) {
			assert.Equal(t, size[0], displayWidth(r), "row %d", i)
		}
	}
	f := send(t, press(t, base, "/"), tea.WindowSizeMsg{Width: 160, Height: 40}).m
	f = typeText(t, f, "o")
	assertCursorAfter(t, f, " /o", " /o")
}

func TestPromptStillPastesAndSanitises(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "N")
	m = typeText(t, m, "ab")
	m = press(t, m, "left")
	m = paste(t, m, "X\r\nY\x1b[31m\tZ\x07")
	assert.Equal(t, "aX Y[31m Zb", m.dlg.(promptDialog).field.Value())
	assert.NotContains(t, view(m), "\x1b")
	assertCursorAfter(t, m, "> aX", "Z")

	// typed text is cleaned too
	m = press(t, m, "end")
	m = send(t, m, tea.KeyPressMsg{Code: 'q', Text: "q\x1b[2J"}).m
	assert.Equal(t, "aX Y[31m Zbq[2J", m.dlg.(promptDialog).field.Value())
	assert.NotContains(t, view(m), "\x1b")

	// a name with escapes is drawn cleaned in a rename
	must(f.CreateCollection("c\x1b]0;pwned\x07"))
	m = press(t, selectRef(t, plain(t, f), "c\x1b]0;pwned\x07"), "r")
	assert.Contains(t, view(m), `> c\x1b]0;pwned\x07`)
	assert.NotContains(t, view(m), "\x1b")
	assert.NotContains(t, view(m), "\x07")

	// the filter
	m = press(t, plain(t, f), "/")
	m = typeText(t, m, "or")
	m = press(t, m, "home")
	m = paste(t, m, "x\ny")
	assert.Equal(t, "x yor", m.filter)
	assertCursorAfter(t, m, " /x y", " /x y")
}

func TestFieldKeysWorkInPromptsAndTheFilter(t *testing.T) {
	f := sampleFake()
	m := press(t, plain(t, f), "N")
	m = typeText(t, m, "one two")
	m = press(t, m, "ctrl+w")
	m = typeText(t, m, "three")
	m = press(t, m, "home", "delete", "ctrl+e", "ctrl+a")
	m = typeText(t, m, "O")
	m = press(t, m, "end", "backspace", "ctrl+u")
	assert.Equal(t, "", m.dlg.(promptDialog).field.Value())
	m = typeText(t, m, "Done")
	m = press(t, m, "left", "left", "ctrl+k", "enter")
	assert.Contains(t, f.calls, "CreateFolder go-notify Do")

	m = press(t, m, "/")
	m = typeText(t, m, "xorder")
	m = press(t, m, "home", "delete")
	assert.Equal(t, "order", m.filter)
	assert.Contains(t, sidebar(m), "> ▾ orders-api")
	m = press(t, m, "ctrl+k")
	assert.Equal(t, "", m.filter)
}

func TestHelpListsFieldKeys(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for range paneCount {
			m := start(t, Options{Backend: sampleFake(), NoColor: true}, size[0], size[1])
			for p := range paneCount {
				v := view(press(t, m, "?"))
				assert.Contains(t, v, "In text fields", "%v pane %d", size, p)
				for _, k := range FieldKeys {
					assert.Contains(t, v, strings.Join(k.Keys, "/")+" "+k.Hint, "%v pane %d", size, p)
				}
				assert.Contains(t, v, "esc or ? close", "%v pane %d", size, p)
				m = press(t, m, "tab")
			}
		}
	}
}
