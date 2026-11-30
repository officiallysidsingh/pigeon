package tui

import (
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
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
}

// keyPane is the pane whose keys work now: the history's, while the
// sidebar has the focus and shows it, or the focused pane's.
func (m Model) keyPane() Pane { return m.keyPaneOf(m.focus) }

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
	return m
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
		if !strings.Contains(strings.ToLower(entryText(m.zone, e)), want) {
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

// entryText is how entry e reads: its time, then what was sent.
func entryText(zone timeZone, e core.HistoryEntry) string {
	return e.At.In(zone).Format("15:04") + "  " + entryLabel(e, false)
}

// entryLabel is what e sent: the method and the path and query of the URL
// sent, or the gRPC service and method; short leaves the service its last
// name only.
func entryLabel(e core.HistoryEntry, short bool) string {
	if g := e.Sent.GRPC; g != nil {
		service := g.Service
		if short {
			service = service[strings.LastIndex(service, ".")+1:]
		}
		return clean(service + "/" + g.Method)
	}
	r := e.Sent.REST
	if r == nil {
		return ""
	}
	return clean(r.Method + " " + sentPath(r.URL))
}

// sentPath is the path and query of raw, an address sent, or raw as it is
// when it is not a full address.
func sentPath(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p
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
	m.hist.offset = scroll(m.hist.offset, max(at, 0), len(lines), m.historyHeight())
	if at > 0 && m.hist.offset == at && lines[at-1].entry < 0 {
		m.hist.offset--
	}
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

// histMove moves the selection n entries, skipping the date lines.
func (m Model) histMove(n int) (Model, tea.Cmd) {
	var shown []int
	for _, l := range m.historyLines() {
		if l.entry >= 0 {
			shown = append(shown, l.entry)
		}
	}
	for i, e := range shown {
		if e == m.hist.cursor && i+n >= 0 && i+n < len(shown) {
			m.hist.cursor = shown[i+n]
			break
		}
	}
	return m, nil
}

// startHistFilter opens the history's filter for editing.
func (m Model) startHistFilter() (Model, tea.Cmd) {
	m.hist.filtering = true
	m.hist.field = newField(m.st, "/", m.hist.filter, m.filterWidth())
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
		out = append(out, " /"+clean(m.hist.filter))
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
	for _, l := range lines[m.hist.offset:min(m.hist.offset+m.historyHeight(), len(lines))] {
		out = append(out, m.historyLine(l, w))
	}
	return out
}

// historyLine draws a line of the history w cells wide: a date, or an
// entry, marked when selected, in the error style when its call failed.
func (m Model) historyLine(l histLine, w int) string {
	if l.entry < 0 {
		return m.st.dim.Render("── " + l.date + " ──")
	}
	e := m.hist.entries[l.entry]
	stamp := e.At.In(m.zone).Format("15:04")
	label := entryLabel(e, false)
	if room := w - 2 - len(stamp) - 2; displayWidth(label) > room {
		label = entryLabel(e, true)
	}
	text := m.st.stamp.Render(stamp) + "  " + label
	if r := e.Sent.REST; r != nil {
		text = m.st.stamp.Render(stamp) + "  " + m.st.method(r.Method).Render(clean(r.Method)) + " " + clean(sentPath(r.URL))
	}
	if e.Result.Outcome() != core.OutcomeOK {
		text = m.st.failed.Render(stamp + "  " + label)
	}
	if l.entry != m.hist.cursor {
		return fit("  "+text, w)
	}
	return m.st.paint(m.st.selection, fit("> "+text, w))
}
