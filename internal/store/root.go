package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ResolveRoot decides where the workspace lives: the flag wins, then the
// PIGEON_HOME environment variable, then "pigeon" under the home directory.
// The home directory is only asked for when neither override is set.
func ResolveRoot(flag string, getenv func(string) string, home func() (string, error)) (string, error) {
	if flag != "" {
		return flag, nil
	}
	if env := getenv("PIGEON_HOME"); env != "" {
		return env, nil
	}
	h, err := home()
	if err != nil {
		return "", err
	}
	return filepath.Join(h, "pigeon"), nil
}

// Open returns the workspace at root, creating the directory and its
// subdirectories (mode 0700) when they are missing.
func Open(root string) (*Store, error) {
	for _, dir := range []string{root, filepath.Join(root, collectionsDir),
		filepath.Join(root, "environments"), filepath.Join(root, "history")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	return &Store{root: root}, nil
}

// OpenExisting returns the workspace at root when root is a directory, and
// ErrNotFound otherwise. Unlike Open it creates nothing, so reading a
// workspace that was never made leaves no trace of it.
func OpenExisting(root string) (*Store, error) {
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return nil, ErrNotFound
	}
	return &Store{root: root}, nil
}

// Rel is path as a slash separated path below the workspace directory, or
// path as it is when it is not below it.
func (s *Store) Rel(path string) string {
	rel, err := filepath.Rel(s.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return path
	}
	return filepath.ToSlash(rel)
}

// Where is what is wrong with a file in the words of someone who knows
// neither Go nor the YAML library: the file below the workspace, the line
// when the problem has one, and the problem (see FileError.Problem), which
// never repeats a value from the file.
func (s *Store) Where(e *FileError) string {
	where := s.Rel(e.Path)
	line, text := e.Problem()
	if line > 0 {
		where += fmt.Sprintf(", line %d", line)
	}
	return where + ": " + text
}
