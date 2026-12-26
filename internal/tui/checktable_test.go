package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

const createOrder = store.Ref("orders-api/create-order")

// testsTabOf opens a request with the checks and captures in a window of
// the size, on the bar of its Tests tab.
func testsTabOf(t *testing.T, kind core.Kind, w, h int, checks []core.Check, captures []core.Capture) Model {
	t.Helper()
	f, ref := sampleFake(), createOrder
	if kind == core.KindGRPC {
		f, ref = grpcFake(), notifyRef
	}
	r := f.reqs[ref]
	r.Expect, r.Capture = checks, captures
	f.reqs[ref] = r
	m := start(t, Options{Backend: f, NoColor: true}, w, h)
	m = press(t, selectRef(t, m, ref), "enter", "tab", "down", "[")
	require.Equal(t, "Tests", m.open.ed.tabs()[m.open.ed.tab].name)
	require.Equal(t, stopTabs, m.open.ed.at().kind)
	return m
}

func sampleTests() ([]core.Check, []core.Capture) {
	return []core.Check{
		{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "201", Enabled: true},
		{Subject: core.SubjectBody, Where: "$.status", Condition: core.CondExists, Enabled: true},
		{Subject: core.SubjectDuration, Condition: core.CondLessThan, Value: "500ms"},
	}, []core.Capture{
		{Name: "order_id", From: core.SubjectBody, Where: "$.id", Enabled: true},
		{Name: "session", From: core.SubjectHeader, Where: "X-Session", Secret: true, Enabled: true},
	}
}

func TestTestsTabIsDrawn(t *testing.T) {
	checks, captures := sampleTests()
	m := testsTabOf(t, core.KindREST, 80, 24, checks, captures)
	assert.Equal(t, []string{
		"> Body  Params  Headers  Auth  Settings [Tests (4)]",
		"      Check   Where         Condition  Value",
		" [x]  status                equals     201",
		" [x]  body    $.status      exists",
		" [ ]  time                  less than  500ms",
		"      Capture    From    Where                Secret",
		" [x]  order_id   body    $.id                 [ ]",
		" [x]  session    header  X-Session            [x]",
	}, paneLines(m)[1:9])

	// a roomy pane has a blank line between the tables
	m = testsTabOf(t, core.KindREST, 120, 40, checks, captures)
	at := indexOf(paneLines(m), "Capture ")
	assert.Empty(t, paneLines(m)[at-1])
	assert.NotEmpty(t, paneLines(m)[at-2])

	// both empty
	m = testsTabOf(t, core.KindGRPC, 80, 24, nil, nil)
	assert.Equal(t, []string{
		"      Check  Where          Condition  Value",
		" No rows. Press a to add one.",
		"      Capture   From  Where                   Secret",
		" No rows. Press a to add one.",
	}, paneLines(m)[2:6])
}

func indexOf(ls []string, s string) int {
	for i, l := range ls {
		if strings.Contains(l, s) {
			return i
		}
	}
	return -1
}

// TestTestsTabFits draws the widest rows there are in every size, with and
// without colour: no line is cut or too long, and each heading is over its
// cells.
func TestTestsTabFits(t *testing.T) {
	long := strings.Repeat("$.wide.漢字\t", 20)
	for _, kind := range []core.Kind{core.KindREST, core.KindGRPC} {
		var checks []core.Check
		for _, l := range core.Subjects(kind) {
			checks = append(checks, core.Check{Subject: l.Subject, Which: l.Which, Where: long, Condition: core.CondNotExists, Enabled: true},
				core.Check{Subject: l.Subject, Which: l.Which, Condition: core.CondGreaterThan, Value: long, Enabled: true})
		}
		for _, size := range [][2]int{{80, 24}, {100, 30}, {200, 60}} {
			for _, noColor := range []bool{true, false} {
				m := testsTabOf(t, kind, size[0], size[1], checks, []core.Capture{{Name: long, From: core.SubjectHeader, Where: long, Secret: true}})
				m.st = newStyles(noColor)
				for range len(m.open.ed.stops()) {
					for _, l := range lines(m) {
						require.Equal(t, size[0], displayWidth(l), "%v %q", size, l)
					}
					m = press(t, m, "down")
				}
				require.Equal(t, wCaptures, m.open.ed.at().what)
				require.Contains(t, ansiStrip(view(m)), "Secret", "%v", size)
			}
		}
	}
}

