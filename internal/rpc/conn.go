package rpc

import (
	"crypto/tls"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// DialFunc opens a client connection. It has the signature of grpc.NewClient
// so tests can substitute an in-memory transport.
type DialFunc func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error)

// tlsConfig returns the settings for a TLS mode. A nil RootCAs makes
// crypto/tls verify against the system roots.
func tlsConfig(mode core.TLSMode) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: mode == core.TLSInsecure}
}

// transportCredentials maps a TLS mode to credentials. Only plaintext is
// insecure; an empty or unknown mode is an error, never a downgrade.
func transportCredentials(mode core.TLSMode) (credentials.TransportCredentials, error) {
	switch mode {
	case core.TLSPlaintext:
		return insecure.NewCredentials(), nil
	case core.TLSOn, core.TLSInsecure:
		return credentials.NewTLS(tlsConfig(mode)), nil
	default:
		return nil, fmt.Errorf("unknown tls mode %q", mode)
	}
}

// dial opens a connection to spec.Target, as written, secured as spec.TLS
// says.
//
// The connection takes no service config from the resolver. For a target
// without a scheme grpc-go's dns resolver would otherwise look up a TXT
// record (_grpc_config.<host>) beside the addresses, and on a network whose
// DNS server does not answer quickly for a name like localhost that lookup
// stalls every connection for seconds. pigeon makes each call itself and
// sets its own deadline, so a service config published in DNS has nothing
// to add. The addresses are still resolved by the same resolver, every
// family the name has included.
func (c *Client) dial(spec core.GRPCSpec) (*grpc.ClientConn, error) {
	creds, err := transportCredentials(spec.TLS)
	if err != nil {
		return nil, err
	}
	dial := c.Dial
	if dial == nil {
		dial = grpc.NewClient
	}
	conn, err := dial(spec.Target, grpc.WithTransportCredentials(creds), grpc.WithDisableServiceConfig(),
		grpc.WithUserAgent(c.UserAgent))
	if err != nil {
		return nil, unreachable(fmt.Errorf("connect to %s: %w", spec.Target, err))
	}
	return conn, nil
}

// outgoingMetadata holds the enabled pairs that have a name, with names
// lower-cased. grpc-go refuses a call whose metadata has an empty key.
func outgoingMetadata(pairs []core.Pair) metadata.MD {
	md := metadata.MD{}
	for _, p := range pairs {
		if p.Enabled && p.Name != "" {
			md.Append(p.Name, p.Value)
		}
	}
	return md
}
