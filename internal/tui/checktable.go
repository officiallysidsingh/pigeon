package tui

import (
	"slices"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// cellKind is what the keys do on a cell of a table.
type cellKind int

// The kinds of cell.
const (
	cellTyped  cellKind = iota // a text, edited in a field
	cellPicked                 // one of a list
	cellMark                   // a yes or no
	cellNone                   // does not apply in its row: blank, and passed over
)

// mixed is a table whose cells are not all texts, and whose rows do not
// start empty: the checks or the captures.
type mixed interface {
	grid
	kind(i, c int) cellKind
	// first is the cell a new row is typed in.
	first() int
	// untouched reports whether row i is as insert made it.
	untouched(i int) bool
	// problem is why row i would fail whatever the response, or "".
	problem(i int) string
	// widths are those of the cells, as cellWidths gives them.
	widths(avail int) []int
}

// cellKindOf is the kind of cell c of row i of g.
func cellKindOf(g grid, i, c int) cellKind {
	if m, ok := g.(mixed); ok {
		return m.kind(i, c)
	}
	return cellTyped
}

// firstCell is the cell of g a new row is typed in.
func firstCell(g grid) int {
	if m, ok := g.(mixed); ok {
		return m.first()
	}
	return 0
}

// untouched reports whether row i of g holds nothing the user typed or
// picked.
func untouched(g grid, i int) bool {
	if m, ok := g.(mixed); ok {
		return m.untouched(i)
	}
	return rowEmpty(g, i)
}

// placeKind is the kind of the cell of the place of s.
func placeKind(s core.Subject) cellKind {
	if s.Place() == core.PlaceNone {
		return cellNone
	}
	return cellTyped
}

// The cells of a check and of a capture.
const (
	checkSubject = iota
	checkWhere
	checkCondition
	checkValue
)

const (
	captureName = iota
	captureFrom
	captureWhere
	captureSecret
)

// checkGrid is the table of the checks of a request of one kind.
type checkGrid struct {
	p   *[]core.Check
	req core.Kind
}

// newCheck is a check as a adds it.
func newCheck() core.Check {
	return core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals, Enabled: true}
}

func (g checkGrid) rows() int { return len(*g.p) }

func (g checkGrid) cols() int { return 4 }

func (g checkGrid) cell(i, c int) string {
	r := (*g.p)[i]
	return [...]string{core.Look{Subject: r.Subject, Which: r.Which}.String(), r.Where, r.Condition.Words(), r.Value}[c]
}

// setCell sets a cell that is typed; the others are picked.
func (g checkGrid) setCell(i, c int, v string) {
	r := &(*g.p)[i]
	*map[int]*string{checkWhere: &r.Where, checkValue: &r.Value}[c] = v
}

func (g checkGrid) on(i int) bool { return (*g.p)[i].Enabled }

func (g checkGrid) toggle(i int) { (*g.p)[i].Enabled = !(*g.p)[i].Enabled }

func (g checkGrid) insert(at int) { *g.p = slices.Insert(*g.p, at, newCheck()) }

func (g checkGrid) remove(i int) { *g.p = slices.Delete(*g.p, i, i+1) }

func (g checkGrid) row(i int) any { return (*g.p)[i] }

func (g checkGrid) put(at int, row any) { *g.p = slices.Insert(*g.p, at, row.(core.Check)) }

func (g checkGrid) kind(i, c int) cellKind {
	r := (*g.p)[i]
	switch {
	case c == checkWhere:
		return placeKind(r.Subject)
	case c != checkValue:
		return cellPicked
	case r.Condition.TakesValue():
		return cellTyped
	}
	return cellNone
}

func (g checkGrid) first() int { return checkValue }

func (g checkGrid) untouched(i int) bool { return (*g.p)[i] == newCheck() }

// problem judges a check that is on. What a variable holds is not known
// before the send, so a place or a value with one is taken to be right.
func (g checkGrid) problem(i int) string {
	c := (*g.p)[i]
	if !c.Enabled {
		return ""
	}
	c.Where = placeToJudge(c.Subject, c.Where)
	if len(core.References(c.Value)) > 0 {
		c.Condition = core.CondExists
	}
	return c.Problem(g.req)
}

// placeToJudge is where, or a place that is right when it has a variable.
func placeToJudge(s core.Subject, where string) string {
	if len(core.References(where)) > 0 {
		return map[core.Place]string{core.PlaceName: "X", core.PlacePath: "$"}[s.Place()]
	}
	return where
}

// widths gives the subject and the condition what they need, and shares
// the rest.
func (g checkGrid) widths(avail int) []int {
	subject, condition := widest(g, wChecks, checkSubject), widest(g, wChecks, checkCondition)
	rest := avail - subject - condition
	return []int{subject, rest / 2, condition, rest - rest/2}
}

