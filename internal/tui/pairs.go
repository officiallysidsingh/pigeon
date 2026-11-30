package tui

import (
	"slices"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// grid is a table of a request: the parameters, the headers, the form or
// the multipart parts. Each row has text cells and an enabled mark.
type grid interface {
	cols() int
	cell(i, c int) string
	setCell(i, c int, v string)
	on(i int) bool
	toggle(i int)
	insert(at int)
	remove(i int)
}

// gridOf is the table w of r, changed in place.
func gridOf(r *core.Request, w what) grid {
	switch w {
	case wParams:
		return pairGrid{&r.REST.Params}
	case wHeaders:
		return pairGrid{&r.REST.Headers}
	case wForm:
		return pairGrid{&r.REST.Body.Form}
	}
	return partGrid{&r.REST.Body.Parts}
}

// pairGrid is a table of names and values.
type pairGrid struct{ p *[]core.Pair }

func (g pairGrid) cols() int { return 2 }

func (g pairGrid) cell(i, c int) string {
	return [...]string{(*g.p)[i].Name, (*g.p)[i].Value}[c]
}

func (g pairGrid) setCell(i, c int, v string) {
	*[...]*string{&(*g.p)[i].Name, &(*g.p)[i].Value}[c] = v
}

func (g pairGrid) on(i int) bool { return (*g.p)[i].Enabled }

func (g pairGrid) toggle(i int) { (*g.p)[i].Enabled = !(*g.p)[i].Enabled }

func (g pairGrid) insert(at int) { *g.p = slices.Insert(*g.p, at, core.Pair{Enabled: true}) }

func (g pairGrid) remove(i int) { *g.p = slices.Delete(*g.p, i, i+1) }

// partGrid is the parts of a multipart body: a name, a value and a file.
type partGrid struct{ p *[]core.Part }

func (g partGrid) cols() int { return 3 }

func (g partGrid) cell(i, c int) string {
	return [...]string{(*g.p)[i].Name, (*g.p)[i].Value, (*g.p)[i].File}[c]
}

func (g partGrid) setCell(i, c int, v string) {
	*[...]*string{&(*g.p)[i].Name, &(*g.p)[i].Value, &(*g.p)[i].File}[c] = v
}

func (g partGrid) on(i int) bool { return (*g.p)[i].Enabled }

func (g partGrid) toggle(i int) { (*g.p)[i].Enabled = !(*g.p)[i].Enabled }

func (g partGrid) insert(at int) { *g.p = slices.Insert(*g.p, at, core.Part{Enabled: true}) }

func (g partGrid) remove(i int) { *g.p = slices.Delete(*g.p, i, i+1) }

// rowX is where a table row's first cell starts: after a space, the
// enabled mark and a space.
const rowX = 5

// cellWidths are the widths of a table's cells in a pane w cells wide,
// each with its gutter and the space after it: a third for the name of a
// pair, a quarter for the name of a part and the rest shared.
func cellWidths(cols, w int) []int {
	avail := w - rowX
	if cols == 2 {
		return []int{avail / 3, avail - avail/3}
	}
	name, value := avail/4, avail*3/8
	return []int{name, value, avail - name - value}
}

// cellX is where the text of cell c starts, after its gutter.
func cellX(cols, c, w int) int {
	x := rowX + 1
	for _, cw := range cellWidths(cols, w)[:c] {
		x += cw
	}
	return x
}

// addRow adds a row below the focused one of a table, or the first row of
// an empty table, and moves to its first cell.
func (e editor) addRow() editor {
	s := e.at()
	if s.kind != stopRow && s.kind != stopEmpty {
		return e
	}
	at := 0
	if s.kind == stopRow {
		at = s.i + 1
		e.focus++
	}
	e = e.change(func(r *core.Request) { gridOf(r, s.what).insert(at) })
	e.col = 0
	return e
}

// deleteRow deletes the focused row of a table.
func (e editor) deleteRow() editor {
	s := e.at()
	if s.kind != stopRow {
		return e
	}
	return e.change(func(r *core.Request) { gridOf(r, s.what).remove(s.i) }).fix()
}

// toggleRow enables or disables the focused row of a table.
func (e editor) toggleRow() editor {
	s := e.at()
	return e.change(func(r *core.Request) { gridOf(r, s.what).toggle(s.i) })
}

// moveCell moves to the cell n places across in a table, staying inside
// the row.
func (e editor) moveCell(n int) editor {
	cols := gridOf(&e.work, e.at().what).cols()
	e.col = max(min(e.col+n, cols-1), 0)
	return e
}

// tableRow draws row s.i of a table, w cells wide, with the focus on cell
// col when focused.
func (m Model) tableRow(e editor, i int, s stop, w int) string {
	g := gridOf(&e.work, s.what)
	line := " " + check(g.on(s.i)) + " "
	for c, cw := range cellWidths(g.cols(), w) {
		focused := e.focus == i && e.col == c
		text := fit(m.st.vars(clean(g.cell(s.i, c))), cw-2)
		if focused && e.edit.on {
			text = e.edit.line.View()
		} else {
			text = m.st.element(text, focused)
		}
		line += gutter(focused) + text + " "
	}
	return line
}

// emptyLine draws an empty table.
func (m Model) emptyLine(focused bool) string {
	return gutter(focused) + m.st.dim.Render("No rows. Press a to add one.")
}
