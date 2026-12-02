package rpc

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	grpcresolver "google.golang.org/grpc/resolver"
	"google.golang.org/grpc/resolver/manual"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestTLSConfig(t *testing.T) {
	on := tlsConfig(core.TLSOn)
	require.False(t, on.InsecureSkipVerify)
	require.Nil(t, on.RootCAs, "nil RootCAs uses the system roots")

	require.True(t, tlsConfig(core.TLSInsecure).InsecureSkipVerify)
}

func TestTransportCredentials(t *testing.T) {
	for mode, want := range map[core.TLSMode]string{
		core.TLSPlaintext: "insecure",
		core.TLSOn:        "tls",
		core.TLSInsecure:  "tls",
	} {
		creds, err := transportCredentials(mode)
		require.NoError(t, err)
		require.Equal(t, want, creds.Info().SecurityProtocol, mode)
	}
	for _, mode := range []core.TLSMode{"", "tsl"} {
		_, err := transportCredentials(mode)
		require.EqualError(t, err, `unknown tls mode "`+string(mode)+`"`)
	}
}

func TestDialHandsTheTargetOverAsWritten(t *testing.T) {
	for _, target := range []string{
		"localhost:50051",
		"127.0.0.1:50051",
		"[::1]:50051",
		"dns:///localhost:50051",
		"unix:///tmp/pigeon.sock",
		"passthrough:///localhost:50051",
		"xds:///service",
		"",
	} {
		var got string
		c := Client{Dial: func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
			got = target
			return nil, errors.New("not dialled")
		}}
		_, err := c.dial(core.GRPCSpec{Target: target, TLS: core.TLSPlaintext})
		require.EqualError(t, err, "connect to "+target+": not dialled")
		require.Equal(t, target, got)
	}
}

// TestDialDisablesServiceConfigLookup pins that the resolver is told not to
// fetch a service config: for a target without a scheme the dns resolver
// would otherwise look up a TXT record, which can stall for seconds.
func TestDialDisablesServiceConfigLookup(t *testing.T) {
	r := manual.NewBuilderWithScheme("pigeontest")
	built := make(chan bool, 1)
	r.BuildCallback = func(_ grpcresolver.Target, _ grpcresolver.ClientConn, o grpcresolver.BuildOptions) {
		built <- o.DisableServiceConfig
	}
	c := Client{Dial: func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target, append(opts, grpc.WithResolvers(r))...)
	}}
	conn, err := c.dial(core.GRPCSpec{Target: "pigeontest:///server", TLS: core.TLSPlaintext})
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	conn.Connect()
	select {
	case disabled := <-built:
		require.True(t, disabled, "the resolver may fetch a service config")
	case <-time.After(10 * time.Second):
		t.Fatal("the resolver was not built")
	}
}

func TestOutgoingMetadataSkipsRowsWithNoName(t *testing.T) {
	md := outgoingMetadata([]core.Pair{
		{Value: "lost", Enabled: true}, {Name: "X-A", Value: "1", Enabled: true}, {Enabled: true},
		{Name: "x-off", Value: "2"},
	})
	require.Equal(t, map[string][]string{"x-a": {"1"}}, map[string][]string(md))
}
