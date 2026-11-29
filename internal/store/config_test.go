package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestConfigDefaultsWhenMissing(t *testing.T) {
	c, err := open(t).LoadConfig()
	require.NoError(t, err)
	require.Equal(t, store.Config{HistoryDays: 30}, c)
}

func TestConfigRoundTrip(t *testing.T) {
	s, root := openAt(t)
	want := store.Config{Environment: "staging", HistoryDays: 7}
	require.NoError(t, s.SaveConfig(want))
	got, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, want, got)

	b, err := os.ReadFile(filepath.Join(root, "config.yaml"))
	require.NoError(t, err)
	require.Equal(t, "version: 1\nenvironment: staging\nhistory_days: 7\n", string(b))
	fi, err := os.Stat(filepath.Join(root, "config.yaml"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestConfigHistoryDaysDefaultsWhenAbsent(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "config.yaml", "version: 1\nenvironment: local\n")
	c, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, store.Config{Environment: "local", HistoryDays: 30}, c)

	put(t, root, "config.yaml", "version: 1\nhistory_days: 0\n")
	c, err = s.LoadConfig()
	require.NoError(t, err)
	require.Zero(t, c.HistoryDays, "an explicit zero is kept")
}

func TestConfigErrors(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "config.yaml", "version: 1\nbogus: 1\n")
	_, err := s.LoadConfig()
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	require.Equal(t, filepath.Join(root, "config.yaml"), fe.Path)

	require.NoError(t, os.Remove(filepath.Join(root, "config.yaml")))
	require.NoError(t, os.Mkdir(filepath.Join(root, "config.yaml"), 0o700))
	_, err = s.LoadConfig()
	require.ErrorAs(t, err, &fe)
	require.Error(t, s.SaveConfig(store.Config{}))
}
