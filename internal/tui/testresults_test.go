package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func checkResult(s core.Subject, where string, c core.Condition, value string, state core.CheckState, got string) core.CheckResult {
	return core.CheckResult{Check: core.Check{Subject: s, Where: where, Condition: c, Value: value, Enabled: true}, State: state, Got: got}
}

// testedResult is an answer of status with a check that failed, two that
// passed and three captures, one of which failed.
func testedResult(status int, text string) core.Result {
	return core.Result{Kind: core.KindREST, Duration: 48 * time.Millisecond,
		REST: &core.RESTResult{Status: status, StatusText: text, Headers: []core.Pair{{Name: "X-Id", Value: "1"}}, Body: []byte("hello"), Size: 5},
		Checks: []core.CheckResult{
			checkResult(core.SubjectStatus, "", core.CondEquals, "201", core.CheckPassed, "201"),
			checkResult(core.SubjectBody, "$.status", core.CondEquals, "pending", core.CheckFailed, `"shipped"`),
			checkResult(core.SubjectDuration, "", core.CondLessThan, "500ms", core.CheckPassed, "48ms"),
		},
		Captures: append(capturedOf(core.Variable{Name: "order_id", Value: "ord_81f2"}, core.Variable{Name: "token", Value: "s3cr3t-token", Secret: true}),
			core.CaptureResult{Capture: core.Capture{Name: "next", From: core.SubjectHeader, Where: "X-Next", Enabled: true}, State: core.CheckFailed, Reason: "nothing found"}),
	}
}

// passedResult is testedResult with what failed left out.
func passedResult(status int, text string) core.Result {
	res := testedResult(status, text)
	res.Checks = slices.Delete(res.Checks, 1, 2)
	res.Captures = res.Captures[:2]
	return res
}

func TestTestsPage(t *testing.T) {
	want := []string{
		" PASS  status equals 201",
		" FAIL  body $.status equals pending",
		`       got "shipped"`,
		" PASS  time less than 500ms  48ms",
		" FAIL  capture next from header X-Next",
		"       nothing found",
		"",
		" Captured",
		" order_id  ord_81f2",
		" token     ***",
	}
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		for _, noColor := range []bool{true, false} {
			f := sampleFake()
			f.result = testedResult(201, "Created")
			m := start(t, Options{Backend: f, NoColor: noColor}, size[0], size[1])
			m = press(t, selectRef(t, m, createOrder), "enter", "ctrl+s", "tab", "tab")
			assert.Equal(t, 0, m.resp.tab, "the body stays the tab shown")
			assert.Contains(t, ansiStrip(responsePane(m)[0]), "Tests (4/6)")
			m = press(t, m, "[")
			if noColor {
				assert.Equal(t, "  Body   Headers (1)  [Tests (4/6)]", responsePane(m)[0])
			}
			m = press(t, m, "z")
			var got []string
			for _, l := range responsePane(m)[1:] {
				got = append(got, strings.TrimRight(ansiStrip(l), " "))
			}
			for len(got) > 0 && got[len(got)-1] == "" { // rows below the page
				got = got[:len(got)-1]
			}
			assert.Equal(t, want, got, "%v", size)
			assert.NotContains(t, view(m), "s3cr3t")
			for _, l := range lines(m) {
				require.Equal(t, size[0], displayWidth(l))
			}
		}
	}
}

func TestTestsLabelColour(t *testing.T) {
	f := sampleFake()
	f.result = testedResult(201, "Created")
	m := press(t, selectRef(t, start(t, Options{Backend: f}, 120, 40), createOrder), "enter", "ctrl+s", "tab", "tab")
	assert.Contains(t, m.responseTabs(), m.st.tabOffFailed.Render(" Tests (4/6) "))
	m = press(t, m, "[")
	assert.Contains(t, m.responseTabs(), m.st.tabOnFailed.Render("Tests (4/6)"))
	f.result = passedResult(201, "Created")
	m = press(t, m, "ctrl+s")
	assert.Contains(t, m.responseTabs(), m.st.tabOff.Render(" Tests (4/4) "))
}

func TestNoTestsTabWithoutChecks(t *testing.T) {
	f := sampleFake()
	f.result = testedResult(200, "OK")
	f.result.Checks, f.result.Captures = nil, nil
	assert.Equal(t, " [Body]  Headers (1)", responsePane(sendPlain(t, f))[0])
	f.history = []core.HistoryEntry{tokenEntry()}
	assert.NotContains(t, responsePane(viewing(t, f))[0], "Tests")
}

