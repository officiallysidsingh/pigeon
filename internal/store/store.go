package store

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	collectionsDir = "collections"
	collectionMeta = "collection.yaml"
	folderMeta     = "folder.yaml"
	ext            = ".yaml"
)

// Store is a pigeon workspace on disk.
type Store struct {
	root string
}

// Ref names a collection, folder or request: a slash separated path below
// collections/, without extension, such as "orders-api/admin/cancel-order".
type Ref string

// validate rejects references that are empty, absolute, contain "..", an empty
// segment or a backslash. Every method calls it before touching the disk.
func (r Ref) validate() error {
	s := string(r)
	if s == "" || strings.HasPrefix(s, "/") || strings.Contains(s, "..") ||
		strings.Contains(s, `\`) || strings.Contains(s, "//") || strings.HasSuffix(s, "/") {
		return ErrInvalidRef
	}
	return nil
}

func (r Ref) depth() int { return strings.Count(string(r), "/") + 1 }

func (r Ref) parent() Ref { return Ref(path.Dir(string(r))) }

func (r Ref) base() string { return path.Base(string(r)) }

func (r Ref) join(name string) Ref { return Ref(string(r) + "/" + name) }

// sibling is a reference with the same parent and a different last segment.
func (r Ref) sibling(name string) Ref {
	if r.depth() == 1 {
		return Ref(name)
	}
	return r.parent().join(name)
}

// collection is the first segment: the collection the reference belongs to.
func (r Ref) collection() Ref { return Ref(strings.SplitN(string(r), "/", 2)[0]) }

// dirPath is where a collection or folder lives on disk.
func (s *Store) dirPath(r Ref) string {
	return filepath.Join(s.root, collectionsDir, filepath.FromSlash(string(r)))
}

// filePath is where a request lives on disk.
func (s *Store) filePath(r Ref) string { return s.dirPath(r) + ext }

func reserved(name string) bool { return name == "collection" || name == "folder" }

// requestRef validates a reference to a request: it needs a collection, and
// may not be named like a metadata file.
func requestRef(r Ref) error {
	if err := r.validate(); err != nil {
		return err
	}
	if r.depth() < 2 {
		return ErrInvalidRef
	}
	if reserved(r.base()) {
		return ErrReservedName
	}
	return nil
}

// locate finds what a reference points at on disk: a directory (collection
// or folder) or a request file.
func (s *Store) locate(r Ref) (p string, isDir bool, err error) {
	if err := r.validate(); err != nil {
		return "", false, err
	}
	if d := s.dirPath(r); isDirectory(d) {
		return d, true, nil
	}
	if f := s.filePath(r); exists(f) {
		return f, false, nil
	}
	return "", false, ErrNotFound
}

func isDirectory(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// taken reports whether a request or a directory already uses the name
// base (a path without extension) in its parent.
func taken(base string) bool { return exists(base) || exists(base+ext) }

// refOr returns ref when err is nil, and an empty reference otherwise.
func refOr(ref Ref, err error) (Ref, error) {
	if err != nil {
		return "", err
	}
	return ref, nil
}
