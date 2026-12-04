package tui

import (
	"slices"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// varTable is a table of variables, each a name, a value and whether it is
// secret: an environment's, or a collection's. One row has the focus, on
// its name or its value; the focused row's secret value can be revealed
// until the focus leaves the row.
type varTable struct {
	vars   []core.Variable
	row    int  // the focused row
	col    int  // the focused cell: 0 the name, 1 the value
	reveal bool // the focused row's value is shown, secret or not
}

// newVarTable is a table of a copy of vars.
func newVarTable(vars []core.Variable) varTable { return varTable{vars: cloneList(vars)} }

// change applies f to a copy of the rows, so that earlier models keep
// theirs.
func (t varTable) change(f func(vars []core.Variable) []core.Variable) varTable {
	t.vars = f(slices.Clone(t.vars))
	return t
}

// setRow moves the focus to row i, hiding a revealed value when that is
// another row.
func (t varTable) setRow(i int) varTable {
	if i != t.row {
		t.row, t.reveal = i, false
	}
	return t
}

// side moves the focus n cells across the row.
func (t varTable) side(n int) varTable {
	t.col = max(min(t.col+n, 1), 0)
	return t
}

// add adds a row below the focused one, or the first row, and focuses its
// name.
func (t varTable) add() varTable {
	at := 0
	if len(t.vars) > 0 {
		at = t.row + 1
	}
	t = t.change(func(v []core.Variable) []core.Variable { return slices.Insert(v, at, core.Variable{}) })
	t.row, t.col, t.reveal = at, 0, false
	return t
}

// remove deletes the focused row.
func (t varTable) remove() varTable {
	if len(t.vars) == 0 {
		return t
	}
	t = t.change(func(v []core.Variable) []core.Variable { return slices.Delete(v, t.row, t.row+1) })
	t.row, t.reveal = max(min(t.row, len(t.vars)-1), 0), false
	return t
}

// rowEmpty reports whether the focused row has neither a name nor a value.
func (t varTable) rowEmpty() bool { return t.vars[t.row].Name == "" && t.vars[t.row].Value == "" }

// settle is the table once the editing of the focused row has ended: a row
// that was just added, as fresh says, and is still empty is removed.
func (t varTable) settle(fresh bool) varTable {
	if fresh && t.rowEmpty() {
		return t.remove()
	}
	return t
}

// stepped is what comes of tab or shift+tab in a cell being edited.
type stepped int

// What comes of it: nothing, the editing ends, or another cell is edited,
// of a row that was there or of one just added.
const (
	stepStay stepped = iota
	stepDone
	stepEdit
	stepFresh
)

// step moves the focus as tab (n = 1) or shift+tab (n = -1) does from a
// cell being edited whose text is kept, of a row just added when fresh is
// set: to the next cell, or the one before. From the first cell there is
// nowhere to go back to. From the last cell of the last row a row is added
// and its name focused, unless the row left is empty, where the editing
// ends. A row just added that is left empty is removed.
func (t varTable) step(n int, fresh bool) (varTable, stepped) {
	switch {
	case t.col+n == 0 || t.col+n == 1:
		t.col += n
		if fresh {
			return t, stepFresh
		}
		return t, stepEdit
	case n < 0 && t.row == 0:
		return t, stepStay
	case n > 0 && t.row == len(t.vars)-1:
		return t.stepPast(fresh)
	}
	return t.stepRow(n, fresh), stepEdit
}

// stepPast is step from the last cell of the last row.
func (t varTable) stepPast(fresh bool) (varTable, stepped) {
	if t.rowEmpty() {
		return t.settle(fresh), stepDone
	}
	return t.add(), stepFresh
}

// stepRow is step to the row n away: to its name going on, and to its
// value going back.
func (t varTable) stepRow(n int, fresh bool) varTable {
	to, rows := t.row+n, len(t.vars)
	t = t.settle(fresh)
	if n > 0 && len(t.vars) < rows {
		to-- // the row left was removed: those below moved up
	}
	t = t.setRow(to)
	t.col = (1 - n) / 2
	return t
}

// toggleSecret marks the focused row secret, or not; either way its value
// is hidden again, so that a value made secret is never left shown.
func (t varTable) toggleSecret() varTable {
	if len(t.vars) == 0 {
		return t
	}
	t.reveal = false
	return t.change(func(v []core.Variable) []core.Variable { v[t.row].Secret = !v[t.row].Secret; return v })
}

// toggleReveal shows or hides the focused row's value, when the value has
// the focus and is secret.
func (t varTable) toggleReveal() varTable {
	if len(t.vars) > 0 && t.col == 1 && t.vars[t.row].Secret {
		t.reveal = !t.reveal
	}
	return t
}

// cell is the text of the focused cell.
func (t varTable) cell() string {
	v := t.vars[t.row]
	if t.col == 0 {
		return v.Name
	}
	return v.Value
}

// set makes s the text of the focused cell.
func (t varTable) set(s string) varTable {
	return t.change(func(v []core.Variable) []core.Variable {
		if t.col == 0 {
			v[t.row].Name = s
		} else {
			v[t.row].Value = s
		}
		return v
	})
}

// editsHidden reports whether the focused cell is edited with bullets: a
// secret value that is not revealed.
func (t varTable) editsHidden() bool {
	return typedHidden(t.col == 1 && t.vars[t.row].Secret, t.reveal)
}

// tableTail is what each row of the table ends with after its value: the
// secret mark; and the heading over it.
const (
	tableTail     = "  [x] "
	tableTailHead = " Secret"
)

// varCells are the widths of a table's name and value w cells wide: after
// a space, a gutter before each cell, a space between them, and the
// secret mark.
func varCells(w int) (name, value int) {
	avail := max(w-4-len(tableTailHead), 2)
	return avail / 3, avail - avail/3
}

// varCellX is where the text of cell col starts in a table w cells wide.
func varCellX(col, w int) int {
	name, _ := varCells(w)
	return [...]int{2, 4 + name}[col]
}

// tableStart is the first row shown of a table h rows high: the focused
// row stays in view while the table has the focus.
func (t varTable) tableStart(h int, focused bool) int {
	if !focused {
		return 0
	}
	return scroll(0, t.row, len(t.vars), h)
}

// lines draws the table w cells wide in h lines: a heading, then the rows
// in view, the focused cell marked while focused, and the cell being
// edited as its field. Secret values are masked unless revealed.
func (t varTable) lines(st styles, w, h int, focused bool, edit lineEdit, show func(string) string) []string {
	name, value := varCells(w)
	out := []string{st.dim.Render("  " + pad("Name", name) + "  " + pad("Value", value) + tableTailHead)}
	if len(t.vars) == 0 {
		return append(out, " "+gutter(focused)+st.dim.Render("No variables. Press a to add one."))
	}
	start := t.tableStart(h-1, focused)
	for i := start; i < min(start+h-1, len(t.vars)); i++ {
		v := t.vars[i]
		cells := [2]string{fit(show(clean(v.Name)), name),
			fit(masked(st, v.Value, !v.Secret || (t.reveal && i == t.row), func(s string) string { return show(clean(s)) }), value)}
		line := " "
		for c, text := range cells {
			on := focused && i == t.row && c == t.col
			if on && edit.on {
				text = edit.f.View()
			} else {
				text = st.element(text, on)
			}
			line += gutter(on) + text + " "
		}
		out = append(out, strings.TrimSuffix(line, " ")+"  "+check(v.Secret)+" ")
	}
	return out
}

// checkVariables finds the first problem with vars that stops them being
// saved: a variable with no name, one that cannot be referred to, or two of
// the same name. It returns the row and the problem, or -1.
func checkVariables(vars []core.Variable) (int, string) {
	seen := map[string]bool{}
	for i, v := range vars {
		switch {
		case v.Name == "":
			return i, "every variable needs a name"
		case !core.ValidVariableName(v.Name):
			return i, `"` + clean(v.Name) + `" cannot be referred to: start with a letter or _, then letters, digits, _, . or -`
		case seen[v.Name]:
			return i, `two variables are called "` + clean(v.Name) + `"`
		}
		seen[v.Name] = true
	}
	return -1, ""
}
