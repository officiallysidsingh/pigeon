package store

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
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

type fakeTail struct {
	size    int64
	last    byte
	statErr error
	readErr error
}

func (f fakeTail) Stat() (fs.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	return fakeInfo{size: f.size}, nil
}

func (f fakeTail) ReadAt(p []byte, off int64) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	if off != f.size-1 {
		return 0, errors.New("read at the wrong place")
	}
	p[0] = f.last
	return 1, nil
}

type fakeInfo struct {
	fs.FileInfo
	size int64
}

func (i fakeInfo) Size() int64 { return i.size }

func TestEndsTorn(t *testing.T) {
	torn, err := endsTorn(fakeTail{size: 5, last: '}'})
	require.NoError(t, err)
	require.True(t, torn)
	torn, err = endsTorn(fakeTail{size: 5, last: '\n'})
	require.NoError(t, err)
	require.False(t, torn)
	torn, err = endsTorn(fakeTail{})
	require.NoError(t, err)
	require.False(t, torn, "an empty file has no torn line")

	_, err = endsTorn(fakeTail{statErr: errors.New("stat")})
	require.ErrorContains(t, err, "stat")
	_, err = endsTorn(fakeTail{size: 5, readErr: errors.New("read")})
	require.ErrorContains(t, err, "read")
}

func TestAppendHistoryTailCheckFails(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	real := checkTail
	t.Cleanup(func() { checkTail = real })
	checkTail = func(tailReader) (bool, error) { return false, errors.New("tail") }
	at := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)
	require.ErrorContains(t, s.AppendHistory(core.HistoryEntry{At: at}), "tail")
	es, err := os.ReadDir(filepath.Join(s.root, "history"))
	require.NoError(t, err)
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(s.root, "history", e.Name()))
		require.NoError(t, err)
		require.Empty(t, b, "nothing is written")
	}
}

// seedDay writes lines of sent requests of refs to a day file of s.
func seedDay(t *testing.T, s *Store, name string, refs ...string) string {
	t.Helper()
	p := filepath.Join(s.root, "history", name)
	for i, ref := range refs {
		e := core.HistoryEntry{ID: name + "-" + string(rune('a'+i)), Ref: ref, Sent: core.NewREST("r")}
		e.At, _ = time.ParseInLocation(dayLayout+dayExt, name, time.Local)
		require.NoError(t, s.AppendHistory(e))
	}
	return p
}

func TestDeleteHistoryEntryWriteFails(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	p := seedDay(t, s, "2000-01-01.jsonl", "c/a", "c/b")
	before, err := os.ReadFile(p)
	require.NoError(t, err)
	real := createTemp
	t.Cleanup(func() { createTemp = real })
	createTemp = func(string, string) (tempFile, error) { return nil, errors.New("boom") }

	err = s.DeleteHistoryEntry("2000-01-01.jsonl-a")
	require.ErrorContains(t, err, "boom")
	var file *FileError
	require.ErrorAs(t, err, &file)
	require.Equal(t, p, file.Path)
	after, err := os.ReadFile(p)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

func TestHistoryRemovalKeepsGoingAfterAFailure(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	days := []string{"2000-01-01.jsonl", "2000-01-02.jsonl", "2000-01-03.jsonl"}
	for _, n := range days {
		seedDay(t, s, n, "c/a")
	}
	real := removeFile
	t.Cleanup(func() { removeFile = real })
	removeFile = func(p string) error {
		if filepath.Base(p) == "2000-01-02.jsonl" {
			return errors.New("boom")
		}
		return os.Remove(p)
	}

	err = s.DeleteCollectionHistory("c")
	require.ErrorContains(t, err, "boom")
	require.ErrorContains(t, err, "2000-01-02.jsonl")
	require.NoFileExists(t, filepath.Join(s.root, "history", days[0]))
	require.FileExists(t, filepath.Join(s.root, "history", days[1]))
	require.NoFileExists(t, filepath.Join(s.root, "history", days[2]))

	for _, n := range days {
		seedDay(t, s, n, "c/a")
	}
	err = s.ClearHistory()
	require.ErrorContains(t, err, "boom")
	require.NoFileExists(t, filepath.Join(s.root, "history", days[0]))
	require.FileExists(t, filepath.Join(s.root, "history", days[1]))
	require.NoFileExists(t, filepath.Join(s.root, "history", days[2]))
}
