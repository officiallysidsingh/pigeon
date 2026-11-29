package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPruneHistoryKeepsGoingAfterAFailure(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	for _, n := range []string{"2000-01-01.jsonl", "2000-01-02.jsonl", "2000-01-03.jsonl"} {
		require.NoError(t, os.WriteFile(filepath.Join(s.root, "history", n), nil, 0o600))
	}
	real := removeFile
	t.Cleanup(func() { removeFile = real })
	removeFile = func(p string) error {
		if filepath.Base(p) == "2000-01-02.jsonl" {
			return errors.New("boom")
		}
		return os.Remove(p)
	}

	err = s.PruneHistory(time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), 30)
	require.ErrorContains(t, err, "boom")
	require.NoFileExists(t, filepath.Join(s.root, "history", "2000-01-01.jsonl"))
	require.FileExists(t, filepath.Join(s.root, "history", "2000-01-02.jsonl"))
	require.NoFileExists(t, filepath.Join(s.root, "history", "2000-01-03.jsonl"))
}

func TestSplitLines(t *testing.T) {
	got, err := splitLines(strings.NewReader("a\n\nlong line\nlast"))
	require.NoError(t, err)
	require.Equal(t, [][]byte{[]byte("a"), {}, []byte("long line"), []byte("last")}, got)

	_, err = splitLines(io.MultiReader(strings.NewReader("a\nb"), iotest.ErrReader(errors.New("disk"))))
	require.ErrorContains(t, err, "disk")
}
