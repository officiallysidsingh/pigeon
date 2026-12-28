package cli

import (
	"fmt"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// report says on standard error, one line each, which checks and captures
// of res failed, and in full mode how the others ended too. In json mode
// the object on standard output holds them.
func (a *app) report(mode string, res core.Result) {
	if mode == "json" {
		return
	}
	for _, line := range resultLines(res, mode == "full") {
		fmt.Fprintf(a.d.Stderr, "pigeon: %s\n", line)
	}
}

// resultLines says, one line each, which checks and captures of res failed,
// and with full set how the others ended too.
func resultLines(res core.Result, full bool) []string {
	var out []string
	line := func(state core.CheckState, words map[core.CheckState]string, what, detail string) {
		if state != core.CheckFailed && !full {
			return
		}
		if detail != "" {
			detail = ": " + detail
		}
		out = append(out, words[state]+": "+what+detail)
	}
	for _, c := range res.Checks {
		line(c.State, checkWords, c.Check.String(), c.Explain())
	}
	for _, c := range res.Captures {
		line(c.State, captureWords, c.Capture.String(), c.Explain())
	}
	return out
}

var checkWords = map[core.CheckState]string{core.CheckPassed: "check passed", core.CheckFailed: "check failed", core.CheckNotChecked: "not checked"}

var captureWords = map[core.CheckState]string{core.CheckPassed: "captured", core.CheckFailed: "capture failed", core.CheckNotChecked: "not captured"}

// jsonResults is the end of the json output of a request that has checks or
// captures.
type jsonResults struct {
	Checks   []jsonCheck   `json:"checks,omitempty"`
	Captures []jsonCapture `json:"captures,omitempty"`
}

type jsonCheck struct {
	Subject   core.Subject    `json:"subject"`
	Where     string          `json:"where"`
	Which     core.Which      `json:"which,omitempty"`
	Condition core.Condition  `json:"condition"`
	Value     string          `json:"value"`
	State     core.CheckState `json:"state"`
	Want      string          `json:"want,omitempty"`
	Got       string          `json:"got"`
	Reason    string          `json:"reason"`
	Message   int             `json:"message,omitempty"`
}

// jsonCapture has the value captured, whole, or *** for a secret.
type jsonCapture struct {
	Name   string          `json:"name"`
	State  core.CheckState `json:"state"`
	Value  string          `json:"value"`
	Secret bool            `json:"secret,omitempty"`
	Reason string          `json:"reason"`
}

func newJSONResults(res core.Result) jsonResults {
	var out jsonResults
	for _, r := range res.Checks {
		c := r.Check
		out.Checks = append(out.Checks, jsonCheck{Subject: c.Subject, Where: c.Where, Which: c.Which, Condition: c.Condition, Value: c.Value,
			State: r.State, Want: r.Want, Got: r.Got, Reason: r.Reason, Message: r.Message})
	}
	for _, r := range res.Captures {
		c := jsonCapture{Name: r.Capture.Name, State: r.State, Value: r.Value, Secret: r.Capture.Secret, Reason: r.Reason}
		if c.Secret {
			c.Value = r.Shown
		}
		out.Captures = append(out.Captures, c)
	}
	return out
}
