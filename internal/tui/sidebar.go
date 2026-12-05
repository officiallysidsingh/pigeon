package tui

import (
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// row is one visible line of the sidebar.
type row struct {
	ref      store.Ref
	parent   store.Ref // the container; empty for a collection
	name     string    // cleaned for drawing
	raw      string    // as stored
	typ      store.NodeType
	label    string // requests only, cleaned
	err      error
	depth    int
	expanded bool
	forced   bool // a container the filter holds open, whatever was collapsed
}

func (r row) container() bool { return r.typ != store.NodeRequest }

// flatten lists the rows to show: every node whose container is expanded,
// or, with a filter, every node whose name or a descendant's name contains
// it, ignoring case, and everything inside a container whose own name does.
// A filter shows matches inside collapsed containers.
func flatten(nodes []store.Node, collapsed map[store.Ref]bool, filter string) []row {
	var out []row
	walk(&out, nodes, "", 0, collapsed, strings.ToLower(filter))
	return out
}

func walk(out *[]row, nodes []store.Node, parent store.Ref, depth int, collapsed map[store.Ref]bool, filter string) {
	for _, n := range nodes {
		if filter != "" && !matches(n, filter) {
			continue
		}
		r := row{ref: n.Ref, parent: parent, name: clean(n.Name), raw: n.Name, typ: n.Type, label: clean(n.Label),
			err: n.Err, depth: depth, expanded: filter != "" || !collapsed[n.Ref]}
		r.forced = r.container() && filter != ""
		*out = append(*out, r)
		if r.container() && r.expanded {
			inside := filter
			if named(n.Name, filter) {
				inside = "" // the container itself matches: all of it is shown
			}
			walk(out, n.Children, n.Ref, depth+1, collapsed, inside)
		}
	}
}

// named reports whether name contains filter, which is in lower case.
func named(name, filter string) bool { return strings.Contains(strings.ToLower(name), filter) }

func matches(n store.Node, filter string) bool {
	return named(n.Name, filter) || slices.ContainsFunc(n.Children, func(c store.Node) bool { return matches(c, filter) })
}

// contains reports whether ref is anywhere in nodes.
func contains(nodes []store.Node, ref store.Ref) bool {
	return slices.ContainsFunc(nodes, func(n store.Node) bool { return n.Ref == ref || contains(n.Children, ref) })
}

// methodLabel fits a request's label into its four-cell column.
func methodLabel(label string) string {
	short := map[string]string{"DELETE": "DEL", "OPTIONS": "OPT", "PATCH": "PTCH"}
	if s, ok := short[label]; ok {
		label = s
	}
	return pad(ansi.Truncate(label, 4, ""), 4)
}

// text is how r reads in the sidebar, without the selection marker: a
// request's label in its method's colour, and the marker of a broken file
// in the error style.
func (r row) text(st styles, modified bool) string {
	indent := strings.Repeat("  ", r.depth)
	if !r.container() {
		label := st.method(r.label).Render(methodLabel(r.label))
		if r.err != nil {
			label = st.err.Render(methodLabel("!"))
		}
		mark := ""
		if modified {
			mark = st.modified.Render(modifiedMark) + " "
		}
		return indent + label + " " + mark + r.name
	}
	arrow, bang := "▾ ", ""
	if !r.expanded {
		arrow = "▸ "
	}
	if r.err != nil {
		bang = st.err.Render("!") + " "
	}
	return indent + arrow + bang + r.name
}

// scroll is the first row to show so that cursor stays among the h rows
// shown out of n.
func scroll(offset, cursor, n, h int) int {
	if h <= 0 {
		return 0
	}
	offset = min(offset, cursor)
	offset = max(offset, cursor-h+1)
	return max(min(offset, n-h), 0)
}

// cueScroll is scroll for a list that marks the rows hidden beyond its ends
// by a cue in place of the first and last row it shows (see cueRows): the
// cursor stays clear of both, so that the selection is never on a cue.
func cueScroll(offset, cursor, n, h int) int {
	if h < minCued || n <= h {
		return scroll(offset, cursor, n, h)
	}
	offset = max(min(offset, n-h), 0)
	if above := min(offset, 1); cursor < offset+above {
		offset = cursor - 1
	}
	if below := min(n-offset-h, 1); cursor > offset+h-1-below {
		offset = cursor - h + 2
	}
	return max(min(offset, n-h), 0)
}

// minCued is the fewest rows a list needs to show cues: one at each end and
// a row between.
const minCued = 3

// cueRows puts a cue, dimmed, in place of the first of rows when rows of
// the list are hidden above it (offset is the number of rows before it) and
// of the last when rows are hidden below, of the n rows in all, each w cells
// wide. A cue counts the rows it hides, itself and the row it stands for
// included.
func cueRows(st styles, rows []string, offset, n, w int) []string {
	if len(rows) < minCued {
		return rows
	}
	if offset > 0 {
		rows[0] = st.cue("↑", offset+1, w)
	}
	if end := offset + len(rows); end < n {
		rows[len(rows)-1] = st.cue("↓", n-end+1, w)
	}
	return rows
}

// cue is the row that says n more rows lie in the direction of arrow.
func (st styles) cue(arrow string, n, w int) string {
	return st.dim.Render(fit("  "+arrow+" "+strconv.Itoa(n)+" more", w))
}

// wrapWords breaks s into lines of at most width cells, at spaces where it
// can and inside words longer than a line.
func wrapWords(s string, width int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		var long []string
		long, w = splitLong(w, width)
		if len(long) > 0 && line != "" {
			out, line = append(out, line), ""
		}
		out = append(out, long...)
		switch {
		case line == "":
			line = w
		case displayWidth(line+" "+w) <= width:
			line += " " + w
		default:
			out, line = append(out, line), w
		}
	}
	return append(out, line)
}

