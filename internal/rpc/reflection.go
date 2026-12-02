package rpc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	reflectionv1 "google.golang.org/grpc/reflection/grpc_reflection_v1"
	reflectionv1alpha "google.golang.org/grpc/reflection/grpc_reflection_v1alpha"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	// Link the well-known types into GlobalFiles for servers that do not
	// serve them over reflection.
	_ "google.golang.org/protobuf/types/known/anypb"
	_ "google.golang.org/protobuf/types/known/apipb"
	_ "google.golang.org/protobuf/types/known/durationpb"
	_ "google.golang.org/protobuf/types/known/emptypb"
	_ "google.golang.org/protobuf/types/known/fieldmaskpb"
	_ "google.golang.org/protobuf/types/known/sourcecontextpb"
	_ "google.golang.org/protobuf/types/known/structpb"
	_ "google.golang.org/protobuf/types/known/timestamppb"
	_ "google.golang.org/protobuf/types/known/typepb"
	_ "google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// defaultReflectionTimeout bounds reflection when ctx has no deadline.
const defaultReflectionTimeout = 10 * time.Second

var (
	errNoReflection = errors.New("server does not support reflection; use proto files")
	errUnexpected   = errors.New("unexpected response")
)

// The v1 and v1alpha reflection messages are identical on the wire, so both
// methods are spoken with the v1 Go types.
var reflectionStream = grpc.StreamDesc{ServerStreams: true, ClientStreams: true}

type (
	reflectionRequest  = reflectionv1.ServerReflectionRequest
	reflectionResponse = reflectionv1.ServerReflectionResponse
)

// discoverReflection learns spec.Target's services through server
// reflection, sending spec's enabled metadata with every reflection call.
func (c *Client) discoverReflection(ctx context.Context, spec core.GRPCSpec) (*Catalog, error) {
	ctx, cancel := withDefaultDeadline(ctx)
	defer cancel()
	conn, err := c.dial(spec)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	ctx = metadata.NewOutgoingContext(ctx, outgoingMetadata(spec.Metadata))
	cat, err := reflect(ctx, conn)
	switch {
	case err == nil:
		return cat, nil
	case errors.Is(err, errNoReflection):
		return nil, err
	case status.Code(err) == codes.Unavailable:
		return nil, unreachable(fmt.Errorf("connect to %s: %w", spec.Target, err))
	default:
		return nil, fmt.Errorf("reflection: %w", err)
	}
}

// withDefaultDeadline bounds ctx by the default reflection timeout when it
// has no deadline. Client.Now is deliberately not used: deadlines are
// measured against the real clock.
func withDefaultDeadline(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, defaultReflectionTimeout)
}

// reflect lists the services over v1 reflection, falling back to v1alpha,
// then fetches the files defining them and every file they import.
func reflect(ctx context.Context, conn *grpc.ClientConn) (*Catalog, error) {
	r := &reflector{ctx: ctx, conn: conn, method: reflectionv1.ServerReflection_ServerReflectionInfo_FullMethodName}
	names, err := r.listServices()
	if status.Code(err) == codes.Unimplemented {
		r = &reflector{ctx: ctx, conn: conn, method: reflectionv1alpha.ServerReflection_ServerReflectionInfo_FullMethodName}
		names, err = r.listServices()
	}
	if status.Code(err) == codes.Unimplemented {
		return nil, errNoReflection
	}
	if err != nil {
		return nil, err
	}
	set := fileSet{}
	for name := range names {
		req := &reflectionRequest{MessageRequest: &reflectionv1.ServerReflectionRequest_FileContainingSymbol{
			FileContainingSymbol: string(name),
		}}
		if err := r.files(req, set); err != nil {
			return nil, err
		}
	}
	if err := r.fetchMissing(set); err != nil {
		return nil, err
	}
	return set.catalog(func(n protoreflect.FullName) bool { return names[n] })
}

// reflector holds one reflection stream, opened on first use.
type reflector struct {
	ctx    context.Context
	conn   *grpc.ClientConn
	method string
	stream grpc.ClientStream
}

// ask sends req and returns the answer; an error response becomes a status
// error with the server's code and message.
func (r *reflector) ask(req *reflectionRequest) (*reflectionResponse, error) {
	if r.stream == nil {
		st, err := r.conn.NewStream(r.ctx, &reflectionStream, r.method)
		if err != nil {
			return nil, err
		}
		r.stream = st
	}
	// A failed send is reported by the RecvMsg that follows.
	_ = r.stream.SendMsg(req)
	resp := &reflectionResponse{}
	if err := r.stream.RecvMsg(resp); err != nil {
		return nil, err
	}
	if e := resp.GetErrorResponse(); e != nil {
		return nil, status.Error(codes.Code(e.GetErrorCode()), e.GetErrorMessage())
	}
	return resp, nil
}

// listServices returns the advertised services other than reflection itself.
func (r *reflector) listServices() (map[protoreflect.FullName]bool, error) {
	resp, err := r.ask(&reflectionRequest{MessageRequest: &reflectionv1.ServerReflectionRequest_ListServices{ListServices: "*"}})
	if err != nil {
		return nil, err
	}
	list := resp.GetListServicesResponse()
	if list == nil {
		return nil, errUnexpected
	}
	names := map[protoreflect.FullName]bool{}
	for _, s := range list.GetService() {
		if name := protoreflect.FullName(s.GetName()); !isReflectionService(name) {
			names[name] = true
		}
	}
	return names, nil
}

// files asks req and adds the returned file descriptors to set.
func (r *reflector) files(req *reflectionRequest, set fileSet) error {
	resp, err := r.ask(req)
	if err != nil {
		return err
	}
	fdr := resp.GetFileDescriptorResponse()
	if fdr == nil {
		return errUnexpected
	}
	for _, raw := range fdr.GetFileDescriptorProto() {
		fd := &descriptorpb.FileDescriptorProto{}
		if err := proto.Unmarshal(raw, fd); err != nil {
			return fmt.Errorf("decode file descriptor: %w", err)
		}
		set[fd.GetName()] = fd
	}
	return nil
}

// fetchMissing fetches imports by file name until every import is present.
func (r *reflector) fetchMissing(set fileSet) error {
	for name := set.missing(); name != ""; name = set.missing() {
		if err := r.fetchFile(name, set); err != nil {
			return err
		}
	}
	return nil
}

// fetchFile asks the server for the file name. A well-known-type file the
// server does not know, or leaves out of its answer, is taken from the
// descriptors built into this binary.
func (r *reflector) fetchFile(name string, set fileSet) error {
	req := &reflectionRequest{MessageRequest: &reflectionv1.ServerReflectionRequest_FileByFilename{FileByFilename: name}}
	err := r.files(req, set)
	if err == nil && set[name] != nil {
		return nil
	}
	if strings.HasPrefix(name, "google/protobuf/") && (err == nil || status.Code(err) == codes.NotFound) {
		if fd, ferr := protoregistry.GlobalFiles.FindFileByPath(name); ferr == nil {
			set[name] = protodesc.ToFileDescriptorProto(fd)
			return nil
		}
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("server did not return %q", name)
}
