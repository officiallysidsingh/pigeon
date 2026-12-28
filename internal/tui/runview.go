package tui

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// runState is the run whose results are kept, and how they are looked at.
// The results fill the window while on is set, and wait while one of them is
// open in the request and response panes.
type runState struct {
	runChoices
	on       bool
	kept     bool // there is a run
	gen      int
	starting bool // it is to run again, and the files are being read
	stopping bool // it was asked to stop
	quit     bool // the program quits once it has stopped
	run      Running
	cancel   context.CancelFunc
	requests []store.Ref
	dataRows int
	all      int // how many requests it sends

	lines  []runLine
	totals engine.RunTotals // of lines
	spent  time.Duration    // by lines
	end    *runEnd

	failures bool     // only those that failed are shown
	shown    []runRow // what the list shows
	sel      int      // the line selected, or the one hidden that was
	moved    bool     // the selection does not follow the newest
	offset   int
	nameW    int
	codeW    int
}

// runRow is a row of the list: line i, or, before the first line shown of a
// round, a blank row and the round's name.
type runRow struct {
	line int
	kind runRowKind
}

type runRowKind int

const (
	rowResult runRowKind = iota
	rowBlank
	rowRound
	rowNext // the request being sent
)

// runLabelsOf are the words the lines start with, all as wide.
var runLabelsOf = map[engine.RunStatus]string{engine.RunPassed: "PASS", engine.RunFailed: "FAIL", engine.RunError: "ERR ",
	engine.RunUnsent: "ERR ", engine.RunSkipped: "SKIP", engine.RunStopped: "STOP"}

// The parts of a line of a fixed width: the mark and the label with what
// follows it, a duration, and the least a note gets.
const (
	runLead     = 9
	runTimeW    = 7
	minRunNote  = 8
	minCodeW    = 3
	runFootRows = 2
)

// going reports whether the run goes on.
func (r runState) going() bool { return r.kept && r.end == nil }

// startRun runs what msg read, with the choices it was read for.
func (m Model) startRun(msg runReadyMsg) (Model, tea.Cmd) {
	c := msg.choices
	ctx, cancel := context.WithCancel(context.Background())
	o := engine.RunOptions{Env: c.env, Iterations: c.iterations, Rows: msg.rows, Delay: c.delay, Bail: c.bail}
	r := runState{runChoices: c, on: true, kept: true, gen: m.run.gen + 1, cancel: cancel, requests: msg.plan.Requests,
		dataRows: len(msg.rows), all: len(msg.plan.Requests) * c.iterations * max(len(msg.rows), 1), codeW: minCodeW}
	for _, ref := range r.requests {
		r.nameW = max(r.nameW, displayWidth(r.label(ref)))
	}
	r.run = m.backend.StartRun(ctx, msg.plan, o)
	m.run = r
	return m, nextOf(r.run, r.gen)
}

// runMoreMsg carries what run number gen had to say.
type runMoreMsg struct {
	gen   int
	lines []runLine
	end   *runEnd
}

// nextOf waits for what run number gen says next.
func nextOf(r Running, gen int) tea.Cmd {
	return func() tea.Msg {
		lines, end := r.Next()
		return runMoreMsg{gen: gen, lines: lines, end: end}
	}
}

// gotRunMore adds the results that came, and waits for more until the run
// has ended. A run with nothing to say is not asked again.
func (m Model) gotRunMore(msg runMoreMsg) (Model, tea.Cmd) {
	if msg.gen != m.run.gen || !m.run.going() {
		return m, nil
	}
	for _, l := range msg.lines {
		m.run = m.run.add(l)
	}
	switch {
	case msg.end != nil:
		return m.runEnded(*msg.end)
	case len(msg.lines) == 0:
		return m, nil
	}
	return m, nextOf(m.run.run, m.run.gen)
}

// runEnded keeps how the run ended, and quits when that waited for it.
func (m Model) runEnded(end runEnd) (Model, tea.Cmd) {
	m.run.cancel()
	m.run.end = &end
	m.fail(end.err)
	if m.run.quit {
		m.run.quit = false
		return m.quitNow()
	}
	return m, nil
}

