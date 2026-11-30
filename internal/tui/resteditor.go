package tui

import (
	"strconv"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The request pane's geometry, in cells from the left inside its border:
// every element has a one-cell gutter before it, which shows > when the
// element has the focus.
const (
	methodX     = 1  // the method, after its gutter
	methodW     = 7  // as wide as OPTIONS
	urlX        = 10 // the URL, after the method, a space and its gutter
	sendButton  = "[ Send ]"
	headSpare   = urlX + 1 + len(sendButton) + 1 // what the first line takes besides the URL
	labelW      = 16                             // as wide as Follow redirects
	valueX      = labelW + 2                     // a labelled row's value
	paneContent = 2                              // the first content line, after the first line and the tabs
)

// gutter is the cell before an element: > when it has the focus.
func gutter(focused bool) string {
	if focused {
		return ">"
	}
	return " "
}

// element draws s, the content of an element, on the selection's ground
// when it has the focus.
func (st styles) element(s string, focused bool) string {
	if focused {
		return st.paint(st.selection, s)
	}
	return s
}

// lineOf is the content line the stop i starts on; the stops of the first
// line are on line 0.
func (e editor) lineOf(i int) int {
	stops, n := e.stops(), 0
	for j := headStops; j < i; j++ {
		n += e.height(stops[j])
	}
	return n
}

// height is how many content lines a stop takes.
func (e editor) height(s stop) int {
	switch {
	case s.what == wAuthType && inherits(e.work):
		return 2
	case s.kind != stopText:
		return 1
	case e.edit.on:
		return e.edit.area.ta.Height()
	}
	return max(strings.Count(e.work.REST.Body.Content, "\n")+1, 1)
}

// contentLines is how many content lines the active tab has.
func (e editor) contentLines() int { return e.lineOf(len(e.stops())) }

// place is where the stop s, in cell col of a table, is drawn: its x, its
// row inside the pane, and its width, w being the pane's inside width.
func (m Model) place(e editor, s stop, col int) (x, y, width int) {
	w := m.layout.Request.W - 2
	switch s.what {
	case wMethod:
		return methodX, 0, methodW
	case wURL:
		return urlX, 0, w - headSpare
	}
	y = paneContent + e.lineOf(m.stopIndex(e, s)) - e.offset
	switch s.kind {
	case stopText:
		return 1, y, w - 1
	case stopRow:
		cols := gridOf(&e.work, s.what).cols()
		return cellX(cols, col, w), y, cellWidths(cols, w)[col] - 2
	}
	return valueX, y, w - valueX
}

// stopIndex is the index of s among the editor's stops.
func (m Model) stopIndex(e editor, s stop) int {
	for i, t := range e.stops() {
		if t == s {
			return i
		}
	}
	return 0
}

// areaHeight is how many lines the text area gets: from where the body's
// text starts to the bottom of the pane.
func (m Model) areaHeight(e editor) int {
	_, y, _ := m.place(e, e.at(), 0)
	return m.layout.Request.H - 2 - y
}

// contentHeight is how many content lines the request pane shows.
func (m Model) contentHeight() int { return m.layout.Request.H - 2 - paneContent }

// syncEditor keeps the focused stop in view and fits the widget being
// edited to where it is drawn.
func (m *Model) syncEditor() {
	e, ok := m.ed()
	if !ok {
		return
	}
	e.offset = scroll(e.offset, e.lineOf(e.focus), e.contentLines(), m.contentHeight())
	switch {
	case e.edit.multi:
		_, _, w := m.place(e, e.edit.at, 0)
		e.edit.area = e.edit.area.resize(w, m.areaHeight(e))
	case e.edit.on:
		_, _, w := m.place(e, e.edit.at, e.edit.col)
		e.edit.line = e.edit.line.resize(w)
	}
	m.setEd(e)
}

// restBody is the request pane's content for e, w cells wide and h high.
func (m Model) restBody(e editor, w, h int) []string {
	if m.focus != PaneRequest {
		e.focus = -1 // nothing is marked in a pane without focus
	}
	out := []string{m.headLine(e, w), m.tabBar(e)}
	stops := e.stops()
	var content []string
	for i := headStops; i < len(stops); i++ {
		content = append(content, m.stopLines(e, i, w)...)
	}
	end := min(e.offset+h-paneContent, len(content))
	return append(out, content[min(e.offset, end):end]...)
}

// headLine is the first line: the method, the URL and the send button.
func (m Model) headLine(e editor, w int) string {
	method := e.work.REST.Method
	mcell := m.cell(e, 0, fit(m.st.method(method).Render(clean(method)), methodW))
	ucell := m.cell(e, 1, fit(m.st.vars(clean(e.work.REST.URL)), w-headSpare))
	return gutter(e.focus == 0) + mcell + " " + gutter(e.focus == 1) + ucell + " " + m.st.key.Render(sendButton) + " "
}

// cell is the element of stop i showing s, or the field when it is being
// edited.
func (m Model) cell(e editor, i int, s string) string {
	focused := e.focus == i
	if focused && e.edit.on {
		return e.edit.line.View()
	}
	return m.st.element(s, focused)
}

// tabBar is the second line: the tabs, the active one marked.
func (m Model) tabBar(e editor) string {
	cells := make([]string, tabCount)
	for t := range tabCount {
		label := tabLabel(e.work, t)
		if t == e.tab {
			open, shut := " ", " "
			if m.st.plain {
				open, shut = "[", "]"
			}
			cells[t] = m.st.tabOn.Render(open + label + shut)
		} else {
			cells[t] = m.st.tabOff.Render(" " + label + " ")
		}
	}
	return strings.Join(cells, " ")
}

// tabLabel is t's label: its name, with the number of enabled rows for
// the tables when there are any.
func tabLabel(r core.Request, t tab) string {
	n := 0
	switch t {
	case tabParams:
		n = enabledPairs(r.REST.Params)
	case tabHeaders:
		n = enabledPairs(r.REST.Headers)
	}
	if n == 0 {
		return tabNames[t]
	}
	return tabNames[t] + " (" + strconv.Itoa(n) + ")"
}

// enabledPairs counts the enabled pairs.
func enabledPairs(ps []core.Pair) int {
	n := 0
	for _, p := range ps {
		if p.Enabled {
			n++
		}
	}
	return n
}

// stopLines draws the stop i of the active tab.
func (m Model) stopLines(e editor, i, w int) []string {
	s := e.stops()[i]
	var v string
	switch s.kind {
	case stopRow:
		return []string{m.tableRow(e, i, s, w)}
	case stopEmpty:
		return []string{m.emptyLine(e.focus == i)}
	case stopText:
		return m.textLines(e, i, w)
	case stopField:
		v = m.cell(e, i, fit(m.st.vars(clean(e.value(s, 0))), w-valueX))
	case stopChoice:
		v = m.cell(e, i, strings.ReplaceAll(clean(choices[s.what].get(e.work)), "_", " "))
	case stopToggle:
		v = m.cell(e, i, check(*toggles[s.what](&e.work)))
	}
	out := []string{gutter(e.focus == i) + pad(labels[s.what], labelW) + " " + v}
	if s.what == wAuthType && inherits(e.work) {
		out = append(out, m.sourceLine(e.source))
	}
	return out
}

// check draws a yes or no setting.
func check(on bool) string {
	if on {
		return "[x]"
	}
	return "[ ]"
}

// textLines draws the body's text: the text area while it is being
// edited.
func (m Model) textLines(e editor, i, w int) []string {
	if !e.edit.multi {
		return m.bodyLines(e, e.focus == i, w)
	}
	rows := e.edit.area.View()
	for j, r := range rows {
		rows[j] = gutter(j == 0) + r
	}
	return rows
}
