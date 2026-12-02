package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestRenameEnvironmentReportsAFailedRemoval(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "old"}))
	real := removeFile
	t.Cleanup(func() { removeFile = real })
	removeFile = func(string) error { return errors.New("boom") }

	require.ErrorContains(t, s.RenameEnvironment("old", core.Environment{Name: "new"}), "boom")
	require.ErrorContains(t, s.DeleteEnvironment("old"), "boom")
}

func TestRenameEnvironmentChangesNothingWhenTheWriteFails(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	old := core.Environment{Name: "old", Variables: []core.Variable{{Name: "a", Value: "1"}}}
	require.NoError(t, s.SaveEnvironment(old))
	orig := createTemp
	t.Cleanup(func() { createTemp = orig })
	createTemp = func(dir, pattern string) (tempFile, error) {
		f, err := os.CreateTemp(dir, pattern)
		return failingTemp{File: f, write: true}, err
	}
	for _, name := range []string{"new", "Old"} { // to another file, and in place
		require.ErrorContains(t, s.RenameEnvironment("old", core.Environment{Name: name}), "write failed")
		require.Equal(t, []string{"old.yaml"}, leftovers(t, filepath.Join(s.root, environmentsDir)))
		got, err := s.LoadEnvironment("old")
		require.NoError(t, err)
		require.Equal(t, old, got)
	}
}
