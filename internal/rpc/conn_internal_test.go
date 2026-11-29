package rpc

import (
	"testing"

	"github.com/stretchr/testify/require"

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
