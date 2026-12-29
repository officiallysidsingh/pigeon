package tui

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// PaneHistory names the keys of the sidebar while it shows the history:
// the sidebar has the focus, and its keys are the history's own.
const PaneHistory Pane = 3

// historyLimit is how many entries the history shows.
const historyLimit = 200

// historyMsg carries the history read for visit number gen.
type historyMsg struct {
	gen     int
	entries []core.HistoryEntry
	err     error
}

// historyState is the history the sidebar shows instead of the
// collections, as visit number gen read it, newest first: the entry
// selected, the first line shown and the filter.
type historyState struct {
	on        bool
	gen       int
	loading   bool
	err       error
	entries   []core.HistoryEntry
	cursor    int // the selected entry, in entries
	offset    int // the first line shown
	filter    string
	filtering bool
	field     field
	// removing is set while entries are being counted or deleted.
	removing bool
}

// keyPane is the pane whose keys work now: the results of a run while they
// are shown, the history's, while the
// sidebar has the focus and shows it, or the focused pane's.
func (m Model) keyPane() Pane {
	if m.run.on {
		return PaneRunner
	}
	return m.keyPaneOf(m.focus)
}

// keyPaneOf is p, or the history when p is the sidebar showing it.
func (m Model) keyPaneOf(p Pane) Pane {
	if p == PaneSidebar && m.hist.on {
		return PaneHistory
	}
	return p
}

// showHistory shows the history in the sidebar, reading it again in a
// command.
func (m Model) showHistory() (Model, tea.Cmd) {
	m.hist = historyState{on: true, gen: m.hist.gen + 1, loading: true}
	b, gen := m.backend, m.hist.gen
	return m, func() tea.Msg {
		entries, err := b.History(historyLimit)
		return historyMsg{gen: gen, entries: entries, err: err}
	}
}

// hideHistory shows the collections again.
func (m Model) hideHistory() (Model, tea.Cmd) {
	m.hist = historyState{gen: m.hist.gen}
	return m, nil
}

// gotHistory shows the history read, unless it is for an earlier visit.
func (m Model) gotHistory(msg historyMsg) Model {
	if !m.hist.on || msg.gen != m.hist.gen {
		return m
	}
	m.hist.loading, m.hist.entries, m.hist.err = false, msg.entries, msg.err
	if text, ok := skippedText(msg.err); ok {
		m.hist.err, m.message = nil, text
	}
	return m
}

// skippedText is what the bottom line says of a history read without the
// days of err that could not be read; ok is false for any other error.
func skippedText(err error) (text string, ok bool) {
	var skipped *store.HistorySkipped
	if !errors.As(err, &skipped) {
		return "", false
	}
	if n := len(skipped.Files); n > 1 {
		return fmt.Sprintf("%d days of history could not be read; the first: %s", n, friendly(err)), true
	}
	return "1 day of history could not be read: " + friendly(err), true
}

// histLine is one line of the history list: a date, or entry i.
type histLine struct {
	date  string
	entry int
}

// historyLines are the lines of the entries that match the filter, a date
// line before the first of each day, in the window's zone.
func (m Model) historyLines() []histLine {
	var out []histLine
	date := ""
	want := strings.ToLower(m.hist.filter)
	for i, e := range m.hist.entries {
		if !strings.Contains(strings.ToLower(rowOf(m.zone, e).text()), want) {
			continue
		}
		if d := e.At.In(m.zone).Format("2006-01-02"); d != date {
			date = d
			out = append(out, histLine{date: d, entry: -1})
		}
		out = append(out, histLine{entry: i})
	}
	return out
}

// incomplete is the status a row shows for a call that did not complete,
// and stopped the one it shows for a call the user cancelled.
const (
	incomplete = "ERR"
	stopped    = "STOPPED"
)

// entryRow is what a row of the history says of an entry, every part made
// safe to draw.
type entryRow struct {
	stamp  string // the local time it was sent
	status string // how the call ended
	method string // the method of a REST request; a gRPC call has none
	addr   string // the path and query of the URL sent, or Service/Method
	where  string // the host of the URL sent, or the gRPC target
	whole  string // the gRPC service with its package
	name   string // the name of the request as it was saved
	failed string // how many checks and captures failed, if any
}

// rowOf is the row of e, its time in zone.
func rowOf(zone timeZone, e core.HistoryEntry) entryRow {
	row := entryRow{stamp: e.At.In(zone).Format("15:04"), status: entryStatus(e.Result), name: clean(e.Saved.Name),
		failed: testsOf(e.Result).failedText()}
	switch g, r := e.Sent.GRPC, e.Sent.REST; {
	case g != nil:
		row.addr = clean(g.Service[strings.LastIndex(g.Service, ".")+1:] + "/" + g.Method)
		row.where, row.whole = clean(g.Target), clean(g.Service)
	case r != nil:
		host, path := sentAddress(r.URL)
		row.method, row.where, row.addr = clean(r.Method), clean(host), clean(path)
	}
	return row
}

