package tui

import (
	"fmt"
	"slices"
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
	assert.Equal(t, ">No rows. Press a to add one.", paneLines(m)[3])
	m = press(t, m, "x", "space", "left") // nothing to delete, toggle or move
	assert.Empty(t, work(m).REST.Params)

	m = press(t, m, "a")
	m = typeText(t, m, "page")
	m = press(t, m, "enter", "right", "i")
	m = typeText(t, m, "{{n}}")
	m = press(t, m, "enter")
	assert.Equal(t, []core.Pair{{Name: "page", Value: "{{n}}", Enabled: true}}, work(m).REST.Params)
	assert.Equal(t, pairRow(true, "page", "{{n}}", 1), paneLines(m)[3])
	assert.Equal(t, "  Body  [Params (1)]  Headers   Auth   Settings   Tests", paneLines(m)[1])

	m = press(t, m, "space")
	assert.False(t, work(m).REST.Params[0].Enabled)
	assert.Equal(t, pairRow(false, "page", "{{n}}", 1), paneLines(m)[3])
	assert.Equal(t, "  Body  [Params]  Headers   Auth   Settings   Tests", paneLines(m)[1])

	// a adds a row below and edits its first cell
	m = press(t, m, "a", "n", "enter")
	require.Len(t, work(m).REST.Params, 2)
	assert.Equal(t, core.Pair{Name: "n", Enabled: true}, work(m).REST.Params[1])
	assert.Equal(t, pairRow(true, "n", "", 0), paneLines(m)[4])
	m = press(t, m, "right", "right")
	assert.Equal(t, pairRow(true, "n", "", 1), paneLines(m)[4], "right stops at the last cell")
	m = press(t, m, "up")
	assert.Equal(t, pairRow(false, "page", "{{n}}", 1), paneLines(m)[3], "the cell stays the same")
	m = press(t, m, "left", "left")
	assert.Equal(t, pairRow(false, "page", "{{n}}", 0), paneLines(m)[3])

	// x deletes the focused row
	m = press(t, m, "x")
	assert.Equal(t, []core.Pair{{Name: "n", Enabled: true}}, work(m).REST.Params)
	m = press(t, m, "x")
	assert.Empty(t, work(m).REST.Params)
	assert.Equal(t, ">No rows. Press a to add one.", paneLines(m)[3])

	// a does nothing where the tab shown is not a table
	m = press(t, m, "]", "]")
	assert.Equal(t, "Auth", m.open.ed.tabs()[m.open.ed.tab].name)
	m = press(t, m, "a")
	assert.Empty(t, work(m).REST.Params)
	assert.Empty(t, work(m).REST.Headers)
}

// TestAddRowFromAnywhereOnATableTab: while a tab that is a table is shown, a
// adds a row wherever the focus is, as the placeholder says: on the first
// line, below the focused row, or at the end of the table.
func TestAddRowFromAnywhereOnATableTab(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "]", "]") // Headers, the focus still on the method
	assert.Equal(t, " No rows. Press a to add one.", paneLines(m)[3])
	assert.Contains(t, footer(m), "a add")
	m = press(t, m, "a")
	m = typeText(t, m, "X-One")
	m = press(t, m, "enter")
	assert.Equal(t, []core.Pair{{Name: "X-One", Enabled: true}}, work(m).REST.Headers)

	// from the URL line, a row goes to the end of the table
	m = press(t, m, "a")
	m = typeText(t, m, "X-Two")
	m = press(t, m, "enter", "up", "up", "up", "up", "right")
	assert.Equal(t, stop{kind: stopField, what: wURL}, m.open.ed.at())
	m = press(t, m, "a")
	m = typeText(t, m, "X-Three")
	m = press(t, m, "enter")
	require.Len(t, work(m).REST.Headers, 3)
	assert.Equal(t, "X-Three", work(m).REST.Headers[2].Name)
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 2}, m.open.ed.at())
}

