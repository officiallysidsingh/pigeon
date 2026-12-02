package store

import (
	"os"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// fold spells name one way: composed (NFC) and in lower case. Two names
// that fold to the same text are the same name.
func fold(name string) string {
	return strings.Map(unicode.ToLower, norm.NFC.String(name))
}

// Slug turns a display name into a file name: its letters, in lower case,
// combining marks and digits, of any script, with every other run of
// characters becoming a single dash. A name with none of them is "untitled".
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range fold(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "untitled"
	}
	return b.String()
}

// freeSlug picks the file name of an item called name directly under
// parent, which is empty for a collection: the slug of name, or, when
// something else has it, the slug with -2, -3 and so on. self is the file
// name the item has now, when it is being renamed, and is empty for a new
// one. Another item there with the same name is a *TakenError.
func (s *Store) freeSlug(parent Ref, name, self string) (string, error) {
	if err := s.nameFree(parent, name, self); err != nil {
		return "", err
	}
	return s.freeBase(parent, Slug(name), self), nil
}

// nameFree reads the display name of every item directly under parent,
// but the one in the file called self, and fails with a *TakenError when
// one of them is name.
func (s *Store) nameFree(parent Ref, name, self string) error {
	entries, err := os.ReadDir(s.dirPath(parent))
	if err != nil {
		return notFound(err)
	}
	for _, e := range entries {
		base := e.Name()
		if !e.IsDir() {
			if !e.Type().IsRegular() || !isRequestFile(base) {
				continue
			}
			base = strings.TrimSuffix(base, ext)
		}
		if base != self && fold(s.nameAt(parent.child(base), e.IsDir())) == fold(name) {
			return &TakenError{Name: name}
		}
	}
	return nil
}

// nameAt is the display name of the collection or folder, or else the
// request, at ref. One that cannot be loaded goes by its file name, as in
// the tree.
func (s *Store) nameAt(ref Ref, isDir bool) string {
	name, err := s.loadName(ref, isDir)
	if err != nil {
		return ref.base()
	}
	return name
}

func (s *Store) loadName(ref Ref, isDir bool) (string, error) {
	switch {
	case !isDir:
		r, err := loadRequestFile(s.filePath(ref))
		return r.Name, err
	case ref.depth() == 1:
		c, err := s.LoadCollection(ref)
		return c.Name, err
	}
	f, err := s.LoadFolder(ref)
	return f.Name, err
}

// freeBase is the first of want, want-2, want-3 and so on that nothing
// directly under parent uses as its file name, or that is self.
func (s *Store) freeBase(parent Ref, want, self string) string {
	return firstFree(want, func(base string) bool {
		return base == self || !taken(s.dirPath(parent.child(base)))
	})
}

// firstFree is the first of want, want-2, want-3 and so on that is free.
func firstFree(want string, free func(base string) bool) string {
	base := want
	for i := 2; !free(base); i++ {
		base = want + "-" + strconv.Itoa(i)
	}
	return base
}
