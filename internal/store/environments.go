package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const environmentsDir = "environments"

// environmentFile is the file in environments/ with the base name base.
func (s *Store) environmentFile(base string) string {
	return filepath.Join(s.root, environmentsDir, base+ext)
}

// environmentNamed is the file of the environment whose name is name:
// whichever file holds an environment of that name, so that a file named
// by hand, or by an older rule, is found as one named after the slug is.
// Names are compared as fold spells them. A symbolic link where the slug
// would be is refused, and no environment of that name is ErrNotFound.
func (s *Store) environmentNamed(name string) (string, error) {
	if isSymlink(s.environmentFile(Slug(name))) {
		return "", ErrInvalidRef
	}
	return s.scanEnvironments(func(path, _ string) bool {
		e, err := loadEnvironmentFile(path)
		return err == nil && fold(e.Name) == fold(name)
	})
}

// findEnvironment is the file of the environment chosen with name: the
// one of that name or, when no environment has that name, the file called
// name, as typed or as its slug, whatever the environment in it is called
// and whether or not it can be loaded.
func (s *Store) findEnvironment(name string) (string, error) {
	p, err := s.environmentNamed(name)
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}
	for _, want := range []string{name, Slug(name)} {
		p, err = s.scanEnvironments(func(_, base string) bool { return base == want })
		if !errors.Is(err, ErrNotFound) {
			break
		}
	}
	return p, err
}

// scanEnvironments looks through the files of environments/ for the first
// that match accepts, given its path and its name without the extension.
func (s *Store) scanEnvironments(match func(path, base string) bool) (string, error) {
	dir := filepath.Join(s.root, environmentsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", notFound(err)
	}
	for _, e := range entries {
		base, isYAML := strings.CutSuffix(e.Name(), ext)
		if !e.Type().IsRegular() || !isYAML {
			continue
		}
		if p := filepath.Join(dir, e.Name()); match(p, base) {
			return p, nil
		}
	}
	return "", ErrNotFound
}

// fileBase is the name of the file at path without its extension.
func fileBase(path string) string { return strings.TrimSuffix(filepath.Base(path), ext) }

// nameIn is the name of the environment in the file p, or name when it
// cannot be loaded.
func nameIn(p, name string) string {
	if e, err := loadEnvironmentFile(p); err == nil {
		return e.Name
	}
	return name
}

// newEnvironmentFile is the file a new environment called name is written
// to, or one that is in the file self now: the slug of name, or the slug
// with -2, -3 and so on when another environment has that file.
func (s *Store) newEnvironmentFile(name, self string) string {
	return s.environmentFile(firstFree(Slug(name), func(base string) bool {
		p := s.environmentFile(base)
		return p == self || !exists(p) || sameFile(p, self)
	}))
}

// LoadEnvironment reads the environment called name, or, when there is
// none, the one in the file called name. A missing environment is
// ErrNotFound; any other failure is a *FileError.
func (s *Store) LoadEnvironment(name string) (core.Environment, error) {
	p, err := s.findEnvironment(name)
	if err != nil {
		return core.Environment{}, err
	}
	return loadEnvironmentFile(p)
}

// loadEnvironmentFile reads the environment in the file at path. One with
// no name goes by the name of its file.
func loadEnvironmentFile(path string) (core.Environment, error) {
	var f environmentFile
	if err := readYAML(path, &f); err != nil {
		return core.Environment{}, err
	}
	if f.Name == "" {
		f.Name = fileBase(path)
	}
	seen := make(map[string]bool, len(f.Variables))
	for _, v := range f.Variables {
		if seen[v.Name] {
			return core.Environment{}, &FileError{Path: path, Err: fmt.Errorf("duplicate variable %q", v.Name)}
		}
		seen[v.Name] = true
	}
	return environmentFromFile(&f), nil
}

// SaveEnvironment writes e atomically: over the environment of its name,
// when there is one, or to a new file named after the slug of its name.
func (s *Store) SaveEnvironment(e core.Environment) error {
	p, err := s.environmentNamed(e.Name)
	if errors.Is(err, ErrNotFound) {
		p, err = s.newEnvironmentFile(e.Name, ""), nil
	}
	if err != nil {
		return err
	}
	return writeYAML(p, environmentToFile(e))
}

// DeleteEnvironment removes the environment called name. A missing one is
// ErrNotFound. When config.yaml names it, it names none afterwards.
func (s *Store) DeleteEnvironment(name string) error {
	p, err := s.findEnvironment(name)
	if err != nil {
		return err
	}
	was := nameIn(p, name)
	if err := notFound(removeFile(p)); err != nil {
		return err
	}
	return s.followConfig("", name, was, fileBase(p))
}

// Environments returns the display names of all environments, sorted without
// regard to case. A file that cannot be loaded is left out.
func (s *Store) Environments() ([]string, error) {
	dir := filepath.Join(s.root, environmentsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ext {
			continue
		}
		if env, err := loadEnvironmentFile(filepath.Join(dir, e.Name())); err == nil {
			names = append(names, env.Name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		return a < b || (a == b && names[i] < names[j])
	})
	return names, nil
}

// RenameEnvironment writes e in place of the environment called old, in one
// step: with old empty it creates e; otherwise it writes e to the file its
// name gives and, when that is another file than old's on disk, removes
// old's. It
// never replaces another environment: then it fails with ErrExists and
// changes nothing. When config.yaml names old, it names e afterwards.
func (s *Store) RenameEnvironment(old string, e core.Environment) error {
	from, to, err := s.renameTarget(old, e.Name)
	if err != nil {
		return err
	}
	was := nameIn(from, old)
	if err := rewrite(from, to, environmentToFile(e)); err != nil {
		return err
	}
	if old == "" {
		return nil
	}
	return s.followConfig(e.Name, old, was, fileBase(from))
}

// rewrite writes v to the file to, in place of the file from, which is
// empty when there was none. The new file is written first, so that a
// write that fails changes nothing, and the old one removed after. When
// the two are one file on disk, it is written and then given its new name.
func rewrite(from, to string, v any) error {
	if from == "" {
		return writeYAML(to, v)
	}
	same := from == to || sameFile(from, to)
	if same {
		to, from = from, to
	}
	if err := writeYAML(to, v); err != nil {
		return err
	}
	if same {
		return os.Rename(to, from)
	}
	return removeFile(from)
}

// renameTarget is the file the environment called old is in, empty when
// old is empty or has no file, and the file it is written to when it is
// called name. Another environment called name is a *TakenError.
func (s *Store) renameTarget(old, name string) (from, to string, err error) {
	if old != "" {
		if from, err = s.findEnvironment(old); err != nil && !errors.Is(err, ErrNotFound) {
			return "", "", err
		}
	}
	at, err := s.environmentNamed(name)
	switch {
	case err == nil && at != from:
		return "", "", &TakenError{Name: name}
	case err != nil && !errors.Is(err, ErrNotFound):
		return "", "", err
	}
	return from, s.newEnvironmentFile(name, from), nil
}

// followConfig makes config.yaml name the environment called name, or none
// when name is empty, when it names the environment by one of was: what
// it was chosen with, what it was called, and what its file was called.
func (s *Store) followConfig(name string, was ...string) error {
	c, err := s.LoadConfig()
	if err != nil {
		return err
	}
	named := func(old string) bool { return fold(old) == fold(c.Environment) }
	if c.Environment == "" || c.Environment == name || !slices.ContainsFunc(was, named) {
		return nil
	}
	c.Environment = name
	return s.SaveConfig(c)
}
