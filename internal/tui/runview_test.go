package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// running starts a run of orders-api, which has three requests, after the
// keys pressed in its choices.
func running(t *testing.T, f *fakeBackend, keys ...string) Model {
	t.Helper()
	m := press(t, choosing(t, f), append(keys, "ctrl+s")...)
	require.True(t, m.run.on)
	return m
}

// deliver gives m what the last run of f has to say: lines and, when end is
// set, that it has ended.
func deliver(t *testing.T, m Model, f *fakeBackend, end *runEnd, lines ...runLine) result {
	t.Helper()
	r := f.runs[len(f.runs)-1]
	r.lines, r.end = lines, end
	return settle(t, m, nextOf(r, m.run.gen))
}

// withID is a history of one entry, called id.
func withID(id string) []core.HistoryEntry {
	e := tokenEntry()
	e.ID = id
	return []core.HistoryEntry{e}
}

// lineAt is a result of request i of orders-api, in the order they run.
func lineAt(i int, status engine.RunStatus) runLine {
	refs := []store.Ref{"orders-api/v1/get-order", "orders-api/list-orders", "orders-api/create-order"}
	l := runLine{iteration: 1 + i/3, ref: refs[i%3], status: status, code: "200", duration: 48 * time.Millisecond, entry: fmt.Sprintf("id%d", i)}
	switch status {
	case engine.RunPassed:
		l.note = "2 checks"
	case engine.RunFailed:
		l.note = "1 check failed"
	case engine.RunUnsent:
		l.code, l.duration, l.entry, l.note = "", 0, "", "Not sent: No value for {{path}}."
	case engine.RunStopped:
		l.code, l.note = "", "Cancelled after 48ms."
	}
	return l
}

func passes(from, to int) []runLine {
	var out []runLine
	for i := from; i < to; i++ {
		out = append(out, lineAt(i, engine.RunPassed))
	}
	return out
}

func focusSidebar(m Model) Model {
	m.focus = PaneSidebar
	return m
}

// runBody is the text inside the frame of the results.
func runBody(m Model) []string {
	all := lines(m)
	var out []string
	for _, l := range all[2 : len(all)-2] {
		out = append(out, trimRight(strings.Trim(l, "│")))
	}
	return out
}

func markedLine(m Model) string {
	for _, l := range runBody(m) {
		if strings.HasPrefix(l, " > ") {
			return l
		}
	}
	return ""
}

func TestRunViewShowsResults(t *testing.T) {
	f := runFake()
	f.cfg.Environment = "staging"
	m := running(t, f)
	assert.Contains(t, lines(m)[1], "─ Run · orders-api · staging ─")
	assert.Contains(t, lines(m)[1], " 0 of 3 ")
	assert.Equal(t, "   ...   v1/get-order", runBody(m)[0], "the one being sent")
	m = deliver(t, m, f, nil, lineAt(0, engine.RunPassed), lineAt(1, engine.RunFailed)).m
	assert.Contains(t, lines(m)[1], " 2 of 3 ")
	body := runBody(m)
	assert.Equal(t, []string{
		"   PASS  v1/get-order  200     48ms  2 checks",
		" > FAIL  list-orders   200     48ms  1 check failed",
		"   ...   create-order",
	}, body[:3])
	assert.Equal(t, " 1 passed, 1 failed", trimRight(body[len(body)-1][:40]))
	assert.True(t, strings.HasSuffix(body[len(body)-1], " 96ms"))
	assert.Equal(t, "ctrl+x stop  enter open  f failures  esc close  ? help", footerNote(m))

	end := &runEnd{totals: engine.RunTotals{Requests: 3, Passed: 1, Failed: 2, Duration: 1200 * time.Millisecond}}
	m = deliver(t, m, f, end, lineAt(2, engine.RunUnsent)).m
	body = runBody(m)
	assert.Equal(t, " > ERR   create-order                Not sent: No value for {{path}}.", body[2])
	assert.Equal(t, " 1 passed, 2 failed", trimRight(body[len(body)-1][:40]))
	assert.True(t, strings.HasSuffix(body[len(body)-1], " 1.2s"))
	assert.Equal(t, "enter open  f failures  r again  esc close  ? help", footerNote(m))
	assert.Nil(t, press(t, m, "esc").dlg)
	assert.False(t, press(t, m, "esc").run.kept, "the results are gone")
	assert.Contains(t, view(press(t, m, "q")), "Collections")
}

