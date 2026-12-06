package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// jsonBody opens Create order with its body type set to JSON and the
// focus on the body's text.
func jsonBody(t *testing.T, f *fakeBackend) Model {
	t.Helper()
	m := openREST(t, f, "orders-api/create-order")
	return press(t, m, "down", "down", "right", "down")
}

func TestBodyTypeSwitchKeepsContent(t *testing.T) {
	m := jsonBody(t, sampleFake())
	assert.Equal(t, core.BodyJSON, work(m).REST.Body.Type)
	assert.Equal(t, ">Empty. Press enter to type.", paneLines(m)[3])

	m = press(t, m, "enter")
	assert.Contains(t, footer(m), "esc done")
	m = typeText(t, m, "{")
	m = press(t, m, "enter", "tab")
	m = typeText(t, m, `"item": "book"`)
	m = press(t, m, "enter")
	m = typeText(t, m, "}")
	m = press(t, m, "esc")
	want := "{\n  \"item\": \"book\"\n}"
	assert.Equal(t, want, work(m).REST.Body.Content)
	assert.Equal(t, []string{">{", `   "item": "book"`, " }"}, paneLines(m)[3:6])

	m = press(t, m, "up")
	for _, typ := range []core.BodyType{core.BodyText, core.BodyForm, core.BodyMultipart, core.BodyFile,
		core.BodyNone, core.BodyJSON} {
		m = press(t, m, "right")
		assert.Equal(t, typ, work(m).REST.Body.Type)
		assert.Equal(t, want, work(m).REST.Body.Content, typ)
	}
	m = press(t, m, "down")
	assert.Equal(t, []string{">{", `   "item": "book"`, " }"}, paneLines(m)[3:6])
}

func TestBodyTextArea(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body = core.Body{Type: core.BodyText, Content: "one\ntwo\nthree"}
	f.reqs["orders-api/create-order"] = r
	m := openREST(t, f, "orders-api/create-order")
	m = press(t, m, "down", "down", "down", "i")
	assert.True(t, m.typing())
	assertCursorAfter(t, m, "│ >one", "│ >")

	// up and down move between lines; q and the pane keys type
	m = press(t, m, "down", "end")
	m = typeText(t, m, "q]a")
	assertCursorAfter(t, m, "twoq]a", "twoq]a")
	m = press(t, m, "down", "home", "delete", "up", "up", "ctrl+k")
	assert.Equal(t, "\ntwoq]a\nhree", work(m).REST.Body.Content)

	// keys kept for other things do nothing
	before := work(m).REST.Body.Content
	for _, k := range []string{"ctrl+r", "ctrl+d", "ctrl+p", "ctrl+n", "ctrl+v", "ctrl+t", "alt+d"} {
		m = press(t, m, k)
		assert.Equal(t, before, work(m).REST.Body.Content, k)
	}

	// pasted text keeps its lines
	m = paste(t, m, "a\nb")
	assert.Equal(t, "a\nb\ntwoq]a\nhree", work(m).REST.Body.Content)

	// typing it all back restores the original exactly
	m = press(t, m, "esc")
	assert.False(t, m.typing())
	m = press(t, m, "enter", "ctrl+k", "ctrl+k", "ctrl+k", "ctrl+k", "ctrl+k", "ctrl+k", "ctrl+k")
	assert.Equal(t, "", work(m).REST.Body.Content)
	m = paste(t, m, "one\ntwo\nthree")
	assert.Equal(t, "one\ntwo\nthree", work(m).REST.Body.Content)

	// tab indents and does not leave the pane
	m = press(t, m, "tab")
	assert.Equal(t, PaneRequest, m.focus)
	assert.Equal(t, "one\ntwo\nthree  ", work(m).REST.Body.Content)
}

