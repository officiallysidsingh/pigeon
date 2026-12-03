package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// pairRow is how a row of a two-column table reads at 100×30: the enabled
// mark, then the name and value cells, focus marked in the cell's gutter.
func pairRow(on bool, name, value string, focus int) string {
	g := [2]string{" ", " "}
	if focus >= 0 {
		g[focus] = ">"
	}
	return strings.TrimRight(" "+check(on)+" "+g[0]+pad(name, 20)+" "+g[1]+value, " ")
}

func TestPairsAddToggleDelete(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "]", "down", "down")
	assert.Equal(t, ">No rows. Press a to add one.", paneLines(m)[2])
	m = press(t, m, "x", "space", "left") // nothing to delete, toggle or move
	assert.Empty(t, work(m).REST.Params)

	m = press(t, m, "a")
	m = typeText(t, m, "page")
	m = press(t, m, "enter", "right", "i")
	m = typeText(t, m, "{{n}}")
	m = press(t, m, "enter")
	assert.Equal(t, []core.Pair{{Name: "page", Value: "{{n}}", Enabled: true}}, work(m).REST.Params)
	assert.Equal(t, pairRow(true, "page", "{{n}}", 1), paneLines(m)[2])
	assert.Equal(t, " Body  [Params (1)]  Headers   Auth   Settings", paneLines(m)[1])

	m = press(t, m, "space")
	assert.False(t, work(m).REST.Params[0].Enabled)
	assert.Equal(t, pairRow(false, "page", "{{n}}", 1), paneLines(m)[2])
	assert.Equal(t, " Body  [Params]  Headers   Auth   Settings", paneLines(m)[1])

	// a adds a row below and edits its first cell
	m = press(t, m, "a", "n", "enter")
	require.Len(t, work(m).REST.Params, 2)
	assert.Equal(t, core.Pair{Name: "n", Enabled: true}, work(m).REST.Params[1])
	assert.Equal(t, pairRow(true, "n", "", 0), paneLines(m)[3])
	m = press(t, m, "right", "right")
	assert.Equal(t, pairRow(true, "n", "", 1), paneLines(m)[3], "right stops at the last cell")
	m = press(t, m, "up")
	assert.Equal(t, pairRow(false, "page", "{{n}}", 1), paneLines(m)[2], "the cell stays the same")
	m = press(t, m, "left", "left")
	assert.Equal(t, pairRow(false, "page", "{{n}}", 0), paneLines(m)[2])

	// x deletes the focused row
	m = press(t, m, "x")
	assert.Equal(t, []core.Pair{{Name: "n", Enabled: true}}, work(m).REST.Params)
	m = press(t, m, "x")
	assert.Empty(t, work(m).REST.Params)
	assert.Equal(t, ">No rows. Press a to add one.", paneLines(m)[2])

	// a does nothing outside a table
	m = press(t, m, "up", "a")
	assert.Empty(t, work(m).REST.Params)
}

func TestTabLabelCounts(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Params = []core.Pair{{Name: "a", Enabled: true}, {Name: "b"}}
	r.REST.Headers = []core.Pair{{Name: "X", Enabled: true}, {Name: "Y", Enabled: true}, {Name: "Z"}}
	f.reqs["orders-api/list-orders"] = r
	m := openREST(t, f, "orders-api/list-orders")
	assert.Equal(t, "[Body]  Params (1)   Headers (2)   Auth   Settings", paneLines(m)[1])
	m = press(t, m, "]", "]", "down", "down")
	assert.Equal(t, []string{pairRow(true, "X", "", 0), pairRow(true, "Y", "", -1), pairRow(false, "Z", "", -1)},
		paneLines(m)[2:5])
}

func TestHeadersHighlightVariables(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Headers = []core.Pair{{Name: "Authorization", Value: "Bearer {{token}}", Enabled: true}}
	f.reqs["orders-api/list-orders"] = r
	f.collections["orders-api"] = core.Collection{Variables: []core.Variable{{Name: "token"}}}
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab", "]", "]")
	assert.Contains(t, lines(m)[4], rgb(Mocha.Flamingo)+"m{{token}}")
}

func TestLongTablesScroll(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	for i := range 15 {
		r.REST.Headers = append(r.REST.Headers, core.Pair{Name: fmt.Sprintf("H%02d", i), Enabled: true})
	}
	f.reqs["orders-api/list-orders"] = r
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "]", "]")
	for range 16 {
		m = press(t, m, "down")
	}
	rows := paneLines(m)
	require.Len(t, rows, 12)
	assert.Equal(t, pairRow(true, "H14", "", 0), rows[11])
	assert.Equal(t, pairRow(true, "H05", "", -1), rows[2])

	// editing a cell down there puts the cursor in it
	m = press(t, m, "enter", "end")
	assertCursorAfter(t, m, "H14", "H14")
	for range 16 {
		m = press(t, m, "esc", "up")
	}
	assert.Equal(t, pairRow(true, "H00", "", -1), paneLines(m)[2])
}

