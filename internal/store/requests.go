package store

import (
	"os"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// LoadRequest reads the request at ref. Every failure is a *FileError.
func (s *Store) LoadRequest(ref Ref) (core.Request, error) {
	if err := s.requestRef(ref); err != nil {
		return core.Request{}, err
	}
	return loadRequestFile(s.filePath(ref))
}

func loadRequestFile(path string) (core.Request, error) {
	var f requestFile
	if err := readYAML(path, &f); err != nil {
		return core.Request{}, err
	}
	r, err := requestFromFile(&f)
	if err != nil {
		return core.Request{}, &FileError{Path: path, Err: err}
	}
	return r, nil
}

// SaveRequest writes r to ref atomically. The collection or folder holding it
// must exist. The request is not validated: drafts can be saved.
func (s *Store) SaveRequest(ref Ref, r core.Request) error {
	if err := s.requestRef(ref); err != nil {
		return err
	}
	f, err := requestToFile(r)
	if err != nil {
		return err
	}
	return notFound(writeYAML(s.filePath(ref), f))
}

// CreateRequest saves r under parent, in a file named after its slug, or the
// slug with -2, -3 and so on when another name has that file, and returns
// its reference. It fails with ErrExists when the name is taken.
func (s *Store) CreateRequest(parent Ref, r core.Request) (Ref, error) {
	if err := s.guard(parent); err != nil {
		return "", err
	}
	if err := s.requestRef(parent.join(Slug(r.Name))); err != nil {
		return "", err
	}
	slug, err := s.freeSlug(parent, r.Name, "")
	if err != nil {
		return "", err
	}
	ref := parent.join(slug)
	return refOr(ref, s.SaveRequest(ref, r))
}

// Duplicate copies a request next to the original, named with " copy" added,
// and after it in the running order when that names the original. The error
// may be an *OrderKeptError: see Rename.
func (s *Store) Duplicate(ref Ref) (Ref, error) {
	r, err := s.LoadRequest(ref)
	if err != nil {
		return "", err
	}
	r.Name += " copy"
	dup, err := s.CreateRequest(ref.parent(), r)
	if err != nil {
		return "", err
	}
	return dup, s.follow(ref.parent(), dup, swapped(ref.base(), ref.base(), dup.base()))
}

// Delete removes a request, or a collection or folder with everything in it.
// A collection takes its history with it: when that cannot be deleted the
// collection is gone all the same, and the error is a HistoryKeptError. When
// a request or folder cannot be taken out of its running order it is gone
// too, and the error is an OrderKeptError.
func (s *Store) Delete(ref Ref) error {
	p, _, err := s.locate(ref)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(p); err != nil {
		return err
	}
	if ref.depth() > 1 {
		return s.follow(ref.parent(), "", removed(ref.base()))
	}
	if err := s.DeleteCollectionHistory(ref); err != nil {
		return &HistoryKeptError{Err: err}
	}
	return nil
}

// Rename gives a request, folder or collection a new display name and moves
// it to the matching slug, or the slug with -2, -3 and so on when another
// name has it. It returns the new reference, and fails with ErrExists when
// the name is taken. When a request is saved under its new name but its
// file cannot be given its new spelling, the reference it still has comes
// back with the error. When everything is done but the running order it is
// in could not follow, the error is an *OrderKeptError and the new reference
// comes with it.
func (s *Store) Rename(ref Ref, newName string) (Ref, error) {
	_, isDir, err := s.locate(ref)
	if err != nil {
		return "", err
	}
	rename := s.renameRequest
	if isDir {
		rename = s.renameContainer
	}
	to, err := rename(ref, newName)
	if err != nil {
		return to, err
	}
	return to, s.follow(ref.above(), to, swapped(ref.base(), to.base()))
}

func (s *Store) renameRequest(ref Ref, newName string) (Ref, error) {
	r, err := s.LoadRequest(ref)
	if err != nil {
		return "", err
	}
	if err := s.requestRef(ref.sibling(Slug(newName))); err != nil {
		return "", err
	}
	slug, err := s.freeSlug(ref.above(), newName, ref.base())
	if err != nil {
		return "", err
	}
	newRef := ref.sibling(slug)
	r.Name = newName
	from, to := s.filePath(ref), s.filePath(newRef)
	if to == from || sameFile(to, from) {
		// its own file, under this or another spelling of the name
		if err := s.SaveRequest(ref, r); err != nil {
			return "", err
		}
		if err := renameFile(from, to); err != nil {
			return ref, err // saved, where it was
		}
		return newRef, nil
	}
	// the new file first, so that a write that fails changes nothing
	if err := s.SaveRequest(newRef, r); err != nil {
		return "", err
	}
	return refOr(newRef, removeFile(from))
}

func (s *Store) renameContainer(ref Ref, newName string) (Ref, error) {
	save, err := s.renamer(ref, newName)
	if err != nil {
		return "", err
	}
	slug, err := s.freeSlug(ref.above(), newName, ref.base())
	if err != nil {
		return "", err
	}
	newRef := ref.sibling(slug)
	if newRef != ref {
		if err := os.Rename(s.dirPath(ref), s.dirPath(newRef)); err != nil {
			return "", err
		}
	}
	return refOr(newRef, save(newRef))
}

// renamer loads a collection or folder and returns a function that saves it,
// with its new name, at the given reference.
func (s *Store) renamer(ref Ref, name string) (func(Ref) error, error) {
	if ref.depth() == 1 {
		c, err := s.LoadCollection(ref)
		c.Name = name
		return func(to Ref) error { return s.SaveCollection(to, c) }, err
	}
	f, err := s.LoadFolder(ref)
	f.Name = name
	return func(to Ref) error { return s.SaveFolder(to, f) }, err
}

// pathOf is where the collection or folder, or else the request, at ref lives
// on disk.
func (s *Store) pathOf(ref Ref, isDir bool) string {
	if isDir {
		return s.dirPath(ref)
	}
	return s.filePath(ref)
}

// Move puts a request or folder under newParent, a collection or folder, and
// returns its new reference. It keeps its file name, or gets it with -2, -3
// and so on when another name has it there; a name that is taken there is
// ErrExists. Moving it to where it is changes nothing. Collections cannot
// be moved. Its name is taken out of the running order it was in, and the
// error may be an *OrderKeptError: see Rename.
func (s *Store) Move(ref, newParent Ref) (Ref, error) {
	if err := s.guard(newParent); err != nil {
		return "", err
	}
	from, isDir, err := s.locate(ref)
	if err != nil {
		return "", err
	}
	if ref.depth() == 1 || newParent == ref || strings.HasPrefix(string(newParent), string(ref)+"/") {
		return "", ErrInvalidRef
	}
	if !isDirectory(s.dirPath(newParent)) {
		return "", ErrNotFound
	}
	if newParent == ref.parent() {
		return ref, nil
	}
	if err := s.nameFree(newParent, s.nameAt(ref, isDir), ""); err != nil {
		return "", err
	}
	dest := newParent.join(s.freeBase(newParent, ref.base(), ""))
	if err := os.Rename(from, s.pathOf(dest, isDir)); err != nil {
		return "", err
	}
	return dest, s.follow(ref.parent(), dest, removed(ref.base()))
}
