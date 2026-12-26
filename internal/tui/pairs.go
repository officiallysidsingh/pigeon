package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// grid is a table of a request: the parameters, the headers, the form,
// the multipart parts, the gRPC metadata, a list of paths, the checks or
// the captures. Each row has cells, all texts unless the table is mixed,
// and, when the table has marks, an enabled mark.
type grid interface {
	rows() int
	cols() int
	cell(i, c int) string
	setCell(i, c int, v string)
	insert(at int)
	remove(i int)
	row(i int) any
	put(at int, row any)
}

// marks is a table whose rows can be enabled and disabled.
type marks interface {
	on(i int) bool
	toggle(i int)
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
	case wMetadata:
		return pairGrid{&r.GRPC.Metadata}
	case wProtoFiles:
		return pathGrid{&r.GRPC.Discovery.ProtoFiles}
	case wImportPaths:
		return pathGrid{&r.GRPC.Discovery.ImportPaths}
	case wChecks:
		return checkGrid{&r.Expect, r.Kind}
	case wCaptures:
		return captureGrid{&r.Capture, r.Kind}
	}
	return partGrid{&r.REST.Body.Parts}
}

// pairGrid is a table of names and values.
type pairGrid struct{ p *[]core.Pair }

func (g pairGrid) rows() int { return len(*g.p) }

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

func (g pairGrid) row(i int) any { return (*g.p)[i] }

func (g pairGrid) put(at int, row any) { *g.p = slices.Insert(*g.p, at, row.(core.Pair)) }

// partGrid is the parts of a multipart body: a name, a value and a file.
type partGrid struct{ p *[]core.Part }

func (g partGrid) rows() int { return len(*g.p) }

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

func (g partGrid) row(i int) any { return (*g.p)[i] }

func (g partGrid) put(at int, row any) { *g.p = slices.Insert(*g.p, at, row.(core.Part)) }

// pathGrid is a list of paths, one a row, with no enabled mark: the proto
// files or the import paths of a gRPC request.
type pathGrid struct{ p *[]string }

func (g pathGrid) rows() int { return len(*g.p) }

func (g pathGrid) cols() int { return 1 }

func (g pathGrid) cell(i, _ int) string { return (*g.p)[i] }

func (g pathGrid) setCell(i, _ int, v string) { (*g.p)[i] = v }

func (g pathGrid) insert(at int) { *g.p = slices.Insert(*g.p, at, "") }

func (g pathGrid) remove(i int) { *g.p = slices.Delete(*g.p, i, i+1) }

func (g pathGrid) row(i int) any { return (*g.p)[i] }

func (g pathGrid) put(at int, row any) { *g.p = slices.Insert(*g.p, at, row.(string)) }

// rowX is where a table row's first cell starts: after a space, the
// enabled mark and a space.
const rowX = 5

// cellWidths are the widths of the cells of g in a pane w cells wide,
// each with its gutter and the space after it: all of it for a path, a
// third for the name of a pair, a quarter for the name of a part and the
// rest shared; a mixed table has its own.
func cellWidths(g grid, w int) []int {
	avail := w - rowX
	if m, ok := g.(mixed); ok {
		return m.widths(avail)
	}
	switch g.cols() {
	case 1:
		return []int{avail}
	case 2:
		return []int{avail / 3, avail - avail/3}
	}
	name, value := avail/4, avail*3/8
	return []int{name, value, avail - name - value}
}

// cellX is where the text of cell c starts, after its gutter.
func cellX(g grid, c, w int) int {
	x := rowX + 1
	for _, cw := range cellWidths(g, w)[:c] {
		x += cw
	}
	return x
}

// shownTable is the table that a adds a row to: the one the focus is in or
// else the first the tab shown has; false when the tab has none.
func (e editor) shownTable() (what, bool) {
	if s := e.at(); s.kind == stopRow || s.kind == stopEmpty {
		return s.what, true
	}
	for _, s := range e.tabs()[e.tab].stops(e.work) {
		if s.kind == stopRow || s.kind == stopEmpty {
			return s.what, true
		}
	}
	return 0, false
}

