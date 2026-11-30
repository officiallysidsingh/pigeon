package engine_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
)

func TestVariablesInLookupOrder(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{
		{Name: "host", Value: "col.example"}, {Name: "id", Value: "1"}, {Name: "id", Value: "2"},
		{Name: "key", Value: "k", Secret: true},
	}})
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{
		{Name: "host", Value: "dev.example"}, {Name: "tok", Value: "s3cr3t", Secret: true},
	}}))
	ref := create(t, s, col, restReq("get", "https://{{host}}"))
	e := &engine.Engine{Store: s}

	got, err := e.Variables(ref, "dev")
	require.NoError(t, err)
	require.Equal(t, []core.Variable{
		{Name: "host", Value: "dev.example"}, {Name: "tok", Value: "s3cr3t", Secret: true},
		{Name: "id", Value: "1"}, {Name: "key", Value: "k", Secret: true},
	}, got, "the environment first, then the collection's, each name once")

	got, err = e.Variables(ref, "")
	require.NoError(t, err)
	require.Equal(t, []core.Variable{
		{Name: "host", Value: "col.example"}, {Name: "id", Value: "1"}, {Name: "key", Value: "k", Secret: true},
	}, got, "no environment: the collection's only")

	got, err = e.Variables(col, "")
	require.NoError(t, err)
	require.Len(t, got, 3, "a collection's own reference works too")
}

func TestVariablesErrors(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://x"))
	e := &engine.Engine{Store: s}

	_, err := e.Variables(ref, "ghost")
	require.EqualError(t, err, `environment "ghost" not found`)
	_, err = e.Variables("nope/x", "")
	require.Error(t, err, "a collection that does not exist")
}
