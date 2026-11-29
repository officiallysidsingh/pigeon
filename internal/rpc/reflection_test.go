package rpc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	reflectionv1 "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
	testv1 "github.com/officiallysidsingh/pigeon/internal/rpc/rpctest/testpb/pigeon/test/v1"
)

type (
	request  = reflectionv1.ServerReflectionRequest
	response = reflectionv1.ServerReflectionResponse
)

func listed() *response {
	return &response{MessageResponse: &reflectionv1.ServerReflectionResponse_ListServicesResponse{
		ListServicesResponse: &reflectionv1.ListServiceResponse{Service: []*reflectionv1.ServiceResponse{
			{Name: "grpc.reflection.v1.ServerReflection"},
			{Name: echoService},
		}},
	}}
}

func filesResponse(raw ...[]byte) *response {
	return &response{MessageResponse: &reflectionv1.ServerReflectionResponse_FileDescriptorResponse{
		FileDescriptorResponse: &reflectionv1.FileDescriptorResponse{FileDescriptorProto: raw},
	}}
}

func errorResponse(code codes.Code, msg string) *response {
	return &response{MessageResponse: &reflectionv1.ServerReflectionResponse_ErrorResponse{
		ErrorResponse: &reflectionv1.ErrorResponse{ErrorCode: int32(code), ErrorMessage: msg},
	}}
}

func marshal(t *testing.T, fdp *descriptorpb.FileDescriptorProto) []byte {
	t.Helper()
	raw, err := proto.Marshal(fdp)
	require.NoError(t, err)
	return raw
}

func fileProto(fd protoreflect.FileDescriptor) *descriptorpb.FileDescriptorProto {
	return protodesc.ToFileDescriptorProto(fd)
}

// testFileOnly answers the symbol query with test.proto alone, leaving its
// imports to be fetched by name, which byName answers.
func testFileOnly(t *testing.T, byName func(string) *response) rpctest.ReflectionHandler {
	t.Helper()
	return serveOnly(t, fileProto(testv1.File_pigeon_test_v1_test_proto), byName)
}

// serveOnly answers the symbol query with fdp alone and file-name queries
// with byName.
func serveOnly(t *testing.T, fdp *descriptorpb.FileDescriptorProto, byName func(string) *response) rpctest.ReflectionHandler {
	t.Helper()
	testFile := marshal(t, fdp)
	return func(_ context.Context, req *request) *response {
		switch {
		case req.GetListServices() != "":
			return listed()
		case req.GetFileContainingSymbol() != "":
			return filesResponse(testFile)
		default:
			return byName(req.GetFileByFilename())
		}
	}
}

func discoverFake(t *testing.T, h rpctest.ReflectionHandler) (*rpc.Catalog, error) {
	t.Helper()
	target, dial := rpctest.Start(t, rpctest.WithFakeReflection(h))
	c := rpc.Client{Dial: dial}
	return c.Discover(t.Context(), reflectionSpec(target))
}

func TestDiscoverFetchesMissingImportsByName(t *testing.T) {
	var asked []string
	cat, err := discoverFake(t, testFileOnly(t, func(name string) *response {
		asked = append(asked, name)
		fd, err := protoregistry.GlobalFiles.FindFileByPath(name)
		if err != nil {
			return errorResponse(codes.NotFound, "not found")
		}
		return filesResponse(marshal(t, fileProto(fd)))
	}))
	require.NoError(t, err)
	require.Equal(t, wantSummary, summary(cat))
	require.ElementsMatch(t, []string{
		"google/protobuf/any.proto", "google/protobuf/duration.proto", "google/protobuf/timestamp.proto",
	}, asked)
}

func TestDiscoverFallsBackToBuiltInWellKnownTypes(t *testing.T) {
	for name, byName := range map[string]func(string) *response{
		"not found":    func(string) *response { return errorResponse(codes.NotFound, "no such file") },
		"another file": func(string) *response { return filesResponse() },
	} {
		t.Run(name, func(t *testing.T) {
			cat, err := discoverFake(t, testFileOnly(t, byName))
			require.NoError(t, err)
			require.Equal(t, wantSummary, summary(cat))
			_, err = cat.Types().FindMessageByName("google.protobuf.Timestamp")
			require.NoError(t, err)
		})
	}
}

func TestDiscoverReflectionFailures(t *testing.T) {
	testFile := fileProto(testv1.File_pigeon_test_v1_test_proto)
	unlinked := proto.CloneOf(testFile)
	unlinked.Dependency = nil
	unlinkedRaw := marshal(t, unlinked)
	// withImport is test.proto importing one more file.
	withImport := func(dep string) *descriptorpb.FileDescriptorProto {
		fdp := proto.CloneOf(testFile)
		fdp.Dependency = append(fdp.Dependency, dep)
		return fdp
	}
	notFound := func(string) *response { return errorResponse(codes.NotFound, "no such file") }

	for name, tc := range map[string]struct {
		h    rpctest.ReflectionHandler
		want string
	}{
		"list error": {
			h:    func(context.Context, *request) *response { return errorResponse(codes.PermissionDenied, "not for you") },
			want: "reflection: rpc error: code = PermissionDenied desc = not for you",
		},
		"list answered with files": {
			h:    func(context.Context, *request) *response { return filesResponse() },
			want: "reflection: unexpected response",
		},
		"stream closed": {
			h:    func(context.Context, *request) *response { return nil },
			want: "reflection: EOF",
		},
		"symbol answered with list": {
			h:    func(context.Context, *request) *response { return listed() },
			want: "reflection: unexpected response",
		},
		"undecodable descriptor": {
			h: func(_ context.Context, req *request) *response {
				if req.GetListServices() != "" {
					return listed()
				}
				return filesResponse([]byte{0xff})
			},
			want: "reflection: decode file descriptor: ",
		},
		"import not found": {
			h:    serveOnly(t, withImport("other/missing.proto"), notFound),
			want: "reflection: rpc error: code = NotFound desc = no such file",
		},
		"unknown google/protobuf import not found": {
			h:    serveOnly(t, withImport("google/protobuf/nope.proto"), notFound),
			want: "reflection: rpc error: code = NotFound desc = no such file",
		},
		"import answered with another file": {
			h:    serveOnly(t, withImport("other/missing.proto"), func(string) *response { return filesResponse() }),
			want: `reflection: server did not return "other/missing.proto"`,
		},
		"well-known import refused": {
			h:    testFileOnly(t, func(string) *response { return errorResponse(codes.Unauthenticated, "who are you") }),
			want: "reflection: rpc error: code = Unauthenticated desc = who are you",
		},
		"well-known import answered badly": {
			h:    testFileOnly(t, func(string) *response { return listed() }),
			want: "reflection: unexpected response",
		},
		"files do not link": {
			h: func(_ context.Context, req *request) *response {
				if req.GetListServices() != "" {
					return listed()
				}
				return filesResponse(unlinkedRaw)
			},
			want: "reflection: link descriptors: ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := discoverFake(t, tc.h)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestDiscoverReflectionErrorKeepsStatus(t *testing.T) {
	_, err := discoverFake(t, func(context.Context, *request) *response { return errorResponse(codes.NotFound, "x") })
	require.Equal(t, codes.NotFound, status.Code(err))
}
