package store

import (
	"errors"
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
