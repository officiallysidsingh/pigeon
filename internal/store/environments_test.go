package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

const specEnvironment = `version: 1
name: staging
variables:
  - {name: base_url, value: "https://staging.example.com"}
  - {name: token, value: "abc123", secret: true}
`

func stagingEnv() core.Environment {
	return core.Environment{Name: "staging", Variables: []core.Variable{
		{Name: "base_url", Value: "https://staging.example.com"},
		{Name: "token", Value: "abc123", Secret: true},
	}}
}

func TestEnvironmentLoadsSpecExample(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "environments/staging.yaml", specEnvironment)
	got, err := s.LoadEnvironment("staging")
	require.NoError(t, err)
	require.Equal(t, stagingEnv(), got)
}

func TestEnvironmentRoundTrip(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	got, err := s.LoadEnvironment("staging")
	require.NoError(t, err)
	require.Equal(t, stagingEnv(), got)

	p := filepath.Join(root, "environments", "staging.yaml")
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	require.Equal(t, "version: 1\nname: staging\nvariables:\n"+
		"  - {name: base_url, value: 'https://staging.example.com'}\n"+
		"  - {name: token, value: abc123, secret: true}\n", string(b))
	fi, err := os.Stat(p)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestEnvironmentFileNameIsSlug(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "Prod / EU"}))
	require.FileExists(t, filepath.Join(root, "environments", "prod-eu.yaml"))
	got, err := s.LoadEnvironment("Prod / EU")
	require.NoError(t, err)
	require.Equal(t, "Prod / EU", got.Name)
	require.Empty(t, got.Variables)

	// Nothing escapes the environments directory.
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "../../evil"}))
	require.FileExists(t, filepath.Join(root, "environments", "evil.yaml"))
}

func TestLoadEnvironmentMissingIsNotFound(t *testing.T) {
	_, err := open(t).LoadEnvironment("nope")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestLoadEnvironmentDuplicateVariable(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "environments/dup.yaml", "version: 1\nname: dup\nvariables:\n"+
		"  - {name: x, value: '1'}\n  - {name: y, value: '2'}\n  - {name: x, value: '3'}\n")
	_, err := s.LoadEnvironment("dup")
	var fe *store.FileError
	require.True(t, errors.As(err, &fe))
	require.Equal(t, filepath.Join(root, "environments", "dup.yaml"), fe.Path)
	require.EqualError(t, fe.Err, `duplicate variable "x"`)
}

func TestLoadEnvironmentStrictFile(t *testing.T) {
	s, root := openAt(t)
	for name, content := range map[string]string{
		"noversion": "name: a\n",
		"unknown":   "version: 1\nname: a\nextra: 1\n",
		"empty":     "",
	} {
		put(t, root, "environments/"+name+".yaml", content)
		_, err := s.LoadEnvironment(name)
		var fe *store.FileError
		require.True(t, errors.As(err, &fe), name)
		require.NotErrorIs(t, err, store.ErrNotFound, name)
	}
}

func TestEnvironmentsListsSortedNames(t *testing.T) {
	s, root := openAt(t)
	got, err := s.Environments()
	require.NoError(t, err)
	require.Empty(t, got)

	for _, n := range []string{"staging", "Local", "beta", "Alpha"} {
		require.NoError(t, s.SaveEnvironment(core.Environment{Name: n}))
	}
	put(t, root, "environments/broken.yaml", "version: 1\nunknown: true\n")
	put(t, root, "environments/notes.txt", "ignored")
	require.NoError(t, os.Mkdir(filepath.Join(root, "environments", "dir.yaml"), 0o700))
	require.NoError(t, os.Symlink(filepath.Join(root, "environments", "beta.yaml"),
		filepath.Join(root, "environments", "link.yaml")))

	got, err = s.Environments()
	require.NoError(t, err)
	require.Equal(t, []string{"Alpha", "beta", "Local", "staging"}, got)
}

func TestEnvironmentsUnreadableDirectory(t *testing.T) {
	s, root := openAt(t)
	readOnly(t, filepath.Join(root, "environments"), 0o000)
	_, err := s.Environments()
	require.Error(t, err)
}

func TestDeleteEnvironment(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	require.NoError(t, s.DeleteEnvironment("Staging"))
	require.NoFileExists(t, filepath.Join(root, "environments", "staging.yaml"))
	require.ErrorIs(t, s.DeleteEnvironment("staging"), store.ErrNotFound)
}

func TestEnvironmentSymlinkIsRefused(t *testing.T) {
	s, root := openAt(t)
	out := t.TempDir()
	target := filepath.Join(out, "secret.yaml")
	require.NoError(t, os.WriteFile(target, []byte(specEnvironment), 0o600))
	require.NoError(t, os.Symlink(target, filepath.Join(root, "environments", "staging.yaml")))

	_, err := s.LoadEnvironment("staging")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	require.ErrorIs(t, s.SaveEnvironment(core.Environment{Name: "staging"}), store.ErrInvalidRef)
	require.ErrorIs(t, s.DeleteEnvironment("staging"), store.ErrInvalidRef)

	b, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, specEnvironment, string(b), "the target is untouched")
}

func TestSaveEnvironmentMissingDirectory(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.Remove(filepath.Join(root, "environments")))
	require.Error(t, s.SaveEnvironment(stagingEnv()))
}