func TestTabRowDropsCounts(t *testing.T) {
	f := sampleFake()
	r := f.reqs[createOrder]
	r.REST.Params = []core.Pair{{Name: "a", Enabled: true}, {Name: "b", Enabled: true}}
	r.REST.Headers = r.REST.Params
	r.Expect, r.Capture = sampleTests()
	f.reqs[createOrder] = r
	m := press(t, selectRef(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), createOrder), "enter", "tab")
	for _, want := range []string{
		" [Body]  Params   Headers   Auth   Settings   Tests",
		"  Body  [Params (2)] Headers  Auth  Settings  Tests",
		"  Body  Params [Headers (2)] Auth  Settings  Tests",
		"  Body   Params   Headers  [Auth]  Settings   Tests",
		"  Body   Params   Headers   Auth  [Settings]  Tests",
		"  Body  Params  Headers  Auth  Settings [Tests (4)]",
	} {
		assert.Equal(t, strings.Join(strings.Fields(want), " "), strings.Join(strings.Fields(paneLines(m)[1]), " "))
		assert.NotContains(t, paneLines(m)[1], "…")
		m = press(t, m, "]")
	}
	m = press(t, selectRef(t, start(t, Options{Backend: f, NoColor: true}, 120, 24), createOrder), "enter", "tab")
	assert.Equal(t, " [Body]  Params (2)   Headers (2)   Auth   Settings   Tests (4)", paneLines(m)[1], "with room they all show")
}

func TestMovingPassesCellsThatDoNotApply(t *testing.T) {
	checks, captures := sampleTests()
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, captures), "down")
	col := func(keys ...string) int { m = press(t, m, keys...); return m.open.ed.col }
	assert.Equal(t, checkSubject, m.open.ed.col)
	assert.Equal(t, checkCondition, col("right"), "a status has no place")
	assert.Equal(t, checkValue, col("right"))
	assert.Equal(t, checkValue, col("right"))
	assert.Equal(t, checkCondition, col("down"), "exists takes no value")
	assert.Equal(t, checkCondition, col("right"))
	assert.Equal(t, checkWhere, col("left"))
	assert.Equal(t, checkSubject, col("down"), "a time has no place")
	assert.Equal(t, checkSubject, col("left"))
	assert.Equal(t, captureName, col("down"))
	assert.Equal(t, captureSecret, col("right", "right", "right", "right"))
	assert.Equal(t, stop{kind: stopRow, what: wCaptures, i: 1}, func() stop { m = press(t, m, "down", "down"); return m.open.ed.at() }())
}

func checksOf(m Model) []core.Check { return m.open.ed.work.Expect }

func capturesOf(m Model) []core.Capture { return m.open.ed.work.Capture }

func TestAddCheck(t *testing.T) {
	checks, captures := sampleTests()
	for name, tt := range map[string]struct {
		checks []core.Check
		keys   []string
		at     int
	}{
		"from the tab bar": {checks, nil, 3},
		"to an empty tab":  {nil, []string{"down"}, 0},
		"in the middle":    {checks, []string{"down"}, 1},
	} {
		m := press(t, testsTabOf(t, core.KindREST, 80, 24, tt.checks, captures), append(tt.keys, "a")...)
		require.True(t, m.editing(), name)
		assert.Equal(t, checkValue, m.open.ed.edit.col, name)
		m = press(t, typeText(t, m, "404"), "enter")
		require.Len(t, checksOf(m), len(tt.checks)+1, name)
		assert.Equal(t, core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "404", Enabled: true}, checksOf(m)[tt.at], name)
		assert.Equal(t, captures, capturesOf(m), name)
	}
}

