package engine_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
)

func TestCatalogOfAPreparedRequest(t *testing.T) {
	srv, target, dial := rpctest.StartServer(t, rpctest.WithReflection())
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "host", Value: target}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "{{host}}"
	ref := create(t, s, col, g)
	e := &engine.Engine{Store: s, RPC: &rpc.Client{Dial: dial}}
	p, err := e.Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)

	cat, err := e.Catalog(t.Context(), p)
	require.NoError(t, err, "the target's variable is resolved")
	var names []string
	for _, svc := range cat.Services {
		names = append(names, svc.Name)
	}
	require.Contains(t, names, echoService)
	calls := srv.ReflectionCalls()

	_, err = e.Catalog(t.Context(), p)
	require.NoError(t, err)
	require.Equal(t, calls, srv.ReflectionCalls(), "the catalog is cached")

	require.NoError(t, e.Forget(p))
	_, err = e.Catalog(t.Context(), p)
	require.NoError(t, err)
	require.Greater(t, srv.ReflectionCalls(), calls, "forgotten, it is discovered again")
}

func TestCatalogErrors(t *testing.T) {
	e, ref := streamEngine(t, "Echo", "")
	p, err := e.Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	p.Resolved.Secrets = []string{secret}
	p.Resolved.Request.GRPC.Target = "passthrough:///" + secret
	e.RPC = &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) { return nil, errors.New("no") }}
	_, err = e.Catalog(t.Context(), p)
	require.EqualError(t, err, "connect to passthrough:///***: no")

	rest, err := e.Prepare(engine.SendOptions{Ref: create(t, e.Store, "api", restReq("get", "https://x/"))})
	require.NoError(t, err)
	_, err = e.Catalog(t.Context(), rest)
	require.EqualError(t, err, "not a gRPC request")
	require.EqualError(t, e.Forget(rest), "not a gRPC request")

	e.RPC = nil
	_, err = e.Catalog(t.Context(), p)
	require.EqualError(t, err, "gRPC is not configured")
	require.EqualError(t, e.Forget(p), "gRPC is not configured")
}
