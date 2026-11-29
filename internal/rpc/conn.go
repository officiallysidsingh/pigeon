package rpc

import "google.golang.org/grpc"

// DialFunc opens a client connection. It has the signature of grpc.NewClient
// so tests can substitute an in-memory transport.
type DialFunc func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error)