func TestAddCapture(t *testing.T) {
	for kind, from := range map[core.Kind]core.Subject{core.KindREST: core.SubjectBody, core.KindGRPC: core.SubjectMessage} {
		m := press(t, testsTabOf(t, kind, 80, 24, nil, nil), "down", "down", "a")
		m = press(t, typeText(t, m, "order_id"), "tab")
		m = press(t, typeText(t, m, "$.id"), "tab")
		assert.Equal(t, 1, m.open.ed.edit.at.i, "tab from the place adds a row")
		m = press(t, m, "tab", "tab")
		assert.False(t, m.editing(), "and out of the row left untouched stops")
		assert.Equal(t, []core.Capture{{Name: "order_id", From: from, Where: "$.id", Enabled: true}}, capturesOf(m))
		assert.Empty(t, checksOf(m))
	}
}

func TestANewCheckLeftWithNothingTyped(t *testing.T) {
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, nil, nil), "a")
	kept := press(t, m, "enter")
	assert.Equal(t, []core.Check{newCheck()}, checksOf(kept), "enter keeps it, to pick another subject")
	assert.False(t, kept.editing())
	kept = press(t, kept, "enter", "x", "esc")
	assert.Equal(t, []core.Check{newCheck()}, checksOf(kept), "it is then a row as any other")

	for _, k := range []string{"esc", "tab"} {
		assert.Empty(t, checksOf(press(t, m, k)), k)
		assert.Empty(t, checksOf(press(t, typeText(t, m, "1"), "backspace", k)), k)
	}
	assert.Empty(t, checksOf(press(t, typeText(t, m, "1"), "esc")))
	assert.True(t, press(t, m, "shift+tab").editing(), "there is no text before it")
}

func TestTypingPassesPickedCells(t *testing.T) {
	checks, captures := sampleTests()
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, captures), "down", "right", "right", "enter")
	at := func(k string) string {
		m = press(t, m, k)
		require.True(t, m.editing())
		return fmt.Sprint(m.open.ed.edit.at.i, m.open.ed.edit.col)
	}
	assert.Equal(t, fmt.Sprint(1, checkWhere), at("tab"))
	assert.Equal(t, fmt.Sprint(2, checkValue), at("tab"))
	assert.Equal(t, fmt.Sprint(1, checkWhere), at("shift+tab"))
	assert.Equal(t, fmt.Sprint(0, checkValue), at("shift+tab"))
	assert.Equal(t, fmt.Sprint(0, checkValue), at("shift+tab"))
	assert.Equal(t, checks, checksOf(m))
}

func TestRowsOfTheTestsTab(t *testing.T) {
	checks, captures := sampleTests()
	m := testsTabOf(t, core.KindREST, 80, 24, checks, captures)
	f := m.backend.(*fakeBackend)
	m = press(t, m, "down", "space")
	assert.False(t, checksOf(m)[0].Enabled)
	assert.Contains(t, paneLines(m)[1], "Tests (3)")
	m = press(t, m, "right", "right", "x")
	assert.Equal(t, checks[1:], checksOf(m))
	assert.Equal(t, checkCondition, m.open.ed.col, "the row below takes no value")
	m = press(t, m, "u")
	assert.Equal(t, checks[1:], checksOf(m)[1:])
	m = press(t, m, "down", "down", "down", "x")
	assert.Equal(t, captures[1:], capturesOf(m))
	m = press(t, m, "right", "right", "right", "enter")
	assert.False(t, capturesOf(m)[0].Secret)
	m = press(t, m, "i", "ctrl+w")
	assert.True(t, capturesOf(m)[0].Secret)
	m = press(t, m, "ctrl+s")
	assert.Equal(t, captures[1:], f.reqs[createOrder].Capture, "sending saves them")
	assert.False(t, f.reqs[createOrder].Expect[0].Enabled)
}

