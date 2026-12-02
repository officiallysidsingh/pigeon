package rpc_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	reflectionv1 "google.golang.org/grpc/reflection/grpc_reflection_v1"
	grpcresolver "google.golang.org/grpc/resolver"
	"google.golang.org/grpc/resolver/manual"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
)

var wantSummary = []string{
	"pigeon.test.v1.EchoService pigeon.test.v1.EchoService/Echo 0 pigeon.test.v1.EchoRequest pigeon.test.v1.EchoResponse",
	"pigeon.test.v1.EchoService pigeon.test.v1.EchoService/Count 1 pigeon.test.v1.CountRequest pigeon.test.v1.CountResponse",
	"pigeon.test.v1.EchoService pigeon.test.v1.EchoService/Collect 2 pigeon.test.v1.EchoRequest pigeon.test.v1.CollectResponse",
	"pigeon.test.v1.EchoService pigeon.test.v1.EchoService/Chat 3 pigeon.test.v1.EchoRequest pigeon.test.v1.EchoResponse",
	"pigeon.test.v1.EchoService pigeon.test.v1.EchoService/Fail 0 pigeon.test.v1.FailRequest pigeon.test.v1.EchoResponse",
	"pigeon.test.v1.EchoService pigeon.test.v1.EchoService/Shape 0 pigeon.test.v1.Everything pigeon.test.v1.Everything",
}

func TestDiscoverByReflection(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	c := rpc.Client{Dial: dial}
	cat, err := c.Discover(t.Context(), reflectionSpec(target))
	require.NoError(t, err)
	require.Len(t, cat.Services, 1)
	svc := cat.Services[0]
	require.Equal(t, echoService, svc.Name)
	var names []string
	var kinds []rpc.MethodKind
	for _, m := range svc.Methods {
		names = append(names, m.Name)
		kinds = append(kinds, m.Kind)
	}
	require.Equal(t, []string{"Echo", "Count", "Collect", "Chat", "Fail", "Shape"}, names)
	require.Equal(t, []rpc.MethodKind{rpc.Unary, rpc.ServerStream, rpc.ClientStream, rpc.Bidi, rpc.Unary, rpc.Unary}, kinds)
	require.Equal(t, wantSummary, summary(cat))
}

func TestDiscoverTypesResolveEveryMessage(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	c := rpc.Client{Dial: dial}
	cat, err := c.Discover(t.Context(), reflectionSpec(target))
	require.NoError(t, err)
	for _, name := range []string{"pigeon.test.v1.Everything", "pigeon.test.v1.Inner", "google.protobuf.Timestamp", "google.protobuf.Any"} {
		_, err := cat.Types().FindMessageByName(protoreflect.FullName(name))
		require.NoError(t, err, name)
	}
}

func TestDiscoverFallsBackToV1Alpha(t *testing.T) {
	srv, target, dial := rpctest.StartServer(t, rpctest.WithReflectionV1AlphaOnly())
	c := rpc.Client{Dial: dial}
	cat, err := c.Discover(t.Context(), reflectionSpec(target))
	require.NoError(t, err)
	require.Equal(t, wantSummary, summary(cat))
	require.Equal(t, 2, srv.ReflectionCalls())
}

func TestDiscoverSendsMetadataToReflection(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection(), rpctest.WithAPIKey("k"))
	c := rpc.Client{Dial: dial}

	_, err := c.Discover(t.Context(), reflectionSpec(target,
		core.Pair{Name: "x-api-key", Value: "k", Enabled: false}))
	require.Error(t, err)
	require.Equal(t, codes.Unauthenticated, status.Code(err))

	cat, err := c.Discover(t.Context(), reflectionSpec(target,
		core.Pair{Name: "X-Api-Key", Value: "k", Enabled: true}))
	require.NoError(t, err)
	require.Equal(t, wantSummary, summary(cat))
}