// splitLong cuts whole lines of width cells off the front of w while it is
// too long, and returns them with what is left.
func splitLong(w string, width int) ([]string, string) {
	var out []string
	for width > 0 && displayWidth(w) > width {
		head := ansi.Truncate(w, width, "")
		if head == "" {
			break
		}
		out = append(out, head)
		w = w[len(head):]
	}
	return out, w
}

// selected is the selected row, if any.
func (m Model) selected() (row, bool) {
	if len(m.rows) == 0 {
		return row{}, false
	}
	return m.rows[m.cursor], true
}

// sync recomputes the rows after any change and keeps the selection on the
// same item, or on the row now where it was, and in view.
func (m *Model) sync() {
	m.rows = flatten(m.nodes, m.collapsed, m.filter)
	if i := slices.IndexFunc(m.rows, func(r row) bool { return r.ref == m.sel }); i >= 0 {
		m.cursor = i
	}
	m.cursor = max(min(m.cursor, len(m.rows)-1), 0)
	if r, ok := m.selected(); ok {
		m.sel = r.ref
	}
	m.offset = cueScroll(m.offset, m.cursor, len(m.rows), m.listHeight())
	m.syncEditor()
	m.syncResponse()
	m.syncHistory()
	m.fitHelp()
}

// listHeight is how many rows the sidebar shows.
func (m Model) listHeight() int {
	h := m.layout.Sidebar.H - 2
	if m.showFilter() {
		h--
	}
	return h
}

func (m Model) showFilter() bool { return m.filtering || m.filter != "" }

// moveBy moves the selection n rows; past either end it stays.
func (m Model) moveBy(n int) Model {
	if i := m.cursor + n; i >= 0 && i < len(m.rows) {
		return m.moveTo(i)
	}
	return m
}

// moveTo selects row i, or the first or last row when there is no such
// row.
func (m Model) moveTo(i int) Model {
	if len(m.rows) > 0 {
		m.sel = m.rows[max(min(i, len(m.rows)-1), 0)].ref
	}
	return m
}

// collapse closes the selected container, or selects the container of
// anything else, and of a container the filter holds open: closing that
// would show nothing now and surprise once the filter is cleared.
func (m Model) collapse() Model {
	r, ok := m.selected()
	switch {
	case !ok:
	case r.container() && r.expanded && !r.forced:
		m.collapsed[r.ref] = true
	case r.parent != "":
		m.sel = r.parent
	}
	return m
}

// expand opens the selected container.
func (m Model) expand() Model {
	if r, ok := m.selected(); ok && r.container() {
		delete(m.collapsed, r.ref)
	}
	return m
}

// enter opens the selected request, or opens or closes the selected
// container, unless the filter holds it open.
func (m Model) enter() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		return m.nothingSelected(), nil
	case !r.container():
		return m.load(r.ref)
	case r.forced:
		return m, nil
	case r.expanded:
		return m.collapse(), nil
	}
	return m.expand(), nil
}

// load starts loading the request at ref to open it, after leaving an open
// stream and saving the open request when it is another. Only the latest load is shown, however the
// loads finish.
func (m Model) load(ref store.Ref) (Model, tea.Cmd) {
	if !m.isOpen(ref) && m.streamBusy() {
		return m.leave(pendingAction{run: func(m Model) (Model, tea.Cmd) { return m.load(ref) }})
	}
	if !m.isOpen(ref) && m.modified() {
		return m.save(func(m Model) (Model, tea.Cmd) { return m.load(ref) })
	}
	m = m.cancelLookup()
	m.gen++
	m.opening, m.openGen = ref, m.gen
	return m, openRequest(m.backend, ref, m.gen)
}