// entryStatus is how a call ended, as a row says it: the status of the
// response, the gRPC status code, STOPPED when the user cancelled it, as
// the result's reason says, which a server's own CANCELLED status is not
// to be taken for, or ERR when it did not complete otherwise.
func entryStatus(res core.Result) string {
	switch {
	case res.Err != "" && res.Reason == core.ReasonCanceled:
		return stopped
	case res.Err != "":
	case res.REST != nil && res.REST.Status > 0:
		return strconv.Itoa(res.REST.Status)
	case res.GRPC != nil && res.GRPC.Code != "":
		return clean(res.GRPC.Code)
	}
	return incomplete
}

// outcomeStyle is the style of a row's status: of its class for a
// response, of OK or of any other gRPC status, the failure's for a call
// that did not complete, and plain text for one the user cancelled, which
// is no failure. The text says the same without colour. See resultStyle.
func (st styles) outcomeStyle(res core.Result) lipgloss.Style {
	switch entryStatus(res) {
	case stopped:
		return st.text
	case incomplete:
		return st.failed
	}
	return st.resultStyle(res)
}

// brief is what the row called, as short as rows say it: the method and
// the path, or the gRPC service and method.
func (r entryRow) brief() string { return strings.TrimSpace(r.method + " " + r.addr) }

// target is what follows the status and the method: the path, or the
// service and method; with far set, where it was sent comes first, the
// host or the gRPC target.
func (r entryRow) target(far bool) string {
	switch {
	case !far || r.where == "":
		return r.addr
	case r.method == "":
		return r.where + " " + r.addr
	}
	return r.where + r.addr
}

// text is everything a row can show of the entry, which is what the
// filter matches: a narrow pane cuts a row, but not what finds it.
func (r entryRow) text() string {
	return strings.Join([]string{r.stamp, r.status, r.brief(), r.where, strings.TrimSpace(r.method + " " + r.target(true)),
		r.whole, r.name, r.failed}, " ")
}

// sentAddress is the host of raw, an address sent, and its path and query;
// raw as it is, and no host, when it is not a full address.
func sentAddress(raw string) (host, path string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", raw
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return u.Host, p
}

// repeated finds the rows of lines that would read the same though they
// went to different places: the same method and path on two hosts, or the
// same gRPC method on two targets. It holds what such rows have in common.
func (m Model) repeated(lines []histLine) map[string]bool {
	seen, out := map[string]string{}, map[string]bool{}
	for _, l := range lines {
		if l.entry < 0 {
			continue
		}
		r := rowOf(m.zone, m.hist.entries[l.entry])
		if where, ok := seen[r.brief()]; ok && where != r.where {
			out[r.brief()] = true
		}
		seen[r.brief()] = r.where
	}
	return out
}

// minNameWidth is the least of a request's name a row shows when it cannot
// show all of it: less than that, the name is left out.
const minNameWidth = 6

// shareRoom divides room cells of a row between what was called, target
// cells wide, and the request's name, name cells wide, with two spaces
// between them. Both in full when they fit. Otherwise the name gets half,
// or what the target leaves when that is more, and the target is cut to
// the rest; a name that would be left with too little is not shown, and
// the target has the room.
func shareRoom(room, target, name int) (targetW, nameW int) {
	if name == 0 || target+2+name <= room {
		return room, name
	}
	nameW = min(name, max((room-2)/2, room-2-target))
	if nameW < min(name, minNameWidth) {
		return room, 0
	}
	return room - 2 - nameW, nameW
}

// historyHeight is how many lines the history shows.
func (m Model) historyHeight() int {
	h := m.layout.Sidebar.H - 2
	if m.hist.filtering || m.hist.filter != "" {
		h--
	}
	return h
}

// syncHistory keeps the selection on an entry that is shown, the first
// one when the filter hides it, and in view, with its date above it when
// it is the first line shown.
func (m *Model) syncHistory() {
	if !m.hist.on {
		return
	}
	lines := m.historyLines()
	at := m.historyAt(lines)
	if at >= 0 {
		m.hist.cursor = lines[at].entry
	}
	m.hist.offset = cueScroll(m.hist.offset, max(at, 0), len(lines), m.historyHeight())
	if at > 0 && lines[at-1].entry < 0 && at-1 < m.hist.offset+min(m.hist.offset, 1) {
		m.hist.offset = revealDate(m.hist.offset, at, len(lines), m.historyHeight())
	}
}

