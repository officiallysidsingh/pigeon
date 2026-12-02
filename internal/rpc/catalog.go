package rpc

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// MethodKind says whether each side of a method streams.
type MethodKind int

// The method kinds.
const (
	Unary MethodKind = iota
	ServerStream
	ClientStream
	Bidi
)

// Method is one RPC of a service.
type Method struct {
	Service, Name string
	Kind          MethodKind
	Input, Output protoreflect.MessageDescriptor
}

// Service is a gRPC service and its methods in declaration order.
type Service struct {
	Name    string
	Methods []Method
}

// Catalog is what discovery learned about a server: its services sorted by
// name, and a resolver for every type in the files that define them.
type Catalog struct {
	Services []Service
	types    *dynamicpb.Types
}

// Client discovers services and caches what it learns. Dial nil uses
// grpc.NewClient. Now reports the time for timing results (nil uses
// time.Now); it never affects deadlines. UserAgent goes in front of grpc-go's
// own name in the user-agent of every call; empty leaves grpc-go's alone. The
// zero value is ready to use and a Client is safe for concurrent use.
type Client struct {
	Dial      DialFunc
	Now       func() time.Time
	UserAgent string

	mu    sync.Mutex
	cache map[string]*Catalog

	// Hooks for tests: afterSendMsg runs after each successful SendMsg of a
	// stream, beforeClose once a stream has stopped receiving, before it is
	// closed.
	afterSendMsg, beforeClose func(*Stream)
}

// Discover returns the services spec's discovery source describes: by server
// reflection on spec.Target, or by compiling spec's proto files. A catalog is
// cached by target, TLS mode, source, proto files and import paths; a failed
// discovery is not cached.
func (c *Client) Discover(ctx context.Context, spec core.GRPCSpec) (*Catalog, error) {
	key := cacheKey(spec)
	c.mu.Lock()
	cat, ok := c.cache[key]
	c.mu.Unlock()
	if ok {
		return cat, nil
	}
	var err error
	if spec.Discovery.Source == core.DiscoveryProto {
		cat, err = discoverProto(ctx, spec.Discovery)
	} else {
		cat, err = c.discoverReflection(ctx, spec)
	}
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = map[string]*Catalog{}
	}
	c.cache[key] = cat
	return cat, nil
}

// Forget drops the cached catalog for spec, so the next Discover asks again.
func (c *Client) Forget(spec core.GRPCSpec) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.cache, cacheKey(spec))
}

func cacheKey(spec core.GRPCSpec) string {
	d := spec.Discovery
	return strings.Join([]string{
		spec.Target, string(spec.TLS), string(d.Source),
		strings.Join(d.ProtoFiles, "\x00"), strings.Join(d.ImportPaths, "\x00"),
	}, "\x01")
}

// Method finds a method by its service's full name and its own name. The
// error for an unknown name lists what exists.
func (cat *Catalog) Method(service, name string) (Method, error) {
	var services []string
	for _, s := range cat.Services {
		services = append(services, s.Name)
		if s.Name != service {
			continue
		}
		var methods []string
		for _, m := range s.Methods {
			if m.Name == name {
				return m, nil
			}
			methods = append(methods, m.Name)
		}
		return Method{}, fmt.Errorf("unknown method %q in %s; available: %s", name, service, available(methods))
	}
	return Method{}, fmt.Errorf("unknown service %q; available: %s", service, available(services))
}

// Types resolves every message and extension in the discovered files.
func (cat *Catalog) Types() *dynamicpb.Types { return cat.types }

func available(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// fileSet holds file descriptors by path until they are linked.
type fileSet map[string]*descriptorpb.FileDescriptorProto

// missing returns an import that is not in the set, or "".
func (s fileSet) missing() string {
	paths := make([]string, 0, len(s))
	for p := range s {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		for _, dep := range s[p].GetDependency() {
			if s[dep] == nil {
				return dep
			}
		}
	}
	return ""
}

// catalog links the set and lists the services keep accepts, sorted by name.
func (s fileSet) catalog(keep func(protoreflect.FullName) bool) (*Catalog, error) {
	set := &descriptorpb.FileDescriptorSet{}
	for _, fd := range s {
		set.File = append(set.File, fd)
	}
	files, err := protodesc.NewFiles(set)
	if err != nil {
		return nil, fmt.Errorf("link descriptors: %w", err)
	}
	cat := &Catalog{types: dynamicpb.NewTypes(files)}
	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		sds := fd.Services()
		for i := range sds.Len() {
			if sd := sds.Get(i); keep(sd.FullName()) {
				cat.Services = append(cat.Services, newService(sd))
			}
		}
		return true
	})
	sort.Slice(cat.Services, func(i, j int) bool { return cat.Services[i].Name < cat.Services[j].Name })
	return cat, nil
}

func newService(sd protoreflect.ServiceDescriptor) Service {
	s := Service{Name: string(sd.FullName())}
	mds := sd.Methods()
	for i := range mds.Len() {
		md := mds.Get(i)
		s.Methods = append(s.Methods, Method{
			Service: s.Name,
			Name:    string(md.Name()),
			Kind:    kindOf(md),
			Input:   md.Input(),
			Output:  md.Output(),
		})
	}
	return s
}

func kindOf(md protoreflect.MethodDescriptor) MethodKind {
	switch {
	case md.IsStreamingClient() && md.IsStreamingServer():
		return Bidi
	case md.IsStreamingClient():
		return ClientStream
	case md.IsStreamingServer():
		return ServerStream
	default:
		return Unary
	}
}

// isReflectionService reports whether name is a gRPC reflection service.
func isReflectionService(name protoreflect.FullName) bool {
	return strings.HasPrefix(string(name), "grpc.reflection.")
}