// TestAddKeyStillTypesInAField: a printable key typed while a one-line
// field is edited is text, not the key of an action.
func TestAddKeyStillTypesInAField(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = press(t, m, "]", "]", "right", "enter") // editing the URL
	m = typeText(t, m, "a")
	assert.True(t, m.typing())
	assert.Empty(t, work(m).REST.Headers)
	assert.True(t, strings.HasSuffix(work(m).REST.URL, "a"), work(m).REST.URL)
}

func TestTabLabelCounts(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Params = []core.Pair{{Name: "a", Enabled: true}, {Name: "b"}}
	r.REST.Headers = []core.Pair{{Name: "X", Enabled: true}, {Name: "Y", Enabled: true}, {Name: "Z"}}
	f.reqs["orders-api/list-orders"] = r
	m := openREST(t, f, "orders-api/list-orders")
	assert.Equal(t, " [Body]  Params (1)   Headers (2)   Auth   Settings   Tests", paneLines(m)[1])
	m = press(t, m, "]", "]", "down", "down")
	assert.Equal(t, []string{pairRow(true, "X", "", 0), pairRow(true, "Y", "", -1), pairRow(false, "Z", "", -1)},
		paneLines(m)[3:6])
}

func TestHeadersHighlightVariables(t *testing.T) {
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Headers = []core.Pair{{Name: "Authorization", Value: "Bearer {{token}}", Enabled: true}}
	f.reqs["orders-api/list-orders"] = r
	f.collections["orders-api"] = core.Collection{Variables: []core.Variable{{Name: "token"}}}
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab", "]", "]")
	assert.Contains(t, lines(m)[paneRow(m, 3)], rgb(Mocha.Flamingo)+"m{{token}}")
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
	require.Len(t, rows, 9)
	assert.Equal(t, pairRow(true, "H14", "", 0), rows[8])
	assert.Equal(t, pairRow(true, "H08", "", -1), rows[2])

	// editing a cell down there puts the cursor in it
	m = press(t, m, "enter", "end")
	assertCursorAfter(t, m, "H14", "H14")
	for range 16 {
		m = press(t, m, "esc", "up")
	}
	assert.Equal(t, []string{pairHead, pairRow(true, "H00", "", -1)}, paneLines(m)[2:4], "the headings come back with the first row")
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
	m = press(t, m, "down", "a", "n", "enter", "right", "right", "i")
	m = typeText(t, m, "/tmp/a.png")
	m = press(t, m, "enter", "right", "space")
	assert.Equal(t, []core.Part{{Name: "n", File: "/tmp/a.png"}}, work(m).REST.Body.Parts)
	assert.Equal(t, []core.Pair{{Name: "qty", Value: "2", Enabled: true}}, work(m).REST.Body.Form, "the form stays")
	row := paneLines(m)[4]
	assert.True(t, strings.HasPrefix(row, " [ ]  "), row)
	assert.True(t, strings.HasSuffix(row, ">/tmp/a.png"), row)
	m = press(t, m, "x")
	assert.Empty(t, work(m).REST.Body.Parts)

	m = press(t, m, "up", "right")
	assert.Equal(t, core.BodyFile, work(m).REST.Body.Type)
	m = press(t, m, "down", "i")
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
		assert.Equal(t, cellFooter, trimRight(footer(m)), name)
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
	assert.Equal(t, pairRow(false, "X-Trace", "on", 0), paneLines(m)[4])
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
	g := press(t, openREST(t, grpcFake(), notifyRef), "[", "[", "down", "down", "down", "enter", "down")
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

// pairHead is the column headings of a two-column table at 100×30, over
// the cells pairRow draws.
var pairHead = strings.Repeat(" ", rowX+1) + pad("Name", 20) + "  Value"

// cellFooter is the footer while a cell of a request's table is edited.
const cellFooter = " enter done  tab next  esc cancel  ctrl+s send"

