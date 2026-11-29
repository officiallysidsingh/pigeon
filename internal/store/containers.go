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

// CreateCollection makes a new, empty collection named after the slug of name.
func (s *Store) CreateCollection(name string) (Ref, error) {
	ref := Ref(Slug(name))
	if err := os.Mkdir(s.dirPath(ref), 0o700); err != nil {
		if errors.Is(err, os.ErrExist) {
			err = ErrExists
		}
		return "", err
	}
	return refOr(ref, s.SaveCollection(ref, core.Collection{Name: name, Auth: inherit()}))
}

// CreateFolder makes a new, empty folder under a collection or another folder.
func (s *Store) CreateFolder(parent Ref, name string) (Ref, error) {
	if err := s.guard(parent); err != nil {
		return "", err
	}
	if !isDirectory(s.dirPath(parent)) {
		return "", ErrNotFound
	}
	ref := parent.join(Slug(name))
	if taken(s.dirPath(ref)) {
		return "", ErrExists
	}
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

// AuthChain returns the authentication settings that apply to a request, from
// the request itself outwards: the request, each folder from the innermost,
// then the collection.
func (s *Store) AuthChain(ref Ref) ([]core.Auth, error) {
	r, err := s.LoadRequest(ref)
	if err != nil {
		return nil, err
	}
	chain := []core.Auth{r.Auth}
	for p := ref.parent(); p.depth() > 1; p = p.parent() {
		f, err := s.LoadFolder(p)
		if err != nil {
			return nil, err
		}
		chain = append(chain, f.Auth)
	}
	c, err := s.LoadCollection(ref.collection())
	if err != nil {
		return nil, err
	}
	return append(chain, c.Auth), nil
}