func TestPasteInTheTestsTab(t *testing.T) {
	checks, captures := sampleTests()
	for keys, want := range map[string]bool{"down": false, "down right": false, "down right right": true, "down down right": true,
		"down down down down": true, "down down down down right": false, "down down down down right right right": false} {
		m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, captures), strings.Fields(keys)...)
		m = paste(t, m, "zz")
		assert.Equal(t, want, m.editing(), keys)
		assert.Equal(t, want, strings.Contains(fmt.Sprint(checksOf(m), capturesOf(m)), "zz"), keys)
	}
}

// TestFocusedRowIsInView goes down and up tabs longer than the pane: the
// first row of a table is in view with its heading, not the heading alone.
func TestFocusedRowIsInView(t *testing.T) {
	many := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	paths := openREST(t, withNotify(func(r *core.Request) {
		r.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: many, ImportPaths: many}
	}), notifyRef)
	checks := make([]core.Check, 9)
	for i := range checks {
		checks[i] = newCheck()
	}
	for name, m := range map[string]Model{
		"checks": testsTabOf(t, core.KindREST, 80, 24, checks, nil),
		"roomy":  testsTabOf(t, core.KindREST, 80, 30, checks, nil),
		"paths":  press(t, paths, "[", "[", "down", "down"),
	} {
		stops := len(m.open.ed.stops())
		for _, k := range append(repeat("down", stops), repeat("up", stops-3)...) {
			m = press(t, m, k)
			require.Contains(t, strings.Join(paneLines(m), "\n"), ">", "%s: %s to %v", name, k, m.open.ed.at())
		}
	}
}

func TestWrongRowIsMarkedAndSaysWhy(t *testing.T) {
	on := func(s core.Subject, where string, c core.Condition, value string) core.Check {
		return core.Check{Subject: s, Where: where, Condition: c, Value: value, Enabled: true}
	}
	for _, tt := range []struct {
		check core.Check
		want  string // the start of what the bottom line says after "will fail: "
	}{
		{newCheck(), "no value"},
		{on(core.SubjectBody, "$[", core.CondExists, ""), "bad path: "},
		{on(core.SubjectBody, "", core.CondMatches, "("), "bad pattern: "},
		{on(core.SubjectHeader, "", core.CondExists, ""), "no header name"},
		{on(core.SubjectHeader, "", core.CondEquals, "{{a}}"), "no header name"},
		{on(core.SubjectBody, "$.a[{{i}}", core.CondEquals, ""), "no value"},
		{on(core.SubjectDuration, "", core.CondLessThan, "fast"), ""},
		{on(core.SubjectTrailer, "a", core.CondExists, ""), "trailer works on gRPC requests only"},
		{on(core.SubjectStatus, "", core.CondEquals, "201"), "-"},
		{on(core.SubjectBody, "$.a[{{i}}", core.CondMatches, "({{x}}"), "-"},
		{on(core.SubjectHeader, "{{name}}", core.CondLength, "{{n}}"), "-"},
		{on(core.SubjectHeader, "a", core.CondLength, "{{$randomInt}}"), "-"},
		{on(core.SubjectHeader, "a", core.CondLength, "{{$other}}"), ""},
		{core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals}, "-"},
	} {
		m := press(t, testsTabOf(t, core.KindREST, 120, 24, []core.Check{tt.check}, nil), "down")
		row := ansiStrip(paneLines(m)[3])
		if tt.want == "-" {
			assert.Equal(t, " ", row[:1], "%v", tt.check)
			assert.NotContains(t, footer(m), "will fail", "%v", tt.check)
			continue
		}
		assert.Equal(t, "!", row[:1], "%v", tt.check)
		assert.Contains(t, footer(m), "This check will fail: "+tt.want, "%v", tt.check)
	}
	for name, want := range map[string]string{"": "no name", "a b": "a variable cannot have this name", "a": ""} {
		m := press(t, testsTabOf(t, core.KindREST, 120, 24, nil, []core.Capture{{Name: name, From: core.SubjectBody, Where: "$.{{x}}", Enabled: true}}), "down", "down")
		assert.Equal(t, want != "", strings.Contains(footer(m), "This capture will fail: "+want), name)
		assert.Equal(t, want != "", strings.HasPrefix(paneLines(m)[5], "!"), name)
	}
}