func TestSpecialBodiesAreNotEditedInPlace(t *testing.T) {
	for _, body := range []string{"a\r\nb\r\n", "a\tb", "a\x1b[2Jb", "a\x00b", "a\xffb", "a\uFFFDb"} {
		f := sampleFake()
		r := f.reqs["orders-api/create-order"]
		r.REST.Body = core.Body{Type: core.BodyText, Content: body}
		f.reqs["orders-api/create-order"] = r
		m := openREST(t, f, "orders-api/create-order")
		m = press(t, m, "down", "down", "down")
		for _, k := range []string{"enter", "i"} {
			got := press(t, m, k)
			assert.False(t, got.typing(), "%q %s", body, k)
			assert.Equal(t, " this body has tabs or special characters: press ctrl+o to edit it in your editor",
				trimRight(footer(got)), "%q", body)
		}
		assert.NotContains(t, view(m), "\x1b[2J")

		// editing another field and saving keeps it byte for byte
		m = setURL(t, m, "https://example.test/special")
		_ = press(t, m, "ctrl+s")
		assert.Equal(t, body, f.reqs["orders-api/create-order"].REST.Body.Content, "%q", body)
		assert.Equal(t, "https://example.test/special", f.reqs["orders-api/create-order"].REST.URL)
	}
}

func TestSpecialBodiesRoundTripThroughTheEditor(t *testing.T) {
	for _, body := range []string{"a\r\nb\r\n", "a\tb", "a\x1b[2Jb", "a\x00b"} {
		m, _ := withEditor(t, "upper", body)
		m = press(t, m, "ctrl+o")
		assert.Equal(t, strings.ToUpper(body), work(m).REST.Body.Content, "%q", body)
	}
	m, _ := withEditor(t, "upper", "a\tb")
	m = press(t, m, "ctrl+o")
	assert.True(t, m.modified())
}

func TestPasteIntoTheBodyIsNormalised(t *testing.T) {
	m := jsonBody(t, sampleFake())
	m = press(t, m, "enter")
	m = paste(t, m, "a\r\nb\tc\rd\x1be")
	assert.Equal(t, "a\nb  c\nde", work(m).REST.Body.Content)
	m = press(t, m, "esc", "enter")
	assert.True(t, m.typing(), "what was pasted can be edited in place")
}

func TestLongBodyFitsThePane(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	var b []string
	for range 30 {
		b = append(b, strings.Repeat("長x", 60))
	}
	r.REST.Body = core.Body{Type: core.BodyJSON, Content: strings.Join(b, "\n")}
	f.reqs["orders-api/create-order"] = r
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, noColor := range []bool{true, false} {
			m := start(t, Options{Backend: f, NoColor: noColor}, size[0], size[1])
			m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "tab", "down", "down", "down")
			for _, keys := range [][]string{nil, {"enter"}, {"enter", "down", "down", "end"}} {
				rows := lines(press(t, m, keys...))
				require.Len(t, rows, size[1])
				for i, row := range rows {
					assert.Equal(t, size[0], displayWidth(row), "%v %v %v row %d", size, noColor, keys, i)
				}
			}
		}
	}
}

// areaKeyNames is every key the text area binds: those of FieldKeys and
// AreaKeys, but tab, which the wrapper handles itself, and ctrl+e, which
// picks the environment.
func areaKeyNames() []string {
	out := fieldKeyNames()
	for _, k := range AreaKeys {
		out = append(out, k.Keys...)
	}
	return slices.DeleteFunc(out, func(k string) bool { return k == "tab" || k == lineEndKey })
}

func TestAreaKeysAreTheComponentsOnly(t *testing.T) {
	a := newArea(newStyles(true), "", 20, 5)
	km := reflect.ValueOf(a.ta.KeyMap)
	var bound []string
	for i := range km.NumField() {
		b := km.Field(i).Interface().(key.Binding)
		if b.Enabled() {
			for _, k := range b.Keys() {
				assert.Contains(t, areaKeyNames(), k, "%s", km.Type().Field(i).Name)
				bound = append(bound, k)
			}
		}
	}
	for _, k := range areaKeyNames() {
		assert.Contains(t, bound, k)
	}
	for _, forbidden := range []string{"ctrl+e", "ctrl+s", "ctrl+x", "ctrl+o", "ctrl+p", "ctrl+r", "ctrl+d", "ctrl+c",
		"ctrl+g", "tab"} {
		assert.NotContains(t, bound, forbidden)
	}
	assert.False(t, a.ta.VirtualCursor())
}

