package core_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestExpand(t *testing.T) {
	s := core.NewScope(nil, &core.Environment{Name: "e", Variables: []core.Variable{
		{Name: "a", Value: "1"},
		{Name: "b", Value: "2"},
		{Name: "c", Value: "{{b}}"},
		{Name: "dotted.name-x", Value: "D"},
	}}, nil)
	tests := []struct {
		name, in, want string
		missing        []string
	}{
		{"plain", "no variables", "no variables", nil},
		{"simple", "x{{a}}y", "x1y", nil},
		{"spaced", "{{ a }}", "1", nil},
		{"repeated", "{{a}}-{{a}}", "1-1", nil},
		{"adjacent", "{{a}}{{b}}", "12", nil},
		{"unknown", "{{zz}} {{yy}} {{zz}}", "{{zz}} {{yy}} {{zz}}", []string{"zz", "yy"}},
		{"dollar untouched", "{{$uuid}}", "{{$uuid}}", nil},
		{"unclosed", "{{a", "{{a", nil},
		{"unclosed after value", "{{a}} {{b", "1 {{b", nil},
		{"not re-expanded", "{{c}}", "{{b}}", nil},
		{"dots and dashes", "{{dotted.name-x}}", "D", nil},
		{"bad start", "{{1a}}", "{{1a}}", nil},
		{"empty braces", "{{}}", "{{}}", nil},
		{"inner space in name", "{{a b}}", "{{a b}}", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, missing, secrets := s.Expand(tc.in)
			require.Equal(t, tc.want, out)
			require.Equal(t, tc.missing, missing)
			require.Empty(t, secrets)
		})
	}
}

func TestExpandSecretsDeduplicatedInOrder(t *testing.T) {
	s := core.NewScope(nil, &core.Environment{Variables: []core.Variable{
		{Name: "t", Value: "tok", Secret: true},
		{Name: "u", Value: "usr", Secret: true},
		{Name: "p", Value: "plain"},
	}}, nil)
	out, missing, secrets := s.Expand("{{u}} {{t}} {{p}} {{u}}")
	require.Equal(t, "usr tok plain usr", out)
	require.Empty(t, missing)
	require.Equal(t, []string{"usr", "tok"}, secrets)
}

func TestScopePrecedence(t *testing.T) {
	env := &core.Environment{Variables: []core.Variable{
		{Name: "x", Value: "env", Secret: true},
		{Name: "y", Value: "env-y"},
	}}
	coll := []core.Variable{
		{Name: "x", Value: "coll"},
		{Name: "y", Value: "coll-y"},
		{Name: "z", Value: "coll-z", Secret: true},
	}
	s := core.NewScope(map[string]string{"x": "override"}, env, coll)

	out, _, secrets := s.Expand("{{x}} {{y}} {{z}}")
	require.Equal(t, "override env-y coll-z", out)
	require.Equal(t, []string{"coll-z"}, secrets, "override values are never secret")

	// Without overrides the environment wins over the collection.
	out, _, secrets = core.NewScope(nil, env, coll).Expand("{{x}}")
	require.Equal(t, "env", out)
	require.Equal(t, []string{"env"}, secrets)

	// Without an environment the collection answers.
	out, _, _ = core.NewScope(nil, nil, coll).Expand("{{x}}")
	require.Equal(t, "coll", out)

	// An empty scope has nothing.
	out, missing, _ := core.NewScope(nil, nil, nil).Expand("{{x}}")
	require.Equal(t, "{{x}}", out)
	require.Equal(t, []string{"x"}, missing)
}

func TestScopeDoesNotAliasInputs(t *testing.T) {
	over := map[string]string{"a": "1"}
	s := core.NewScope(over, nil, nil)
	over["a"] = "changed"
	out, _, _ := s.Expand("{{a}}")
	require.Equal(t, "1", out)
}

func TestMissingVariablesError(t *testing.T) {
	err := &core.MissingVariablesError{Names: []string{"a", "b"}}
	require.Equal(t, "missing variables: a, b", err.Error())
}

func TestReferences(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []core.Reference
	}{
		{"no variables", nil},
		{"x{{a}}y", []core.Reference{{Start: 1, End: 6, Name: "a"}}},
		{"{{ a }}{{b}}", []core.Reference{{Start: 0, End: 7, Name: "a"}, {Start: 7, End: 12, Name: "b"}}},
		{"{{dotted.name-x}}", []core.Reference{{Start: 0, End: 17, Name: "dotted.name-x"}}},
		{"{{$uuid}} {{1a}} {{}} {{a b}} {{a", nil},
	} {
		require.Equal(t, tc.want, core.References(tc.in), tc.in)
	}
}

func TestValidVariableName(t *testing.T) {
	for _, name := range []string{"a", "_x", "base_url", "a.b-c", "A9"} {
		require.True(t, core.ValidVariableName(name), name)
	}
	for _, name := range []string{"", "1a", "$uuid", "a b", "a}", "-a", "a\n"} {
		require.False(t, core.ValidVariableName(name), name)
	}
}

func TestRequestVariableNames(t *testing.T) {
	r := core.NewREST("n {{name}}")
	r.REST.Method = "{{method}}"
	r.REST.URL = "https://{{host}}/{{path}}"
	r.REST.Params = []core.Pair{{Name: "{{p}}", Value: "{{host}}"}}
	r.REST.Headers = []core.Pair{{Name: "h", Value: "{{h}}", Enabled: false}}
	r.REST.Body = core.Body{Type: core.BodyJSON, Content: `{"a": "{{b}}"}`, File: "{{file}}",
		Form: []core.Pair{{Name: "f", Value: "{{f}}"}}, Parts: []core.Part{{Name: "{{pn}}", Value: "v", File: "{{pf}}"}}}
	r.Auth = core.Auth{Type: core.AuthBasic, Username: "{{user}}", Password: "{{ pass }}"}
	require.Equal(t, []string{"host", "path", "p", "h", "b", "file", "f", "pn", "pf", "user", "pass"}, r.VariableNames())

	r.Auth.Type = core.AuthInherit
	require.NotContains(t, r.VariableNames(), "user", "inherited auth is not the request's own")

	g := core.NewGRPC("g")
	g.GRPC.Target = "{{target}}"
	g.GRPC.Service = "{{svc}}"
	g.GRPC.Message = `{"x": "{{m}}"}`
	g.GRPC.Metadata = []core.Pair{{Name: "k", Value: "{{md}}"}}
	g.GRPC.Discovery.ProtoFiles = []string{"{{proto}}"}
	g.GRPC.Discovery.ImportPaths = []string{"{{imp}}"}
	g.Auth = core.Auth{Type: core.AuthAPIKey, HeaderName: "{{hn}}", HeaderValue: "{{hv}}"}
	require.Equal(t, []string{"target", "m", "md", "proto", "imp", "hn", "hv"}, g.VariableNames())
	require.Empty(t, core.NewREST("x").VariableNames())
}
