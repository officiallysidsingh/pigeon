package rpc

import "google.golang.org/grpc"

// StreamExited is closed once every goroutine s started has returned.
func StreamExited(s *Stream) <-chan struct{} { return s.exited }

// StreamConn is the connection s opened.
func StreamConn(s *Stream) *grpc.ClientConn { return s.conn }

// SetAfterSendMsg makes c call f after every successful SendMsg of a stream.
func SetAfterSendMsg(c *Client, f func(*Stream)) { c.afterSendMsg = f }

// StreamReceiveEnded is closed once s has stopped receiving.
func StreamReceiveEnded(s *Stream) <-chan struct{} { return s.recvEnded }

// SetBeforeClose makes c call f once a stream has stopped receiving, before
// it is closed.
func SetBeforeClose(c *Client, f func(*Stream)) { c.beforeClose = f }