func TestRunViewFollows(t *testing.T) {
	f := runFake()
	m := running(t, f, "down", "enter", "0", "0", "enter")
	m = deliver(t, m, f, nil, passes(0, 60)...).m
	newest := func(m Model) int { return m.run.sel }
	assert.Equal(t, 59, newest(m))
	m = press(t, m, "up")
	assert.Equal(t, 58, newest(m))
	m = deliver(t, m, f, nil, passes(60, 70)...).m
	assert.Equal(t, 58, newest(m), "it stays where it was moved")
	assert.Equal(t, 69, newest(press(t, m, "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")))
	m = press(t, m, "G")
	m = deliver(t, m, f, nil, passes(70, 80)...).m
	assert.Equal(t, 79, newest(m), "and follows again after G")
	assert.NotEmpty(t, markedLine(m))
	top := press(t, m, "g")
	assert.Equal(t, 0, newest(top))
	assert.NotEmpty(t, markedLine(top))
	assert.Equal(t, 0, newest(press(t, top, "up", "pgup")))
	paged := press(t, top, "pgdown")
	assert.Greater(t, newest(paged), 10)
	assert.NotEmpty(t, markedLine(paged))
	assert.Less(t, newest(press(t, paged, "pgup")), 3)
}

func TestRunViewOnlyFailures(t *testing.T) {
	f := runFake()
	m := running(t, f, "down", "enter", "0", "enter")
	m = press(t, m, "f")
	assert.Contains(t, view(m), "Nothing has failed so far.")
	m = deliver(t, m, f, nil, lineAt(0, engine.RunPassed), lineAt(1, engine.RunPassed)).m
	assert.Contains(t, view(m), "Nothing has failed so far.")
	assert.NotContains(t, m.hints(), "enter open")
	assert.Equal(t, m.run.sel, press(t, m, "up", "down", "g", "pgdown", "enter").run.sel, "there is nothing to select")
	m = press(t, m, "f", "g", "f")
	m = deliver(t, m, f, nil, lineAt(2, engine.RunPassed), lineAt(3, engine.RunFailed), lineAt(4, engine.RunUnsent)).m
	assert.Contains(t, markedLine(m), "v1/get-order", "the first failure is selected when what was selected is hidden")
	assert.NotContains(t, view(m), "PASS")
	assert.Contains(t, view(m), "Iteration 2 of 10")
	assert.NotContains(t, view(m), "Iteration 1 of 10")
	assert.Contains(t, m.hints(), "f all")
	assert.Equal(t, 0, press(t, m, "f").run.sel, "the selection is back where it was")
	assert.Contains(t, markedLine(press(t, m, "down", "f")), "list-orders")
	m = deliver(t, press(t, m, "G"), f, nil, lineAt(5, engine.RunError), lineAt(6, engine.RunPassed)).m
	assert.Contains(t, markedLine(m), "create-order", "the newest failure is followed")

	f = runFake()
	m = press(t, deliver(t, running(t, f), f, &runEnd{totals: engine.RunTotals{Requests: 3, Passed: 3}}, passes(0, 3)...).m, "f")
	assert.Contains(t, view(m), "Nothing failed.")
}

func TestRunViewHeadings(t *testing.T) {
	tree(t)
	f := runFake()
	m := choosing(t, f)
	m = press(t, markOn(t, press(t, m, "down", "enter", "ctrl+u", "2", "enter", "down", "enter"), "a.txt"), "enter", "ctrl+s")
	assert.Contains(t, lines(m)[1], " 0 of 18 ")
	assert.Equal(t, []string{" Iteration 1 of 2, row 1 of 3", "   ...   v1/get-order"}, runBody(m)[:2])
	all := passes(0, 3)
	for i := range all {
		all[i].row = 1
	}
	m = deliver(t, m, f, nil, all...).m
	body := runBody(m)
	assert.Equal(t, []string{"", " Iteration 1 of 2, row 2 of 3", "   ...   v1/get-order"}, body[4:7])
	assert.Equal(t, " Iteration 1 of 2, row 1 of 3", body[0])
	assert.Contains(t, body[1], "PASS")
}

