package rpctest

import (
	"context"
	"errors"
	"io"
	"net"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	reflectionv1 "google.golang.org/grpc/reflection/grpc_reflection_v1"
	reflectionv1alpha "google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
	testv1 "github.com/officiallysidsingh/pigeon/internal/rpc/rpctest/testpb/pigeon/test/v1"
)

// Target is the address Start returns; it only works with the returned dial.
const Target = "passthrough:///bufnet"

const bufSize = 1 << 20

// Option configures the test server.
type Option func(*config)

// ReflectionHandler answers one reflection request; ctx is the stream's
// context. Returning nil closes the stream without an error.
type ReflectionHandler func(ctx context.Context, req *reflectionv1.ServerReflectionRequest) *reflectionv1.ServerReflectionResponse

type config struct {
	reflection     bool
	v1alphaOnly    bool
	apiKey         string
	fakeReflection ReflectionHandler
	hook           CallHook
	streamEnd      func(fullMethod string)
	echoGate       <-chan struct{}
	endAfterFirst  bool
}

// CallHook runs at the start of every call that passed authentication,
// unary or streaming (reflection streams excepted), before the handler. A
// non-nil error fails the call with that error. A hook may block, for
// example until ctx is done, or send headers with grpc.SendHeader.
type CallHook func(ctx context.Context, fullMethod string) error

// WithCallHook runs h at the start of every call but reflection.
func WithCallHook(h CallHook) Option { return func(c *config) { c.hook = h } }

// WithStreamEnd calls f after the handler of every streaming call but
// reflection has returned, before the status is sent.
func WithStreamEnd(f func(fullMethod string)) Option { return func(c *config) { c.streamEnd = f } }

// WithEchoGate makes Chat wait for a value from gate before it echoes each
// message, so a test can order what the client sees.
func WithEchoGate(gate <-chan struct{}) Option { return func(c *config) { c.echoGate = gate } }

// WithChatEndAfterFirst makes Chat end the stream with OK right after it has
// read its first message, without echoing it.
func WithChatEndAfterFirst() Option { return func(c *config) { c.endAfterFirst = true } }

// WithReflection registers the v1 and v1alpha reflection services.
func WithReflection() Option { return func(c *config) { c.reflection = true } }

// WithReflectionV1AlphaOnly registers only the v1alpha reflection service.
func WithReflectionV1AlphaOnly() Option { return func(c *config) { c.v1alphaOnly = true } }

// WithAPIKey rejects every call, reflection included, whose metadata
// x-api-key is not key.
func WithAPIKey(key string) Option { return func(c *config) { c.apiKey = key } }

// WithFakeReflection registers a v1 reflection service whose answers come
// from h, for testing clients against misbehaving servers.
func WithFakeReflection(h ReflectionHandler) Option {
	return func(c *config) { c.fakeReflection = h }
}

// Server is a running test server.
type Server struct {
	reflectionCalls atomic.Int64
}

// ReflectionCalls reports how many reflection streams the server has opened.
func (s *Server) ReflectionCalls() int { return int(s.reflectionCalls.Load()) }

// Start runs the test server on bufconn and stops it when the test ends. The
// returned dial ignores its options and always dials the in-memory listener
// without transport security.
func Start(t testing.TB, opts ...Option) (target string, dial rpc.DialFunc) {
	t.Helper()
	_, target, dial = StartServer(t, opts...)
	return target, dial
}

// StartServer is Start that also returns the server handle.
func StartServer(t testing.TB, opts ...Option) (*Server, string, rpc.DialFunc) {
	t.Helper()
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}
	s := &Server{}
	lis := bufconn.Listen(bufSize)
	gs := grpc.NewServer(
		grpc.ChainUnaryInterceptor(cfg.unaryAuth),
		grpc.ChainStreamInterceptor(s.countReflection, cfg.streamAuth),
		// Route unknown methods through the interceptors so that calls to an
		// unregistered reflection service are counted too.
		grpc.UnknownServiceHandler(unknown),
	)
	testv1.RegisterEchoServiceServer(gs, echoServer{gate: cfg.echoGate, endAfterFirst: cfg.endAfterFirst})
	switch {
	case cfg.fakeReflection != nil:
		reflectionv1.RegisterServerReflectionServer(gs, fakeReflection{h: cfg.fakeReflection})
	case cfg.v1alphaOnly:
		reflectionv1alpha.RegisterServerReflectionServer(gs,
			reflection.NewServer(reflection.ServerOptions{Services: gs}))
	case cfg.reflection:
		reflection.Register(gs)
	}
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(gs.Stop)
	dial := func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target,
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
				return lis.DialContext(ctx)
			}),
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
	}
	return s, Target, dial
}

func unknown(_ any, ss grpc.ServerStream) error {
	method, _ := grpc.MethodFromServerStream(ss)
	return status.Errorf(codes.Unimplemented, "unknown method %s", method)
}

func (s *Server) countReflection(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, h grpc.StreamHandler) error {
	if strings.HasPrefix(info.FullMethod, "/grpc.reflection.") {
		s.reflectionCalls.Add(1)
	}
	return h(srv, ss)
}