// gotOpened shows a loaded request, unless another load was asked for
// since or the request has gone, and asks where its inherited auth comes
// from.
func (m Model) gotOpened(msg openedMsg) (Model, tea.Cmd) {
	if m.opening == "" || msg.gen != m.openGen {
		return m, nil
	}
	var drop tea.Cmd
	if e, ok := m.ed(); ok && m.open.ref == m.opening && msg.err == nil {
		// the same request read again, as after a rename: the edits stay
		e.saved, e.work.Name = cloneRequest(msg.req), msg.req.Name
		m.setEd(e)
		m.open.req = msg.req
	} else {
		drop = m.dropResponse()
		m.open = &opened{ref: m.opening, req: msg.req, err: msg.err, ed: newEditor(msg.req)}
		m = m.editFresh()
	}
	m.opening = ""
	return m, tea.Batch(drop, m.sourceCmd())
}

// editFresh moves to the request pane and starts editing the URL, or the
// gRPC target, of the request just opened when it is the one just created:
// a new request has neither, and what is typed next goes there.
func (m Model) editFresh() Model {
	fresh := m.fresh == m.open.ref
	m.fresh = ""
	e, ok := m.ed()
	if !fresh || !ok {
		return m
	}
	if m.expanded {
		m = m.toggleExpanded()
	}
	m.focus = PaneRequest
	e.focus = slices.IndexFunc(e.stops(), func(s stop) bool { return s.what == wURL || s.what == wTarget })
	m.setEd(m.openField(e))
	return m
}

// startFilter opens the filter for editing, holding the filter there is.
func (m Model) startFilter() (Model, tea.Cmd) {
	m.filtering = true
	m.filterField = newField(m.st, "/", m.filter, m.filterWidth())
	return m, nil
}

// filterWidth is how wide the filter's field is: the sidebar's inside, less
// the space before it.
func (m Model) filterWidth() int { return m.layout.Sidebar.W - 3 }

// filterRow is where the filter's field is drawn.
func (m Model) filterRow() (x, y int) { return m.layout.Sidebar.X + 2, m.layout.Sidebar.Y + 1 }

// filterKey edits the filter: enter keeps it, esc clears it, and typing
// selects the first match.
func (m Model) filterKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.filtering = false
	case "esc":
		m.filtering = false
		m = m.dropFilter()
	default:
		var cmd tea.Cmd
		m.filterField, cmd = m.filterField.Update(msg)
		return m.setFilter(m.filterField.Value()), cmd
	}
	return m, nil
}

// setFilter filters the tree by text and selects the first row whose own
// name matches it, if any does.
func (m Model) setFilter(text string) Model {
	m.filter = text
	want := strings.ToLower(text)
	if want == "" {
		return m
	}
	for _, r := range flatten(m.nodes, m.collapsed, text) {
		if named(r.raw, want) {
			m.sel = r.ref
			break
		}
	}
	return m
}

// dropFilter shows the whole tree again, the selection on the same item:
// the containers above it are expanded so that it stays in view.
func (m Model) dropFilter() Model {
	m.filter = ""
	for _, a := range ancestors(m.nodes, m.sel) {
		delete(m.collapsed, a)
	}
	return m
}

// filterKept reports whether the tree is filtered and the keys are the
// tree's again.
func filterKept(m Model) bool { return m.filter != "" && !m.filtering }

// clearFilter is esc in the tree. It clears the filter that was kept with
// enter. While a method is being looked up it stops that first, as esc does
// in every pane, and with no filter it does what esc does anywhere.
func (m Model) clearFilter() (Model, tea.Cmd) {
	if m.tmpl.on || !filterKept(m) {
		return m.stopLookup()
	}
	return m.dropFilter(), nil
}

// minFilterShown is how many cells of a kept filter's text stay in view
// before the way to clear it is said shorter.
const minFilterShown = 12

// keptRow is a filter as a pane shows it once kept, w cells wide: the text,
// cut when long, then how to clear it (the key of action), in fewer words
// when the text would be cut to less than minFilterShown cells.
func (m Model) keptRow(filter, action string, w int) string {
	text := "/" + clean(filter)
	how := "  (" + keyFor(action) + " clears)"
	if room := w - 1 - len(how); displayWidth(text) > room && room < minFilterShown {
		how = "  (" + keyFor(action) + ")"
	}
	return " " + truncate(text, w-1-len(how)) + m.st.dim.Render(how)
}

// gotTree shows a newly read tree. After a rename or move it asks again
// where the open request's inherited auth comes from, since names may have
// changed.
func (m Model) gotTree(msg treeMsg) (Model, tea.Cmd) {
	m, cmd := m.showTree(msg)
	if msg.from != "" {
		return m, tea.Batch(cmd, m.sourceCmd())
	}
	return m, cmd
}