func TestRunViewDraws(t *testing.T) {
	f := runFake()
	must(f.CreateRequest("orders-api", restReq(strings.Repeat("long ", 20), "GET", "")))
	m := running(t, f)
	long := lineAt(1, engine.RunError)
	long.ref, long.code, long.note = store.Ref("orders-api/"+strings.Repeat("long-", 20)), "", "Failed: "+strings.Repeat("words ", 40)
	m = deliver(t, m, f, nil, lineAt(0, engine.RunPassed), long,
		runLine{ref: "orders-api/x", status: engine.RunSkipped, note: "no messages to send"}, lineAt(0, engine.RunStopped)).m
	for _, size := range [][2]int{{80, 24}, {100, 30}, {160, 50}} {
		at := send(t, m, windowSize(size[0], size[1])).m
		for _, l := range lines(at) {
			assert.Equal(t, size[0], displayWidth(l), "%v %q", size, l)
		}
		assert.Equal(t, size[0] > 100, strings.Contains(view(at), "2 checks"), "%v: the note goes first", size)
		for _, want := range []string{"PASS", "ERR ", "SKIP", "STOP", "200"} {
			assert.Contains(t, view(at), want, "%v", size)
		}
		body := runBody(press(t, at, "g", "down"))
		assert.Contains(t, body[len(body)-2], "Failed: words", "what is cut is whole above the totals")
	}
	small := send(t, m, windowSize(60, 20)).m
	assert.Contains(t, view(small), "pigeon needs a window")
	assert.Equal(t, view(m), view(send(t, small, windowSize(m.width, m.height)).m))
}

func TestRunViewIsDrawnSafely(t *testing.T) {
	f := hostileFake()
	m := running(t, f)
	assertSafe(t, view(m), false, "the title")
	l := lineAt(0, engine.RunFailed)
	l.ref = "orders-api/" + store.Ref(hostile)
	assertSafe(t, view(deliver(t, m, f, nil, l).m), false, "a line")
}

func TestRunStops(t *testing.T) {
	f := runFake()
	m := deliver(t, running(t, f), f, nil, lineAt(0, engine.RunPassed)).m
	stopped := &runEnd{totals: engine.RunTotals{Requests: 3, Passed: 1, Stopped: 1, NotRun: 1, Cancelled: true}}
	at := press(t, m, "ctrl+x")
	require.Error(t, f.runs[0].ctx.Err())
	assert.Contains(t, footer(at), "stopping the run…")
	at = deliver(t, at, f, stopped, lineAt(1, engine.RunStopped)).m
	assert.True(t, at.run.on, "the results stay")
	assert.Contains(t, view(at), "1 passed, 1 stopped, 1 not run")
	assert.NotContains(t, view(at), "...")
	assert.Equal(t, view(at), view(press(t, at, "ctrl+x")), "there is nothing left to stop")

	for _, key := range []string{"esc", "q"} {
		f = runFake()
		m = running(t, f)
		asked := press(t, m, key)
		assert.Contains(t, view(asked), "Stop the run?")
		assert.False(t, asked.typing())
		for _, no := range []string{"n", "esc"} {
			back := press(t, asked, no)
			assert.Nil(t, back.dlg)
			assert.True(t, back.run.on)
			require.NoError(t, f.runs[0].ctx.Err())
		}
		ended := deliver(t, asked, f, stopped).m
		assert.True(t, press(t, ended, "y").run.on, "it ended while the question was open")
		small := send(t, asked, windowSize(60, 20)).m
		assert.Contains(t, view(small), "Stop the run?")
		at = press(t, small, "y")
		require.Error(t, f.runs[0].ctx.Err())
		assert.True(t, at.run.on)
	}
}

func TestQuitDuringARun(t *testing.T) {
	for name, keys := range map[string][]string{"from the results": {"ctrl+c"}, "while an entry is shown": {"enter", "q"}} {
		f := runFake()
		f.history = withID("id0")
		m := deliver(t, running(t, f), f, nil, lineAt(0, engine.RunPassed)).m
		m = press(t, m, keys...)
		assert.Contains(t, view(m), "A run is going on. Stop it and quit?", name)
		require.NoError(t, f.runs[0].ctx.Err(), name)
		assert.Nil(t, press(t, m, "n").dlg, name)
		res := send(t, m, keyMsg("y"))
		assert.False(t, res.quit, "%s: what is being sent is recorded first", name)
		again := send(t, res.m, keyMsg("ctrl+c"))
		assert.Nil(t, again.m.dlg, "%s: it was asked already", name)
		assert.False(t, again.quit, name)
		require.Error(t, f.runs[0].ctx.Err(), name)
		res = deliver(t, res.m, f, &runEnd{}, lineAt(1, engine.RunStopped))
		assert.True(t, res.quit, name)
	}

	// it ended while the question was open
	f := runFake()
	m := press(t, running(t, f), "ctrl+c")
	m = deliver(t, m, f, &runEnd{}, passes(0, 3)...).m
	assert.True(t, send(t, m, keyMsg("y")).quit)
	m = press(t, m, "n")
	asksToQuit(t, press(t, m, "ctrl+c"))
}

