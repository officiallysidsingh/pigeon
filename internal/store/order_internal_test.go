package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestOrderKept checks that a change stands when the order cannot be written
// after it, and that the error says where the item is now.
func TestOrderKept(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Store) (Ref, error)
		ref    Ref
	}{
		{"rename", func(s *Store) (Ref, error) { return s.Rename("c/fa", "New") }, "c/new"},
		{"move", func(s *Store) (Ref, error) { return s.Move("c/ra", "c/fa") }, "c/fa/ra"},
		{"delete", func(s *Store) (Ref, error) { return "", s.Delete("c/ra") }, ""},
		{"duplicate", func(s *Store) (Ref, error) { return s.Duplicate("c/ra") }, "c/ra-copy"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Open(t.TempDir())
			require.NoError(t, err)
			dir := s.dirPath("c")
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "fa"), 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "collection.yaml"), []byte("version: 1\nname: C\norder: [ra, fa]\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "ra.yaml"), []byte("version: 1\nname: ra\nkind: rest\n"), 0o600))
			orig := createTemp
			t.Cleanup(func() { createTemp = orig })
			full := errors.New("disk full")
			createTemp = func(dir, pattern string) (tempFile, error) {
				if pattern == ".collection.yaml-*.tmp" {
					return nil, full
				}
				return orig(dir, pattern)
			}

			ref, err := tt.change(s)
			var kept *OrderKeptError
			require.ErrorAs(t, err, &kept)
			require.ErrorIs(t, err, full)
			require.Equal(t, tt.ref, kept.Ref)
			require.Equal(t, tt.ref, ref)
			if tt.ref != "" {
				_, _, err = s.locate(tt.ref)
				require.NoError(t, err)
			}
		})
	}
}
