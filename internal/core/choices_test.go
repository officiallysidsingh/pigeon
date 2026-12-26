package core_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// fitting is a value the condition takes on the subject.
func fitting(s core.Subject, c core.Condition) string {
	unit := map[core.Subject]string{core.SubjectDuration: "5ms", core.SubjectSize: "5KiB"}[s]
	switch {
	case !c.TakesValue():
		return ""
	case c == core.CondOneOf && unit != "":
		return `["` + unit + `"]`
	case c == core.CondOneOf:
		return "[5]"
	case c == core.CondType:
		return "string"
	case unit != "":
		return unit
	}
	return "5"
}

var places = map[core.Place]string{core.PlaceName: "X-Id", core.PlacePath: "$.id"}

func TestSubjectsWork(t *testing.T) {
	all := []core.Condition{core.CondEquals, core.CondNotEquals, core.CondContains, core.CondMatches, core.CondExists, core.CondNotExists,
		core.CondOneOf, core.CondLessThan, core.CondGreaterThan, core.CondLength, core.CondType}
	for kind, other := range map[core.Kind]core.Kind{core.KindREST: core.KindGRPC, core.KindGRPC: core.KindREST} {
		offered := map[core.Subject]bool{}
		for _, look := range core.Subjects(kind) {
			offered[look.Subject] = true
			for _, cond := range all {
				c := core.Check{Subject: look.Subject, Which: look.Which, Where: places[look.Subject.Place()], Condition: cond, Value: fitting(look.Subject, cond)}
				require.Equal(t, slices.Contains(core.Conditions(look.Subject), cond), c.Problem(kind) == "", "%s %s: %s", kind, c, c.Problem(kind))
			}
		}
		for _, look := range core.Subjects(other) {
			c := core.Check{Subject: look.Subject, Where: places[look.Subject.Place()], Condition: core.CondExists}
			require.Equal(t, offered[look.Subject], c.Problem(kind) == "", "%s %s", kind, c)
		}
	}
}

func TestSourcesWork(t *testing.T) {
	for _, kind := range []core.Kind{core.KindREST, core.KindGRPC} {
		for _, look := range core.Subjects(kind) {
			c := core.Capture{Name: "a", From: look.Subject, Which: look.Which, Where: places[look.Subject.Place()]}
			require.Equal(t, slices.Contains(core.Sources(kind), look), c.Problem(kind) == "", "%s %s", kind, c)
		}
	}
}

func TestLooksInWords(t *testing.T) {
	words := func(looks []core.Look) (out []string) {
		for _, l := range looks {
			out = append(out, l.String())
		}
		return out
	}
	require.Equal(t, []string{"status", "header", "body", "time", "size"}, words(core.Subjects(core.KindREST)))
	require.Equal(t, []string{"status", "header", "trailer", "first message", "last message", "any message", "every message", "time", "message count"},
		words(core.Subjects(core.KindGRPC)))
	require.Equal(t, []string{"body", "header"}, words(core.Sources(core.KindREST)))
	require.Equal(t, []string{"first message", "last message", "header", "trailer"}, words(core.Sources(core.KindGRPC)))
	require.Equal(t, "does not equal", core.CondNotEquals.Words())
}
