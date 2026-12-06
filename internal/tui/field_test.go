package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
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
	var checked []string
	// Each case starts from "one two three" with the cursor after "two".
	for _, tt := range []struct {
		key   string
		value string
		caret int
	}{
		{"left", "one two three", 6},
		{"right", "one two three", 8},
		{"home", "one two three", 0},
		{"end", "one two three", 13},
		{"backspace", "one tw three", 6},
		{"delete", "one twothree", 7},
		{"ctrl+w", "one  three", 4},
		{"ctrl+u", " three", 0},
		{"ctrl+k", "one two", 7},
		{"ctrl+a", "one two three", 0},
		{"ctrl+e", "one two three", 13},
		{"alt+b", "one two three", 4},
		{"alt+left", "one two three", 4},
		{"ctrl+left", "one two three", 4},
		{"alt+f", "one two three", 13},
		{"alt+right", "one two three", 13},
		{"ctrl+right", "one two three", 13},
		{"alt+backspace", "one  three", 4},
	} {
		checked = append(checked, tt.key)
		f := newField(plainSt, "", "one two three", 40)
		f = typeInto(t, f, "home", "right", "right", "right", "right", "right", "right", "right")
		require.Equal(t, 7, caret(t, f))
		f = typeInto(t, f, tt.key)
		assert.Equal(t, tt.value, f.Value(), tt.key)
		assert.Equal(t, tt.caret, caret(t, f), tt.key)
	}
	// every key the table lists is one of those checked above
	assert.ElementsMatch(t, checked, fieldKeyNames())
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
	// the word keys are the field's own, since the component's stop at spaces only
	bound = append(bound, "alt+left", "alt+b", "alt+right", "alt+f", "ctrl+left", "ctrl+right", "ctrl+w", "alt+backspace")
	for _, k := range fieldKeyNames() {
		assert.Contains(t, bound, k)
	}
	assert.False(t, f.in.ShowSuggestions)

	// keys the component binds by default do nothing here
	for _, k := range []string{"ctrl+b", "ctrl+f", "ctrl+d", "ctrl+h", "ctrl+v", "ctrl+n", "ctrl+p",
		"alt+d", "ctrl+delete", "tab", "up", "down", "ctrl+c", "esc", "enter"} {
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
	m = press(t, m, "home", "delete", "end", "home")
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

// TestFieldCursorKeys checks the line and word keys where fields are used;
// TestFieldEditingKeys checks each of them on a field alone.
func TestFieldCursorKeys(t *testing.T) {
	// in the URL: ctrl+e goes to the end and the environment picker stays
	// closed, and what is typed next goes where the cursor is
	m := openREST(t, withEnvs(sampleFake(), "local"), "orders-api/create-order")
	m = press(t, m, "right", "enter", "ctrl+a")
	m = typeText(t, m, "<")
	m = press(t, m, "ctrl+e")
	assert.Nil(t, m.dlg, "the picker does not open while a field is edited")
	m = typeText(t, m, ">")
	assert.Equal(t, "<https://example.test/orders>", work(m).REST.URL)
	m = typeText(t, press(t, m, "ctrl+u"), "one two three")
	m = press(t, m, "alt+b", "alt+left", "ctrl+left", "alt+f")
	m = typeText(t, m, "|")
	m = press(t, m, "ctrl+right", "alt+right", "alt+backspace")
	assert.Equal(t, "one| two ", work(m).REST.URL)

	// outside a field ctrl+e picks the environment, and in the body's text too
	m = press(t, m, "enter", "ctrl+e")
	assert.IsType(t, envPicker{}, m.dlg)
	body := press(t, jsonBody(t, withEnvs(sampleFake(), "local")), "enter", "ctrl+e")
	assert.IsType(t, envPicker{}, body.dlg)

	// a name prompt and the filter take the keys too
	p := typeText(t, press(t, plain(t, sampleFake()), "N"), "one two")
	p = typeText(t, press(t, p, "ctrl+a"), "0 ")
	p = typeText(t, press(t, p, "ctrl+e"), " 3")
	assert.Equal(t, "0 one two 3", p.dlg.(promptDialog).field.Value())
	fl := typeText(t, press(t, plain(t, sampleFake()), "/"), "rders")
	assert.Equal(t, "orders", typeText(t, press(t, fl, "ctrl+a"), "o").filter)
}

// cursorStops presses key until the cursor stops moving and lists where it
// was after each press, as the text before the cursor.
func cursorStops(f field, key string) []string {
	var out []string
	for {
		before := f.in.Position()
		f, _ = f.Update(keyMsg(key))
		if f.in.Position() == before {
			return out
		}
		out = append(out, string([]rune(f.Value())[:f.in.Position()]))
	}
}

func TestWordKeysStopInsideAURL(t *testing.T) {
	const u = "http://127.0.0.1:18473/one/two?a=b"
	st := newStyles(true)
	f := newField(st, "", u, 60)

	// back a word: to the start of each run of letters and digits
	back := []string{"http://127.0.0.1:18473/one/two?a=", "http://127.0.0.1:18473/one/two?", "http://127.0.0.1:18473/one/",
		"http://127.0.0.1:18473/", "http://127.0.0.1:", "http://127.0.0.", "http://127.0.", "http://127.", "http://", ""}
	for _, key := range []string{"alt+b", "alt+left", "ctrl+left"} {
		assert.Equal(t, back, cursorStops(f, key), key)
	}
	// forward a word: to the end of each
	home, _ := f.Update(keyMsg("home"))
	forward := []string{"http", "http://127", "http://127.0", "http://127.0.0", "http://127.0.0.1", "http://127.0.0.1:18473",
		"http://127.0.0.1:18473/one", "http://127.0.0.1:18473/one/two", "http://127.0.0.1:18473/one/two?a", u}
	for _, key := range []string{"alt+f", "alt+right", "ctrl+right"} {
		assert.Equal(t, forward, cursorStops(home, key), key)
	}
	// deleting a word takes what back a word would pass over
	for _, key := range []string{"alt+backspace", "ctrl+w"} {
		d := f
		var got []string
		for range 4 {
			d, _ = d.Update(keyMsg(key))
			got = append(got, d.Value())
		}
		assert.Equal(t, []string{"http://127.0.0.1:18473/one/two?a=", "http://127.0.0.1:18473/one/two?",
			"http://127.0.0.1:18473/one/", "http://127.0.0.1:18473/"}, got, key)
	}
	// in the middle the rest of the text stays
	mid, _ := home.Update(keyMsg("alt+f"))
	mid, _ = mid.Update(keyMsg("alt+f"))
	mid, _ = mid.Update(keyMsg("alt+backspace"))
	assert.Equal(t, "http://.0.0.1:18473/one/two?a=b", mid.Value())
	assert.Equal(t, 7, mid.in.Position())

	// every boundary: / ? & = . : # @ - _ and the space
	all := newField(st, "", "a/b?c&d=e.f:g#h@i-j_k l", 60)
	assert.Len(t, cursorStops(all, "alt+b"), 12)
	// a hidden value gives nothing away: the keys go to its ends
	secret := newField(st, "", "one two", 60).masked()
	assert.Equal(t, []string{""}, cursorStops(secret, "alt+b"))
	gone, _ := secret.Update(keyMsg("alt+backspace"))
	assert.Empty(t, gone.Value())
	start, _ := secret.Update(keyMsg("home"))
	assert.Equal(t, []string{"one two"}, cursorStops(start, "alt+f"))
}

func TestEscRestoresTheField(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	m = press(t, m, "right", "enter")
	assert.Equal(t, " enter done  esc cancel  ctrl+s send", trimRight(footer(m)))
	m = typeText(t, m, "/more")
	assert.True(t, m.modified())
	m = press(t, m, "esc")
	assert.False(t, m.editing())
	assert.Equal(t, "https://example.test/orders", work(m).REST.URL)
	assert.False(t, m.modified(), "the request is as it was")
	assert.Empty(t, m.message)

	// enter keeps
	m = typeText(t, press(t, m, "enter"), "/more")
	m = press(t, m, "enter")
	assert.Equal(t, "https://example.test/orders/more", work(m).REST.URL)
	assert.True(t, m.modified())

	// esc on a second edit goes back to the first one's text, and the
	// request stays marked changed
	m = typeText(t, press(t, m, "enter"), "/again")
	m = press(t, m, "esc")
	assert.Equal(t, "https://example.test/orders/more", work(m).REST.URL)
	assert.True(t, m.modified())

	// a cell of a table
	m = press(t, m, "]", "down", "a")
	m = press(t, typeText(t, m, "page"), "enter", "enter")
	m = press(t, typeText(t, m, "s"), "esc")
	assert.Equal(t, "page", work(m).REST.Params[0].Name)

	// a field whose text does not fit yet: nothing is said of it
	m = press(t, m, "]", "]", "]", "down", "enter")
	m = press(t, typeText(t, m, "zz"), "esc")
	assert.Equal(t, 30*time.Second, work(m).REST.Timeout)
	assert.Empty(t, m.message)

	// the body's text keeps esc as done
	b := press(t, jsonBody(t, sampleFake()), "enter")
	assert.Equal(t, " esc done  ctrl+s send  ctrl+o editor", trimRight(footer(b)))
	b = press(t, typeText(t, b, "{}"), "esc")
	assert.Equal(t, "{}", work(b).REST.Body.Content)
}

func TestEscRestoresTheFieldInDialogs(t *testing.T) {
	// the environment editor: its name and a cell
	m := editEnv(t, plain(t, stagingFake()), 1)
	m = press(t, m, "enter")
	assert.Equal(t, " enter done  esc cancel  ctrl+s save", trimRight(footer(m)))
	m = press(t, typeText(t, m, "-2"), "esc")
	d := m.dlg.(envEditor)
	assert.False(t, d.edit.on)
	assert.Equal(t, "staging", d.name)
	assert.False(t, d.modified())
	m = press(t, m, "down", "enter")
	m = press(t, typeText(t, m, "x"), "esc")
	assert.Equal(t, "base_url", m.dlg.(envEditor).table.vars[0].Name)
	m = press(t, m, "enter", "enter")
	assert.False(t, m.dlg.(envEditor).modified(), "enter on a text not changed changes nothing")
	m = press(t, m, "enter")
	m = press(t, typeText(t, m, "x"), "enter")
	assert.Equal(t, "base_urlx", m.dlg.(envEditor).table.vars[0].Name, "enter keeps")

	// the settings of a collection: an auth field and a variable
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthBearer, Token: "t0"},
		Variables: []core.Variable{{Name: "id", Value: "1"}}}
	s := press(t, openSettings(t, plain(t, f), "orders-api"), "down", "down", "enter")
	assert.Equal(t, " enter done  esc cancel  ctrl+s save", trimRight(footer(s)))
	s = press(t, typeText(t, s, "x"), "esc")
	assert.Equal(t, "t0", s.dlg.(settingsDialog).auth.Token)
	s = press(t, s, "down", "enter")
	s = press(t, typeText(t, s, "x"), "esc")
	assert.Equal(t, "id", s.dlg.(settingsDialog).table.vars[0].Name)
	assert.False(t, s.dlg.(settingsDialog).modified())
	s = press(t, s, "enter")
	s = press(t, typeText(t, s, "x"), "enter")
	assert.Equal(t, "idx", s.dlg.(settingsDialog).table.vars[0].Name, "enter keeps")
}

// TestEditHintsAct presses every key the footer hints while a one-line
// field is being edited: each does something that shows or starts a command.
func TestEditHintsAct(t *testing.T) {
	m := press(t, openREST(t, sampleFake(), "orders-api/create-order"), "right", "enter")
	m = typeText(t, m, "x")
	for _, hint := range m.footerHints() {
		k, _ := SplitHint(hint)
		next, cmd := m.Update(keyMsg(k))
		after := next.(Model)
		assert.Empty(t, after.message, hint)
		assert.True(t, cmd != nil || view(after) != view(m), "%q does nothing", hint)
	}
}
