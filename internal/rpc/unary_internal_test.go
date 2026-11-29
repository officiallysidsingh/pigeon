package rpc

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestCodeName(t *testing.T) {
	want := []string{
		"OK", "CANCELLED", "UNKNOWN", "INVALID_ARGUMENT", "DEADLINE_EXCEEDED", "NOT_FOUND",
		"ALREADY_EXISTS", "PERMISSION_DENIED", "RESOURCE_EXHAUSTED", "FAILED_PRECONDITION",
		"ABORTED", "OUT_OF_RANGE", "UNIMPLEMENTED", "INTERNAL", "UNAVAILABLE", "DATA_LOSS",
		"UNAUTHENTICATED",
	}
	for i, name := range want {
		require.Equal(t, name, codeName(codes.Code(i)))
	}
	require.Equal(t, "CODE_99", codeName(codes.Code(99)))
}

func TestMetadataPairs(t *testing.T) {
	require.Empty(t, metadataPairs(nil))
	got := metadataPairs(metadata.MD{
		"b":     {"2"},
		"a-bin": {"\x00", "\xff"},
		"a":     {"y", "x"},
	})
	pair := func(n, v string) core.Pair { return core.Pair{Name: n, Value: v, Enabled: true} }
	require.Equal(t, []core.Pair{
		pair("a", "y"), pair("a", "x"), pair("a-bin", "AA=="), pair("a-bin", "/w=="), pair("b", "2"),
	}, got)
}

// TestResolverPrefersCatalogThenGlobal checks every lookup against a catalog
// that holds one message and one extension of its own.
func TestResolverPrefersCatalogThenGlobal(t *testing.T) {
	var c Client
	spec := core.GRPCSpec{Discovery: core.Discovery{
		Source:     core.DiscoveryProto,
		ProtoFiles: []string{"testdata/ext.proto"},
	}}
	cat, err := c.Discover(t.Context(), spec)
	require.NoError(t, err)
	r := resolver{types: cat.Types()}

	mt, err := r.FindMessageByName("pigeon.ext.Base")
	require.NoError(t, err)
	require.Equal(t, protoreflect.FullName("pigeon.ext.Base"), mt.Descriptor().FullName())
	mt, err = r.FindMessageByURL("type.googleapis.com/pigeon.ext.Base")
	require.NoError(t, err)
	require.Equal(t, protoreflect.FullName("pigeon.ext.Base"), mt.Descriptor().FullName())

	xt, err := r.FindExtensionByName("pigeon.ext.note")
	require.NoError(t, err)
	require.Equal(t, protoreflect.FullName("pigeon.ext.note"), xt.TypeDescriptor().FullName())
	xt, err = r.FindExtensionByNumber("pigeon.ext.Base", 100)
	require.NoError(t, err)
	require.Equal(t, protoreflect.FullName("pigeon.ext.note"), xt.TypeDescriptor().FullName())

	// Not in the catalog: the global registry answers.
	mt, err = r.FindMessageByName("google.protobuf.Duration")
	require.NoError(t, err)
	require.Equal(t, protoreflect.FullName("google.protobuf.Duration"), mt.Descriptor().FullName())
	_, err = r.FindMessageByURL("type.googleapis.com/google.rpc.ErrorInfo")
	require.NoError(t, err)

	_, err = r.FindMessageByName("nope.Missing")
	require.ErrorIs(t, err, protoregistry.NotFound)
	_, err = r.FindMessageByURL("type.googleapis.com/nope.Missing")
	require.ErrorIs(t, err, protoregistry.NotFound)
	_, err = r.FindExtensionByName("nope.missing")
	require.ErrorIs(t, err, protoregistry.NotFound)
	_, err = r.FindExtensionByNumber("google.protobuf.Duration", 100)
	require.ErrorIs(t, err, protoregistry.NotFound)
}