// add is r with one more result.
func (r runState) add(l runLine) runState {
	r.lines = append(r.lines, l)
	r.totals.Count(l.status)
	r.spent += l.duration
	r.codeW = max(r.codeW, displayWidth(l.code))
	r = r.show(len(r.lines) - 1)
	if !r.moved {
		r.sel = len(r.lines) - 1
	}
	return r
}

// show puts line i at the end of the list, unless only failures are shown
// and it is none.
func (r runState) show(i int) runState {
	l := r.lines[i]
	if r.failures && !l.failed() {
		return r
	}
	if name := r.round(i); name != "" && (len(r.shown) == 0 || r.round(r.shown[len(r.shown)-1].line) != name) {
		if len(r.shown) > 0 {
			r.shown = append(r.shown, runRow{i, rowBlank})
		}
		r.shown = append(r.shown, runRow{i, rowRound})
	}
	r.shown = append(r.shown, runRow{i, rowResult})
	return r
}

// round names the round of line i, which may be the next one to come.
func (r runState) round(i int) string {
	size, rows := len(r.requests), max(r.dataRows, 1)
	return engine.RoundName(i/(size*rows)+1, r.iterations, i/size%rows+1, r.dataRows)
}

// toggleFailures shows only what failed, or everything.
func (r runState) toggleFailures() runState {
	r.failures, r.shown = !r.failures, nil
	for i := range r.lines {
		r = r.show(i)
	}
	return r
}

// cursor is the row of the list that is selected: the line sel, or, when it
// is hidden, the nearest before it, or else the first. It is -1 in an empty
// list.
func (r runState) cursor() int {
	after := sort.Search(len(r.shown), func(i int) bool { return r.shown[i].line > r.sel })
	if after > 0 {
		return after - 1
	}
	return r.result(0, 1)
}

// result is the first row from i on, going by step, that is a result, or
// -1.
func (r runState) result(i, step int) int {
	for ; i >= 0 && i < len(r.shown); i += step {
		if r.shown[i].kind == rowResult {
			return i
		}
	}
	return -1
}

// move selects the result by rows below the one selected, stopping at the
// first and the last.
func (r runState) move(by int) runState {
	at := r.cursor()
	if at < 0 {
		return r
	}
	to := r.result(max(min(at+by, len(r.shown)-1), 0), 1)
	if by < 0 {
		if up := r.result(max(at+by, 0), -1); up >= 0 {
			to = up
		}
	}
	r.sel, r.moved = r.shown[to].line, true
	return r
}

// selected is the result selected, if any.
func (r runState) selected() (runLine, bool) {
	at := r.cursor()
	if at < 0 {
		return runLine{}, false
	}
	return r.lines[r.shown[at].line], true
}

// next are the rows of the request being sent, below the results.
func (r runState) next() []runRow {
	i := len(r.lines)
	if !r.going() || r.failures || i >= r.all {
		return nil
	}
	name := r.round(i)
	switch {
	case name == "" || i > 0 && r.round(i-1) == name:
		return []runRow{{i, rowNext}}
	case i == 0:
		return []runRow{{i, rowRound}, {i, rowNext}}
	}
	return []runRow{{i, rowBlank}, {i, rowRound}, {i, rowNext}}
}

// label is ref as the lines show it: its path in what is run.
func (r runState) label(ref store.Ref) string {
	return clean(strings.TrimPrefix(string(ref), string(r.ref)+"/"))
}

// runHeight is how many rows of the list the window shows.
func (m Model) runHeight() int { return max(m.height-4-runFootRows, 1) }

// syncRun keeps the selection in view, or, while it follows the newest, the
// end of the list.
func (m *Model) syncRun() {
	n, h := len(m.run.shown)+len(m.run.next()), m.runHeight()
	if !m.run.moved {
		m.run.offset = max(n-h, 0)
		return
	}
	m.run.offset = cueScroll(m.run.offset, max(m.run.cursor(), 0), n, h)
}

