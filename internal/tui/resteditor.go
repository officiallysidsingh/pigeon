package tui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The request pane's geometry, in cells from the left inside its border:
// every element has a one-cell gutter before it, which shows > when the
// element has the focus. All of it is drawn after a margin.
const (
	margin  = 1          // the blank cells before everything in the pane
	methodX = 1          // the method, after its gutter
	methodW = 7          // as wide as OPTIONS
	arrowW  = 2          // the arrow after a method that can be changed, and the cell between them
	targetX = 2          // a gRPC target, after its gutter and a space
	urlX    = 13         // the URL, after the method, its arrow, a space, its gutter and a space
	labelW  = 16         // as wide as Follow redirects
	valueX  = labelW + 2 // a labelled row's value
)

// headY, tabsY and paneContent are the rows of the first line, of the tabs
// and of the first content line inside the pane. A roomy pane has a blank
// line before each of them.
func (m Model) headY() int { return m.spaced(0) }

func (m Model) tabsY() int { return m.spaced(1) }

func (m Model) paneContent() int { return m.spaced(2) }

// spaced is the row of the part of the pane that n parts come before.
func (m Model) spaced(n int) int {
	if m.layout.Roomy {
		return 2*n + 1
	}
	return n
}

// sendLabel names the key that sends, at the end of the first line, and
// headSpare is what the first line takes besides the URL.
var (
	sendLabel = keyFor(actSend) + " send"
	headSpare = urlX + 1 + len(sendLabel) + 1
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
	for j := rowStops; j < i; j++ {
		n += e.height(stops[j])
	}
	return n
}

// height is how many content lines a stop takes.
func (e editor) height(s stop) int {
	switch {
	case e.apart(s):
		return 3
	case s.what == wAuthType && inherits(e.work), headed(s):
		return 2
	case s.kind != stopText:
		return 1
	case e.edit.on:
		return e.edit.area.ta.Height()
	}
	return max(strings.Count(e.value(s, 0), "\n")+1, 1)
}

// contentLines is how many content lines the active tab has.
func (e editor) contentLines() int { return e.lineOf(len(e.stops())) }

// place is where the stop s, in cell col of a table, is drawn: its x, its
// row inside the pane, and its width.
func (m Model) place(e editor, s stop, col int) (x, y, width int) {
	e.roomy = m.layout.Roomy
	x, y, width = m.placeIn(e, s, col, m.layout.Request.W-2-margin)
	return x + margin, y, width
}

// placeIn is place inside the margin, where the pane is w cells wide.
func (m Model) placeIn(e editor, s stop, col, w int) (x, y, width int) {
	switch s.what {
	case wMethod:
		// a cell more than the method: OPTIONS and the cursor after it fit
		return methodX, m.headY(), methodW + 1
	case wURL:
		return urlX, m.headY(), w - headSpare
	case wTarget:
		tw, _ := grpcHead(e.work, w)
		return targetX, m.headY(), tw
	}
	y = m.paneContent() + e.lineOf(m.stopIndex(e, s)) - e.offset
	if headed(s) {
		y++
	}
	if e.apart(s) {
		y++
	}
	switch s.kind {
	case stopText:
		return 1, y, w - 1
	case stopRow:
		g := gridOf(&e.work, s.what)
		return cellX(g, col, w), y, cellWidths(g, w)[col] - 2
	}
	return valueX, y, w - valueX
}

// stopIndex is the index of s among the editor's stops.
func (m Model) stopIndex(e editor, s stop) int { return slices.Index(e.stops(), s) }

// areaHeight is how many lines the text area gets: from where the body's
// text starts to the bottom of the pane.
func (m Model) areaHeight(e editor) int {
	_, y, _ := m.place(e, e.at(), 0)
	return m.layout.Request.H - 2 - y
}

// contentHeight is how many content lines the request pane shows.
func (m Model) contentHeight() int { return m.layout.Request.H - 2 - m.paneContent() }

