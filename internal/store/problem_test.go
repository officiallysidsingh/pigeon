package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestOpenExistingCreatesNothing(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "ws")
	_, err := store.OpenExisting(missing)
	require.ErrorIs(t, err, store.ErrNotFound)
	require.NoDirExists(t, missing, "a workspace that does not exist is not made")

	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err = store.OpenExisting(file)
	require.ErrorIs(t, err, store.ErrNotFound)

	require.NoError(t, os.Mkdir(missing, 0o700))
	s, err := store.OpenExisting(missing)
	require.NoError(t, err)
	_, err = s.Tree()
	require.Error(t, err)
	entries, err := os.ReadDir(missing)
	require.NoError(t, err)
	require.Empty(t, entries, "nor are its directories")

	made, root := openAt(t)
	_, ref := seed(t, made)
	link := filepath.Join(base, "link")
	require.NoError(t, os.Symlink(root, link))
	for _, at := range []string{root, link} {
		s, err = store.OpenExisting(at)
		require.NoError(t, err)
		_, err = s.LoadRequest(ref)
		require.NoError(t, err, at)
	}
}

func TestRelIsThePathBelowTheWorkspace(t *testing.T) {
	s, root := openAt(t)
	require.Equal(t, "collections/c/get-x.yaml", s.Rel(filepath.Join(root, "collections", "c", "get-x.yaml")))
	require.Equal(t, "collections", s.Rel(filepath.Join(root, "collections")))
	outside := filepath.Join(filepath.Dir(root), "other", "x.yaml")
	require.Equal(t, outside, s.Rel(outside))
	require.Equal(t, filepath.Dir(root), s.Rel(filepath.Dir(root)))
	require.Equal(t, "x.yaml", s.Rel("x.yaml"), "a relative path has no place to be measured from")
}

func TestWhereNamesTheFileBelowTheWorkspaceAndTheProblem(t *testing.T) {
	s, root := openAt(t)
	seed(t, s)
	put(t, root, "collections/c/bad.yaml", "version: 1\nname: a\nkind: rest\nrest:\n  metod: GET\n")
	_, err := s.LoadRequest("c/bad")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	require.Equal(t, `collections/c/bad.yaml, line 5: unknown field "metod"`, s.Where(fe))

	_, err = s.LoadRequest("c/none")
	require.ErrorAs(t, err, &fe)
	require.Equal(t, "collections/c/none.yaml: not found", s.Where(fe), "no line to name")
}

// problemOf is the problem of the file error that loading c/bad reports
// when the file holds content.
func problemOf(t *testing.T, content string) (int, string) {
	t.Helper()
	s, root := openAt(t)
	seed(t, s)
	put(t, root, "collections/c/bad.yaml", content)
	_, err := s.LoadRequest("c/bad")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	return fe.Problem()
}

func TestProblemGivesTheLineAndNoGoNames(t *testing.T) {
	cases := []struct {
		name, content string
		line          int
		text          string
	}{
		{"unknown field", "version: 1\nname: bad\nkind: rest\nrest:\n  metod: GET\n", 5, `unknown field "metod"`},
		{"several", "version: 1\nname: bad\nkind: rest\nrest:\n  metod: GET\n  url: x\n  uurl: y\nzzz: 1\n", 5,
			`unknown field "metod"; line 7: unknown field "uurl"; line 8: unknown field "zzz"`},
		{"syntax", "not: [valid", 2, "did not find expected ',' or ']'"},
		{"text", "version: abc\nname: x\n", 1, "cannot construct text into int"},
		{"a list", "version: 1\nname: a\nkind: rest\nrest: [1,2]\n", 4, "cannot construct a list"},
		{"a mapping", "version: 1\nname: {a: b}\n", 2, "cannot construct a mapping into string"},
		{"a number", "version: 1\nname: a\nkind: rest\nrest: 12\n", 4, "cannot construct a number"},
		{"a fraction", "version: 1\nname: a\nkind: rest\nrest: 1.5\n", 4, "cannot construct a number"},
		{"true or false", "version: 1\nname: a\nkind: rest\nrest: true\n", 4, "cannot construct true or false"},
		{"repeated key", "version: 1\nname: a\nname: b\n", 3, `mapping key "name" already defined at line 2`},
		{"empty", "", 0, "file is empty"},
		{"no version", "name: a\n", 0, "missing version field (want version: 1)"},
		{"bad kind", "version: 1\nname: a\nkind: soap\n", 0, `unknown kind "soap"`},
		{"bad duration", "version: 1\nname: bad\nkind: rest\nrest:\n  method: GET\n  timeout: xyz\n", 0,
			`timeout: time: invalid duration "xyz"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			line, text := problemOf(t, c.content)
			require.Equal(t, c.line, line)
			require.Equal(t, c.text, text)
		})
	}
}

func TestProblemOfAFileThatCannotBeRead(t *testing.T) {
	s, root := openAt(t)
	_, err := s.LoadRequest("c/none")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	line, text := fe.Problem()
	require.Zero(t, line)
	require.Equal(t, "not found", text)

	require.NoError(t, os.RemoveAll(filepath.Join(root, "collections")))
	_, err = s.Tree()
	require.ErrorAs(t, err, &fe)
	line, text = fe.Problem()
	require.Zero(t, line)
	require.Equal(t, "no such file or directory", text, "without the path, which the file error has")
}

// TestProblemNeverRepeatsAValue checks the value the YAML library quotes
// from the file, which may be the start of a secret, is not in the problem.
func TestProblemNeverRepeatsAValue(t *testing.T) {
	for _, value := range []string{"sk-live-4f9a8b7c6d5e", "sk-live-`4f9a`-8b7c", "'sk-live 4f9a ` 8b7c'", "4111111111111111"} {
		line, text := problemOf(t, "version: 1\nname: a\nkind: rest\nrest:\n  method: GET\n  headers: "+value+"\n")
		require.Equal(t, 6, line, value)
		require.Contains(t, []string{"cannot construct text", "cannot construct a number"}, text, value)
	}
}