func TestRunAgain(t *testing.T) {
	tree(t)
	f := runFake()
	m := press(t, markOn(t, press(t, choosing(t, f), "right", "down", "down", "enter"), "a.txt"), "enter", "ctrl+s")
	assert.Equal(t, view(m), view(press(t, m, "r")), "not while it runs")
	old := f.runs[0]
	late := nextOf(old, m.run.gen)
	m = deliver(t, m, f, &runEnd{}, passes(0, 9)...).m
	f.rows = f.rows[:2]
	f.calls = nil
	m = press(t, m, "f", "r")
	require.Len(t, f.runs, 2)
	assert.Contains(t, f.calls, "Plan orders-api")
	assert.Len(t, f.runs[1].options.Rows, 2, "the file is read again")
	assert.Equal(t, "local", f.runs[1].options.Env)
	assert.Contains(t, lines(m)[1], " 0 of 6 ")
	old.lines = passes(0, 1)
	m = settle(t, m, late).m
	assert.Contains(t, lines(m)[1], " 0 of 6 ", "a late result of the run before is dropped")

	// what cannot be read leaves the results as they are
	m = deliver(t, m, f, &runEnd{}, passes(0, 6)...).m
	f.fail["ReadData"] = errors.New("a.txt: gone")
	m = press(t, m, "r")
	assert.Contains(t, footer(m), "a.txt: gone")
	assert.Len(t, f.runs, 2)
	assert.True(t, m.run.on)

	// closed while the files are read
	delete(f.fail, "ReadData")
	next, read := m.Update(keyMsg("r"))
	assert.Contains(t, footer(next.(Model)), "Reading the files…")
	assert.Equal(t, view(next.(Model)), view(press(t, next.(Model), "r")))
	m = settle(t, press(t, next.(Model), "esc"), read).m
	assert.Len(t, f.runs, 2)
	assert.False(t, m.run.on)
}

func TestRunThatCannotStart(t *testing.T) {
	f := runFake()
	m := running(t, f)
	m = deliver(t, m, f, &runEnd{err: errors.New(`environment "staging" not found`)}).m
	assert.Contains(t, footer(m), `environment "staging" not found`)
	assert.Contains(t, view(m), "Nothing was sent.")
	assert.False(t, m.run.going())
}

func TestHeaderShowsTheRun(t *testing.T) {
	f := runFake()
	f.history = withID("id0")
	m := deliver(t, running(t, f), f, nil, lineAt(0, engine.RunPassed)).m
	assert.NotContains(t, header(m), "run 1 of 3", "the results say so themselves")
	m = press(t, m, "enter")
	assert.Contains(t, header(m), "run 1 of 3")
	m = deliver(t, m, f, nil, lineAt(1, engine.RunPassed)).m
	assert.Contains(t, header(m), "run 2 of 3")
	m = deliver(t, m, f, &runEnd{}, lineAt(2, engine.RunPassed)).m
	assert.NotContains(t, header(m), "run 3")
	narrow := press(t, send(t, running(t, f), windowSize(80, 24)).m, "ctrl+x")
	assert.Len(t, lines(narrow), 24)
}

// TestRunKeysTakeOverFields: a field that was open when the results came
// does not get their keys.
func TestRunKeysTakeOverFields(t *testing.T) {
	f := runFake()
	m := press(t, running(t, f), "/", "x")
	assert.False(t, m.filtering)
	m.filtering, m.filterField = true, newField(m.st, "/", "", 10)
	assert.False(t, m.typing())
	assert.Nil(t, m.View().Cursor)
	assert.Equal(t, m.filterField.Value(), send(t, m, tea.PasteMsg{Content: "x"}).m.filterField.Value())
	assert.True(t, press(t, m, "f").run.failures)
	for _, k := range []string{"tab", "shift+tab", "ctrl+s", "ctrl+d", "ctrl+e", "H"} {
		assert.Equal(t, view(m), view(press(t, m, k)), k)
	}
}

func TestGoldenRun(t *testing.T) {
	f := runFake()
	m := send(t, running(t, f, "down", "enter", "ctrl+u", "2", "enter"), windowSize(80, 24)).m
	m = deliver(t, m, f, nil, lineAt(0, engine.RunPassed), lineAt(1, engine.RunFailed), lineAt(2, engine.RunUnsent),
		lineAt(3, engine.RunPassed)).m
	teatest.RequireEqualOutput(t, []byte(view(m)))
}