// showTree shows a newly read tree.
func (m Model) showTree(msg treeMsg) (Model, tea.Cmd) {
	m.busy = m.busy && !msg.change
	switch {
	case msg.gen < m.treeGen:
		return m, nil
	case msg.err != nil:
		m.fail(msg.err)
		return m, nil
	}
	m.nodes, m.treeGen = msg.nodes, msg.gen
	if msg.note != "" {
		m.passing = msg.note
	}
	if msg.from != "" {
		m.rebase(msg.from, msg.sel)
	}
	drop := m.forgetGone()
	if msg.sel == "" {
		return m, drop
	}
	m.reveal(msg.sel)
	if msg.open {
		if msg.fresh {
			m.fresh = msg.sel
		}
		m, cmd := m.load(msg.sel)
		return m, tea.Batch(drop, cmd)
	}
	return m, drop
}

// rebase follows a rename or move from one reference to another: the open
// request, the one being opened and collapsed containers keep their state
// at their new references.
func (m *Model) rebase(from, to store.Ref) {
	if m.open != nil {
		o := *m.open
		o.ref, _ = o.ref.Rebase(from, to)
		m.open = &o
	}
	m.opening, _ = m.opening.Rebase(from, to)
	collapsed := make(map[store.Ref]bool, len(m.collapsed))
	for ref := range m.collapsed {
		ref, _ = ref.Rebase(from, to)
		collapsed[ref] = true
	}
	m.collapsed = collapsed
}

// forgetGone closes the open request, dropping its response and cancelling
// a send or stream that is running, and stops opening one, when it is no
// longer in the tree. It returns the command that drains a stream, and
// what a leave question that was open asked to do.
func (m *Model) forgetGone() tea.Cmd {
	var drop tea.Cmd
	if m.open != nil && m.open.hist == nil && !contains(m.nodes, m.open.ref) {
		if d, ok := m.dlg.(interface{ request() store.Ref }); ok && d.request() == m.open.ref {
			*m = m.closeDialog()
		}
		*m = m.cancelLookup()
		m.open = nil
		drop = m.dropResponse()
		m.dropPendingOnOpen()
		drop = tea.Batch(drop, m.answerForGone())
	}
	if !contains(m.nodes, m.opening) {
		m.opening = ""
	}
	return drop
}

// reveal selects ref and makes sure it is shown: every container above it
// is expanded, and a filter that hides it is cleared.
func (m *Model) reveal(ref store.Ref) {
	m.sel = ref
	for _, a := range ancestors(m.nodes, ref) {
		delete(m.collapsed, a)
	}
	shown := slices.ContainsFunc(flatten(m.nodes, m.collapsed, m.filter), func(r row) bool { return r.ref == ref })
	if !shown {
		m.filter, m.filtering = "", false
	}
}

// ancestors lists the containers above ref, outermost first, or nil when
// ref is not in nodes.
func ancestors(nodes []store.Node, ref store.Ref) []store.Ref {
	for _, n := range nodes {
		if n.Ref == ref {
			return []store.Ref{}
		}
		if above := ancestors(n.Children, ref); above != nil {
			return append([]store.Ref{n.Ref}, above...)
		}
	}
	return nil
}

// sidebarBody is what the sidebar shows inside its border, w cells wide.
func (m Model) sidebarBody(w int) []string {
	if m.hist.on {
		return m.historyBody(w)
	}
	var out []string
	switch {
	case m.filtering:
		out = append(out, " "+m.filterField.View())
	case m.filter != "":
		out = append(out, m.keptRow(m.filter, actClearFilter, w))
	}
	if len(m.rows) == 0 {
		text := "No collections yet. Press N to create one."
		if m.filter != "" {
			text = "No matches."
		}
		for _, l := range wrapWords(text, w-1) {
			out = append(out, " "+l)
		}
		return out
	}
	end := min(m.offset+m.listHeight(), len(m.rows))
	list := make([]string, 0, max(end-m.offset, 0))
	for i := m.offset; i < end; i++ {
		list = append(list, m.rowLine(i, w))
	}
	return append(out, cueRows(m.st, list, m.offset, len(m.rows), w)...)
}

// rowLine draws row i, marking it when selected.
func (m Model) rowLine(i, w int) string {
	r := m.rows[i]
	if e, ok := m.ed(); ok && m.isOpen(r.ref) && !e.grpc() {
		r.label = clean(e.work.REST.Method) // as it is now, saved or not
	}
	text := r.text(m.st, m.isOpen(r.ref) && m.modified())
	if i != m.cursor {
		return fit("  "+text, w)
	}
	return m.st.paint(m.st.selection, fit("> "+text, w))
}