// runPane draws the results over the whole window but its first and last
// line.
func (m Model) runPane() []string {
	r, w := m.run, m.width-2
	title := "Run · " + r.name
	if r.env != "" {
		title += " · " + clean(r.env)
	}
	body := append(m.runList(w), make([]string, m.runHeight())...)[:m.runHeight()]
	body = append(body, m.runDetail(w), m.runTotals(w))
	return box(m.st, m.width, m.height-2, title, m.st.dim.Render(r.progress()), lookFocused, body)
}

// progress is how many requests have ended, of how many.
func (r runState) progress() string { return fmt.Sprintf("%d of %d", len(r.lines), r.all) }

// runList is the rows in view, w cells wide, or what there is instead.
func (m Model) runList(w int) []string {
	r := m.run
	all := slices.Concat(r.shown, r.next())
	if len(all) == 0 {
		return []string{" " + m.st.dim.Render(r.nothing())}
	}
	at := r.cursor()
	var out []string
	for i := r.offset; i < min(r.offset+m.runHeight(), len(all)); i++ {
		out = append(out, m.runRow(all[i], i == at, w))
	}
	return cueRows(m.st, out, r.offset, len(all), w)
}

// nothing says why the list is empty.
func (r runState) nothing() string {
	switch {
	case len(r.lines) == 0 && !r.going():
		return "Nothing was sent."
	case r.going():
		return "Nothing has failed so far."
	}
	return "Nothing failed."
}

// runRow draws one row of the list.
func (m Model) runRow(row runRow, selected bool, w int) string {
	r := m.run
	switch row.kind {
	case rowBlank:
		return ""
	case rowRound:
		return " " + m.st.heading.Render(sentence(r.round(row.line)))
	case rowNext:
		return m.st.dim.Render(fit("   ...   "+r.label(r.requests[row.line%len(r.requests)]), w))
	}
	l := r.lines[row.line]
	nameW, noteW := r.widths(w)
	text := m.st.runStyle(l.status).Render(runLabelsOf[l.status]) + "  " + fit(r.label(l.ref), nameW) + "  " +
		m.st.runStyle(l.status).Render(pad(l.code, r.codeW)) + "  " + m.st.dim.Render(fmt.Sprintf("%*s", runTimeW, l.took()))
	if noteW > 0 {
		text += "  " + truncate(l.note, noteW)
	}
	if selected {
		return m.st.paint(m.st.selection, fit(" > "+text, w))
	}
	return "   " + text
}

// widths share a line w cells wide between the name and the note: when
// there is not room for both the note goes first, then the name is cut.
func (r runState) widths(w int) (name, note int) {
	room := w - runLead - 2 - r.codeW - 2 - runTimeW - 1
	name = min(r.nameW, room)
	if note = room - name - 2; note < minRunNote {
		note = 0
	}
	return name, note
}

// runStyle is the style of a result's label and status.
func (st styles) runStyle(s engine.RunStatus) lipgloss.Style {
	switch s {
	case engine.RunPassed:
		return st.ok
	case engine.RunFailed, engine.RunError, engine.RunUnsent:
		return st.failed
	}
	return st.dim
}

// took is how long the request took, if it was sent.
func (l runLine) took() string {
	if l.duration == 0 {
		return ""
	}
	return core.FormatDuration(l.duration)
}

// runDetail is the note of the selected result, when its line has not the
// room for it.
func (m Model) runDetail(w int) string {
	l, ok := m.run.selected()
	if _, noteW := m.run.widths(w); !ok || displayWidth(l.note) <= noteW {
		return ""
	}
	return " " + m.st.runStyle(l.status).Render(truncate(l.note, w-2))
}

// runTotals is the last line: how many passed and failed, and how long it
// took: the requests alone while the run goes on, then all of it.
func (m Model) runTotals(w int) string {
	t, took := m.run.totals, m.run.spent
	if end := m.run.end; end != nil && end.err == nil {
		t, took = end.totals, end.totals.Duration
	}
	right := core.FormatDuration(took)
	return " " + fit(t.String(), w-displayWidth(right)-3) + " " + m.st.dim.Render(right)
}