func (c *config) check(ctx context.Context) error {
	if c.apiKey == "" {
		return nil
	}
	md, _ := metadata.FromIncomingContext(ctx)
	if v := md.Get("x-api-key"); len(v) != 1 || v[0] != c.apiKey {
		return status.Error(codes.Unauthenticated, "missing or invalid x-api-key")
	}
	return nil
}

func (c *config) unaryAuth(ctx context.Context, req any, info *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
	if err := c.check(ctx); err != nil {
		return nil, err
	}
	if c.hook != nil {
		if err := c.hook(ctx, info.FullMethod); err != nil {
			return nil, err
		}
	}
	return h(ctx, req)
}

func (c *config) streamAuth(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, h grpc.StreamHandler) error {
	if err := c.check(ss.Context()); err != nil {
		return err
	}
	if strings.HasPrefix(info.FullMethod, "/grpc.reflection.") {
		return h(srv, ss)
	}
	if c.hook != nil {
		if err := c.hook(ss.Context(), info.FullMethod); err != nil {
			return err
		}
	}
	err := h(srv, ss)
	if c.streamEnd != nil {
		c.streamEnd(info.FullMethod)
	}
	return err
}

type fakeReflection struct {
	reflectionv1.UnimplementedServerReflectionServer
	h ReflectionHandler
}

func (f fakeReflection) ServerReflectionInfo(st reflectionv1.ServerReflection_ServerReflectionInfoServer) error {
	for {
		req, err := st.Recv()
		if err != nil {
			return nil
		}
		resp := f.h(st.Context(), req)
		if resp == nil {
			return nil
		}
		if err := st.Send(resp); err != nil {
			return err
		}
	}
}

type echoServer struct {
	testv1.UnimplementedEchoServiceServer
	gate          <-chan struct{}
	endAfterFirst bool
}

// Echo returns the text and the received metadata, and copies the metadata
// into response headers prefixed "echo-".
func (echoServer) Echo(ctx context.Context, req *testv1.EchoRequest) (*testv1.EchoResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	resp := &testv1.EchoResponse{Text: req.GetText(), Metadata: map[string]string{}}
	header := metadata.MD{}
	for k, vs := range md {
		resp.MetadataKeys = append(resp.MetadataKeys, k)
		resp.Metadata[k] = strings.Join(vs, ",")
		if !strings.HasPrefix(k, ":") {
			header.Append("echo-"+k, vs...)
		}
	}
	sort.Strings(resp.MetadataKeys)
	if err := grpc.SetHeader(ctx, header); err != nil {
		return nil, err
	}
	return resp, nil
}

// Count sends n numbered messages, or streams until cancelled when n is 0.
func (echoServer) Count(req *testv1.CountRequest, st testv1.EchoService_CountServer) error {
	interval := time.Duration(req.GetIntervalMs()) * time.Millisecond
	for i := int32(1); req.GetN() == 0 || i <= req.GetN(); i++ {
		if i > 1 && interval > 0 {
			select {
			case <-st.Context().Done():
				return status.FromContextError(st.Context().Err()).Err()
			case <-time.After(interval):
			}
		}
		if err := st.Send(&testv1.CountResponse{Number: i}); err != nil {
			return err
		}
	}
	return nil
}

// Collect returns the received texts joined by commas.
func (echoServer) Collect(st testv1.EchoService_CollectServer) error {
	var texts []string
	for {
		req, err := st.Recv()
		if errors.Is(err, io.EOF) {
			return st.SendAndClose(&testv1.CollectResponse{Text: strings.Join(texts, ",")})
		}
		if err != nil {
			return err
		}
		texts = append(texts, req.GetText())
	}
}

// Chat echoes each received message, after a value from the gate when there
// is one.
func (e echoServer) Chat(st testv1.EchoService_ChatServer) error {
	for {
		req, err := st.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if e.endAfterFirst {
			return nil
		}
		if e.gate != nil {
			select {
			case <-e.gate:
			case <-st.Context().Done():
				return status.FromContextError(st.Context().Err()).Err()
			}
		}
		if err := st.Send(&testv1.EchoResponse{Text: req.GetText()}); err != nil {
			return err
		}
	}
}

// Fail returns the requested status with one ErrorInfo detail. Code 0
// succeeds and echoes the message.
func (echoServer) Fail(_ context.Context, req *testv1.FailRequest) (*testv1.EchoResponse, error) {
	if req.GetCode() == 0 {
		return &testv1.EchoResponse{Text: req.GetMessage()}, nil
	}
	st, err := status.New(codes.Code(req.GetCode()), req.GetMessage()).WithDetails(&errdetails.ErrorInfo{
		Reason:   "TEST_FAILURE",
		Domain:   "pigeon.test",
		Metadata: map[string]string{"code": codes.Code(req.GetCode()).String()},
	})
	if err != nil {
		return nil, err
	}
	return nil, st.Err()
}

// Shape returns the message it was given.
func (echoServer) Shape(_ context.Context, req *testv1.Everything) (*testv1.Everything, error) {
	return req, nil
}