func TestFormAndMultipartTables(t *testing.T) {
	m := openREST(t, sampleFake(), "orders-api/create-order")
	m = press(t, m, "down", "down", "right", "right", "right")
	assert.Equal(t, core.BodyForm, work(m).REST.Body.Type)
	m = press(t, m, "down", "a")
	m = typeText(t, m, "qty")
	m = press(t, m, "enter", "right", "enter")
	m = typeText(t, m, "2")
	m = press(t, m, "enter")
	assert.Equal(t, []core.Pair{{Name: "qty", Value: "2", Enabled: true}}, work(m).REST.Body.Form)

	m = press(t, m, "up", "right")
	assert.Equal(t, core.BodyMultipart, work(m).REST.Body.Type)
	m = press(t, m, "down", "a", "n", "enter", "right", "right", "enter")
	m = typeText(t, m, "/tmp/a.png")
	m = press(t, m, "enter", "right", "space")
	assert.Equal(t, []core.Part{{Name: "n", File: "/tmp/a.png"}}, work(m).REST.Body.Parts)
	assert.Equal(t, []core.Pair{{Name: "qty", Value: "2", Enabled: true}}, work(m).REST.Body.Form, "the form stays")
	row := paneLines(m)[3]
	assert.True(t, strings.HasPrefix(row, " [ ]  "), row)
	assert.True(t, strings.HasSuffix(row, ">/tmp/a.png"), row)
	m = press(t, m, "x")
	assert.Empty(t, work(m).REST.Body.Parts)

	m = press(t, m, "up", "right")
	assert.Equal(t, core.BodyFile, work(m).REST.Body.Type)
	m = press(t, m, "down", "enter")
	m = typeText(t, m, "body.json")
	m = press(t, m, "enter")
	assert.Equal(t, "body.json", work(m).REST.Body.File)
	assert.Equal(t, ">File             body.json", paneLines(m)[3])
}

func TestTablesFitTheWindow(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Headers = []core.Pair{{Name: strings.Repeat("長", 40), Value: strings.Repeat("v", 90), Enabled: true}}
	r.REST.Body = core.Body{Type: core.BodyMultipart, Parts: []core.Part{{Name: "n", Value: strings.Repeat("x", 90),
		File: strings.Repeat("f", 90)}}}
	f.reqs["orders-api/list-orders"] = r
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		m := start(t, Options{Backend: f}, size[0], size[1])
		m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab")
		for _, keys := range [][]string{{"down", "down", "down"}, {"]", "]", "down", "down", "right", "enter"}} {
			for i, row := range lines(press(t, m, keys...)) {
				assert.Equal(t, size[0], displayWidth(row), "%v %v row %d", size, keys, i)
			}
		}
	}
}

func TestAddRowStartsEditingItsName(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body.Type = core.BodyForm
	f.reqs["orders-api/create-order"] = r
	for name, tt := range map[string]struct {
		keys []string
		rows func(core.Request) []core.Pair
	}{
		"Params":  {[]string{"]", "down", "down"}, func(r core.Request) []core.Pair { return r.REST.Params }},
		"Headers": {[]string{"]", "]", "down", "down"}, func(r core.Request) []core.Pair { return r.REST.Headers }},
		"form":    {[]string{"down", "down", "down"}, func(r core.Request) []core.Pair { return r.REST.Body.Form }},
	} {
		m := press(t, openREST(t, f, "orders-api/create-order"), tt.keys...)
		m = press(t, m, "a")
		assert.True(t, m.editing(), name)
		assert.Equal(t, " enter done  esc cancel  ctrl+s send", trimRight(footer(m)), name)
		m = typeText(t, m, "page")
		assert.Equal(t, []core.Pair{{Name: "page", Enabled: true}}, tt.rows(work(m)), name)
		m = press(t, m, "enter")
		assert.False(t, m.editing(), name)

		// below a row too, and the letters of the commands are typed
		m = typeText(t, press(t, m, "a"), "qax?")
		assert.Equal(t, []core.Pair{{Name: "page", Enabled: true}, {Name: "qax?", Enabled: true}}, tt.rows(work(m)), name)
	}
}

func TestAddRowDuringAStreamDoesNothing(t *testing.T) {
	m, _, _ := chatStream(t, "{}")
	m = press(t, m, "]", "down", "down", "a")
	assert.False(t, m.editing())
	assert.Empty(t, work(m).GRPC.Metadata)
}

// traced is a request with three headers, focus on the second, X-Trace.
func traced(t *testing.T) Model {
	t.Helper()
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Headers = []core.Pair{{Name: "Accept", Value: "*/*", Enabled: true}, {Name: "X-Trace", Value: "on"},
		{Name: "X-Last", Enabled: true}}
	f.reqs["orders-api/create-order"] = r
	return press(t, openREST(t, f, "orders-api/create-order"), "]", "]", "down", "down", "down")
}

