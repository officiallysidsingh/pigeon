package store

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func inherit() core.Auth { return core.Auth{Type: core.AuthInherit} }

// collectionRef validates a reference to a collection: exactly one segment.
func (s *Store) collectionRef(r Ref) error {
	if err := s.guard(r); err != nil {
		return err
	}
	if r.depth() != 1 {
		return ErrInvalidRef
	}
	return nil
}

// folderRef validates a reference to a folder: below a collection.
func (s *Store) folderRef(r Ref) error {
	if err := s.guard(r); err != nil {
		return err
	}
	if r.depth() < 2 {
		return ErrInvalidRef
	}
	return nil
}

// CreateCollection makes a new, empty collection in a directory named after
// the slug of name, or the slug with -2, -3 and so on when another name has
// it. It fails with ErrExists when the name is taken.
func (s *Store) CreateCollection(name string) (Ref, error) {
	slug, err := s.freeSlug("", name, "")
	if err != nil {
		return "", err
	}
	ref := Ref(slug)
	if err := os.Mkdir(s.dirPath(ref), 0o700); err != nil {
		return "", err
	}
	return refOr(ref, s.SaveCollection(ref, core.Collection{Name: name, Auth: inherit()}))
}

// CreateFolder makes a new, empty folder under a collection or another
// folder, named as CreateCollection names a collection.
func (s *Store) CreateFolder(parent Ref, name string) (Ref, error) {
	if err := s.guard(parent); err != nil {
		return "", err
	}
	if !isDirectory(s.dirPath(parent)) {
		return "", ErrNotFound
	}
	slug, err := s.freeSlug(parent, name, "")
	if err != nil {
		return "", err
	}
	ref := parent.join(slug)
	if err := os.Mkdir(s.dirPath(ref), 0o700); err != nil {
		return "", err
	}
	return refOr(ref, s.SaveFolder(ref, core.Folder{Name: name, Auth: inherit()}))
}

// LoadCollection reads collection.yaml. A collection directory without one is
// still a collection, named after its directory.
func (s *Store) LoadCollection(ref Ref) (core.Collection, error) {
	if err := s.collectionRef(ref); err != nil {
		return core.Collection{}, err
	}
	dir := s.dirPath(ref)
	if !isDirectory(dir) {
		return core.Collection{}, &FileError{Path: dir, Err: ErrNotFound}
	}
	var f collectionFile
	err := readYAML(filepath.Join(dir, collectionMeta), &f)
	if errors.Is(err, ErrNotFound) {
		return core.Collection{Name: ref.base(), Auth: inherit()}, nil
	}
	if err != nil {
		return core.Collection{}, err
	}
	return collectionFromFile(&f), nil
}

// SaveCollection writes collection.yaml for an existing collection.
func (s *Store) SaveCollection(ref Ref, c core.Collection) error {
	if err := s.collectionRef(ref); err != nil {
		return err
	}
	return s.writeMeta(ref, collectionMeta, collectionToFile(c))
}

// LoadFolder reads folder.yaml. A directory without one is still a folder,
// named after its directory.
func (s *Store) LoadFolder(ref Ref) (core.Folder, error) {
	if err := s.folderRef(ref); err != nil {
		return core.Folder{}, err
	}
	dir := s.dirPath(ref)
	if !isDirectory(dir) {
		return core.Folder{}, &FileError{Path: dir, Err: ErrNotFound}
	}
	var f folderFile
	err := readYAML(filepath.Join(dir, folderMeta), &f)
	if errors.Is(err, ErrNotFound) {
		return core.Folder{Name: ref.base(), Auth: inherit()}, nil
	}
	if err != nil {
		return core.Folder{}, err
	}
	return folderFromFile(&f), nil
}

// SaveFolder writes folder.yaml for an existing folder.
func (s *Store) SaveFolder(ref Ref, f core.Folder) error {
	if err := s.folderRef(ref); err != nil {
		return err
	}
	return s.writeMeta(ref, folderMeta, folderToFile(f))
}

func (s *Store) writeMeta(ref Ref, file string, v any) error {
	dir := s.dirPath(ref)
	if !isDirectory(dir) {
		return ErrNotFound
	}
	return writeYAML(filepath.Join(dir, file), v)
}

// authLevel is one place on the way from a request to its collection, with
// the auth set there.
type authLevel struct {
	source AuthSource
	auth   core.Auth
}

// authLevels lists the request or folder at ref, each folder above it
// from the innermost, then the collection, each with its auth. A
// collection or folder without a metadata file is named after its
// directory and inherits.
func (s *Store) authLevels(ref Ref) ([]authLevel, error) {
	first, err := s.ownLevel(ref)
	if err != nil {
		return nil, err
	}
	out := []authLevel{first}
	for p := ref.parent(); p.depth() > 1; p = p.parent() {
		f, err := s.LoadFolder(p)
		if err != nil {
			return nil, err
		}
		out = append(out, authLevel{AuthSource{"folder", f.Name, f.Auth.Type}, f.Auth})
	}
	c, err := s.LoadCollection(ref.collection())
	if err != nil {
		return nil, err
	}
	return append(out, authLevel{AuthSource{"collection", c.Name, c.Auth.Type}, c.Auth}), nil
}

// ownLevel is the request at ref, or the folder when ref is one, with its
// auth.
func (s *Store) ownLevel(ref Ref) (authLevel, error) {
	if ref.depth() > 1 && isDirectory(s.dirPath(ref)) {
		f, err := s.LoadFolder(ref)
		return authLevel{AuthSource{"folder", f.Name, f.Auth.Type}, f.Auth}, err
	}
	r, err := s.LoadRequest(ref)
	return authLevel{AuthSource{"request", r.Name, r.Auth.Type}, r.Auth}, err
}

// AuthChain returns the authentication settings that apply to a request, from
// the request itself outwards: the request, each folder from the innermost,
// then the collection.
func (s *Store) AuthChain(ref Ref) ([]core.Auth, error) {
	levels, err := s.authLevels(ref)
	if err != nil {
		return nil, err
	}
	chain := make([]core.Auth, len(levels))
	for i, l := range levels {
		chain[i] = l.auth
	}
	return chain, nil
}

// AuthSource says where the auth that applies to a request is set: Kind is
// request, folder or collection, Name its name and Type the auth it sets;
// Kind is empty when nothing sets auth.
type AuthSource struct {
	Kind string
	Name string
	Type core.AuthType
}

// AuthSource finds where the auth that applies to the request at ref is
// set: the first place, from the request outwards, that does not inherit,
// as core.EffectiveAuth picks it.
func (s *Store) AuthSource(ref Ref) (AuthSource, error) { return s.firstSetting(ref, 0) }

// AuthSourceAbove finds where the auth the request or folder at ref would
// inherit is set, leaving out its own setting.
func (s *Store) AuthSourceAbove(ref Ref) (AuthSource, error) { return s.firstSetting(ref, 1) }

// firstSetting is the first level from skip on that does not inherit.
func (s *Store) firstSetting(ref Ref, skip int) (AuthSource, error) {
	levels, err := s.authLevels(ref)
	if err != nil {
		return AuthSource{}, err
	}
	for _, l := range levels[skip:] {
		if l.auth.Type != core.AuthInherit {
			return l.source, nil
		}
	}
	return AuthSource{}, nil
}
