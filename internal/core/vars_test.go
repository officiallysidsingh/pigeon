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
		{"dollar untouched", "{{$other}}", "{{$other}}", nil},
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
	require.Equal(t, []string{"override", "coll-z"}, secrets, "an override of a secret variable is secret")

	// An override is secret when any variable of its name is marked secret,
	// and not otherwise.
	over := map[string]string{"y": "over-y", "z": "over-z", "new": "over-new"}
	out, _, secrets = core.NewScope(over, env, coll).Expand("{{y}} {{z}} {{new}}")
	require.Equal(t, "over-y over-z over-new", out)
	require.Equal(t, []string{"over-z"}, secrets)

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
	require.Equal(t, "no value for {{a}}, {{b}}", err.Error())
	require.Equal(t, "no value for {{a}}", (&core.MissingVariablesError{Names: []string{"a"}}).Error())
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
		{"{{$uuid}}", []core.Reference{{Start: 0, End: 9, Name: "$uuid"}}},
		{"{{$other}} {{1a}} {{}} {{a b}} {{a", nil},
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

func TestCapturedOrder(t *testing.T) {
	env := &core.Environment{Variables: []core.Variable{{Name: "over", Value: "env"}, {Name: "kept", Value: "env"}, {Name: "hidden", Value: "env", Secret: true}, {Name: "env", Value: "env"}}}
	plain := core.NewScope(map[string]string{"over": "override"}, env, []core.Variable{{Name: "col", Value: "collection"}})
	s := plain.WithCaptured([]core.Variable{{Name: "over", Value: "captured"}, {Name: "kept", Value: "captured"},
		{Name: "hidden", Value: "captured-secret"}, {Name: "col", Value: "captured"}, {Name: "own", Value: "captured-own", Secret: true}})
	out, missing, secrets := s.Expand("{{over}} {{kept}} {{env}} {{col}} {{hidden}} {{own}}")
	require.Equal(t, "override captured env captured captured-secret captured-own", out)
	require.Empty(t, missing)
	require.Equal(t, []string{"captured-secret", "captured-own"}, secrets, "one the environment marks is secret too")
	out, _, _ = plain.Expand("{{kept}}")
	require.Equal(t, "env", out, "the scope it was made from has not changed")
}