func TestTestsOfCapturesOnly(t *testing.T) {
	f := sampleFake()
	f.result = passedResult(200, "OK")
	f.result.Checks = nil
	m := press(t, sendPlain(t, f), "[")
	assert.Equal(t, []string{"  Body   Headers (1)  [Tests (2/2)]", " Captured", " order_id  ord_81f2", " token     ***"}, responsePane(m))
}

// TestTestsOfEveryKind checks a unary call, a stream, and history entries of
// a REST request, a call and a stream.
func TestTestsOfEveryKind(t *testing.T) {
	tested := testedResult(0, "")
	unary := core.Result{Kind: core.KindGRPC, Checks: tested.Checks, Captures: tested.Captures,
		GRPC: &core.GRPCResult{Code: "OK", Messages: []core.StreamMessage{numbered(1)}}}
	last := func(m Model) string {
		t.Helper()
		m = press(t, m, "[")
		require.Contains(t, responsePane(m)[0], "[Tests (4/6)]")
		require.Equal(t, " PASS  status equals 201", responsePane(m)[1])
		return responsePane(m)[0]
	}
	f := grpcFake()
	f.result = unary
	m := press(t, selectRef(t, wide(t, f), notifyRef), "enter", "ctrl+s", "tab", "tab")
	assert.Equal(t, "  Message   Headers   Trailers  [Tests (4/6)]", last(m))

	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	assert.Equal(t, []string{"Messages"}, m.resp.view.labels, "nothing is known before the end")
	s.emit(numbered(1), numbered(2))
	s.end(unary)
	m = settle(t, m, read).m
	assert.Equal(t, "  Messages   Headers   Trailers  [Tests (4/6)]", last(m))

	e := tokenEntry()
	e.Result.Checks, e.Result.Captures = tested.Checks, tested.Captures
	stream := core.HistoryEntry{ID: "2", Sent: grpcReq("Notify", "h:1", "a.B", "C"), Result: unary}
	stream.Result.GRPC = &core.GRPCResult{Code: "OK", Messages: []core.StreamMessage{numbered(1), numbered(2)}}
	for _, entry := range []core.HistoryEntry{e, stream} {
		f = sampleFake()
		f.history = []core.HistoryEntry{entry}
		last(press(t, viewing(t, f), "tab", "tab"))
	}
}

func TestLongAndHostileResults(t *testing.T) {
	f := sampleFake()
	f.result = testedResult(200, "OK")
	f.result.Checks[1].Got = `"` + strings.Repeat("wide 漢字 \t\x1b[31m\x00", 60) + `"`
	f.result.Checks[1].Check.Value = "\x1b]0;title\x07"
	f.result.Captures[0].Shown = strings.Repeat("v\u202e\r\n", 100)
	f.result.Captures[0].Capture.Name = strings.Repeat("n", 100)
	m := press(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), "enter")
	m = press(t, selectRef(t, m, createOrder), "enter", "ctrl+s", "tab", "tab", "[", "z")
	for range 60 {
		for _, l := range lines(m) {
			require.Equal(t, 80, displayWidth(l))
			require.NotContains(t, l, "\x1b[31m")
			require.NotContains(t, l, "\u202e")
		}
		m = press(t, m, "down")
	}
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "token", "the end is reached")
}

func TestNotCheckedIsSaid(t *testing.T) {
	broken := testedResult(200, "OK")
	broken.Err = "unexpected EOF"
	for i := range broken.Checks {
		broken.Checks[i].State, broken.Checks[i].Got = core.CheckNotChecked, ""
	}
	for i := range broken.Captures {
		broken.Captures[i].State, broken.Captures[i].Shown, broken.Captures[i].Reason = core.CheckNotChecked, "", ""
	}
	f := sampleFake()
	f.result = broken
	m := press(t, sendPlain(t, f), "[")
	pane := responsePane(m)
	assert.Contains(t, pane[0], "[Tests (0/6)]")
	assert.Equal(t, " ----  status equals 201  not checked", pane[1])
	assert.Contains(t, pane, " ----  capture order_id from body $.order_id  not checked")

	f.result.REST = nil
	m = sendPlain(t, f)
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "Not checked: 3 checks and 3 captures.")
	f.result.Checks = nil
	m = sendPlain(t, f)
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "Not checked: 3 captures.")
	f.result.Checks, f.result.Captures = broken.Checks[:1], nil
	m = sendPlain(t, f)
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "Not checked: 1 check.")

	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.end(core.Result{Kind: core.KindGRPC, Err: "reset", GRPC: &core.GRPCResult{}, Checks: broken.Checks})
	m = settle(t, m, read).m
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "Not checked: 3 checks.")
	assert.NotContains(t, responsePane(m)[0], "Tests", "there are no tabs to turn to")
}