func TestAreaKeysTable(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range append(slices.Clone(FieldKeys), AreaKeys...) {
		require.NotEmpty(t, k.Keys)
		assert.NotEmpty(t, k.Action)
		assert.NotEmpty(t, k.Hint)
		for _, name := range k.Keys {
			assert.False(t, seen[name], name)
			seen[name] = true
		}
	}
}

func TestVeryLongBodyIsEditedOutside(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body = core.Body{Type: core.BodyText, Content: strings.Repeat("l\n", maxAreaLines)}
	f.reqs["orders-api/create-order"] = r
	m := openREST(t, f, "orders-api/create-order")
	m = press(t, m, "down", "down", "down", "enter")
	assert.False(t, m.typing())
	assert.Contains(t, footer(m), "too long to edit here; ctrl+o opens your editor")
	assert.Len(t, rawPaneLines(m), 12)
}

func TestAreaRoundTripDecidesEditability(t *testing.T) {
	long := strings.Repeat("abc ", 5000)
	cases := map[string]string{
		"plain ASCII": "hello", "multi-line": "one\ntwo\nthree", "trailing newline": "x\n",
		"leading and trailing spaces": "  x  ", "empty": "", "only newlines": "\n\n\n",
		"non-ASCII letters": "ünïcödé ñ 漢字", "emoji with ZWJ": "👩‍💻 done", "combining marks": "éä",
		"very long line": long, "CRLF": "a\r\nb", "tab": "a\tb", "ESC": "a\x1bb", "NUL": "a\x00b", "DEL": "a\x7fb",
		"C1 control": "a\u0085b", "U+FFFD": "a\uFFFDb", "U+2028": "a\u2028b", "BOM": "\uFEFFa",
		"invalid UTF-8": "a\xffb",
	}
	editable := map[string]bool{}
	for name, body := range cases {
		a := newArea(newStyles(true), body, 40, 5)
		same := a.Value() == body
		editable[name] = areaRefusal(body) == nil
		assert.Equal(t, same, editable[name], "%s: editable ⇔ the text area holds it exactly", name)
		if !editable[name] {
			continue
		}
		// opening the area and leaving it changes nothing
		f := sampleFake()
		r := f.reqs["orders-api/create-order"]
		r.REST.Body = core.Body{Type: core.BodyText, Content: body}
		f.reqs["orders-api/create-order"] = r
		m := openREST(t, f, "orders-api/create-order")
		m = press(t, m, "down", "down", "down", "enter")
		require.True(t, m.typing(), name)
		m = press(t, m, "esc")
		assert.Equal(t, body, work(m).REST.Body.Content, name)
		assert.False(t, m.modified(), name)
	}
	var yes, no []string
	for name, ok := range editable {
		if ok {
			yes = append(yes, name)
		} else {
			no = append(no, name)
		}
	}
	slices.Sort(yes)
	slices.Sort(no)
	t.Logf("editable in place: %q", yes)
	t.Logf("external editor only: %q", no)
}

func TestBodyTextAreaLineAndWordKeys(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body = core.Body{Type: core.BodyText, Content: "one two three"}
	f.reqs["orders-api/create-order"] = r
	m := press(t, openREST(t, f, "orders-api/create-order"), "down", "down", "down", "i", "end")
	for _, step := range []struct{ keys, text, want string }{
		{"alt+b", "1", "one two 1three"},
		{"ctrl+a", "0", "0one two 1three"},
		{"alt+f", "|", "0one| two 1three"},
		{"ctrl+right", "|", "0one| two| 1three"},
		{"alt+right", "|", "0one| two| 1three|"},
		{"alt+left", "<", "0one| two| <1three|"},
		{"ctrl+left", "<", "0one| two| <<1three|"},
		{"alt+backspace", "", "0one| two| <1three|"},
	} {
		m = typeText(t, press(t, m, step.keys), step.text)
		assert.Equal(t, step.want, work(m).REST.Body.Content, step.keys)
	}
}
