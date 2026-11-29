package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// openAt opens a workspace in a fresh temporary directory.
func openAt(t *testing.T) (*store.Store, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "ws")
	s, err := store.Open(root)
	require.NoError(t, err)
	return s, root
}

func open(t *testing.T) *store.Store {
	t.Helper()
	s, _ := openAt(t)
	return s
}

// put writes a file below root, creating directories as needed.
func put(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
}

// readOnly makes a directory unwritable and unreadable until the test ends.
func readOnly(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.Chmod(dir, mode))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return b
}

// seed creates collection "c" holding a REST request "Get x".
func seed(t *testing.T, s *store.Store) (coll, req store.Ref) {
	t.Helper()
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	r := core.NewREST("Get x")
	r.REST.URL = "http://x"
	req, err = s.CreateRequest(coll, r)
	require.NoError(t, err)
	return coll, req
}
