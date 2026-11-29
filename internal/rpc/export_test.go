package rpc

import "google.golang.org/grpc"

// StreamExited is closed once every goroutine s started has returned.
func StreamExited(s *Stream) <-chan struct{} { return s.exited }

// StreamConn is the connection s opened.
func StreamConn(s *Stream) *grpc.ClientConn { return s.conn }