// syncEditor keeps the focused stop in view and fits the widget being
// edited to where it is drawn.
func (m *Model) syncEditor() {
	e, ok := m.ed()
	if !ok {
		return
	}
	e.roomy = m.layout.Roomy
	line, all := e.lineOf(e.focus), e.contentLines()
	e.offset = scroll(e.offset, line, all, m.contentHeight())
	if s := e.at(); s.kind != stopText {
		e.offset = scroll(e.offset, line+e.height(s)-1, all, m.contentHeight()) // a row is below its heading
	}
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

// editorBody is the request pane's content for e, w cells wide and h
// high: the first line, the tabs and the active tab's content, after the
// margin, with a blank line before each when the pane is roomy.
func (m Model) editorBody(e editor, w, h int) []string {
	if m.focus != PaneRequest {
		e.focus = -1 // nothing is marked in a pane without focus
	}
	w -= margin
	stops := e.stops()
	var content []string
	for i := rowStops; i < len(stops); i++ {
		content = append(content, m.stopLines(e, i, w)...)
	}
	end := min(e.offset+h-m.paneContent(), len(content))
	out := make([]string, m.paneContent(), h)
	out[m.headY()], out[m.tabsY()] = m.headLine(e, w), m.tabBar(e, w)
	out = append(out, content[min(e.offset, end):end]...)
	for i, l := range out {
		if l != "" {
			out[i] = strings.Repeat(" ", margin) + l
		}
	}
	return out
}

// headLine is the first line: the method and the URL, or the target and
// the gRPC method, then, dimmed, the key that sends, or blanks as wide
// while it would not send: in a history entry, while a send runs or a
// stream finishes, and on a stream that takes no more messages.
func (m Model) headLine(e editor, w int) string {
	cells := m.restHead(e, w)
	if e.grpc() {
		first, second := m.grpcHeadCells(e, w)
		cells = " " + first + " " + gutter(e.focus == 1) + second // a space sets the target off from its gutter
	}
	label := strings.Repeat(" ", len(sendLabel))
	if canWrite(m) || canSend(m) {
		label = m.st.dim.Render(sendLabel)
	}
	return gutter(e.focus == 0) + cells + " " + label + " "
}

// methodArrow follows a method that can be changed: enter lists the others.
const methodArrow = "▾"

// methodChanges reports whether the method of the request shown can be
// changed: not in a history entry.
func (m Model) methodChanges() bool {
	e, ok := m.ed()
	return ok && !e.grpc() && editable(m)
}

// restHead is the method, with its arrow where it can be changed, and the
// URL of the first line of a REST request, w cells wide.
func (m Model) restHead(e editor, w int) string {
	if e.grpc() {
		return ""
	}
	method := e.work.REST.Method
	url := m.cell(e, 1, fit(m.headText(e, wURL, w-headSpare), w-headSpare))
	label := m.st.method(method).Render(truncate(clean(method), methodW))
	if m.methodChanges() {
		label += " " + m.st.dim.Render(methodArrow)
	}
	// the field a method is typed in is as wide as the method alone
	// a space sets the URL off from its gutter
	return fit(m.cell(e, 0, fit(label, methodW+arrowW)), methodW+arrowW) + " " + gutter(e.focus == 1) + " " + url
}

// headText is the text of w, the URL or the target, as the first line
// shows it in width cells: with its variables coloured, or, when it is
// empty, its placeholder, dimmed.
func (m Model) headText(e editor, w what, width int) string {
	v := texts[w].get(e.work)
	if v == "" {
		return m.st.dim.Render(placeholderFor(w, width))
	}
	return m.vars(clean(v))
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

// tabBar is the line of the tabs, w cells wide, the active one marked.
// When they do not fit, the others lose their numbers.
func (m Model) tabBar(e editor, w int) string {
	tabs := e.tabs()
	labels := make([]string, len(tabs))
	for t, spec := range tabs {
		labels[t] = tabLabel(e.work, spec)
	}
	if !tabsFit(labels, w) {
		for t := range tabs {
			if tab(t) != e.tab {
				labels[t] = tabs[t].name
			}
		}
	}
	return m.tabLine(labels, int(e.tab), e.focus == tabsStop, w)
}

// tabLabel is the label of the tab spec: its name, with the number of
// enabled rows for the tables when there are any.
func tabLabel(r core.Request, spec tabSpec) string {
	n := 0
	if spec.count != nil {
		n = spec.count(r)
	}
	if n == 0 {
		return spec.name
	}
	return spec.name + " (" + strconv.Itoa(n) + ")"
}

// tabsFit reports whether tabLine draws labels whole in w cells: at its
// closest, after a gutter, each has a cell either side.
func tabsFit(labels []string, w int) bool {
	n := 1
	for _, l := range labels {
		n += displayWidth(l) + 2
	}
	return n <= w
}

// enabledRows counts the enabled rows of the table w, which has marks.
func enabledRows(r *core.Request, w what) int {
	g, n := gridOf(r, w), 0
	for i := range g.rows() {
		if g.(marks).on(i) {
			n++
		}
	}
	return n
}

// stopLines draws the stop i of the active tab, under its heading if it
// has one.
func (m Model) stopLines(e editor, i, w int) []string {
	s := e.stops()[i]
	out := m.stopBody(e, i, s, w)
	if headed(s) {
		out = append([]string{m.heading(e, s, w)}, out...)
	}
	if e.apart(s) {
		out = append([]string{""}, out...)
	}
	return out
}

// fieldText is the text of the field s, coloured, or its placeholder when
// it is empty.
func (m Model) fieldText(e editor, s stop) string {
	v := e.value(s, 0)
	if p, ok := placeholders[s.what]; ok && v == "" {
		return m.st.dim.Render(p)
	}
	show := func(v string) string { return m.vars(clean(v)) }
	if secretFields[s.what] && !m.viewingHistory() {
		return masked(m.st, v, e.shows(s), show)
	}
	return show(v)
}

// stopBody draws the stop s, the stop i of the active tab.
func (m Model) stopBody(e editor, i int, s stop, w int) []string {
	var v string
	switch s.kind {
	case stopRow:
		return []string{m.tableRow(e, i, s, w)}
	case stopEmpty:
		return []string{m.emptyLine(e.focus == i)}
	case stopText:
		return m.textLines(e, i, w)
	case stopField:
		v = m.cell(e, i, fit(m.fieldText(e, s), w-valueX))
	case stopChoice:
		v = m.cell(e, i, choiceText(choices[s.what].get(e.work), e.focus == i))
	case stopToggle:
		v = m.cell(e, i, check(*toggles[s.what](&e.work)))
	}
	out := []string{gutter(e.focus == i) + pad(labels[s.what], labelW) + " " + v}
	if s.what == wAuthType && inherits(e.work) {
		out = append(out, m.sourceLine(e.source))
	}
	return out
}

// choiceText is v, the value of a setting picked from a list, as its row
// shows it: between ‹ and › while it has the focus, which say that left and
// right change it.
func choiceText(v string, focused bool) string {
	v = strings.ReplaceAll(clean(v), "_", " ")
	if focused {
		return "‹ " + v + " ›"
	}
	return v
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
		return m.bodyLines(e, e.stops()[i], e.focus == i, w)
	}
	rows := e.edit.area.View()
	for j, r := range rows {
		rows[j] = gutter(j == 0) + r
	}
	return rows
}
