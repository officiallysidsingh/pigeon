package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestResolveRoot(t *testing.T) {
	homeOK := func() (string, error) { return "/home/u", nil }
	homeFail := func() (string, error) { return "", errors.New("no home") }
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	tests := []struct {
		name    string
		flag    string
		env     map[string]string
		home    func() (string, error)
		want    string
		wantErr string
	}{
		{"flag wins", "/flag", map[string]string{"PIGEON_HOME": "/env"}, homeOK, "/flag", ""},
		{"env beats home", "", map[string]string{"PIGEON_HOME": "/env"}, homeOK, "/env", ""},
		{"home default", "", nil, homeOK, filepath.Join("/home/u", "pigeon"), ""},
		{"home error only when needed (flag)", "/flag", nil, homeFail, "/flag", ""},
		{"home error only when needed (env)", "", map[string]string{"PIGEON_HOME": "/env"}, homeFail, "/env", ""},
		{"home error returned", "", nil, homeFail, "", "no home"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.ResolveRoot(tt.flag, env(tt.env), tt.home)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestOpenCreatesWorkspace(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	_, err := store.Open(root)
	require.NoError(t, err)
	for _, d := range []string{root, "collections", "environments", "history"} {
		p := d
		if d != root {
			p = filepath.Join(root, d)
		}
		fi, err := os.Stat(p)
		require.NoError(t, err, d)
		require.True(t, fi.IsDir(), d)
		require.Equal(t, os.FileMode(0o700), fi.Mode().Perm(), d)
	}
	_, err = store.Open(root) // opening twice is fine
	require.NoError(t, err)
}

func TestOpenFailsWhenRootIsAFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(f, nil, 0o600))
	_, err := store.Open(f)
	require.Error(t, err)
}

func TestSlug(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Create order", "create-order"},
		{"  Ünïcode / x ", "ünïcode-x"},
		{"", "untitled"},
		{"---", "untitled"},
		{"Already-slug_1", "already-slug-1"},
		{"A  B", "a-b"},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, store.Slug(tt.in), tt.in)
	}
}