// pairTables are the request's tables of names and values: how to reach
// each from the request pane of create-order, or of the gRPC request, and
// its rows.
func pairTables() map[string]struct {
	grpc bool
	keys []string
	rows func(core.Request) []core.Pair
} {
	return map[string]struct {
		grpc bool
		keys []string
		rows func(core.Request) []core.Pair
	}{
		"Params":   {false, []string{"]", "down", "down"}, func(r core.Request) []core.Pair { return r.REST.Params }},
		"Headers":  {false, []string{"]", "]", "down", "down"}, func(r core.Request) []core.Pair { return r.REST.Headers }},
		"form":     {false, []string{"down", "down", "down"}, func(r core.Request) []core.Pair { return r.REST.Body.Form }},
		"Metadata": {true, []string{"]", "down", "down"}, func(r core.Request) []core.Pair { return r.GRPC.Metadata }},
	}
}

// onTableOf opens the request that has the table and puts the focus on it.
func onTableOf(t *testing.T, grpc bool, keys []string) Model {
	t.Helper()
	if grpc {
		return press(t, openREST(t, grpcFake(), notifyRef), keys...)
	}
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body.Type = core.BodyForm
	f.reqs["orders-api/create-order"] = r
	return press(t, openREST(t, f, "orders-api/create-order"), keys...)
}

func TestTabCommitsAndEditsTheNextCell(t *testing.T) {
	for name, tt := range pairTables() {
		m := press(t, onTableOf(t, tt.grpc, tt.keys), "a")
		assert.Equal(t, cellFooter, trimRight(footer(m)), name)
		m = press(t, typeText(t, m, "page"), "tab")
		require.True(t, m.editing(), name)
		assert.Equal(t, 1, m.open.ed.edit.col, "%s: the value is edited", name)
		assert.Equal(t, []core.Pair{{Name: "page", Enabled: true}}, tt.rows(work(m)), "%s: the name is kept", name)
		assert.Equal(t, cellFooter, trimRight(footer(m)), name)
		m = press(t, typeText(t, m, "2"), "enter")
		assert.False(t, m.editing(), name)
		assert.Equal(t, []core.Pair{{Name: "page", Value: "2", Enabled: true}}, tt.rows(work(m)), name)
		assert.Equal(t, 1, m.open.ed.col, "%s: the focus stays on the cell left", name)
	}

	// from the last cell of a row to the first of the next, adding nothing
	m := press(t, traced(t), "up", "right", "enter")
	m = press(t, typeText(t, m, "!"), "tab")
	require.True(t, m.editing())
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 1}, m.open.ed.edit.at)
	assert.Equal(t, 0, m.open.ed.edit.col)
	m = press(t, typeText(t, m, "!"), "enter")
	assert.Equal(t, []core.Pair{{Name: "Accept", Value: "*/*!", Enabled: true}, {Name: "X-Trace!", Value: "on"},
		{Name: "X-Last", Enabled: true}}, work(m).REST.Headers)
	assert.Equal(t, pairRow(false, "X-Trace!", "on", 0), paneLines(m)[4], "the focus follows")

	// the three cells of a part, and the one of a path
	p := press(t, onTableOf(t, false, []string{"down", "down", "right", "down"}), "a")
	require.Equal(t, core.BodyMultipart, work(p).REST.Body.Type)
	p = press(t, typeText(t, p, "n"), "tab")
	p = press(t, typeText(t, p, "v"), "tab")
	p = press(t, typeText(t, p, "f"), "tab")
	p = press(t, typeText(t, p, "m"), "enter")
	assert.Equal(t, []core.Part{{Name: "n", Value: "v", File: "f", Enabled: true}, {Name: "m", Enabled: true}},
		work(p).REST.Body.Parts)
	g := press(t, openREST(t, grpcFake(), notifyRef), "[", "[", "down", "down", "down", "enter", "down", "a")
	require.Equal(t, wProtoFiles, g.open.ed.at().what)
	g = press(t, typeText(t, g, "a.proto"), "tab")
	g = press(t, typeText(t, g, "b.proto"), "enter")
	assert.Equal(t, []string{"a.proto", "b.proto"}, work(g).GRPC.Discovery.ProtoFiles)
	assert.Empty(t, work(g).GRPC.Discovery.ImportPaths, "tab stays in its table")
}