func TestWrongRowGivesWayInTheFooter(t *testing.T) {
	bad := []core.Check{newCheck(), newCheck()}
	m := press(t, testsTabOf(t, core.KindREST, 120, 24, bad, nil), "down")
	says := func(m Model) bool { return strings.Contains(footer(m), "will fail") }
	require.True(t, says(m))
	for name, after := range map[string]Model{
		"typing":       press(t, m, "right", "right", "enter"),
		"on a list":    press(t, m, "enter"),
		"help":         press(t, m, "?"),
		"another pane": press(t, m, "tab"),
		"the tab bar":  press(t, m, "up"),
		"removed":      press(t, m, "x"),
		"switched off": press(t, m, "space"),
	} {
		assert.False(t, says(after), "%s: %s", name, footer(after))
	}
	assert.Contains(t, footer(press(t, m, "x")), "undo")
	assert.True(t, says(press(t, m, "x", "left")))

	c := m
	c.st = newStyles(false)
	assert.Contains(t, view(c), c.st.err.Render("!"))
}

// TestWrongRowIsSavedAndFails sends a request with a check that is not
// finished: it is saved as it is.
func TestWrongRowIsSavedAndFails(t *testing.T) {
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, nil, nil), "a", "enter", "ctrl+s")
	saved := m.backend.(*fakeBackend).reqs[createOrder]
	assert.Equal(t, []core.Check{newCheck()}, saved.Expect)
	res := core.Evaluate(saved, core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200}})
	require.Len(t, res.Checks, 1)
	assert.Equal(t, core.CheckFailed, res.Checks[0].State)
	assert.Contains(t, footer(m), "This check will fail: "+res.Checks[0].Reason)
}

// TestTypingLongTextKeepsTheLayout types into every cell that takes text,
// the name's column growing with it: no line gets longer, and the cursor
// stays inside the pane.
func TestTypingLongTextKeepsTheLayout(t *testing.T) {
	checks, captures := sampleTests()
	checks[1].Condition = core.CondContains
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, captures), "down", "right", "right", "enter")
	for {
		at := m.open.ed.edit.at
		for _, r := range strings.Repeat("漢a", 20) {
			m = typeText(t, m, string(r))
			for _, l := range lines(m) {
				require.Equal(t, 80, displayWidth(l), "%v", at)
			}
			c := m.View().Cursor
			require.NotNil(t, c)
			require.Less(t, c.X, 79)
			require.Greater(t, c.X, m.layout.Request.X)
		}
		if at.what == wChecks && at.i == 2 {
			m = press(t, m, "enter", "down", "left", "left", "left", "enter")
			continue
		}
		if at.what == wCaptures && at.i == 1 && m.open.ed.edit.col == captureWhere {
			return
		}
		m = press(t, m, "tab")
	}
}

func TestUndoARemovedCapture(t *testing.T) {
	checks, captures := sampleTests()
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, captures), "down", "down", "down", "down", "x")
	require.Equal(t, captures[1:], capturesOf(m))
	assert.Contains(t, footer(m), `Row "order_id" removed`)
	m = press(t, m, "u")
	assert.Equal(t, captures, capturesOf(m))
	assert.Equal(t, stop{kind: stopRow, what: wCaptures, i: 0}, m.open.ed.at())
}

// TestCursorIsOnTheCellTyped edits the names of the captures, below the
// blank line of a roomy pane and without one.
func TestCursorIsOnTheCellTyped(t *testing.T) {
	checks, captures := sampleTests()
	for _, h := range []int{24, 40} {
		m := press(t, testsTabOf(t, core.KindREST, 80, h, checks, captures), "down", "down", "down", "down")
		for _, c := range captures {
			m = press(t, m, "enter")
			cur := m.View().Cursor
			require.NotNil(t, cur)
			assert.Contains(t, ansiStrip(lines(m)[cur.Y]), c.Name, "%d rows", h)
			m = press(t, m, "enter", "down")
		}
	}
}
