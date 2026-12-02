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

// environmentPath is where the environment called name lives. The file name
// is only ever derived from the slug of name, and a symbolic link there is
// refused.
func (s *Store) environmentPath(name string) (string, error) {
	p := filepath.Join(s.root, environmentsDir, Slug(name)+ext)
	if isSymlink(p) {
		return "", ErrInvalidRef
	}
	return p, nil
}

// LoadEnvironment reads the environment called name. A missing environment
// is ErrNotFound; any other failure is a *FileError.
func (s *Store) LoadEnvironment(name string) (core.Environment, error) {
	p, err := s.environmentPath(name)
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

// SaveEnvironment writes e to environments/<slug of its name>.yaml
// atomically, replacing what was there.
func (s *Store) SaveEnvironment(e core.Environment) error {
	p, err := s.environmentPath(e.Name)
	if err != nil {
		return err
	}
	return writeYAML(p, environmentToFile(e))
}

// DeleteEnvironment removes the environment called name. A missing one is
// ErrNotFound. When config.yaml names it, it names none afterwards.
func (s *Store) DeleteEnvironment(name string) error {
	if err := s.removeEnvironment(name); err != nil {
		return err
	}
	return s.followConfig(name, "")
}

// removeEnvironment removes the file of the environment called name.
func (s *Store) removeEnvironment(name string) error {
	p, err := s.environmentPath(name)
	if err != nil {
		return err
	}
	return notFound(removeFile(p))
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
// step: with old empty it creates e; when e's name has the same file as old
// it replaces it; otherwise it writes e's file and removes old's. It never
// replaces another environment: then it fails with ErrExists and changes
// nothing. When config.yaml names old, it names e afterwards.
func (s *Store) RenameEnvironment(old string, e core.Environment) error {
	to, moves, err := s.renameTarget(old, e.Name)
	if err != nil {
		return err
	}
	if err := writeYAML(to, environmentToFile(e)); err != nil {
		return err
	}
	if old == "" {
		return nil
	}
	if moves {
		if err := s.removeEnvironment(old); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return s.followConfig(old, e.Name)
}

// renameTarget is the file an environment called old is written to when
// it is called name, and whether that is another file than old's. A file
// that belongs to another environment is ErrExists.
func (s *Store) renameTarget(old, name string) (string, bool, error) {
	to, err := s.environmentPath(name)
	if err != nil {
		return "", false, err
	}
	moves := old != "" && Slug(old) != Slug(name)
	if (old == "" || moves) && exists(to) {
		return "", false, &TakenError{Name: name}
	}
	if moves {
		if _, err := s.environmentPath(old); err != nil {
			return "", false, err
		}
	}
	return to, moves, nil
}

// followConfig makes config.yaml name the environment called name, or none
// when name is empty, when it names the environment called old.
func (s *Store) followConfig(old, name string) error {
	c, err := s.LoadConfig()
	if err != nil {
		return err
	}
	if c.Environment == "" || Slug(c.Environment) != Slug(old) || c.Environment == name {
		return nil
	}
	c.Environment = name
	return s.SaveConfig(c)
}