func TestRemoveRowCanBeUndone(t *testing.T) {
	m := traced(t)
	before := work(m).REST.Headers
	assert.NotContains(t, m.hints(), "u undo")
	m = press(t, m, "u")
	assert.Equal(t, before, work(m).REST.Headers, "nothing to undo yet")

	m = press(t, m, "x")
	assert.Equal(t, ` Row "X-Trace" removed · u undo`, trimRight(footer(m)))
	assert.False(t, m.failed)
	assert.Empty(t, m.message, "a note, not a refusal")
	assert.Len(t, work(m).REST.Headers, 2)

	// the note passes with the next key, and the hint stays
	m = press(t, m, "up")
	assert.Contains(t, m.hints(), "u undo")
	assert.Contains(t, footer(m), "x remove  space on/off  u undo")

	// u puts it back where it was, and the focus on it
	m = press(t, m, "u")
	assert.Equal(t, before, work(m).REST.Headers)
	assert.Equal(t, pairRow(false, "X-Trace", "on", 0), paneLines(m)[3])
	assert.NotContains(t, m.hints(), "u undo")

	// a second u does nothing
	m = press(t, m, "u")
	assert.Equal(t, before, work(m).REST.Headers)

	// leaving the tab forgets it
	m = press(t, m, "x", "[", "]", "u")
	assert.Len(t, work(m).REST.Headers, 2)
	assert.NotContains(t, m.hints(), "u undo")

	// the last row, removed, comes back as the last
	m = press(t, m, "down", "down", "down", "x")
	assert.Equal(t, ` Row "X-Last" removed · u undo`, trimRight(footer(m)))
	m = press(t, m, "x", "u")
	assert.Equal(t, []core.Pair{{Name: "Accept", Value: "*/*", Enabled: true}}, work(m).REST.Headers, "one level only")
}

func TestRemoveRowNote(t *testing.T) {
	// a row with no name is not quoted, a long name is cut, and a hostile
	// one is made safe to draw
	m := press(t, traced(t), "a", "n", "enter", "enter", "backspace", "enter", "x")
	assert.Equal(t, " Row removed · u undo", trimRight(footer(m)))
	m = press(t, m, "a")
	m = typeText(t, m, strings.Repeat("n", 50))
	m = press(t, m, "enter", "x")
	assert.Equal(t, ` Row "`+strings.Repeat("n", 29)+`…" removed · u undo`, trimRight(footer(m)))

	// a list of paths has rows too
	g := press(t, openREST(t, grpcFake(), notifyRef), "[", "down", "down", "down", "enter", "down")
	require.Equal(t, wProtoFiles, g.open.ed.at().what)
	g = press(t, g, "a")
	g = typeText(t, g, "a.proto")
	g = press(t, g, "enter", "x")
	assert.Equal(t, ` Row "a.proto" removed · u undo`, trimRight(footer(g)))
	g = press(t, g, "u")
	assert.Equal(t, []string{"a.proto"}, work(g).GRPC.Discovery.ProtoFiles)

	// the parts of a multipart body
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body.Type = core.BodyMultipart
	r.REST.Body.Parts = []core.Part{{Name: "file", File: "a.png", Enabled: true}}
	f.reqs["orders-api/create-order"] = r
	p := press(t, openREST(t, f, "orders-api/create-order"), "down", "down", "down", "x")
	assert.Empty(t, work(p).REST.Body.Parts)
	assert.Equal(t, r.REST.Body.Parts, work(press(t, p, "u")).REST.Body.Parts)

	// changing the body's type forgets the removal
	p = press(t, p, "up", "right", "left", "u")
	assert.Empty(t, work(p).REST.Body.Parts)
}

func TestNewRowNeverNamedIsDropped(t *testing.T) {
	headers := func(m Model) []core.Pair { return work(m).REST.Headers }
	m := press(t, openREST(t, sampleFake(), "orders-api/create-order"), "]", "]", "down", "down")
	require.Empty(t, headers(m))

	// esc, or enter, on the empty name of a row just added removes the row
	for _, key := range []string{"esc", "enter"} {
		got := press(t, m, "a", key)
		assert.False(t, got.editing(), key)
		assert.Empty(t, headers(got), key)
		assert.False(t, got.modified(), key)
		assert.Nil(t, got.open.ed.undo, "%s: there is nothing to put back", key)
		assert.NotContains(t, footer(got), "undo", key)
	}
	// typed and emptied again, it is still dropped; under another row the focus goes back to that one
	named := press(t, typeText(t, press(t, m, "a"), "X-A"), "enter")
	got := press(t, typeText(t, press(t, named, "a"), "x"), "backspace", "esc")
	assert.Equal(t, []core.Pair{{Name: "X-A", Enabled: true}}, headers(got))
	assert.Equal(t, stopRow, got.open.ed.at().kind)
	assert.Equal(t, 0, got.open.ed.at().i)

	// a name typed is kept by enter; esc on a named new row drops what was typed, and so the row
	assert.Len(t, headers(press(t, typeText(t, press(t, named, "a"), "X-B"), "enter")), 2)
	assert.Len(t, headers(press(t, typeText(t, press(t, named, "a"), "X-B"), "esc")), 1)

	// a row that was there before and is emptied by the user is left alone
	cleared := press(t, named, "enter", "ctrl+u", "enter")
	assert.Equal(t, []core.Pair{{Enabled: true}}, headers(cleared))
	assert.Equal(t, []core.Pair{{Name: "X-A", Enabled: true}}, headers(press(t, named, "enter", "ctrl+u", "esc")))
}