func TestDiscoverErrorHidesMetadataValues(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection(), rpctest.WithAPIKey("right-key"))
	c := rpc.Client{Dial: dial}
	_, err := c.Discover(t.Context(), reflectionSpec(target,
		core.Pair{Name: "x-api-key", Value: "wrong-secret-value", Enabled: true}))
	require.Error(t, err)
	require.NotContains(t, err.Error(), "wrong-secret-value")
}

func TestDiscoverNoReflection(t *testing.T) {
	srv, target, dial := rpctest.StartServer(t)
	c := rpc.Client{Dial: dial}
	_, err := c.Discover(t.Context(), reflectionSpec(target))
	require.EqualError(t, err, noReflection)
	require.Equal(t, 2, srv.ReflectionCalls())

	// A failed discovery is not cached.
	_, err = c.Discover(t.Context(), reflectionSpec(target))
	require.EqualError(t, err, noReflection)
	require.Equal(t, 4, srv.ReflectionCalls())
}

func TestDiscoverFromProtoFiles(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	c := rpc.Client{Dial: dial}
	byReflection, err := c.Discover(t.Context(), reflectionSpec(target))
	require.NoError(t, err)

	// The proto path never dials.
	noDial := rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		t.Fatal("proto discovery dialled")
		return nil, nil
	}}
	for name, spec := range map[string]core.GRPCSpec{
		"own directory":         protoSpec([]string{testProto}),
		"name under import":     protoSpec([]string{"pigeon/test/v1/test.proto"}, protoRoot),
		"path inside import":    protoSpec([]string{testProto}, "testdata", protoRoot),
		"absolute import paths": protoSpec([]string{abs(t, testProto)}, abs(t, protoRoot)),
	} {
		t.Run(name, func(t *testing.T) {
			cat, err := noDial.Discover(t.Context(), spec)
			require.NoError(t, err)
			require.Equal(t, summary(byReflection), summary(cat))
			_, err = cat.Types().FindMessageByName("google.protobuf.Duration")
			require.NoError(t, err)
		})
	}
}

func TestDiscoverProtoSortsServicesAcrossFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "b.proto", "syntax = \"proto3\";\npackage b;\nimport \"a.proto\";\nservice Zeta { rpc Do(a.M) returns (a.M); }\nservice Beta { rpc Do(a.M) returns (a.M); }\n")
	write(t, dir, "a.proto", "syntax = \"proto3\";\npackage a;\nmessage M {}\nservice Alpha { rpc Do(M) returns (stream M); }\n")
	var c rpc.Client
	cat, err := c.Discover(t.Context(), protoSpec([]string{filepath.Join(dir, "b.proto"), filepath.Join(dir, "a.proto")}))
	require.NoError(t, err)
	var names []string
	for _, s := range cat.Services {
		names = append(names, s.Name)
	}
	require.Equal(t, []string{"a.Alpha", "b.Beta", "b.Zeta"}, names)
}

func TestDiscoverProtoSyntaxErrorNamesFileAndLine(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "bad.proto", "syntax = \"proto3\";\npackage bad;\nmessage M { string name = ; }\n")
	var c rpc.Client
	_, err := c.Discover(t.Context(), protoSpec([]string{path}))
	require.Error(t, err)
	require.Contains(t, err.Error(), "bad.proto:3:")
}

func TestDiscoverCachesAndForget(t *testing.T) {
	srv, target, dial := rpctest.StartServer(t, rpctest.WithReflection())
	c := rpc.Client{Dial: dial}
	spec := reflectionSpec(target)

	first, err := c.Discover(t.Context(), spec)
	require.NoError(t, err)
	second, err := c.Discover(t.Context(), spec)
	require.NoError(t, err)
	require.Same(t, first, second)
	require.Equal(t, 1, srv.ReflectionCalls())

	// Fields outside the key share the entry; the key fields do not.
	spec.Service, spec.Method, spec.Message = "s", "m", "{}"
	_, err = c.Discover(t.Context(), spec)
	require.NoError(t, err)
	require.Equal(t, 1, srv.ReflectionCalls())
	insecureSpec := spec
	insecureSpec.TLS = core.TLSInsecure
	_, err = c.Discover(t.Context(), insecureSpec)
	require.NoError(t, err)
	require.Equal(t, 2, srv.ReflectionCalls())

	c.Forget(spec)
	third, err := c.Discover(t.Context(), spec)
	require.NoError(t, err)
	require.NotSame(t, first, third)
	require.Equal(t, 3, srv.ReflectionCalls())
	_, err = c.Discover(t.Context(), insecureSpec)
	require.NoError(t, err)
	require.Equal(t, 3, srv.ReflectionCalls())
}

