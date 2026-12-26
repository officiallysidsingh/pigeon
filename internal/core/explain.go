package core

import (
	"fmt"
	"strings"
	"unicode"
)

// subjectWords are the subjects whose name in a file is not the word for
// them.
var subjectWords = map[Subject]string{SubjectDuration: "time", SubjectMessages: "message count"}

// place is where a check looks, or a capture, in words on one line.
func place(s Subject, w Which, where string) string {
	name := subjectWords[s]
	switch {
	case name != "":
	case s == SubjectMessage && w == "":
		name = "first message"
	case s == SubjectMessage:
		name = string(w) + " message"
	default:
		name = string(s)
	}
	return strings.TrimRight(name+" "+printable(where), " ")
}

// String is the check in words on one line: body $.status equals pending.
func (c Check) String() string {
	out := place(c.Subject, c.Which, c.Where) + " " + c.Condition.words()
	if c.Condition.TakesValue() && c.Value != "" {
		out += " " + printable(c.Value)
	}
	return out
}

// Explain is why the check failed, on one line, and "" for one that did
// not.
func (r CheckResult) Explain() string {
	if r.State != CheckFailed {
		return ""
	}
	why := r.Reason
	switch {
	case r.Want != "":
		why = "expected " + typed(r.Want) + ", got " + typed(r.Got)
	case why == "":
		why = "got " + r.Got
	case r.Got != "":
		why += ", got " + r.Got
	}
	switch {
	case r.Message == 0:
	case r.Check.Which == WhichAny:
		why = "no message passes; in the last, " + why
	default:
		why = fmt.Sprintf("message %d: %s", r.Message, why)
	}
	return printable(why)
}

// typed is a value written as JSON with the name a reader has for its type.
// null needs none, and one that is masked has none to give.
func typed(v string) string {
	switch {
	case strings.HasPrefix(v, `"`):
		return v + " (text)"
	case strings.HasPrefix(v, "["):
		return v + " (list)"
	case strings.HasPrefix(v, "{"):
		return v + " (object)"
	case v == "true" || v == "false":
		return v + " (boolean)"
	case v != "" && (v[0] == '-' || v[0] >= '0' && v[0] <= '9'):
		return v + " (number)"
	}
	return v
}

// printable is s with what a terminal would act on, or not show, written as
// JSON escapes it.
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			fmt.Fprintf(&b, "\\u%04x", r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
