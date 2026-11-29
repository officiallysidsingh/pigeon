package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMarshalReportsEncodeErrors(t *testing.T) {
	_, err := marshal(make(chan int))
	require.Error(t, err)
	require.Error(t, writeYAML(filepath.Join(t.TempDir(), "x.yaml"), make(chan int)))
}

// failingTemp wraps a real temp file and fails the chosen step.
type failingTemp struct {
	*os.File
	write, sync, close bool
}

func (f failingTemp) Write(p []byte) (int, error) {
	if f.write {
		return 0, errors.New("write failed")
	}
	return f.File.Write(p)
}

func (f failingTemp) Sync() error {
	if f.sync {
		return errors.New("sync failed")
	}
	return f.File.Sync()
}

func (f failingTemp) Close() error {
	err := f.File.Close()
	if f.close {
		return errors.New("close failed")
	}
	return err
}

func leftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestWriteAtomicCleansUpAfterEveryFailure(t *testing.T) {
	orig := createTemp
	t.Cleanup(func() { createTemp = orig })
	for name, fail := range map[string]failingTemp{
		"write": {write: true}, "sync": {sync: true}, "close": {close: true},
	} {
		createTemp = func(dir, pattern string) (tempFile, error) {
			f, err := os.CreateTemp(dir, pattern)
			fail.File = f
			return fail, err
		}
		dir := t.TempDir()
		require.Error(t, writeAtomic(filepath.Join(dir, "x.yaml"), []byte("a")), name)
		require.Empty(t, leftovers(t, dir), name)
	}
}

func TestWriteAtomicFailures(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "x.yaml")

	// A missing directory makes creating the temp file fail.
	require.Error(t, writeAtomic(filepath.Join(dir, "nope", "x.yaml"), []byte("a")))

	// A non-empty directory at the target makes the rename fail; the temp
	// file is removed.
	require.NoError(t, os.MkdirAll(filepath.Join(target, "child"), 0o700))
	require.Error(t, writeAtomic(target, []byte("a")))
	require.Equal(t, []string{"x.yaml"}, leftovers(t, dir))
}

func TestWriteAtomicTempFilesAreExclusiveAndPrivate(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "x.yaml")
	// A stale file, and a symlink, at the old fixed temp name are untouched.
	outside := filepath.Join(t.TempDir(), "victim")
	require.NoError(t, os.WriteFile(outside, []byte("keep"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, ".x.yaml.tmp")))

	require.NoError(t, writeAtomic(target, []byte("new")))
	b, err := os.ReadFile(outside)
	require.NoError(t, err)
	require.Equal(t, "keep", string(b))
	fi, err := os.Stat(target)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestReadYAMLErrorKinds(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "d.yaml")
	require.NoError(t, os.Mkdir(p, 0o700))
	var c configFile
	err := readYAML(p, &c)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNotFound)
}

func TestFlowNodeReportsEncodeErrors(t *testing.T) {
	_, err := flowNode(make(chan int))
	require.Error(t, err)
}
