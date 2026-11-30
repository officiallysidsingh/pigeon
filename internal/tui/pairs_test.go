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

	m = press(t, m, "a", "enter")
	m = typeText(t, m, "page")
	m = press(t, m, "enter", "right", "i")
	m = typeText(t, m, "{{n}}")
	m = press(t, m, "esc")
	assert.Equal(t, []core.Pair{{Name: "page", Value: "{{n}}", Enabled: true}}, work(m).REST.Params)
	assert.Equal(t, pairRow(true, "page", "{{n}}", 1), paneLines(m)[2])
	assert.Equal(t, " Body  [Params (1)]  Headers   Auth   Settings", paneLines(m)[1])

	m = press(t, m, "space")
	assert.False(t, work(m).REST.Params[0].Enabled)
	assert.Equal(t, pairRow(false, "page", "{{n}}", 1), paneLines(m)[2])
	assert.Equal(t, " Body  [Params]  Headers   Auth   Settings", paneLines(m)[1])

	// a adds a row below and moves to its first cell
	m = press(t, m, "a")
	require.Len(t, work(m).REST.Params, 2)
	assert.Equal(t, core.Pair{Enabled: true}, work(m).REST.Params[1])
	assert.Equal(t, pairRow(true, "", "", 0), paneLines(m)[3])
	m = press(t, m, "right", "right")
	assert.Equal(t, pairRow(true, "", "", 1), paneLines(m)[3], "right stops at the last cell")
	m = press(t, m, "up")
	assert.Equal(t, pairRow(false, "page", "{{n}}", 1), paneLines(m)[2], "the cell stays the same")
	m = press(t, m, "left", "left")
	assert.Equal(t, pairRow(false, "page", "{{n}}", 0), paneLines(m)[2])

	// x deletes the focused row
	m = press(t, m, "x")
	assert.Equal(t, []core.Pair{{Enabled: true}}, work(m).REST.Params)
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
	m = press(t, m, "down", "a", "i")
	m = typeText(t, m, "qty")
	m = press(t, m, "enter", "right", "enter")
	m = typeText(t, m, "2")
	m = press(t, m, "enter")
	assert.Equal(t, []core.Pair{{Name: "qty", Value: "2", Enabled: true}}, work(m).REST.Body.Form)

	m = press(t, m, "up", "right")
	assert.Equal(t, core.BodyMultipart, work(m).REST.Body.Type)
	m = press(t, m, "down", "a", "right", "right", "enter")
	m = typeText(t, m, "/tmp/a.png")
	m = press(t, m, "enter", "right", "space")
	assert.Equal(t, []core.Part{{File: "/tmp/a.png"}}, work(m).REST.Body.Parts)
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
