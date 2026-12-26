package core_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func check(s core.Subject, where string, c core.Condition, value string) core.Check {
	return core.Check{Subject: s, Where: where, Condition: c, Value: value, Enabled: true}
}

func off(c core.Check) core.Check { c.Enabled = false; return c }

func TestResolveChecks(t *testing.T) {
	scope := core.NewScope(map[string]string{"id": "42", "q": `say "hi"`, "key": "status", "none": "", "list": "[1]"}, nil, nil)
	r := core.NewREST("r")
	r.REST.URL = "http://x"
	r.Expect = []core.Check{
		check(core.SubjectBody, "$.{{key}}", core.CondEquals, "{{id}}"),
		check(core.SubjectBody, "$.a", core.CondEquals, "{{q}}"),
		check(core.SubjectBody, "$.a", core.CondOneOf, `["{{q}}", 3, {"k":"{{id}}"}]`),
		check(core.SubjectBody, "$.a", core.CondMatches, "[0-9]{{id}}"),
		check(core.SubjectBody, "$.a", core.CondEquals, "{{none}}"),
		check(core.SubjectStatus, "", core.CondEquals, " 201 "),
		off(check(core.SubjectStatus, "", core.CondEquals, "{{missing}}")),
	}
	r.Capture = []core.Capture{
		{Name: "a", From: core.SubjectBody, Where: "$.{{key}}", Enabled: true},
		{Name: "b", From: core.SubjectBody, Where: "$.{{missing}}"},
	}
	got, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, scope)
	require.NoError(t, err, "a variable of a row that is off is not needed")

	text := func(c core.Check) core.Check { c.AsText = true; return c }
	require.Equal(t, []core.Check{
		text(check(core.SubjectBody, "$.status", core.CondEquals, `"42"`)),
		text(check(core.SubjectBody, "$.a", core.CondEquals, `say "hi"`)),
		text(check(core.SubjectBody, "$.a", core.CondOneOf, `["say \"hi\"",3,{"k":"42"}]`)),
		text(check(core.SubjectBody, "$.a", core.CondMatches, "[0-9]42")),
		text(check(core.SubjectBody, "$.a", core.CondEquals, `""`)),
		check(core.SubjectStatus, "", core.CondEquals, " 201 "),
	}, got.Request.Expect)
	require.Equal(t, []core.Capture{{Name: "a", From: core.SubjectBody, Where: "$.status", Enabled: true}}, got.Request.Capture)
	require.Equal(t, "{{id}}", r.Expect[0].Value, "the request given is not changed")
}

func TestResolveNamesTheMissingVariablesOfChecks(t *testing.T) {
	r := core.NewREST("r")
	r.REST.URL = "http://x"
	r.Expect = []core.Check{check(core.SubjectStatus, "", core.CondEquals, "{{b}}")}
	r.Capture = []core.Capture{{Name: "n", From: core.SubjectHeader, Where: "{{a}}", Enabled: true}}
	_, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.EqualError(t, err, "no value for {{a}}, {{b}}")
}

func TestHistoryMasksSecretsInChecks(t *testing.T) {
	env := &core.Environment{Variables: []core.Variable{
		{Name: "tok", Value: `s3"cret`, Secret: true}, {Name: "pin", Value: "987654", Secret: true}}}
	r := core.NewREST("r")
	r.REST.URL = "http://x"
	r.Expect = []core.Check{
		check(core.SubjectBody, "$.t", core.CondEquals, "{{tok}}"),
		check(core.SubjectBody, "$.t", core.CondEquals, "{{pin}}"),
		check(core.SubjectBody, "$.t", core.CondOneOf, `["s3\"cret",987654]`),
		check(core.SubjectBody, "$['987654']", core.CondEquals, "987654"),
	}
	r.Capture = []core.Capture{{Name: "n", From: core.SubjectBody, Where: "$['987654']", Enabled: true}}
	res, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, core.NewScope(nil, env, nil))
	require.NoError(t, err)
	e := core.NewHistoryEntry("1", time.Now(), "c/r", "", r, res, core.Result{Kind: core.KindREST})
	b, err := json.Marshal(e)
	require.NoError(t, err)
	require.NotContains(t, string(b), "cret")
	require.NotContains(t, string(b), "987654")
	require.Equal(t, "{{tok}}", e.Saved.Expect[0].Value)
	require.Equal(t, "***", e.Sent.Expect[0].Value)
	require.Equal(t, `["***","***"]`, e.Saved.Expect[2].Value)
	require.Equal(t, "$['***']", e.Saved.Capture[0].Where)
}

func TestHistoryEntryWithoutChecksIsUnchanged(t *testing.T) {
	b, err := json.Marshal(core.NewREST("r"))
	require.NoError(t, err)
	for _, field := range []string{"expect", "capture"} {
		require.False(t, strings.Contains(string(b), field), field)
	}
}
