package core_test

import (
	"testing"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// FuzzEvaluate checks that no check and no response makes the evaluator
// panic, that a check with a problem never passes, and that one that fails
// says why.
func FuzzEvaluate(f *testing.F) {
	f.Add(uint8(3), uint8(0), uint8(0), "$.a", `"5"`, `{"a":5}`, true)
	f.Add(uint8(4), uint8(6), uint8(3), "$..*", "[1,{}]", `[[1],{"b":null}]`, false)
	f.Add(uint8(6), uint8(7), uint8(0), "", "2KiB", "", false)
	f.Add(uint8(0), uint8(3), uint8(0), "", "(", "x", false)
	subjects := []core.Subject{core.SubjectStatus, core.SubjectHeader, core.SubjectTrailer, core.SubjectBody, core.SubjectMessage,
		core.SubjectDuration, core.SubjectSize, core.SubjectMessages}
	conditions := []core.Condition{core.CondEquals, core.CondNotEquals, core.CondContains, core.CondMatches, core.CondExists,
		core.CondNotExists, core.CondOneOf, core.CondLessThan, core.CondGreaterThan, core.CondLength, core.CondType}
	which := []core.Which{"", core.WhichFirst, core.WhichLast, core.WhichAny, core.WhichEvery}
	f.Fuzz(func(t *testing.T, s, c, w uint8, where, value, body string, asText bool) {
		k := check(subjects[int(s)%len(subjects)], where, conditions[int(c)%len(conditions)], value)
		k.Which, k.AsText = which[int(w)%len(which)], asText
		for _, res := range []core.Result{restResult(body), grpcResult(body, body)} {
			got := one(t, k, res)
			if got.State == core.CheckPassed && k.Problem(res.Kind) != "" {
				t.Fatalf("%v passed with the problem %q", k, k.Problem(res.Kind))
			}
			if (got.State == core.CheckPassed) != (got.Explain() == "") {
				t.Fatalf("%v: %s with the reason %q", k, got.State, got.Explain())
			}
			r := core.Request{Kind: res.Kind, Expect: []core.Check{k}, Capture: []core.Capture{{Name: "token", From: k.Subject, Where: where, Which: k.Which, Secret: asText, Enabled: true}}}
			masked := core.MaskResults(core.Resolved{Request: r, Secrets: []string{value}}, core.Evaluate(r, res))
			c := masked.Captures[0]
			if (c.State == core.CheckPassed) != (c.Reason == "") || asText && c.Shown != "" && c.Shown != "***" {
				t.Fatalf("%v: %+v", c.Capture, c)
			}
			if n := max(len(c.Shown), len(masked.Checks[0].Got), len(masked.Checks[0].Check.Value)); n > core.MaxShownValue {
				t.Fatalf("a value of %d bytes is shown", n)
			}
		}
	})
}