// revealDate is the offset that shows the date line above line at, below
// the cue if there is one, of n lines in a list h rows tall; the offset it
// has now when that would put the selection out of view, or on the cue at
// the bottom, which a list that short has no room to avoid.
func revealDate(offset, at, n, h int) int {
	want := max(at-2, 0)
	below := 0
	if h >= minCued {
		below = max(min(n-want-h, 1), 0)
	}
	if at > want+h-1-below {
		return offset
	}
	return want
}

// historyAt is the line of lines that shows the selected entry, or of the
// first entry when it is not shown, or -1 when none is.
func (m Model) historyAt(lines []histLine) int {
	first := -1
	for i, l := range lines {
		switch {
		case l.entry < 0:
		case l.entry == m.hist.cursor:
			return i
		case first < 0:
			first = i
		}
	}
	return first
}

// histMove moves the selection n entries, skipping the date lines, and
// stops at the first and the last entry shown.
func (m Model) histMove(n int) (Model, tea.Cmd) {
	var shown []int
	for _, l := range m.historyLines() {
		if l.entry >= 0 {
			shown = append(shown, l.entry)
		}
	}
	if i := slices.Index(shown, m.hist.cursor); i >= 0 {
		m.hist.cursor = shown[max(min(i+n, len(shown)-1), 0)]
	}
	return m, nil
}

// startHistFilter opens the history's filter for editing.
func (m Model) startHistFilter() (Model, tea.Cmd) {
	m.hist.filtering = true
	m.hist.field = newField(m.st, "/", m.hist.filter, m.filterWidth())
	return m, nil
}

// histFilterKept reports whether the history is filtered and the keys are
// the history's again.
func histFilterKept(m Model) bool { return m.hist.on && m.hist.filter != "" && !m.hist.filtering }

// clearHistFilter is esc in the history. It clears the filter that was kept
// with enter, and with none it does what esc does there: it goes back to the
// collections.
func (m Model) clearHistFilter() (Model, tea.Cmd) {
	if !histFilterKept(m) {
		return m.leaveHistory()
	}
	m.hist.filter = ""
	return m, nil
}

// histFilterKey edits the history's filter: enter keeps it, esc clears it.
func (m Model) histFilterKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.hist.filtering = false
	case "esc":
		m.hist.filtering, m.hist.filter = false, ""
	default:
		var cmd tea.Cmd
		m.hist.field, cmd = m.hist.field.Update(msg)
		m.hist.filter = m.hist.field.Value()
		return m, cmd
	}
	return m, nil
}

// historyBody is what the sidebar shows of the history, w cells wide.
func (m Model) historyBody(w int) []string {
	var out []string
	switch {
	case m.hist.filtering:
		out = append(out, " "+m.hist.field.View())
	case m.hist.filter != "":
		out = append(out, m.keptRow(m.hist.filter, actHistEsc, w))
	}
	lines := m.historyLines()
	note := ""
	switch {
	case m.hist.loading:
		note = "Loading…"
	case m.hist.err != nil:
		return append(out, m.errorLines(m.hist.err, w)...)
	case len(m.hist.entries) == 0:
		note = "No history yet. Send a request to see it here."
	case len(lines) == 0:
		note = "No matches."
	}
	if note != "" {
		for _, l := range wrapWords(note, w-1) {
			out = append(out, " "+l)
		}
		return out
	}
	far := m.repeated(lines)
	var list []string
	for _, l := range lines[m.hist.offset:min(m.hist.offset+m.historyHeight(), len(lines))] {
		list = append(list, m.historyLine(l, w, far))
	}
	return append(out, cueRows(m.st, list, m.hist.offset, len(lines), w)...)
}

// historyLine draws a line of the history w cells wide: a date, or an
// entry, marked when selected. An entry reads as its time, how the call
// ended, the method and what was called, then the request's name, dimmed,
// where there is room. How it ended is always there as text, in the colour
// of its class, after a ! when a check or a capture failed. The rows of far
// say where they were sent too.
func (m Model) historyLine(l histLine, w int, far map[string]bool) string {
	if l.entry < 0 {
		return m.st.dim.Render("── " + l.date + " ──")
	}
	e := m.hist.entries[l.entry]
	r := rowOf(m.zone, e)
	text := m.st.stamp.Render(r.stamp) + " "
	if r.failed != "" {
		text += m.st.failed.Render("!")
	}
	text += m.st.outcomeStyle(e.Result).Render(r.status)
	if r.method != "" {
		text += " " + m.st.method(r.method).Render(r.method)
	}
	target := r.target(far[r.brief()])
	targetW, nameW := shareRoom(w-2-displayWidth(text)-1, displayWidth(target), displayWidth(r.name))
	if target != "" && targetW > 0 {
		text += " " + truncate(target, targetW)
	}
	if nameW > 0 {
		text += "  " + m.st.dim.Render(truncate(r.name, nameW))
	}
	if l.entry != m.hist.cursor {
		return fit("  "+text, w)
	}
	return m.st.paint(m.st.selection, fit("> "+text, w))
}