func TestDiscoverConcurrent(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	c := rpc.Client{Dial: dial}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			cat, err := c.Discover(t.Context(), reflectionSpec(target))
			if err == nil && len(cat.Services) != 1 {
				err = errors.New("wrong catalog")
			}
			if err != nil {
				t.Error(err)
			}
			c.Forget(reflectionSpec(target))
		})
	}
	wg.Wait()
}

func TestDiscoverUnreachableTarget(t *testing.T) {
	c := rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		return nil, errors.New("boom")
	}}
	_, err := c.Discover(t.Context(), reflectionSpec("orders:443"))
	require.EqualError(t, err, "connect to orders:443: boom")

	refused := rpc.Client{Dial: func(target string, _ ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target,
			grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
				return nil, errors.New("connection refused")
			}),
			grpc.WithTransportCredentials(insecure.NewCredentials()))
	}}
	_, err = refused.Discover(t.Context(), reflectionSpec("passthrough:///down"))
	require.ErrorContains(t, err, "connect to passthrough:///down: ")
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Equal(t, core.ReasonRefused, core.ReasonOf(err))
}

func TestDiscoverDefaultDial(t *testing.T) {
	var c rpc.Client
	_, err := c.Discover(t.Context(), reflectionSpec("%zz"))
	require.ErrorContains(t, err, "connect to %zz: ")
}

func TestDiscoverDefaultDeadline(t *testing.T) {
	var remaining []time.Duration
	h := func(ctx context.Context, req *reflectionv1.ServerReflectionRequest) *reflectionv1.ServerReflectionResponse {
		if dl, ok := ctx.Deadline(); ok {
			remaining = append(remaining, time.Until(dl))
		}
		return nil
	}
	target, dial := rpctest.Start(t, rpctest.WithFakeReflection(h))
	c := rpc.Client{Dial: dial}

	_, err := c.Discover(t.Context(), reflectionSpec(target))
	require.Error(t, err)
	require.Len(t, remaining, 1)
	require.Positive(t, remaining[0])
	require.LessOrEqual(t, remaining[0], 10*time.Second)

	// A deadline on ctx replaces the default.
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	_, err = c.Discover(ctx, reflectionSpec(target))
	require.Error(t, err)
	require.Len(t, remaining, 2)
	require.Greater(t, remaining[1], 10*time.Second)
}

func TestDiscoverWorksWithFrozenClock(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	frozen := func() time.Time { return time.Date(2001, 9, 9, 1, 46, 40, 0, time.UTC) }
	c := rpc.Client{Dial: dial, Now: frozen}
	cat, err := c.Discover(t.Context(), reflectionSpec(target))
	require.NoError(t, err)
	require.Equal(t, wantSummary, summary(cat))
}

func TestDiscoverHonoursCancellation(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	c := rpc.Client{Dial: dial}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := c.Discover(ctx, reflectionSpec(target))
	require.Equal(t, codes.Canceled, status.Code(err))
	_, err = c.Discover(ctx, protoSpec([]string{testProto}))
	require.ErrorIs(t, err, context.Canceled)
}

