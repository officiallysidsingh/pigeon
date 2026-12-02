package store

import (
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// maxSlug is how many bytes a slug has at most. With a number added, the
// extension and what the temporary file of an atomic write adds, the file
// name stays well below the 255 bytes file systems allow.
const maxSlug = 150

// fold spells name one way: composed (NFC) and in lower case. Two names
// that fold to the same text are the same name. Lower-casing can leave a
// letter and a mark that compose, so the text is composed again after it.
func fold(name string) string {
	return norm.NFC.String(strings.Map(unicode.ToLower, norm.NFC.String(name)))
}

// maxMarks is how many marks a slug keeps after one letter or digit. No
// writing system stacks as many, and file systems refuse a name with a
// run of more than about thirty (APFS: "illegal byte sequence").
const maxMarks = 16

// Slug turns a display name into a file name: its letters, in lower case,
// and digits, of any script, with the marks that combine with them, and
// every other run of characters becoming a single dash. Characters that
// draw nothing (variation selectors, fillers) are left out, a mark is kept
// only after something it combines with, and no more than maxMarks of
// them, and the result is cut to maxSlug bytes. A name with nothing to
// keep is "untitled".
func Slug(name string) string {
	var b strings.Builder
	dash, kept, marks := false, false, 0
	for _, r := range fold(name) {
		switch slugRune(r, kept, marks) {
		case keepRune:
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash, kept, marks = false, true, marks+1
			if !unicode.IsMark(r) {
				marks = 0
			}
		case separator:
			dash, kept = true, false
		}
	}
	// leaving a character out can bring together a letter and a mark that
	// compose
	if slug := capSlug(norm.NFC.String(b.String())); slug != "" {
		return slug
	}
	return "untitled"
}

// What Slug does with a character.
const (
	leaveOut = iota
	keepRune
	separator
)

// slugRune says what Slug does with r, after a character it kept or not,
// and after marks marks in a row.
func slugRune(r rune, kept bool, marks int) int {
	mark := unicode.IsMark(r)
	switch {
	case invisible(r), mark && kept && marks >= maxMarks:
		return leaveOut
	case unicode.IsLetter(r), unicode.IsDigit(r), mark && kept:
		return keepRune
	}
	return separator
}

// invisible reports whether r draws nothing by itself and is left out of
// a slug: a variation selector, or a code point to be ignored such as the
// Hangul filler, which is a letter.
func invisible(r rune) bool {
	return unicode.Is(unicode.Variation_Selector, r) || unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
}

// capSlug cuts s to at most maxSlug bytes: between characters, never
// between a letter and a mark that follows it, and leaving no dash at the
// end. A letter with all its marks is shorter than maxSlug, so something
// is always left.
func capSlug(s string) string {
	if len(s) <= maxSlug {
		return s
	}
	cut := maxSlug
	for !utf8.RuneStart(s[cut]) {
		cut--
	}
	for r, _ := utf8.DecodeRuneInString(s[cut:]); cut > 0 && unicode.IsMark(r); r, _ = utf8.DecodeRuneInString(s[cut:]) {
		_, size := utf8.DecodeLastRuneInString(s[:cut])
		cut -= size
	}
	return strings.TrimRight(s[:cut], "-")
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
// directly under parent uses as its file name, or that is the item called
// self there: by that name, or because the file system takes the two
// names for one file.
func (s *Store) freeBase(parent Ref, want, self string) string {
	own := s.dirPath(parent.child(self))
	return firstFree(want, func(base string) bool {
		p := s.dirPath(parent.child(base))
		return base == self || !taken(p) || self != "" && (sameFile(p, own) || sameFile(p+ext, own+ext))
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
