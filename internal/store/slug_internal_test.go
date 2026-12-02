package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestFold(t *testing.T) {
	require.Equal(t, "í", fold("İ́"), "composed again after lower-casing")
	require.Equal(t, "ᾴ", fold("Άͅ"))
	require.Equal(t, fold("Café"), fold("CAFÉ"))
}

// TestLongestFileNameFits creates two requests whose names have the same,
// longest, slug, and checks every file name the writes used, the
// temporary ones too, against the 255 bytes a file system allows.
func TestLongestFileNameFits(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	coll, err := s.CreateCollection(strings.Repeat("集", 200))
	require.NoError(t, err)

	orig := createTemp
	t.Cleanup(func() { createTemp = orig })
	var temps []string
	createTemp = func(dir, pattern string) (tempFile, error) {
		f, err := orig(dir, pattern)
		if err == nil {
			temps = append(temps, filepath.Base(f.Name()))
		}
		return f, err
	}
	first, err := s.CreateRequest(coll, core.NewREST(strings.Repeat("注", 200)+"一"))
	require.NoError(t, err)
	second, err := s.CreateRequest(coll, core.NewREST(strings.Repeat("注", 200)+"二"))
	require.NoError(t, err)
	require.Len(t, first.base(), maxSlug)
	require.Equal(t, first.base()+"-2", second.base())
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: strings.Repeat("環", 200)}))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: strings.Repeat("環", 200) + "二"}))

	// the temporary name of the longest is its file name between a dot
	// and a dash, a number and .tmp
	require.Len(t, temps, 4)
	require.True(t, strings.HasPrefix(temps[1], "."+second.base()+ext+"-"), temps[1])
	require.True(t, strings.HasSuffix(temps[1], ".tmp"), temps[1])
	for _, name := range temps {
		require.Less(t, len(name), 255, name)
	}
	// the number drawn for a temporary name has at most ten digits, and a
	// name can be given a larger number than -2
	require.Less(t, len(".")+maxSlug+len("-999")+len(ext)+len("-4294967295.tmp"), 255)
}

func TestRenameRequestChangesNothingWhenTheWriteFails(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	r := core.NewREST("Get x")
	r.REST.URL = "http://x"
	ref, err := s.CreateRequest(coll, r)
	require.NoError(t, err)

	orig := createTemp
	t.Cleanup(func() { createTemp = orig })
	createTemp = func(dir, pattern string) (tempFile, error) {
		f, err := os.CreateTemp(dir, pattern)
		return failingTemp{File: f, write: true}, err
	}
	for _, name := range []string{"Fetch y", "get x!"} { // to another file, and in place
		_, err = s.Rename(ref, name)
		require.ErrorContains(t, err, "write failed", name)
		require.Equal(t, []string{"collection.yaml", "get-x.yaml"}, leftovers(t, s.dirPath(coll)), name)
		got, err := s.LoadRequest(ref)
		require.NoError(t, err)
		require.Equal(t, r, got, "%s: the request is as it was", name)
	}

	// once it can be written, the old file goes
	createTemp = orig
	moved, err := s.Rename(ref, "Fetch y")
	require.NoError(t, err)
	require.Equal(t, Ref("c/fetch-y"), moved)
	require.Equal(t, []string{"collection.yaml", "fetch-y.yaml"}, leftovers(t, s.dirPath(coll)))

	// a removal that fails is reported
	realRemove := removeFile
	t.Cleanup(func() { removeFile = realRemove })
	removeFile = func(string) error { return errors.New("boom") }
	_, err = s.Rename(moved, "Other")
	require.ErrorContains(t, err, "boom")
}

// TestRenameOntoItsOwnFile renames items whose new file name is, to the
// file system, the one they have: here the file system is made to compare
// names without regard to case, as APFS does.
func TestRenameOntoItsOwnFile(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	root := s.dirPath("")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "c", "Docs"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "c", "Abc.yaml"),
		[]byte("version: 1\nname: Abc\nkind: rest\nrest:\n  method: GET\n  url: http://x\n"), 0o600))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "one"}))

	orig := sameFile
	t.Cleanup(func() { sameFile = orig })
	sameFile = strings.EqualFold

	got, err := s.Rename("c/Abc", "abc")
	require.NoError(t, err)
	require.Equal(t, Ref("c/abc"), got, "its own file is free: no number is added")
	require.Equal(t, []string{"Docs", "abc.yaml"}, leftovers(t, s.dirPath("c")))
	r, err := s.LoadRequest(got)
	require.NoError(t, err)
	require.Equal(t, "abc", r.Name)

	dir, err := s.Rename("c/Docs", "docs")
	require.NoError(t, err)
	require.Equal(t, Ref("c/docs"), dir)

	// an environment written over its own file is not then removed
	sameFile = func(string, string) bool { return true }
	require.NoError(t, s.RenameEnvironment("one", core.Environment{Name: "two"}))
	got2, err := s.LoadEnvironment("two")
	require.NoError(t, err)
	require.Equal(t, "two", got2.Name)
}

func TestSameFile(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	require.NoError(t, os.WriteFile(a, nil, 0o600))
	require.NoError(t, os.WriteFile(b, nil, 0o600))
	require.True(t, sameFile(a, a))
	require.False(t, sameFile(a, b))
	require.False(t, sameFile(a, filepath.Join(dir, "missing")))
	require.False(t, sameFile(filepath.Join(dir, "missing"), a))
}

// TestRenameOntoItsOwnFileThatCannotBeRenamed renames a request whose new
// file name is its own file to the file system, when giving the file that
// name fails: the request is saved under the name it has, and that
// reference is returned with the error.
func TestRenameOntoItsOwnFileThatCannotBeRenamed(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(s.dirPath("c"), 0o700))
	require.NoError(t, os.WriteFile(s.filePath("c/Abc"),
		[]byte("version: 1\nname: Abc\nkind: rest\nrest:\n  method: GET\n  url: http://x\n"), 0o600))
	origSame, origRename := sameFile, renameFile
	t.Cleanup(func() { sameFile, renameFile = origSame, origRename })
	sameFile = strings.EqualFold
	renameFile = func(string, string) error { return errors.New("rename failed") }

	got, err := s.Rename("c/Abc", "abc")
	require.ErrorContains(t, err, "rename failed")
	require.Equal(t, Ref("c/Abc"), got, "where the request still is")
	require.Equal(t, []string{"Abc.yaml"}, leftovers(t, s.dirPath("c")))
	r, err := s.LoadRequest(got)
	require.NoError(t, err)
	require.Equal(t, "abc", r.Name, "with the name it was given")
}