func TestTabOnTheLastCellAddsARow(t *testing.T) {
	headers := func(m Model) []core.Pair { return work(m).REST.Headers }
	m := press(t, onTableOf(t, false, []string{"]", "]", "down", "down"}), "a")
	m = press(t, typeText(t, m, "A"), "tab")
	m = press(t, typeText(t, m, "1"), "tab")
	require.True(t, m.editing())
	assert.Equal(t, []core.Pair{{Name: "A", Value: "1", Enabled: true}, {Enabled: true}}, headers(m))
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 1}, m.open.ed.edit.at)
	assert.Equal(t, 0, m.open.ed.edit.col, "the name of the new row is edited")
	assert.Equal(t, cellFooter, trimRight(footer(m)))

	// the new row left empty: tab goes to its value, and from there ends
	// the editing and drops the row, so that empty rows never pile up
	m = press(t, m, "tab")
	require.True(t, m.editing())
	assert.Equal(t, 1, m.open.ed.edit.col)
	assert.Len(t, headers(m), 2)
	m = press(t, m, "tab")
	assert.False(t, m.editing())
	assert.Equal(t, []core.Pair{{Name: "A", Value: "1", Enabled: true}}, headers(m))
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 0}, m.open.ed.at())
	assert.Nil(t, m.open.ed.undo, "there is nothing to put back")
	assert.Empty(t, m.message)

	// esc and enter on the new row's empty name drop it too, and so does
	// esc on its empty value
	for _, keys := range [][]string{{"esc"}, {"enter"}, {"tab", "esc"}, {"tab", "enter"}} {
		got := press(t, press(t, m, "right", "enter", "tab"), keys...)
		assert.False(t, got.editing(), "%v", keys)
		assert.Equal(t, []core.Pair{{Name: "A", Value: "1", Enabled: true}}, headers(got), "%v", keys)
	}

	// a value with no name is the user's own: the row stays
	got := press(t, typeText(t, press(t, m, "right", "enter", "tab", "tab"), "v"), "enter")
	assert.Equal(t, []core.Pair{{Name: "A", Value: "1", Enabled: true}, {Value: "v", Enabled: true}}, headers(got))
	// and a name kept by tab stays when esc gives up the value
	got = press(t, typeText(t, press(t, typeText(t, press(t, m, "right", "enter", "tab"), "B"), "tab"), "v"), "esc")
	assert.Equal(t, []core.Pair{{Name: "A", Value: "1", Enabled: true}, {Name: "B", Enabled: true}}, headers(got))

	// a row that was there before and is empty is not followed by another,
	// and is left alone
	e := press(t, m, "left", "enter", "ctrl+u", "tab", "ctrl+u", "tab")
	assert.False(t, e.editing())
	assert.Equal(t, []core.Pair{{Enabled: true}}, headers(e))

	// ctrl+s on a new row left empty saves without it
	s := press(t, m, "right", "enter", "tab", "tab")
	require.Len(t, headers(s), 2)
	s = press(t, s, "ctrl+s")
	assert.Equal(t, []core.Pair{{Name: "A", Value: "1", Enabled: true}}, s.open.ed.saved.REST.Headers)
}

func TestTabPastANewRowInTheMiddle(t *testing.T) {
	// a row added between two others and left empty is dropped when tab
	// or shift+tab leaves it; the editing goes on in the row beside it
	m := press(t, traced(t), "up", "a")
	require.Len(t, work(m).REST.Headers, 4)
	fwd := press(t, m, "tab", "tab")
	require.True(t, fwd.editing())
	assert.Len(t, work(fwd).REST.Headers, 3)
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 1}, fwd.open.ed.edit.at)
	assert.Equal(t, 0, fwd.open.ed.edit.col)
	assert.Equal(t, "X-Trace", fwd.open.ed.edit.line.Value())

	back := press(t, m, "shift+tab")
	require.True(t, back.editing())
	assert.Len(t, work(back).REST.Headers, 3)
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 0}, back.open.ed.edit.at)
	assert.Equal(t, 1, back.open.ed.edit.col)
	assert.Equal(t, "*/*", back.open.ed.edit.line.Value())

	// named, it stays
	kept := press(t, typeText(t, m, "X-New"), "tab", "tab")
	assert.Len(t, work(kept).REST.Headers, 4)
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 2}, kept.open.ed.edit.at)
}

