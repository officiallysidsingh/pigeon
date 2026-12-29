package tui

import (
	"errors"
	"path/filepath"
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

// runFake is the sample workspace with two environments and a data file of
// three rows.
func runFake() *fakeBackend {
	f := withEnvs(sampleFake(), "local", "staging")
	f.rows = make([]engine.Row, 3)
	return f
}

// choosing opens the choices for the collection orders-api of f, which has
// three requests.
func choosing(t *testing.T, f *fakeBackend) Model {
	t.Helper()
	m := press(t, selectRef(t, plain(t, f), "orders-api"), "R")
	formOf(t, m)
	return m
}

func formOf(t *testing.T, m Model) runForm {
	t.Helper()
	d, ok := m.dlg.(runForm)
	require.True(t, ok, "the choices are open, not %T", m.dlg)
	return d
}

// dialogRows are the rows of the open dialog's box, without its border.
func dialogRows(m Model) []string {
	box := m.dialogBox()
	out := make([]string, 0, len(box))
	for _, l := range box[1 : len(box)-1] {
		out = append(out, trimRight(strings.Trim(l, "│")))
	}
	return out
}

func TestRunFormShowsTheChoices(t *testing.T) {
	f := runFake()
	f.cfg.Environment = "staging"
	m := choosing(t, f)
	assert.Contains(t, m.dialogBox()[0], `─ Run "orders-api" ─`)
	assert.Equal(t, []string{
		"",
		"   Requests        3",
		" > Environment     staging",
		"   Iterations      1",
		"   Data file       none",
		"   Delay           none",
		"   On a failure    [go on]  stop",
		"",
		" ↑/↓ move · ←/→ change · ctrl+s run · esc cancel",
	}, dialogRows(m))
	assert.Empty(t, f.runs, "nothing runs until it is asked for")

	folder := press(t, selectRef(t, plain(t, runFake()), "orders-api/v1"), "R")
	assert.Contains(t, view(folder), `Run "v1"`)
	assert.Contains(t, view(folder), "Requests        1")
	inside := press(t, selectRef(t, plain(t, runFake()), "orders-api/v1/get-order"), "R")
	assert.Contains(t, view(inside), `Run "v1"`, "a request stands for the folder it is in")
	nothing := press(t, plain(t, newFake()), "R")
	assert.Nil(t, nothing.dlg)
	assert.Contains(t, footer(nothing), "Nothing is selected.")
}

func TestRunForm(t *testing.T) {
	home := tree(t)
	f := runFake()
	m := choosing(t, f)
	assert.Equal(t, "", formOf(t, m).env)
	m = press(t, m, "right", "right")
	assert.Equal(t, "staging", formOf(t, m).env)
	m = press(t, m, "right", "left", "left", "enter")
	assert.Equal(t, "staging", formOf(t, m).env)

	assert.Equal(t, m.dlg, send(t, m, tea.PasteMsg{Content: "1"}).m.dlg, "nothing is being typed")
	m = press(t, m, "down", "enter")
	assert.True(t, m.typing())
	require.NotNil(t, m.View().Cursor)
	m = send(t, press(t, m, "ctrl+u"), tea.PasteMsg{Content: "1"}).m
	m = press(t, m, "2", "enter")
	assert.Equal(t, 12, formOf(t, m).iterations)
	assert.Nil(t, m.View().Cursor)
	assert.Equal(t, 12, formOf(t, press(t, m, "enter", "5", "esc")).iterations, "esc leaves it as it was")

	m = press(t, m, "down", "enter")
	require.IsType(t, fileBrowser{}, m.dlg)
	m = press(t, markOn(t, m, "a.txt"), "enter")
	assert.Equal(t, filepath.Join(home, "a.txt"), formOf(t, m).data)
	assert.Contains(t, view(m), "> Data file       a.txt (3 rows)")
	assert.Equal(t, formOf(t, m), formOf(t, press(t, m, "enter", "esc")), "closing the browser changes nothing")
	assert.Contains(t, view(press(t, m, "x")), "> Data file       none")

	m = press(t, m, "down", "enter", "2", "s", "enter")
	assert.Equal(t, 2*time.Second, formOf(t, m).delay)
	assert.Contains(t, view(m), "> Delay           2s")
	assert.Zero(t, formOf(t, press(t, m, "enter", "ctrl+u", "enter")).delay, "blank is none")
	m = press(t, m, "down", "enter")
	assert.Contains(t, view(m), "> On a failure    go on  [stop]")
	assert.False(t, formOf(t, press(t, m, "space")).bail)
	assert.Equal(t, m.dlg, press(t, m, "down", "x", "z").dlg, "it is the last, and other keys do nothing")
	assert.Equal(t, runEnv, formOf(t, press(t, m, "k", "up", "up", "up", "up", "up")).field)

	m = press(t, m, "ctrl+s")
	assert.Nil(t, m.dlg)
	require.Len(t, f.runs, 1)
	assert.Equal(t, engine.RunOptions{Env: "staging", Iterations: 12, Rows: f.rows, Delay: 2 * time.Second, Bail: true}, f.runs[0].options)
	assert.Equal(t, store.Ref("orders-api"), f.runs[0].plan.Ref)
}

func TestRunFormRefusesWrongValues(t *testing.T) {
	f := runFake()
	m := press(t, choosing(t, f), "down")
	for _, typed := range []string{"0", "x", "1000001", ""} {
		bad := press(t, m, "enter", "ctrl+u")
		bad = typeText(t, bad, typed)
		for _, key := range []string{"enter", "ctrl+s"} {
			after := press(t, bad, key)
			assert.Contains(t, view(after), "Use a whole number from 1 to 1000000", typed)
			assert.True(t, formOf(t, after).editing, typed)
			assert.Equal(t, 1, formOf(t, press(t, after, "esc")).iterations)
			assert.NotContains(t, view(press(t, after, "1")), "Use a whole number", "typing takes the words away")
		}
	}
	m = press(t, m, "down", "down", "enter")
	for _, typed := range []string{"-1s", "5"} {
		assert.Contains(t, view(press(t, typeText(t, m, typed), "enter")), notADuration, typed)
	}
	assert.Empty(t, f.runs)
	press(t, m, "1", "s", "ctrl+s")
	require.Len(t, f.runs, 1)
	assert.Equal(t, time.Second, f.runs[0].options.Delay, "ctrl+s takes what is typed")
}

func TestRunFormEsc(t *testing.T) {
	f := runFake()
	m := choosing(t, f)
	assert.Nil(t, press(t, m, "esc").dlg)
	assert.Nil(t, press(t, m, "down", "enter", "esc", "esc").dlg)

	// closed while the files are read, nothing runs
	next, read := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	assert.Contains(t, view(m), "Reading the files…")
	assert.Equal(t, m.dlg, press(t, m, "down", "ctrl+s").dlg, "only esc works meanwhile")
	m = settle(t, press(t, m, "esc"), read).m
	assert.Empty(t, f.runs)
	assert.False(t, m.run.on)
}

func TestRunFormSaysWhatIsWrong(t *testing.T) {
	f := runFake()
	f.fail["Plan"] = errors.New("orders-api/a.yaml, line 3: \x1b[31mnot YAML " + strings.Repeat("words ", 60))
	m := choosing(t, f)
	assert.Contains(t, view(m), "orders-api/a.yaml, line 3:")
	assertSafe(t, view(m), false, "plan")
	m = press(t, m, "ctrl+s")
	formOf(t, m)
	assert.Contains(t, footer(m), "orders-api/a.yaml, line 3:")

	f = runFake()
	must(f.CreateCollection("bare"))
	m = press(t, selectRef(t, plain(t, f), "bare"), "R", "ctrl+s")
	formOf(t, m)
	assert.Contains(t, view(m), "Requests        none")
	assert.Contains(t, footer(m), "There is no request to send here")

	f = runFake()
	f.fail["Environments"] = errors.New("no list")
	f.cfg.Environment = "staging"
	m = start(t, Options{Backend: f, NoColor: true}, 80, 24)
	m.env = "staging"
	m = press(t, selectRef(t, m, "orders-api"), "R")
	assert.Contains(t, view(m), "no list")
	assert.Equal(t, "staging", formOf(t, press(t, m, "enter")).env, "there is nothing to change it to")
	press(t, m, "ctrl+s")
	assert.Len(t, f.runs, 1, "the one there is still works")
	assert.Empty(t, f.fail["LoadEnvironment"])
}

// TestRunFormReadsAgain: what is wrong once ctrl+s has read the files again
// is said beside what it is about, and nothing runs.
func TestRunFormReadsAgain(t *testing.T) {
	tree(t)
	for name, tt := range map[string]struct {
		method, keys string
		want         string
	}{
		"plan":        {"Plan", "", "broken file"},
		"environment": {"LoadEnvironment", "right", "broken file"},
		"data":        {"ReadData", "", "broken file"},
	} {
		f := runFake()
		m := choosing(t, f)
		if tt.keys != "" {
			m = press(t, m, tt.keys)
		}
		if name == "data" {
			m = press(t, markOn(t, press(t, m, "down", "down", "enter"), "a.txt"), "enter")
		}
		f.fail[tt.method] = errors.New("broken file")
		m = press(t, m, "ctrl+s")
		assert.Contains(t, strings.Join(dialogRows(m), "\n"), tt.want, name)
		assert.Contains(t, footer(m), tt.want, name)
		assert.Empty(t, f.runs, name)
		delete(f.fail, tt.method)
		press(t, m, "ctrl+s")
		assert.Len(t, f.runs, 1, name)
	}
	f := runFake()
	m := press(t, choosing(t, f), "right")
	f.envs = nil
	m = press(t, m, "ctrl+s")
	assert.Contains(t, footer(m), `environment "local" not found`)
}

func TestRunFormPicksABadDataFile(t *testing.T) {
	tree(t)
	f := runFake()
	f.fail["ReadData"] = errors.New("a.txt: use a .csv or .json file")
	m := press(t, choosing(t, f), "down", "down", "enter")
	m = press(t, markOn(t, m, "a.txt"), "enter")
	assert.Contains(t, view(m), "> Data file       a.txt")
	assert.Contains(t, view(m), "use a .csv or .json file")
	assert.NotContains(t, view(press(t, m, "x")), "use a .csv")

	// one row, and an answer for a file that was cleared meanwhile
	f = runFake()
	f.rows = f.rows[:1]
	m = markOn(t, press(t, choosing(t, f), "down", "down", "enter"), "a.txt")
	next, read := m.Update(keyMsg("enter"))
	assert.Contains(t, view(next.(Model)), "a.txt (reading…)")
	assert.Contains(t, view(settle(t, next.(Model), read).m), "a.txt (1 row)")
	assert.Contains(t, view(settle(t, press(t, next.(Model), "x"), read).m), "> Data file       none")
}

// TestRunFormHearsBackWhileBrowsing: the number of requests may arrive while
// the file browser is over the choices.
func TestRunFormHearsBackWhileBrowsing(t *testing.T) {
	tree(t)
	next, read := selectRef(t, plain(t, runFake()), "orders-api").Update(keyMsg("R"))
	m := next.(Model)
	assert.Contains(t, view(m), "Requests        …")
	m = press(t, m, "down", "down", "enter")
	m = press(t, settle(t, m, read).m, "esc")
	assert.Contains(t, view(m), "Requests        3")
	late := press(t, m, "esc")
	assert.Nil(t, settle(t, late, read).m.dlg, "and one for choices that were closed is dropped")
}

func TestRunFormLeavesTheEnvironmentAlone(t *testing.T) {
	f := runFake()
	m := press(t, choosing(t, f), "right", "ctrl+s")
	assert.Equal(t, "local", f.runs[0].options.Env)
	assert.Empty(t, m.env)
	assert.Empty(t, f.cfg.Environment)
}

func TestRunFormSavesFirst(t *testing.T) {
	f := runFake()
	m := setURL(t, openREST(t, f, "orders-api/list-orders"), "https://example.test/new")
	press(t, m, "shift+tab", "R", "ctrl+s")
	assert.Equal(t, "https://example.test/new", f.reqs["orders-api/list-orders"].REST.URL)
	assert.Len(t, f.runs, 1)

	// closed while it saves, nothing runs
	f = runFake()
	m = setURL(t, openREST(t, f, "orders-api/list-orders"), "https://example.test/new")
	next, save := press(t, m, "shift+tab", "R").Update(keyMsg("ctrl+s"))
	busy := next.(Model)
	again := press(t, busy, "esc", "R", "ctrl+s")
	assert.Contains(t, footer(again), "Another change is still running")
	formOf(t, again)
	settle(t, press(t, busy, "esc"), save)
	assert.Empty(t, f.runs)

	// edits that cannot be saved
	m = press(t, clearMethod(t, openREST(t, runFake(), "orders-api/list-orders")), "shift+tab", "R", "ctrl+s")
	formOf(t, m)
	assert.Contains(t, footer(m), "The method cannot be empty")
}

// TestRunFormWhenTheSaveFails: the choices are there to try again.
func TestRunFormWhenTheSaveFails(t *testing.T) {
	f := runFake()
	m := setURL(t, openREST(t, f, "orders-api/list-orders"), "https://example.test/new")
	f.fail["SaveRequest"] = errors.New("disk full")
	m = press(t, m, "shift+tab", "R", "ctrl+s")
	assert.False(t, formOf(t, m).starting)
	assert.Contains(t, footer(m), "disk full")
	delete(f.fail, "SaveRequest")
	press(t, m, "ctrl+s")
	assert.Len(t, f.runs, 1)
}

func TestRunFormAsksAboutAStream(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	m, read := openStream(t, f)
	m = press(t, m, "tab", "R", "down", "enter", "2", "ctrl+s")
	require.IsType(t, leaveDialog{}, m.dlg)
	back := press(t, m, "n")
	assert.Equal(t, 12, formOf(t, back).iterations, "the choices are kept")

	m = press(t, m, "y")
	res := settle(t, m, read)
	assert.True(t, s.cancelled)
	require.Len(t, f.runs, 1)
	assert.Equal(t, 12, f.runs[0].options.Iterations)
	assert.True(t, res.m.run.on)
}

// TestRunFormWhileAStreamFinishes: the run waits for a stream that is
// closing, unless the choices are closed meanwhile.
func TestRunFormWhileAStreamFinishes(t *testing.T) {
	for _, closed := range []bool{false, true} {
		s := newFakeStream()
		f := streamFake("Count", s)
		m, read := openStream(t, f)
		m = press(t, m, "tab", "R")
		m.resp.stream.phase = streamClosing
		m = press(t, m, "ctrl+s")
		formOf(t, m)
		if closed {
			m = press(t, m, "esc")
		}
		s.end(core.Result{Kind: core.KindGRPC, Err: "cancelled"})
		settle(t, m, read)
		assert.Equal(t, !closed, len(f.runs) == 1)
	}
}

func TestRunFormResizes(t *testing.T) {
	m := press(t, choosing(t, runFake()), "down", "enter")
	m = send(t, m, windowSize(200, 60)).m
	m = send(t, m, windowSize(80, 24)).m
	assert.Contains(t, view(m), "> Iterations")
	require.NotNil(t, m.View().Cursor)
	line := []rune(lines(m)[m.View().Cursor.Y])
	assert.Equal(t, '1', line[m.View().Cursor.X-1], "the cursor is after the text")
}

func TestGoldenRunForm(t *testing.T) {
	m := send(t, choosing(t, runFake()), windowSize(80, 24)).m
	teatest.RequireEqualOutput(t, []byte(view(m)))
}
