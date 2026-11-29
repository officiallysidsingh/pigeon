package rpc

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// discoverProto compiles d's proto files, without touching the network, and
// lists the services they and their imports define.
func discoverProto(ctx context.Context, d core.Discovery) (*Catalog, error) {
	importPaths, names := protoSources(d)
	compiler := protocompile.Compiler{
		Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{ImportPaths: importPaths}),
	}
	compiled, err := compiler.Compile(ctx, names...)
	if err != nil {
		return nil, fmt.Errorf("compile proto files: %w", err)
	}
	set := fileSet{}
	for _, fd := range compiled {
		set.addAll(fd)
	}
	return set.catalog(func(n protoreflect.FullName) bool { return !isReflectionService(n) })
}

// protoSources returns the import paths to search and the names to compile.
// With no import paths each file's own directory is searched; otherwise a
// file inside an import path is named relative to it, as protoc does.
func protoSources(d core.Discovery) (importPaths, names []string) {
	if len(d.ImportPaths) == 0 {
		for _, f := range d.ProtoFiles {
			if dir := filepath.Dir(f); !slices.Contains(importPaths, dir) {
				importPaths = append(importPaths, dir)
			}
			names = append(names, filepath.Base(f))
		}
		return importPaths, names
	}
	for _, f := range d.ProtoFiles {
		names = append(names, relativeName(d.ImportPaths, f))
	}
	return d.ImportPaths, names
}

func relativeName(importPaths []string, file string) string {
	for _, p := range importPaths {
		rel, err := filepath.Rel(p, file)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	return file
}

// addAll adds fd and, transitively, everything it imports.
func (s fileSet) addAll(fd protoreflect.FileDescriptor) {
	if s[fd.Path()] != nil {
		return
	}
	s[fd.Path()] = protodesc.ToFileDescriptorProto(fd)
	imports := fd.Imports()
	for i := range imports.Len() {
		s.addAll(imports.Get(i).FileDescriptor)
	}
}