func TestShiftTabGoesBack(t *testing.T) {
	m := press(t, traced(t), "right", "enter") // the value of X-Trace
	m = press(t, typeText(t, m, "!"), "shift+tab")
	require.True(t, m.editing())
	assert.Equal(t, "on!", work(m).REST.Headers[1].Value, "the text is kept")
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 1}, m.open.ed.edit.at)
	assert.Equal(t, 0, m.open.ed.edit.col, "value to name")
	assert.Equal(t, cellFooter, trimRight(footer(m)))

	m = press(t, m, "shift+tab")
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 0}, m.open.ed.edit.at)
	assert.Equal(t, 1, m.open.ed.edit.col, "the name of a row to the value of the row above")
	assert.Equal(t, "*/*", m.open.ed.edit.line.Value())

	// on the first cell it stays, still editing, the text typed still there
	m = press(t, m, "shift+tab")
	m = press(t, typeText(t, m, "x"), "shift+tab")
	require.True(t, m.editing())
	assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: 0}, m.open.ed.edit.at)
	assert.Equal(t, 0, m.open.ed.edit.col)
	assert.Equal(t, "Acceptx", m.open.ed.edit.line.Value())
	assert.Len(t, work(m).REST.Headers, 3)

	// a new first row, still empty, is neither dropped nor left
	n := press(t, onTableOf(t, false, []string{"]", "]", "down", "down"}), "a", "shift+tab")
	assert.True(t, n.editing())
	assert.Len(t, work(n).REST.Headers, 1)
	assert.Empty(t, work(press(t, n, "esc")).REST.Headers, "and esc still drops it")
}

func TestEscAfterTabRevertsOnlyThatCell(t *testing.T) {
	m := press(t, traced(t), "enter") // the name of X-Trace
	m = press(t, typeText(t, m, "-Id"), "tab")
	m = press(t, typeText(t, m, "ly"), "esc")
	assert.False(t, m.editing())
	assert.Equal(t, core.Pair{Name: "X-Trace-Id", Value: "on"}, work(m).REST.Headers[1])
}

func TestTabOutsideEditingStillChangesPane(t *testing.T) {
	m := traced(t)
	assert.Equal(t, PaneResponse, press(t, m, "tab").focus)
	assert.Equal(t, PaneSidebar, press(t, m, "shift+tab").focus)

	// in a field that is not a cell neither key does anything
	u := press(t, openREST(t, sampleFake(), "orders-api/create-order"), "right", "enter")
	for _, k := range []string{"tab", "shift+tab"} {
		next, cmd := u.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Equal(t, view(u), view(next.(Model)), k)
		assert.Equal(t, PaneRequest, next.(Model).focus, k)
	}
	assert.Equal(t, " enter done  esc cancel  ctrl+s send", trimRight(footer(u)), "and neither is hinted there")
}

func TestRequestTablesHaveColumnHeaders(t *testing.T) {
	// over an empty table and over its rows, and never the focus
	for name, tt := range pairTables() {
		m := onTableOf(t, tt.grpc, tt.keys)
		at := slices.Index(paneLines(m), pairHead)
		require.Positive(t, at, "%s: %q", name, paneLines(m))
		assert.Equal(t, ">No rows. Press a to add one.", paneLines(m)[at+1], name)
		m = press(t, typeText(t, press(t, m, "a"), "n"), "enter", "a", "o", "enter")
		assert.Equal(t, []string{pairHead, pairRow(true, "n", "", -1), pairRow(true, "o", "", 0)}, paneLines(m)[at:at+3], name)
		m = press(t, m, "up", "up")
		assert.NotEqual(t, stopRow, m.open.ed.at().kind, "%s: up from the first row leaves the table", name)
		assert.Equal(t, pairHead, paneLines(m)[at], name)
	}

	// dimmed, with colour
	c := start(t, Options{Backend: sampleFake()}, 100, 30)
	c = press(t, selectRef(t, c, "orders-api/create-order"), "enter", "tab", "]")
	assert.Contains(t, view(c), c.st.dim.Render(pairHead))

	// the parts of a multipart body have three columns
	p := press(t, onTableOf(t, false, []string{"down", "down", "right", "down"}), "a")
	p = press(t, typeText(t, p, "n"), "tab")
	p = press(t, typeText(t, p, "v"), "tab")
	p = press(t, typeText(t, p, "f"), "enter")
	head, row := paneLines(p)[3], paneLines(p)[4]
	for _, col := range [][2]string{{"Name", "n"}, {"Value", "v"}, {"File", "f"}} {
		assert.Equal(t, strings.Index(head, col[0]), strings.Index(row, col[1]), "%s is over its cell", col[0])
	}

	// a list of paths keeps its own heading
	g := press(t, openREST(t, grpcFake(), notifyRef), "[", "[", "down", "down", "down", "enter")
	assert.Contains(t, paneLines(g), " Proto files")
	assert.NotContains(t, strings.Join(paneLines(g), "\n"), "Name")
}

