package rpc

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestTLSConfig(t *testing.T) {
	require.Nil(t, tlsConfig(core.TLSPlaintext))
	require.Nil(t, tlsConfig(""))

	on := tlsConfig(core.TLSOn)
	require.NotNil(t, on)
	require.False(t, on.InsecureSkipVerify)
	require.Nil(t, on.RootCAs, "nil RootCAs uses the system roots")

	require.True(t, tlsConfig(core.TLSInsecure).InsecureSkipVerify)
}

func TestTransportCredentials(t *testing.T) {
	require.Equal(t, "insecure", transportCredentials(core.TLSPlaintext).Info().SecurityProtocol)
	require.Equal(t, "tls", transportCredentials(core.TLSOn).Info().SecurityProtocol)
	require.Equal(t, "tls", transportCredentials(core.TLSInsecure).Info().SecurityProtocol)
}