// addRow adds a row to the table the tab shows and moves to the cell it is
// typed in: below the focused row, or at the end when the focus is elsewhere
// in the pane, or the first row of an empty table.
func (e editor) addRow() editor {
	w, ok := e.shownTable()
	if !ok {
		return e
	}
	at := gridOf(&e.work, w).rows()
	if s := e.at(); s.kind == stopRow {
		at = s.i + 1
	}
	e = e.change(func(r *core.Request) { gridOf(r, w).insert(at) })
	e.focus = slices.Index(e.stops(), stop{kind: stopRow, what: w, i: at})
	e.col = firstCell(gridOf(&e.work, w))
	return e
}

// rowEmpty reports whether every cell of row i of g is empty.
func rowEmpty(g grid, i int) bool {
	for c := range g.cols() {
		if g.cell(i, c) != "" {
			return false
		}
	}
	return true
}

// cellAfter is the next text cell from cell col of row i of g in reading
// order, going on (n = 1) or back (n = -1), and whether there is one.
func cellAfter(g grid, i, col, n int) (row, cell int, ok bool) {
	for at := i*g.cols() + col + n; at >= 0 && at < g.rows()*g.cols(); at += n {
		if row, cell = at/g.cols(), at%g.cols(); cellKindOf(g, row, cell) == cellTyped {
			return row, cell, true
		}
	}
	return 0, 0, false
}

// stepCell does what tab (n = 1) or shift+tab (n = -1) does while a field
// is being edited. In a cell of a table it keeps the text and edits the
// next text cell, or the one before; from the first cell there is nowhere to go
// back to, and from the last cell of the last row it adds a row and edits
// it, unless nothing was typed in the row left, where it stops editing as enter
// does. In any other field it does nothing.
func (m Model) stepCell(n int) (Model, tea.Cmd) {
	e, _ := m.ed()
	s := e.edit.at
	if s.kind != stopRow {
		return m, nil
	}
	g := gridOf(&e.work, s.what)
	row, col, ok := cellAfter(g, s.i, e.edit.col, n)
	switch {
	case ok:
		m.setEd(m.editCell(e, row, col))
		return m, nil
	case n < 0:
		return m, nil
	case untouched(g, s.i):
		return m.stopEdit(), nil
	}
	return m.stopEdit().addRow()
}

// editCell stops editing the cell of e being edited, keeping its text, and
// edits cell col of row row of the same table. A row just added stays so
// while the editing is in it, and is dropped, if it is empty, when the
// editing leaves it. The focus goes to the row by what it is, not by how
// far away it was: dropping a row moves the rows and the focus with them.
func (m Model) editCell(e editor, row, col int) editor {
	s, fresh := e.edit.at, e.edit.fresh
	if row == s.i {
		e.edit = editing{}
	} else {
		rows := gridOf(&e.work, s.what).rows()
		e, fresh = e.endEdit(), false
		if row > s.i && gridOf(&e.work, s.what).rows() < rows {
			row-- // the row left was dropped: those below moved up
		}
	}
	e.focus = slices.Index(e.stops(), stop{kind: stopRow, what: s.what, i: row})
	e.col = col
	e = m.openField(e)
	e.edit.fresh = fresh
	return e
}

// removed is a row taken out of a table, kept so that it can be put back:
// the table, where the row was, and the row.
type removed struct {
	what what
	i    int
	row  any
	name string // the row's first cell
}

// removedNameWidth is how much of a removed row's name the footer shows.
const removedNameWidth = 30

// note is what the footer says once the row is removed.
func (u removed) note() string {
	name := ""
	if u.name != "" {
		name = ` "` + truncate(clean(u.name), removedNameWidth) + `"`
	}
	return "Row" + name + " removed · " + keyFor(actUndoRow) + " undo"
}

// deleteRow deletes the focused row of a table, keeping it for undoRow in
// place of the one deleted before.
func (e editor) deleteRow() editor {
	s := e.at()
	if s.kind != stopRow {
		return e
	}
	g := gridOf(&e.work, s.what)
	e.undo = &removed{what: s.what, i: s.i, row: g.row(s.i), name: g.cell(s.i, 0)}
	return e.change(func(r *core.Request) { gridOf(r, s.what).remove(s.i) }).fix()
}