func TestCopyTests(t *testing.T) {
	f := sampleFake()
	f.result = testedResult(200, "OK")
	var got string
	m := start(t, Options{Backend: f, Clipboard: func(s string) error { got = s; return nil }}, 100, 30)
	m = press(t, selectRef(t, m, createOrder), "enter", "ctrl+s", "tab", "tab", "[", "y")
	assert.Equal(t, `PASS  status equals 201
FAIL  body $.status equals pending
      got "shipped"
PASS  time less than 500ms  48ms
FAIL  capture next from header X-Next
      nothing found

Captured
order_id  ord_81f2
token     ***`, got)
	assert.Contains(t, footer(m), "Copied the test results")
}

func TestTitleSaysWhatFailed(t *testing.T) {
	failing := testedResult(404, "Not Found")
	onlyCheck, onlyCapture, two := failing, failing, failing
	onlyCheck.Captures, onlyCapture.Checks = nil, nil
	two.Captures, two.Checks = nil, append(slices.Clone(failing.Checks), failing.Checks[1])
	for want, res := range map[string]core.Result{
		"2 tests failed · 404 Not Found · 48ms · 5 B":   failing,
		"1 check failed · 404 Not Found · 48ms · 5 B":   onlyCheck,
		"1 capture failed · 404 Not Found · 48ms · 5 B": onlyCapture,
		"2 checks failed · 404 Not Found · 48ms · 5 B":  two,
		" 404 Not Found · 48ms · 5 B":                   passedResult(404, "Not Found"),
	} {
		f := sampleFake()
		f.result = res
		at := func(w, h int) string {
			m := start(t, Options{Backend: f, NoColor: true}, w, h)
			return responseTop(press(t, selectRef(t, m, createOrder), "enter", "ctrl+s"))
		}
		assert.Contains(t, at(120, 40), want)
		assert.Contains(t, at(80, 24), strings.TrimSuffix(want, " · 48ms · 5 B"), "only the end is cut")
	}
	res := onlyCheck
	res.REST, res.Kind, res.GRPC = nil, core.KindGRPC, &core.GRPCResult{Code: "NOT_FOUND"}
	f := grpcFake()
	f.result = res
	m := press(t, selectRef(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), notifyRef), "enter", "ctrl+s")
	assert.Contains(t, responseTop(m), "1 check failed · NOT_FOUND · 48ms")
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.end(res)
	m = settle(t, m, read).m
	assert.Contains(t, responseTop(m), "1 check failed · NOT_FOUND · 0 messages · 48ms")
}

// TestPassedErrorStatusIsNotAnError checks the colour of an error status in
// the title and in the history when every check passed, and without checks.
func TestPassedErrorStatusIsNotAnError(t *testing.T) {
	st := newStyles(false)
	none := passedResult(404, "Not Found")
	none.Checks = nil
	call := core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "NOT_FOUND"}, Checks: passedResult(0, "").Checks}
	for _, tt := range []struct {
		res  core.Result
		text string
		want string
	}{
		{passedResult(404, "Not Found"), "404", st.text.Render("404")},
		{testedResult(404, "Not Found"), "404", st.clientErr.Render("404")},
		{none, "404", st.clientErr.Render("404")},
		{passedResult(200, "OK"), "200", st.ok.Render("200")},
		{call, "NOT_FOUND", st.text.Render("NOT_FOUND")},
	} {
		assert.Equal(t, tt.want, st.resultStyle(tt.res).Render(tt.text))
		assert.Equal(t, tt.want, st.outcomeStyle(tt.res).Render(tt.text))
	}
	f := sampleFake()
	f.result = passedResult(404, "Not Found")
	m := press(t, selectRef(t, start(t, Options{Backend: f}, 120, 40), createOrder), "enter", "ctrl+s")
	assert.Contains(t, view(m), st.text.Render("404 Not Found"))
}

func TestHistoryMarksFailedChecks(t *testing.T) {
	f := sampleFake()
	for i, res := range []core.Result{testedResult(200, "OK"), passedResult(404, "Not Found"), {Kind: core.KindREST, REST: &core.RESTResult{Status: 200}}} {
		e := tokenEntry()
		e.ID, e.Result = string(rune('a'+i)), res
		f.history = append(f.history, e)
	}
	m := press(t, start(t, Options{Backend: f, NoColor: true}, 120, 40), "H")
	rows := func(m Model) []string {
		var out []string
		for _, l := range lines(m) {
			if at := strings.Index(l, "14:05"); at >= 0 {
				out = append(out, strings.Fields(l[at:])[1])
			}
		}
		return out
	}
	assert.Equal(t, []string{"!200", "404", "200"}, rows(m))
	m = typeText(t, press(t, m, "/"), "failed")
	assert.Equal(t, []string{"!200"}, rows(m), "the filter finds them")
}
