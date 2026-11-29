package rpc

import (
	"crypto/tls"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// DialFunc opens a client connection. It has the signature of grpc.NewClient
// so tests can substitute an in-memory transport.
type DialFunc func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error)

// tlsConfig returns the TLS settings for mode, or nil for plaintext. A nil
// RootCAs makes crypto/tls verify against the system roots.
func tlsConfig(mode core.TLSMode) *tls.Config {
	switch mode {
	case core.TLSOn:
		return &tls.Config{MinVersion: tls.VersionTLS12}
	case core.TLSInsecure:
		return &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true}
	default:
		return nil
	}
}

func transportCredentials(mode core.TLSMode) credentials.TransportCredentials {
	if cfg := tlsConfig(mode); cfg != nil {
		return credentials.NewTLS(cfg)
	}
	return insecure.NewCredentials()
}

// dial opens a connection to spec.Target secured as spec.TLS says.
func (c *Client) dial(spec core.GRPCSpec) (*grpc.ClientConn, error) {
	dial := c.Dial
	if dial == nil {
		dial = grpc.NewClient
	}
	return dial(spec.Target, grpc.WithTransportCredentials(transportCredentials(spec.TLS)))
}

// outgoingMetadata holds the enabled pairs, with names lower-cased.
func outgoingMetadata(pairs []core.Pair) metadata.MD {
	md := metadata.MD{}
	for _, p := range pairs {
		if p.Enabled {
			md.Append(p.Name, p.Value)
		}
	}
	return md
}
