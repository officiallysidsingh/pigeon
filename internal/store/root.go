package store

import (
	"os"
	"path/filepath"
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