// undoRow puts the row last deleted back where it was, or at the end of a
// table that has fewer rows now, and moves to it. There is one level: the
// row is then forgotten.
func (e editor) undoRow() editor {
	u := e.undo
	if u == nil {
		return e
	}
	e.undo = nil
	at := min(u.i, gridOf(&e.work, u.what).rows())
	e = e.change(func(r *core.Request) { gridOf(r, u.what).put(at, u.row) })
	e.focus = slices.IndexFunc(e.stops(), func(s stop) bool { return s.kind == stopRow && s.what == u.what && s.i == at })
	e.col = 0
	return e
}

// addRow adds a row to the focused table and starts editing it.
func (m Model) addRow() (Model, tea.Cmd) {
	before, _ := m.ed()
	m, cmd := m.withEditor(editor.addRow)
	if e, ok := m.ed(); ok && !sameRequest(e.work, before.work) {
		e = m.openField(e)
		e.edit.fresh = true
		m.setEd(e)
	}
	return m, cmd
}

// removeRow deletes the focused row of a table and says in the footer that
// it can be put back.
func (m Model) removeRow() (Model, tea.Cmd) {
	before, _ := m.ed()
	m, cmd := m.withEditor(editor.deleteRow)
	if e, _ := m.ed(); e.undo != nil && e.undo != before.undo {
		m.passing = e.undo.note()
	}
	return m, cmd
}

// nothingToUndo is what the footer says when u has no row to put back.
const nothingToUndo = "Nothing to undo."

// undoRow puts back the row last deleted, or says that there is none:
// none was deleted, it is back already, or the tab was left since.
func (m Model) undoRow() (Model, tea.Cmd) {
	if e, _ := m.ed(); editable(m) && e.undo == nil {
		m.passing = nothingToUndo
		return m, nil
	}
	return m.withEditor(editor.undoRow)
}

// toggleRow enables or disables the focused row of a table that has
// marks.
func (e editor) toggleRow() editor {
	s := e.at()
	return e.change(func(r *core.Request) {
		if mk, ok := gridOf(r, s.what).(marks); ok {
			mk.toggle(s.i)
		}
	})
}

// moveCell moves to the next cell that applies going right (n = 1) or left
// (n = -1) in a table, staying inside the row, and with n = 0 stays, or
// goes left when the cell the focus is on does not apply.
func (e editor) moveCell(n int) editor {
	g, row := gridOf(&e.work, e.at().what), e.at().i
	for to := max(min(e.col+n, g.cols()-1), 0); to >= 0 && to < g.cols(); to += n {
		if cellKindOf(g, row, to) != cellNone {
			e.col = to
			break
		}
		if n == 0 {
			n = -1 // the cell does not apply here: the nearest before it does
		}
	}
	return e
}

// tableRow draws row s.i of a table, w cells wide, with the focus on cell
// col when focused.
func (m Model) tableRow(e editor, i int, s stop, w int) string {
	g := gridOf(&e.work, s.what)
	mark := "   "
	if mk, ok := g.(marks); ok {
		mark = check(mk.on(s.i))
	}
	line := " " + mark + " "
	if m.problemOf(g, s.i) != "" {
		line = m.st.err.Render("!") + mark + " "
	}
	for c, cw := range cellWidths(g, w) {
		focused := e.focus == i && e.col == c
		text := m.cellText(g, s.i, c, cw-2, focused)
		if focused && e.edit.on {
			text = e.edit.line.View()
		}
		line += gutter(focused) + text + " "
	}
	return line
}

// unnamedText stands in the name cell of a row that has text and no name.
// Such a row is the user's and is kept, but nothing is sent for it.
const unnamedText = "no name, not sent"

// cellText draws cell c of row i of g, w cells wide. The name of a row
// that has other text and no name is unnamedText, dimmed: it is only
// drawn, never the cell's text.
func (m Model) cellText(g grid, i, c, w int, focused bool) string {
	_, named := g.(marks)
	if _, ok := g.(mixed); !ok && named && c == 0 && g.cell(i, 0) == "" && !rowEmpty(g, i) {
		if focused {
			return m.st.element(fit(unnamedText, w), true)
		}
		return m.st.dim.Render(fit(unnamedText, w))
	}
	return m.st.element(fit(m.vars(clean(g.cell(i, c))), w), focused)
}

// emptyLine draws an empty table.
func (m Model) emptyLine(focused bool) string {
	return gutter(focused) + m.st.dim.Render("No rows. Press a to add one.")
}
