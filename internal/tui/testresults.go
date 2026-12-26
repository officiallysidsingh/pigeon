package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// testsLabel is the name of the response's tab of checks and captures.
const testsLabel = "Tests"

// tests counts how the checks and captures of a result ended.
type tests struct{ passed, all, failedChecks, failedCaptures int }

func testsOf(res core.Result) tests {
	n := tests{all: len(res.Checks) + len(res.Captures)}
	for _, c := range res.Checks {
		switch c.State {
		case core.CheckPassed:
			n.passed++
		case core.CheckFailed:
			n.failedChecks++
		}
	}
	for _, c := range res.Captures {
		switch c.State {
		case core.CheckPassed:
			n.passed++
		case core.CheckFailed:
			n.failedCaptures++
		}
	}
	return n
}

// withTests is v, the pages of res, with a last one for how its checks and
// captures ended, when it has any and there are tabs to turn to it with: a
// gRPC call that did not complete has none.
func (v respView) withTests(st styles, res core.Result) respView {
	n := testsOf(res)
	if n.all == 0 || len(v.pages) == 0 || res.GRPC != nil && res.Err != "" {
		return v
	}
	v.pages = append(v.pages, newBody(testLines(st, res)))
	v.labels = append(v.labels, fmt.Sprintf("%s (%d/%d)", testsLabel, n.passed, n.all))
	v.failed = n.failedChecks+n.failedCaptures > 0
	return v
}

// testLines says how each check of res ended and each capture that took
// nothing, with why below one that failed, and then what was captured: a
// secret as ***.
func testLines(st styles, res core.Result) []string {
	var out []string
	for _, c := range res.Checks {
		found := ""
		if c.State == core.CheckPassed && measured[c.Check.Subject] {
			found = c.Got
		}
		out = append(out, testLine(st, c.State, c.Check.String(), found, c.Explain())...)
	}
	var taken []core.CaptureResult
	for _, c := range res.Captures {
		if c.State == core.CheckPassed {
			taken = append(taken, c)
			continue
		}
		out = append(out, testLine(st, c.State, "capture "+c.Capture.String(), "", c.Explain())...)
	}
	if len(taken) == 0 {
		return out
	}
	if len(out) > 0 {
		out = append(out, "")
	}
	return append(append(out, st.heading.Render("Captured")), takenLines(taken)...)
}

// measured are the subjects whose value is told on a pass too: a limit that
// was met does not say by how much.
var measured = map[core.Subject]bool{core.SubjectDuration: true, core.SubjectSize: true, core.SubjectMessages: true}

// testLine is what ended in state: that in a word, so that it does not rest
// on colour, what it was and the value found, then why on a line of its own.
func testLine(st styles, state core.CheckState, what, found, why string) []string {
	word, look := "----", st.dim
	switch state {
	case core.CheckPassed:
		word, look = "PASS", st.ok
	case core.CheckFailed:
		word, look = "FAIL", st.failed
	default:
		found = "not checked"
	}
	line := look.Render(word) + "  " + clean(what)
	if found != "" {
		line += "  " + st.dim.Render(clean(found))
	}
	if why == "" {
		return []string{line}
	}
	return []string{line, "      " + clean(why)}
}

// maxNameColumn is the widest the names of captured values make their
// column.
const maxNameColumn = 24

// takenLines are the captured values, each after its name.
func takenLines(taken []core.CaptureResult) []string {
	w := 0
	for _, c := range taken {
		w = max(w, displayWidth(clean(c.Capture.Name)))
	}
	w = min(w, maxNameColumn)
	out := make([]string, len(taken))
	for i, c := range taken {
		name := clean(c.Capture.Name)
		out[i] = name + strings.Repeat(" ", max(w-displayWidth(name), 0)+2) + clean(c.Explain())
	}
	return out
}

// notChecked says, wrapped to w cells, how many checks and captures a call
// that did not complete has left, after a blank line; nothing when it has
// none.
func notChecked(st styles, res core.Result, w int) []string {
	var what []string
	if n := len(res.Checks); n > 0 {
		what = append(what, plural(n, "check"))
	}
	if n := len(res.Captures); n > 0 {
		what = append(what, plural(n, "capture"))
	}
	if len(what) == 0 {
		return nil
	}
	out := []string{""}
	for _, l := range wrapWords("Not checked: "+strings.Join(what, " and ")+".", w) {
		out = append(out, st.dim.Render(l))
	}
	return out
}

// testsCopy is the Tests tab as text.
func testsCopy(res core.Result) copyable {
	return copyable{name: "the test results", any: true,
		text: func() string { return strings.Join(testLines(styles{plain: true}, res), "\n") }}
}

// tabStyles are the styles of the active tab and the others, for one that
// holds a failure or not.
func (st styles) tabStyles(failed bool) (on, off lipgloss.Style) {
	if failed {
		return st.tabOnFailed, st.tabOffFailed
	}
	return st.tabOn, st.tabOff
}

// failedTab is the tab of the response that holds a failure, or -1.
func (v respView) failedTab() int {
	if !v.failed {
		return -1
	}
	return slices.IndexFunc(v.labels, func(l string) bool { return strings.HasPrefix(l, testsLabel) })
}

// failedText says how many checks and captures failed, and nothing when none
// did.
func (n tests) failedText() string {
	switch {
	case n.failedChecks+n.failedCaptures == 0:
		return ""
	case n.failedCaptures == 0:
		return plural(n.failedChecks, "check") + " failed"
	case n.failedChecks == 0:
		return plural(n.failedCaptures, "capture") + " failed"
	}
	return plural(n.failedChecks+n.failedCaptures, "test") + " failed"
}

// failedFirst is title, the response pane's, after how many checks and
// captures of res failed, if any did: first, where a narrow pane cuts it
// last.
func (st styles) failedFirst(res core.Result, title string) string {
	if text := testsOf(res).failedText(); text != "" {
		return st.failed.Render(text) + st.dim.Render(" · ") + title
	}
	return title
}

// resultStyle is the style of the status of res: that of its class or of its
// gRPC code, but plain for an error status whose checks all passed, which is
// what the request was meant to get.
func (st styles) resultStyle(res core.Result) lipgloss.Style {
	switch {
	case res.Outcome() == core.OutcomeErrorStatus && res.Succeeded():
		return st.text
	case res.REST != nil:
		return st.statusStyle(res.REST.Status)
	}
	return st.codeStyle(res)
}