// TestCellHintsAct presses every key the footer hints while a cell of a
// table is being edited: each does something that shows or starts a
// command, and each key of CellKeys moves the editing.
func TestCellHintsAct(t *testing.T) {
	m := typeText(t, press(t, traced(t), "enter"), "x")
	require.Equal(t, dialogHints("cell"), m.footerHints())
	keys := []string{}
	for _, hint := range m.footerHints() {
		k, _ := SplitHint(hint)
		keys = append(keys, k)
	}
	for _, k := range CellKeys {
		keys = append(keys, k.Keys...)
		for _, key := range k.Keys {
			assert.Contains(t, cellSteps, key)
		}
	}
	assert.Len(t, cellSteps, len(CellKeys))
	for _, k := range keys {
		next, cmd := m.Update(keyMsg(k))
		after := next.(Model)
		assert.Empty(t, after.message, k)
		assert.True(t, cmd != nil || view(after) != view(m), "%q does nothing", k)
	}
}

// cellTables are every table of a request, each empty and with the focus
// on it.
func cellTables(t *testing.T) map[string]Model {
	t.Helper()
	out := map[string]Model{"Parts": onTableOf(t, false, []string{"down", "down", "right", "down"})}
	for name, tt := range pairTables() {
		out[name] = onTableOf(t, tt.grpc, tt.keys)
	}
	paths := press(t, openREST(t, grpcFake(), notifyRef), "[", "[", "down", "down", "down", "enter", "down")
	out["Proto files"] = paths
	for range 4 {
		if paths.open.ed.at().what != wImportPaths {
			paths = press(t, paths, "down")
		}
	}
	out["Import paths"] = paths
	return out
}

// repeat is the key k, n times.
func repeat(k string, n int) []string { return slices.Repeat([]string{k}, n) }

