package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const environmentsDir = "environments"

// environmentFile is the file in environments/ with the base name base.
func (s *Store) environmentFile(base string) string {
	return filepath.Join(s.root, environmentsDir, base+ext)
}

// findEnvironment is the file of the environment called name: the one the
// slug of name gives, when the environment in it has that name, or else
// whichever file holds an environment of that name, so that a file named
// by hand, or by an older rule, is found too. Names are compared as fold
// spells them. A file at the slug's place that cannot be loaded is
// returned as well, so that loading it says why. A symbolic link there is
// refused, and no environment of that name is ErrNotFound.
func (s *Store) findEnvironment(name string) (string, error) {
	p := s.environmentFile(Slug(name))
	if isSymlink(p) {
		return "", ErrInvalidRef
	}
	e, loadErr := loadEnvironmentFile(p)
	if loadErr == nil && fold(e.Name) == fold(name) {
		return p, nil
	}
	found, err := s.scanEnvironments(name)
	if err == nil || !errors.Is(err, ErrNotFound) {
		return found, err
	}
	if loadErr == nil || errors.Is(loadErr, ErrNotFound) {
		return "", ErrNotFound
	}
	return p, nil
}

// scanEnvironments looks through environments/ for the file of the
// environment called name, leaving out what cannot be loaded.
func (s *Store) scanEnvironments(name string) (string, error) {
	dir := filepath.Join(s.root, environmentsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", notFound(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || filepath.Ext(e.Name()) != ext {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if env, err := loadEnvironmentFile(p); err == nil && fold(env.Name) == fold(name) {
			return p, nil
		}
	}
	return "", ErrNotFound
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

// LoadEnvironment reads the environment called name. A missing environment
// is ErrNotFound; any other failure is a *FileError.
func (s *Store) LoadEnvironment(name string) (core.Environment, error) {
	p, err := s.findEnvironment(name)
	if err != nil {
		return core.Environment{}, err
	}
	return loadEnvironmentFile(p)
}

func loadEnvironmentFile(path string) (core.Environment, error) {
	var f environmentFile
	if err := readYAML(path, &f); err != nil {
		return core.Environment{}, err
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
	p, err := s.findEnvironment(e.Name)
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
	if err := notFound(removeFile(p)); err != nil {
		return err
	}
	return s.followConfig(name, "")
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
	if err := rewrite(from, to, environmentToFile(e)); err != nil {
		return err
	}
	if old == "" {
		return nil
	}
	return s.followConfig(old, e.Name)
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
	at, err := s.findEnvironment(name)
	switch {
	case err == nil && at != from:
		return "", "", &TakenError{Name: name}
	case err != nil && !errors.Is(err, ErrNotFound):
		return "", "", err
	}
	return from, s.newEnvironmentFile(name, from), nil
}

// followConfig makes config.yaml name the environment called name, or none
// when name is empty, when it names the environment called old.
func (s *Store) followConfig(old, name string) error {
	c, err := s.LoadConfig()
	if err != nil {
		return err
	}
	if c.Environment == "" || fold(c.Environment) != fold(old) || c.Environment == name {
		return nil
	}
	c.Environment = name
	return s.SaveConfig(c)
}