func TestCatalogMethodUnknown(t *testing.T) {
	var c rpc.Client
	cat, err := c.Discover(t.Context(), protoSpec([]string{testProto}))
	require.NoError(t, err)

	_, err = cat.Method("pigeon.test.v1.Nope", "Echo")
	require.EqualError(t, err, `unknown service "pigeon.test.v1.Nope"; available: pigeon.test.v1.EchoService`)
	_, err = cat.Method(echoService, "Nope")
	require.EqualError(t, err, `unknown method "Nope" in pigeon.test.v1.EchoService; available: Echo, Count, Collect, Chat, Fail, Shape`)

	m, err := cat.Method(echoService, "Chat")
	require.NoError(t, err)
	require.Equal(t, rpc.Bidi, m.Kind)
	require.Equal(t, echoService, m.Service)
}

func TestCatalogMethodUnknownWhenEmpty(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "empty.proto", "syntax = \"proto3\";\npackage empty;\n")
	var c rpc.Client
	cat, err := c.Discover(t.Context(), protoSpec([]string{path}))
	require.NoError(t, err)
	require.Empty(t, cat.Services)
	_, err = cat.Method("a.B", "C")
	require.EqualError(t, err, `unknown service "a.B"; available: none`)
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func abs(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.Abs(path)
	require.NoError(t, err)
	return p
}

func TestDiscoverRejectsUnknownTLSMode(t *testing.T) {
	dialled := false
	c := rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		dialled = true
		return nil, errors.New("dialled")
	}}
	for _, mode := range []core.TLSMode{"", "tsl"} {
		spec := reflectionSpec("orders:443")
		spec.TLS = mode
		_, err := c.Discover(t.Context(), spec)
		require.EqualError(t, err, `unknown tls mode "`+string(mode)+`"`)
	}
	require.False(t, dialled)
}

// TestDiscoverHostWithNoAddress drives grpc-go with a resolver that finds no
// address for the name, which is what its dns resolver reports for a name
// that does not exist; no name is looked up.
func TestDiscoverHostWithNoAddress(t *testing.T) {
	r := manual.NewBuilderWithScheme("noaddress")
	r.InitialState(grpcresolver.State{})
	c := rpc.Client{Dial: func(target string, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
		return grpc.NewClient(target, append(opts, grpc.WithResolvers(r))...)
	}}
	spec := reflectionSpec("noaddress:///nope.invalid:443")
	_, err := c.Discover(t.Context(), spec)
	require.ErrorContains(t, err, "connect to noaddress:///nope.invalid:443: ")
	require.ErrorContains(t, err, "produced zero addresses", "the text grpc-go gives")
	require.Equal(t, core.ReasonNoHost, core.ReasonOf(err))

	res := c.Unary(t.Context(), spec)
	require.Contains(t, res.Err, "produced zero addresses")
	require.Equal(t, core.ReasonNoHost, res.Reason)
}

func TestConnectCause(t *testing.T) {
	// what grpc-go wraps a failure to connect in comes off, down to the cause
	var c rpc.Client
	spec := reflectionSpec("127.0.0.1:1")
	res := c.Unary(t.Context(), spec)
	require.Equal(t, "dial tcp 127.0.0.1:1: connect: connection refused", rpc.ConnectCause(res.Err, spec.Target))
	_, err := c.Discover(t.Context(), spec)
	require.Equal(t, "dial tcp 127.0.0.1:1: connect: connection refused", rpc.ConnectCause(err.Error(), spec.Target))

	for text, want := range map[string]string{
		"connect to h:1: no route": "no route",
		`connect to h:1: connection error: desc = "transport: authentication handshake failed: tls: bad \"cert\""`: `tls: bad "cert"`,
		"connect to h:1: rpc error: code = Unavailable desc = name resolver error: produced zero addresses":        "produced zero addresses",
		// text that is not wrapped as expected is left as it is
		"connect to other:1: no route":                      "connect to other:1: no route",
		`connect to h:1: connection error: desc = "cut off`: `connection error: desc = "cut off`,
		"something else":                                    "something else",
	} {
		require.Equal(t, want, rpc.ConnectCause(text, "h:1"), text)
	}
}