// TestTabWalksEveryTable walks tab and shift+tab from the first, a middle
// and the last row of every table of a request, and from a row just added
// at the end or in the middle: the cell edited, and so the focus, is the
// one that reads next, what is typed lands there, and nothing else of the
// request changes.
func TestTabWalksEveryTable(t *testing.T) {
	for name, m := range cellTables(t) {
		what := m.open.ed.at().what
		require.Equal(t, stopEmpty, m.open.ed.at().kind, name)
		for _, r := range []string{"r0", "r1", "r2"} {
			m = press(t, typeText(t, press(t, m, "a"), r), "enter")
		}
		first := work(m)
		cols := gridOf(&first, what).cols()
		last := cols - 1
		end := repeat("right", last) // from a name to the last cell of its row
		join := slices.Concat[[]string]
		for _, tt := range []struct {
			name     string
			keys     []string // from the name of the last row, not editing
			row, col int
			rows     int
		}{
			{"back from the first cell", join([]string{"up", "up", "i", "shift+tab"}), 0, 0, 3},
			{"on from the first cell", join([]string{"up", "up", "i", "tab"}), 1 / cols, 1 % cols, 3},
			{"back from a middle row", join([]string{"up", "i", "shift+tab"}), 0, last, 3},
			{"on from a middle row", join([]string{"up"}, end, []string{"i", "tab"}), 2, 0, 3},
			{"back from the last row", join([]string{"i", "shift+tab"}), 1, last, 3},
			{"on from the last row", join(end, []string{"i", "tab"}), 3, 0, 4},
			{"back from a row tab added", join(end, []string{"i", "tab", "shift+tab"}), 2, last, 3},
			{"back from a row a added", join([]string{"a", "shift+tab"}), 2, last, 3},
			{"on from a row added in the middle", join([]string{"up", "up", "a"}, repeat("tab", cols)), 1, 0, 3},
			{"back from a row added in the middle", join([]string{"up", "up", "a", "shift+tab"}), 0, last, 3},
		} {
			got := press(t, m, tt.keys...)
			e := got.open.ed
			require.True(t, got.editing(), "%s: %s", name, tt.name)
			assert.Equal(t, stop{kind: stopRow, what: what, i: tt.row}, e.edit.at, "%s: %s", name, tt.name)
			assert.Equal(t, e.edit.at, e.at(), "%s: %s: the focus is on the cell edited", name, tt.name)
			assert.Equal(t, [2]int{tt.col, tt.col}, [2]int{e.edit.col, e.col}, "%s: %s", name, tt.name)
			before := work(got)
			assert.Equal(t, tt.rows, gridOf(&before, what).rows(), "%s: %s", name, tt.name)

			// what is typed lands in that cell and nowhere else
			want := cloneRequest(before)
			held := gridOf(&want, what).cell(tt.row, tt.col)
			gridOf(&want, what).setCell(tt.row, tt.col, held+"Z")
			after := work(press(t, typeText(t, got, "Z"), "enter"))
			assert.Equal(t, want, after, "%s: %s", name, tt.name)
		}
	}
}

// TestShiftTabOutOfANewLastRow is the way back out of a row just added
// below the last one: to the value of the row above, never to the URL.
func TestShiftTabOutOfANewLastRow(t *testing.T) {
	headers := func(m Model) []core.Pair { return work(m).REST.Headers }
	one := press(t, onTableOf(t, false, []string{"]", "]", "down", "down"}), "a")
	one = press(t, typeText(t, press(t, typeText(t, one, "X-A"), "tab"), "1"), "enter", "left")
	two := press(t, one, "a")
	two = press(t, typeText(t, press(t, typeText(t, two, "B"), "tab"), "2"), "enter", "left")
	for name, tt := range map[string]struct {
		m    Model
		keys []string
		row  int
		want []core.Pair
	}{
		"one row, tab":  {one, []string{"enter", "tab", "tab"}, 0, []core.Pair{{Name: "X-A", Value: "1Z", Enabled: true}}},
		"one row, a":    {one, []string{"a"}, 0, []core.Pair{{Name: "X-A", Value: "1Z", Enabled: true}}},
		"two rows, tab": {two, []string{"enter", "tab", "tab"}, 1, []core.Pair{{Name: "X-A", Value: "1", Enabled: true}, {Name: "B", Value: "2Z", Enabled: true}}},
		"two rows, a":   {two, []string{"a"}, 1, []core.Pair{{Name: "X-A", Value: "1", Enabled: true}, {Name: "B", Value: "2Z", Enabled: true}}},
	} {
		url := work(tt.m).REST.URL
		m := press(t, tt.m, tt.keys...)
		require.Len(t, headers(m), tt.row+2, name)
		m = press(t, m, "shift+tab")
		require.True(t, m.editing(), name)
		assert.Equal(t, stop{kind: stopRow, what: wHeaders, i: tt.row}, m.open.ed.edit.at, name)
		assert.Equal(t, m.open.ed.edit.at, m.open.ed.at(), name)
		assert.Equal(t, 1, m.open.ed.edit.col, name)
		m = press(t, typeText(t, m, "Z"), "enter")
		assert.Equal(t, tt.want, headers(m), name)
		assert.Equal(t, url, work(m).REST.URL, "%s: the URL is as it was", name)
		assert.Equal(t, pairRow(true, tt.want[tt.row].Name, tt.want[tt.row].Value, 1), paneLines(m)[3+tt.row], name)
	}
}

