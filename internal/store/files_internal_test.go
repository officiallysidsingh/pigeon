package store

import (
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

func TestWriteAtomicFailures(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "x.yaml")

	// A directory squatting on the temp name makes the write fail.
	require.NoError(t, os.Mkdir(tempName(target), 0o700))
	require.Error(t, writeAtomic(target, []byte("a")))
	require.NoError(t, os.Remove(tempName(target)))

	// A non-empty directory at the target makes the rename fail, and the
	// temp file is cleaned up.
	require.NoError(t, os.MkdirAll(filepath.Join(target, "child"), 0o700))
	require.Error(t, writeAtomic(target, []byte("a")))
	require.NoFileExists(t, tempName(target))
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
