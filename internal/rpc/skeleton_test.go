package rpc_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

const everythingSkeleton = `{
  "name": "",
  "count": 0,
  "active": false,
  "colour": "COLOUR_UNSPECIFIED",
  "tags": [],
  "scores": {},
  "choiceText": "",
  "inner": {
    "label": "",
    "score": 0
  },
  "createdAt": "1970-01-01T00:00:00Z",
  "ttl": "0s",
  "extra": {},
  "child": {}
}`

func TestSkeletonEverything(t *testing.T) {
	require.Equal(t, everythingSkeleton, rpc.Skeleton(method(t, "Shape").Input))
}

func TestSkeletonRecursiveTerminates(t *testing.T) {
	md := method(t, "Shape").Input
	var v map[string]any
	require.NoError(t, json.Unmarshal([]byte(rpc.Skeleton(md)), &v))
	require.Equal(t, map[string]any{}, v["child"])
}

func TestSkeletonEmptyMessage(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "e.proto", "syntax = \"proto3\";\npackage e;\nmessage E {}\n")
	require.Equal(t, "{}", rpc.Skeleton(message(t, path, "e.E")))
}

func TestSkeletonRecursionIsPerBranch(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "n.proto", `syntax = "proto3";
package n;
message Node {
  Leaf a = 1;
  Leaf b = 2;
  Node next = 3;
  repeated Node many = 4;
}
message Leaf {
  Node back = 1;
  string s = 2;
}
`)
	require.Equal(t, `{
  "a": {
    "back": {},
    "s": ""
  },
  "b": {
    "back": {},
    "s": ""
  },
  "next": {},
  "many": []
}`, rpc.Skeleton(message(t, path, "n.Node")))
}

func TestSkeletonScalarsWellKnownAndOrder(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "w.proto", `syntax = "proto3";
package w;
import "google/protobuf/struct.proto";
import "google/protobuf/wrappers.proto";
import "google/protobuf/field_mask.proto";
import "google/protobuf/empty.proto";
message W {
  bytes raw = 2;
  double d = 1;
  optional string maybe = 3;
  google.protobuf.Struct st = 4;
  google.protobuf.Value val = 5;
  google.protobuf.ListValue lst = 6;
  google.protobuf.FieldMask mask = 7;
  google.protobuf.Empty empty = 8;
  google.protobuf.StringValue sv = 9;
  google.protobuf.BytesValue bv = 10;
  google.protobuf.BoolValue blv = 11;
  google.protobuf.Int64Value i64 = 12;
  google.protobuf.UInt32Value u32 = 13;
  google.protobuf.DoubleValue dv = 14;
  google.protobuf.FloatValue fv = 15;
  google.protobuf.Int32Value i32 = 16;
  google.protobuf.UInt64Value u64 = 17;
  fixed32 f32 = 18;
  sint64 s64 = 19;
  float fl = 20;
  map<string, W> nested = 21;
}
`)
	md := message(t, path, "w.W")
	require.Equal(t, `{
  "d": 0,
  "raw": "",
  "maybe": "",
  "st": {},
  "val": null,
  "lst": [],
  "mask": "",
  "empty": {},
  "sv": "",
  "bv": "",
  "blv": false,
  "i64": 0,
  "u32": 0,
  "dv": 0,
  "fv": 0,
  "i32": 0,
  "u64": 0,
  "f32": 0,
  "s64": 0,
  "fl": 0,
  "nested": {}
}`, rpc.Skeleton(md))
}

func TestSkeletonIsValidProtoJSON(t *testing.T) {
	var c rpc.Client
	cat, err := c.Discover(t.Context(), protoSpec([]string{testProto}))
	require.NoError(t, err)
	m, err := cat.Method(echoService, "Shape")
	require.NoError(t, err)
	msg := dynamicpb.NewMessage(m.Input)
	require.NoError(t, protojson.UnmarshalOptions{Resolver: cat.Types()}.Unmarshal([]byte(rpc.Skeleton(m.Input)), msg))
}

// message compiles path and returns the named message descriptor.
func message(t *testing.T, path, name string) protoreflect.MessageDescriptor {
	t.Helper()
	var c rpc.Client
	cat, err := c.Discover(t.Context(), protoSpec([]string{path}))
	require.NoError(t, err)
	mt, err := cat.Types().FindMessageByName(protoreflect.FullName(name))
	require.NoError(t, err)
	return mt.Descriptor()
}