func TestOpenAResult(t *testing.T) {
	f := runFake()
	f.history = withID("id1")
	m := deliver(t, running(t, f), f, nil, lineAt(0, engine.RunPassed), lineAt(1, engine.RunFailed), lineAt(2, engine.RunUnsent)).m
	m = press(t, m, "up", "f", "enter")
	assert.False(t, m.run.on)
	assert.Equal(t, PaneResponse, m.focus)
	assert.Contains(t, requestTop(m), "History · Create order")
	assert.Contains(t, responseTop(m), "201 Created")
	assert.Contains(t, m.hints(), "H back")
	back := press(t, deliver(t, m, f, nil, passes(3, 6)...).m, "H")
	assert.True(t, back.run.on, "H goes back to the results")
	assert.False(t, back.hist.on, "not to the history")
	assert.True(t, back.run.failures)
	assert.Equal(t, 1, back.run.sel)
	assert.Len(t, back.run.lines, 6, "which went on meanwhile")

	// another request opened, and R from anywhere while it runs
	away := press(t, m, "o")
	assert.False(t, away.viewingHistory())
	away = press(t, selectRef(t, focusSidebar(away), "go-notify"), "R")
	assert.True(t, away.run.on)

	// once it has ended, R goes back to it from its own container
	ended := focusSidebar(deliver(t, m, f, &runEnd{}).m)
	assert.True(t, press(t, selectRef(t, ended, "orders-api/list-orders"), "R").run.on)
	formOf(t, press(t, selectRef(t, ended, "go-notify"), "R"))
	assert.True(t, press(t, ended, "tab", "H").run.on)

	// the history shows its own entries, and H there goes back to it
	hist := press(t, ended, "H", "enter", "tab", "H")
	assert.True(t, hist.hist.on)
	assert.False(t, hist.run.on)
}

// TestClosingTheResultsGoesBackToTheSidebar, where the run was started,
// though a result was opened with the response filling the window.
func TestClosingTheResultsGoesBackToTheSidebar(t *testing.T) {
	f := runFake()
	f.history = withID("id0")
	m := press(t, deliver(t, running(t, f), f, &runEnd{}, lineAt(0, engine.RunPassed)).m, "enter", "z", "H", "esc")
	assert.Equal(t, PaneSidebar, m.focus)
	assert.Contains(t, lines(m)[1], "▶ Collections")
	formOf(t, press(t, m, "R"))
}

func TestOpenAResultWithoutAnEntry(t *testing.T) {
	f := runFake()
	m := deliver(t, running(t, f), f, nil, lineAt(0, engine.RunPassed), lineAt(1, engine.RunUnsent)).m
	at := press(t, m, "enter")
	assert.True(t, at.run.on)
	assert.Contains(t, footer(at), "Not sent: No value for {{path}}.")
	at = press(t, m, "up", "enter")
	assert.Contains(t, footer(at), "Its history entry was deleted")
	f.fail["HistoryEntry"] = errors.New("1 file cannot be read")
	assert.Contains(t, footer(press(t, m, "up", "enter")), "1 file cannot be read")

	l := lineAt(2, engine.RunPassed)
	l.entry, l.unsaved = "", "disk full"
	at = press(t, deliver(t, m, f, nil, l).m, "enter")
	assert.Contains(t, footer(at), "It could not be written to the history: disk full")
}

func TestOpenAResultLeavesWhatIsOpen(t *testing.T) {
	f := runFake()
	f.history = withID("id0")
	m := deliver(t, running(t, f), f, nil, lineAt(0, engine.RunPassed)).m
	next, read := m.Update(keyMsg("enter"))
	m = next.(Model)
	gone := settle(t, press(t, m, "esc", "y", "down"), read).m
	assert.True(t, gone.viewingHistory())
	// closed while the entry is read
	ended := deliver(t, m, f, &runEnd{}).m
	closed := settle(t, press(t, ended, "esc"), read).m
	assert.False(t, closed.viewingHistory())

	// an open stream is asked about
	s := newFakeStream()
	f = streamFake("Count", s)
	f.history = withID("id0")
	m, events := openStream(t, f)
	m, _ = m.startRun(runReadyMsg{choices: runChoices{ref: "orders-api", iterations: 1}, plan: engine.Plan{Ref: "orders-api", Requests: []store.Ref{"orders-api/list-orders"}}})
	m = deliver(t, m, f, &runEnd{}, lineAt(0, engine.RunPassed)).m
	for _, key := range []string{"enter", "r"} {
		assert.IsType(t, leaveDialog{}, press(t, m, key).dlg, key)
	}
	m = settle(t, press(t, m, "enter", "y"), events).m
	assert.True(t, m.viewingHistory())
	assert.True(t, s.cancelled)
}