// TestRowWithNoNameSaysItIsNotSent: a row with a value and no name is kept
// as the user typed it, and its name cell says, dimmed, that it is not
// sent; nothing of that is stored.
func TestRowWithNoNameSaysItIsNotSent(t *testing.T) {
	const note = "no name, not sent"
	for name, tt := range pairTables() {
		m := press(t, typeText(t, press(t, onTableOf(t, tt.grpc, tt.keys), "a", "tab"), "v"), "enter")
		at := slices.Index(paneLines(m), pairHead) + 1
		require.Positive(t, at, name)
		assert.Equal(t, []core.Pair{{Value: "v", Enabled: true}}, tt.rows(work(m)), "%s: the name stays empty", name)
		assert.Equal(t, pairRow(true, note, "v", 1), paneLines(m)[at], name)
		assert.Equal(t, pairRow(true, note, "v", 0), paneLines(press(t, m, "left"))[at], "%s: focused", name)

		// not while the name is typed, and not once it has one
		m = press(t, m, "left", "enter")
		assert.NotContains(t, paneLines(m)[at], note, name)
		m = press(t, typeText(t, m, "n"), "enter")
		assert.Equal(t, pairRow(true, "n", "v", 0), paneLines(m)[at], name)

		// a row with nothing in it at all says nothing
		m = press(t, m, "enter", "ctrl+u", "tab", "ctrl+u", "enter")
		assert.Equal(t, []core.Pair{{Enabled: true}}, tt.rows(work(m)), name)
		assert.Equal(t, pairRow(true, "", "", 1), paneLines(m)[at], name)
	}

	// a part with only a file, and dimmed where there is colour
	p := press(t, onTableOf(t, false, []string{"down", "down", "right", "down"}), "a", "tab", "tab")
	p = press(t, typeText(t, p, "f.txt"), "enter")
	assert.Contains(t, strings.Join(paneLines(p), "\n"), " [x]  no name, not … ", "cut to the narrower cell")
	assert.Equal(t, []core.Part{{File: "f.txt", Enabled: true}}, work(p).REST.Body.Parts)
	c := start(t, Options{Backend: sampleFake()}, 100, 30)
	c = press(t, selectRef(t, c, "orders-api/create-order"), "enter", "tab", "]", "down", "down", "a", "tab")
	c = press(t, typeText(t, c, "v"), "enter")
	assert.Contains(t, view(c), c.st.dim.Render(pad(note, 20)))

	// a path has no name to miss
	g := press(t, openREST(t, grpcFake(), notifyRef), "[", "[", "down", "down", "down", "enter", "down", "a")
	g = press(t, typeText(t, g, "a.proto"), "enter")
	assert.NotContains(t, strings.Join(paneLines(g), "\n"), note)
}

func TestUndoWithNothingToUndoSaysSo(t *testing.T) {
	m := traced(t)
	before := work(m).REST.Headers
	m = press(t, m, "u")
	assert.Equal(t, " Nothing to undo.", trimRight(footer(m)))
	assert.False(t, m.failed, "a note, not a refusal")
	assert.Equal(t, before, work(m).REST.Headers)
	assert.NotContains(t, footer(press(t, m, "up")), "Nothing to undo", "it passes with the next key")

	m = press(t, m, "x", "u")
	assert.Equal(t, before, work(m).REST.Headers)
	assert.NotContains(t, footer(m), "Nothing to undo", "the row is back")
	assert.Equal(t, " Nothing to undo.", trimRight(footer(press(t, m, "u"))), "one level")

	// leaving the tab forgets the row, and u says so
	m = press(t, m, "x", "[", "]", "u")
	assert.Equal(t, " Nothing to undo.", trimRight(footer(m)))

	// where nothing can be changed, u stays silent as every editing key does
	hist := press(t, viewing(t, historyFake()), "tab")
	assert.Equal(t, footer(hist), footer(press(t, hist, "u")))
	none := press(t, plain(t, sampleFake()), "tab")
	require.Equal(t, PaneRequest, none.focus)
	assert.Equal(t, footer(none), footer(press(t, none, "u")))
}
