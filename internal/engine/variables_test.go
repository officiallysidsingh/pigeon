package engine_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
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

// TestUnresolvedMatchesWhatPrepareReports checks that the names a
// Resolver's Unresolved gives for a saved request are exactly those
// Prepare's MissingVariablesError names, wherever the auth comes from.
func TestUnresolvedMatchesWhatPrepareReports(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "host", Value: "h"}},
		Auth: core.Auth{Type: core.AuthBearer, Token: "{{col_tok}}"}})
	inner, err := s.CreateFolder(col, "inner")
	require.NoError(t, err)
	require.NoError(t, s.SaveFolder(inner, core.Folder{Name: "inner", Auth: core.Auth{Type: core.AuthBasic,
		Username: "{{user}}", Password: "{{pass}}"}}))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{{Name: "user", Value: "u"}}}))

	own := restReq("own", "https://{{host}}/{{path}}")
	own.Auth = core.Auth{Type: core.AuthAPIKey, HeaderName: "{{hn}}", HeaderValue: "{{hv}}"}
	fromCollection := restReq("via collection", "https://{{host}}/x")
	fromFolder := restReq("via folder", "https://{{missing}}/x")
	noEnv := restReq("via folder without an environment", "https://{{missing}}/x")
	g := core.NewGRPC("rpc")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "{{target}}:1", "a.B", "C"
	g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{"{{proto}}"}, ImportPaths: []string{"{{inc}}"}}
	g.GRPC.Metadata = []core.Pair{{Name: "k", Value: "{{md}}", Enabled: true}}
	g.Auth = core.Auth{Type: core.AuthNone}
	complete := restReq("complete", "https://{{host}}/x")
	complete.Auth = core.Auth{Type: core.AuthNone}

	e := &engine.Engine{Store: s}
	for _, tt := range []struct {
		parent store.Ref
		req    core.Request
		env    string
		want   []string
	}{
		{col, own, "", []string{"hn", "hv", "path"}},
		{col, fromCollection, "dev", []string{"col_tok"}},
		{inner, fromFolder, "dev", []string{"missing", "pass"}},
		{inner, noEnv, "", []string{"missing", "pass", "user"}},
		{col, g, "", []string{"inc", "md", "proto", "target"}},
		{col, complete, "", nil},
	} {
		ref := create(t, s, tt.parent, tt.req)
		res, err := e.Resolver(ref, tt.env)
		require.NoError(t, err, tt.req.Name)
		got := res.Unresolved(tt.req)
		assert.Equal(t, tt.want, got, tt.req.Name)
		_, err = e.Prepare(engine.SendOptions{Ref: ref, Env: tt.env})
		var missing *core.MissingVariablesError
		if tt.want == nil {
			assert.NoError(t, err, tt.req.Name)
		} else if assert.True(t, errors.As(err, &missing), tt.req.Name) {
			assert.Equal(t, missing.Names, got, "%s: the same as a send would report", tt.req.Name)
		}
	}

	// the request as edited counts, with its own auth in place of the saved one's
	ref := create(t, s, inner, restReq("edited", "https://x"))
	edited := restReq("edited", "https://{{new}}")
	edited.Auth = core.Auth{Type: core.AuthBearer, Token: "{{tok}}"}
	res, err := e.Resolver(ref, "dev")
	require.NoError(t, err)
	assert.Equal(t, []string{"new", "tok"}, res.Unresolved(edited))
	assert.Equal(t, []string{"new", "tok"}, res.Unresolved(edited), "the same answer again, from memory")

	_, err = e.Resolver(ref, "ghost")
	assert.EqualError(t, err, `environment "ghost" not found`)
	_, err = e.Resolver("api/nope", "")
	assert.Error(t, err)
	_, err = e.Resolver("nope/x", "")
	assert.Error(t, err)
}
