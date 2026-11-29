package store

import (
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
// ErrNotFound.
func (s *Store) DeleteEnvironment(name string) error {
	p, err := s.environmentPath(name)
	if err != nil {
		return err
	}
	return notFound(os.Remove(p))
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
