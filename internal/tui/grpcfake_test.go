package tui

import (
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
	testv1 "github.com/officiallysidsingh/pigeon/internal/rpc/rpctest/testpb/pigeon/test/v1"
)

// echoService is the test service's name.
const echoService = "pigeon.test.v1.EchoService"

// kindOf is the kind of the method md.
func kindOf(md protoreflect.MethodDescriptor) rpc.MethodKind {
	switch {
	case md.IsStreamingClient() && md.IsStreamingServer():
		return rpc.Bidi
	case md.IsStreamingClient():
		return rpc.ClientStream
	case md.IsStreamingServer():
		return rpc.ServerStream
	}
	return rpc.Unary
}

// echoMethod is the method name of the test service.
func echoMethod(name string) rpc.Method {
	md := testv1.File_pigeon_test_v1_test_proto.Services().ByName("EchoService").Methods().ByName(protoreflect.Name(name))
	return rpc.Method{Service: echoService, Name: name, Kind: kindOf(md), Input: md.Input(), Output: md.Output()}
}

// notifySend is the unary method of sampleFake's gRPC request.
func notifySend() rpc.Method {
	m := echoMethod("Echo")
	m.Service, m.Name = "notify.v1.Notifier", "Send"
	return m
}

// testCatalog is a server with the notifier and the test service.
func testCatalog() *rpc.Catalog {
	var echo []rpc.Method
	for _, name := range []string{"Echo", "Count", "Collect", "Chat", "Fail", "Shape"} {
		echo = append(echo, echoMethod(name))
	}
	return &rpc.Catalog{Services: []rpc.Service{
		{Name: "notify.v1.Notifier", Methods: []rpc.Method{notifySend()}},
		{Name: echoService, Methods: echo},
	}}
}

// grpcFake is sampleFake whose server is testCatalog.
func grpcFake() *fakeBackend {
	f := sampleFake()
	f.catalog = testCatalog()
	f.method = notifySend()
	return f
}