// captureGrid is the table of the captures of a request of one kind.
type captureGrid struct {
	p   *[]core.Capture
	req core.Kind
}

// newCapture is a capture as a adds it: of the body, or the first message.
func (g captureGrid) newCapture() core.Capture {
	return core.Capture{From: core.Sources(g.req)[0].Subject, Enabled: true}
}

func (g captureGrid) rows() int { return len(*g.p) }

func (g captureGrid) cols() int { return 4 }

func (g captureGrid) cell(i, c int) string {
	r := (*g.p)[i]
	return [...]string{r.Name, core.Look{Subject: r.From, Which: r.Which}.String(), r.Where, check(r.Secret)}[c]
}

// setCell sets a cell that is typed; the others are picked or switched.
func (g captureGrid) setCell(i, c int, v string) {
	r := &(*g.p)[i]
	*map[int]*string{captureName: &r.Name, captureWhere: &r.Where}[c] = v
}

func (g captureGrid) on(i int) bool { return (*g.p)[i].Enabled }

func (g captureGrid) toggle(i int) { (*g.p)[i].Enabled = !(*g.p)[i].Enabled }

func (g captureGrid) insert(at int) { *g.p = slices.Insert(*g.p, at, g.newCapture()) }

func (g captureGrid) remove(i int) { *g.p = slices.Delete(*g.p, i, i+1) }

func (g captureGrid) row(i int) any { return (*g.p)[i] }

func (g captureGrid) put(at int, row any) { *g.p = slices.Insert(*g.p, at, row.(core.Capture)) }

func (g captureGrid) kind(i, c int) cellKind {
	return [...]cellKind{cellTyped, cellPicked, placeKind((*g.p)[i].From), cellMark}[c]
}

func (g captureGrid) first() int { return captureName }

func (g captureGrid) untouched(i int) bool { return (*g.p)[i] == g.newCapture() }

// problem judges a capture that is on, as that of a check does.
func (g captureGrid) problem(i int) string {
	c := (*g.p)[i]
	if !c.Enabled {
		return ""
	}
	c.Where = placeToJudge(c.From, c.Where)
	return c.Problem(g.req)
}

// widths gives the name what it needs, with a cell for the cursor and up to
// a third, the source and the mark what they need, and the place the rest.
func (g captureGrid) widths(avail int) []int {
	name := min(widest(g, wCaptures, captureName)+1, avail/3)
	from, secret := widest(g, wCaptures, captureFrom), widest(g, wCaptures, captureSecret)
	return []int{name, from, avail - name - from - secret, secret}
}

// widest is how wide column c of g, the table w, is to show its heading and
// every cell, with the gutter and the space after it.
func widest(g grid, w what, c int) int {
	n := displayWidth(columns[w][c])
	for i := range g.rows() {
		n = max(n, displayWidth(clean(g.cell(i, c))))
	}
	return n + 2
}

// testStops are the checks, then the captures.
func testStops(r core.Request) []stop {
	return append(tableOf(wChecks)(r), tableOf(wCaptures)(r)...)
}

// enabledTests counts the checks and captures that are on.
func enabledTests(r core.Request) int {
	return enabledRows(&r, wChecks) + enabledRows(&r, wCaptures)
}

// apart reports whether a blank line sets the table of s, whose first row
// it is, off from the table above: the captures in a roomy pane.
func (e editor) apart(s stop) bool { return e.roomy && s.what == wCaptures && s.i == 0 }

// switchSecret marks the focused capture secret, or not.
func (e editor) switchSecret() editor {
	i := e.at().i
	return e.change(func(r *core.Request) { r.Capture[i].Secret = !r.Capture[i].Secret })
}

// problemOf is why row i of g would fail whatever the response, or "". A
// history entry is not judged: it is what was sent, with its secrets hidden.
func (m Model) problemOf(g grid, i int) string {
	if x, ok := g.(mixed); ok && !m.viewingHistory() {
		return x.problem(i)
	}
	return ""
}

// rowProblem is what the footer says of the focused row when it cannot
// work, while the keys go to the request pane and nothing is being typed.
func (m Model) rowProblem() string {
	if m.dlg != nil || m.help || m.typing() || m.keyPane() != PaneRequest || !onTableRow(m) || canCancel(m) {
		return ""
	}
	e, _ := m.ed()
	p := m.problemOf(e.table(), e.at().i)
	switch {
	case p == "":
		return ""
	case e.at().what == wChecks:
		return "This check will fail: " + clean(p)
	}
	return "This capture will fail: " + clean(p)
}
