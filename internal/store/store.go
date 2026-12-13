package store

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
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
	// history is held while a day file is appended to, rewritten or
	// removed, so that an entry recorded while another is deleted is not
	// lost. It guards this process only.
	history sync.Mutex
}

// Ref names a collection, folder or request: a slash separated path below
// collections/, without extension, such as "orders-api/admin/cancel-order".
type Ref string

// validate rejects references that are empty, absolute, contain a backslash,
// or have an empty, "." or ".." segment. It looks at the text only; guard also
// looks at the disk.
func (r Ref) validate() error {
	s := string(r)
	if s == "" || strings.Contains(s, `\`) || strings.HasPrefix(s, "/") {
		return ErrInvalidRef
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ErrInvalidRef
		}
	}
	return nil
}

// guard validates r and refuses any reference that passes through a symbolic
// link below collections/, including the last component (as a directory or
// as a request file). Every method that takes a Ref calls it before using it.
func (s *Store) guard(r Ref) error {
	if err := r.validate(); err != nil {
		return err
	}
	prefix := ""
	for _, seg := range strings.Split(string(r), "/") {
		prefix = path.Join(prefix, seg)
		if isSymlink(s.dirPath(Ref(prefix))) {
			return ErrInvalidRef
		}
	}
	if isSymlink(s.filePath(r)) {
		return ErrInvalidRef
	}
	return nil
}

func isSymlink(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.Mode()&os.ModeSymlink != 0
}

func (r Ref) depth() int { return strings.Count(string(r), "/") + 1 }

func (r Ref) parent() Ref { return Ref(path.Dir(string(r))) }

func (r Ref) base() string { return path.Base(string(r)) }

func (r Ref) join(name string) Ref { return Ref(string(r) + "/" + name) }

// child is the reference of name directly under r, which is empty for the
// place collections are in.
func (r Ref) child(name string) Ref {
	if r == "" {
		return Ref(name)
	}
	return r.join(name)
}

// above is the collection or folder r is in: empty for a collection.
func (r Ref) above() Ref {
	if r.depth() == 1 {
		return ""
	}
	return r.parent()
}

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
func (s *Store) requestRef(r Ref) error {
	if err := s.guard(r); err != nil {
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
	if err := s.guard(r); err != nil {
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

// Rebase moves r from under oldPrefix to under newPrefix: when r is
// oldPrefix, or lies beneath it, it returns r with that prefix replaced and
// true. Otherwise it returns r and false.
func (r Ref) Rebase(oldPrefix, newPrefix Ref) (Ref, bool) {
	switch {
	case oldPrefix == "":
		return r, false
	case r == oldPrefix:
		return newPrefix, true
	}
	if rest, ok := strings.CutPrefix(string(r), string(oldPrefix)+"/"); ok {
		return newPrefix.join(rest), true
	}
	return r, false
}
