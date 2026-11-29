package rpc_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

const (
	testProto    = "../../api/proto/pigeon/test/v1/test.proto"
	protoRoot    = "../../api/proto"
	echoService  = "pigeon.test.v1.EchoService"
	noReflection = "server does not support reflection; use proto files"
)

func reflectionSpec(target string, md ...core.Pair) core.GRPCSpec {
	return core.GRPCSpec{
		Target:    target,
		TLS:       core.TLSPlaintext,
		Discovery: core.Discovery{Source: core.DiscoveryReflection},
		Metadata:  md,
	}
}

func protoSpec(files []string, importPaths ...string) core.GRPCSpec {
	return core.GRPCSpec{
		TLS: core.TLSPlaintext,
		Discovery: core.Discovery{
			Source:      core.DiscoveryProto,
			ProtoFiles:  files,
			ImportPaths: importPaths,
		},
	}
}

// method returns a method of the test service, discovered from test.proto.
func method(t *testing.T, name string) rpc.Method {
	t.Helper()
	var c rpc.Client
	cat, err := c.Discover(t.Context(), protoSpec([]string{testProto}))
	require.NoError(t, err)
	m, err := cat.Method(echoService, name)
	require.NoError(t, err)
	return m
}

// summary flattens a catalog into comparable lines.
func summary(cat *rpc.Catalog) []string {
	var out []string
	for _, s := range cat.Services {
		for _, m := range s.Methods {
			out = append(out, fmt.Sprintf("%s %s/%s %d %s %s",
				s.Name, m.Service, m.Name, m.Kind, m.Input.FullName(), m.Output.FullName()))
		}
	}
	return out
}
