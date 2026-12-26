package core

import (
	"strings"
	"unicode/utf8"
)

// CaptureResult is how one capture ended. The Capture is as Resolve returned
// it, so its Secret says whether Value is one.
type CaptureResult struct {
	Capture Capture    `json:"capture"`
	State   CheckState `json:"state"`
	// Value is what was captured, whole: a text without its quotes, and
	// anything else as JSON. It may be a secret, and history has none.
	Value string `json:"-"`
	// HoldsSecret is set by MaskResults when Value is a secret or has one in
	// it: whatever Value is put into has to be masked like one.
	HoldsSecret bool `json:"-"`
	// Shown is Value to be shown and kept: *** for a secret, and otherwise
	// masked and cut.
	Shown  string `json:"value,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// String is the capture in words on one line: order_id from body $.id.
func (c Capture) String() string {
	return printable(c.Name) + " from " + place(c.From, c.Which, c.Where)
}

// Problem is why the capture cannot work on a request of kind k, whatever
// the response, or "" when it can. A capture with a problem fails.
func (c Capture) Problem(k Kind) string { return newCapturing(c, k).look.problem }

// capturing is a capture and, for one from the first message, what was
// found there.
type capturing struct {
	Capture
	look  judge // finds the value as a check that it exists would
	first found
}

func newCapturing(c Capture, k Kind) capturing {
	out := capturing{Capture: c, look: newJudge(Check{Subject: c.From, Where: c.Where, Which: c.Which, Condition: CondExists}, k)}
	switch {
	case c.Name == "":
		out.look.problem = "no name"
	case !ValidVariableName(c.Name):
		out.look.problem = "a variable cannot have this name"
	case !captureSources[c.From]:
		out.look.problem = "a value is captured from the body, a header, a trailer or a message"
	case c.Which == WhichAny || c.Which == WhichEvery:
		out.look.problem = "only the first or the last message can be captured"
	}
	return out
}

var captureSources = map[Subject]bool{SubjectBody: true, SubjectHeader: true, SubjectTrailer: true, SubjectMessage: true}

// result is c with what was found. null is no value: the next request would
// be sent with the word.
func (c *capturing) result(f found) CaptureResult {
	out := CaptureResult{Capture: c.Capture, State: CheckFailed, Reason: c.look.verdict(f).reason}
	switch {
	case out.Reason != "":
	case f.value == nil:
		out.Reason = "found null"
	case c.Secret && countTexts(f.value) > maxSecretTexts:
		out.Reason = "too many texts to keep secret"
	default:
		out.State, out.Value = CheckPassed, plainText(f.value)
		out.Shown = out.Value
	}
	return out
}

// isSecretCapture reports whether what c takes is a secret: c says so, or
// its name or the header it is of is one a secret has, or s marks a variable
// of its name as one.
func isSecretCapture(c Capture, s Scope) bool {
	return c.Secret || IsSecretName(c.Name) || s.secret(c.Name) ||
		c.From == SubjectHeader && strings.EqualFold(strings.TrimSpace(c.Where), "Set-Cookie")
}

// MaxShownValue is the most bytes of an expected, found or captured value
// that a result shows and history keeps.
const MaxShownValue = 1 << 10

// MaskResults is r, evaluated for the request res, with every secret in its
// checks replaced by ***: those history replaces, and those captured. Each
// value of a check is then cut to MaxShownValue. The values captured are
// left whole beside what is shown of them, since a later request needs
// them. r is not changed.
func MaskResults(res Resolved, r Result) Result {
	if r.Checks == nil && r.Captures == nil {
		return r
	}
	red := historyRedactor(res, r)
	r.Checks = mapSlice(r.Checks, func(c CheckResult) CheckResult { return maskCheck(red, c) })
	r.Captures = mapSlice(r.Captures, func(c CaptureResult) CaptureResult { return maskCapture(red, c) })
	return r
}

func maskCheck(red Redactor, c CheckResult) CheckResult {
	mask := func(s string) string { return cutValue(red.String(s)) }
	c.Check = mapChecks([]Check{c.Check}, red.String)[0]
	c.Check.Where, c.Check.Value = cutValue(c.Check.Where), cutValue(c.Check.Value)
	c.Want, c.Got, c.Reason = mask(c.Want), mask(c.Got), mask(c.Reason)
	return c
}

func maskCapture(red Redactor, c CaptureResult) CaptureResult {
	c.HoldsSecret = c.Capture.Secret || red.String(c.Value) != c.Value
	if c.Capture.Secret && c.Shown != "" {
		c.Shown = redacted
	}
	c.Capture.Where, c.Shown, c.Reason = cutValue(red.String(c.Capture.Where)), cutValue(red.String(c.Shown)), cutValue(red.String(c.Reason))
	return c
}

// Explain is what was captured, or why nothing was, on one line. It is ""
// for a call that did not complete.
func (c CaptureResult) Explain() string { return printable(c.Shown + c.Reason) }

// cutValue is s when it is short enough, and otherwise its start, followed
// by …
func cutValue(s string) string {
	const mark = "…"
	if len(s) <= MaxShownValue {
		return s
	}
	n := MaxShownValue - len(mark)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + mark
}

// capturedSecrets are the secrets r captured, those of minSecret characters
// or more. Of an object or a list they are the texts in it too, since a
// response may lay it out in another way.
func capturedSecrets(r Result) []string {
	var out []string
	keep := func(s string) string {
		if utf8.RuneCountInString(s) >= minSecret {
			out = appendOnce(out, s)
		}
		return s
	}
	for _, c := range r.Captures {
		if !c.Capture.Secret {
			continue
		}
		keep(c.Value)
		eachText(readLiteral(c.Value), keep)
	}
	return out
}

// maxSecretTexts is the most texts an object or a list captured as a secret
// may hold. Each is masked on its own, which for the million that fit in a
// response would take an hour.
const maxSecretTexts = 10_000

func countTexts(v any) int {
	n := 0
	eachText(v, func(string) string { n++; return "" })
	return n
}

// eachText gives f every text in the lists and objects of v.
func eachText(v any, f func(string) string) {
	switch v := v.(type) {
	case string:
		f(v)
	case []any:
		for _, item := range v {
			eachText(item, f)
		}
	case map[string]any:
		for _, item := range v {
			eachText(item, f)
		}
	}
}
