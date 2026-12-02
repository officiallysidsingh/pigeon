package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/text/unicode/norm"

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

func TestRenameEnvironmentCreates(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.RenameEnvironment("", stagingEnv()))
	got, err := s.LoadEnvironment("staging")
	require.NoError(t, err)
	require.Equal(t, stagingEnv(), got)

	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "Staging"}), store.ErrExists,
		"creating never replaces an environment")
	got, err = s.LoadEnvironment("staging")
	require.NoError(t, err)
	require.Equal(t, stagingEnv(), got)
	require.NoFileExists(t, filepath.Join(root, "config.yaml"), "creating leaves the config alone")
}

func TestRenameEnvironmentMovesTheFile(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	renamed := stagingEnv()
	renamed.Name = "Pre prod"
	require.NoError(t, s.RenameEnvironment("staging", renamed))
	require.NoFileExists(t, filepath.Join(root, "environments", "staging.yaml"))
	got, err := s.LoadEnvironment("pre prod")
	require.NoError(t, err)
	require.Equal(t, renamed, got)
	names, err := s.Environments()
	require.NoError(t, err)
	require.Equal(t, []string{"Pre prod"}, names)
}

func TestRenameEnvironmentSameFile(t *testing.T) {
	s, _ := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	changed := stagingEnv()
	changed.Name = "Staging"
	changed.Variables = changed.Variables[:1]
	require.NoError(t, s.RenameEnvironment("staging", changed), "a new spelling of the same file")
	got, err := s.LoadEnvironment("staging")
	require.NoError(t, err)
	require.Equal(t, changed, got)
}

func TestRenameEnvironmentRefusesToReplaceAnother(t *testing.T) {
	s, _ := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "local"}))
	renamed := stagingEnv()
	renamed.Name = "Local"
	require.ErrorIs(t, s.RenameEnvironment("staging", renamed), store.ErrExists)
	got, err := s.LoadEnvironment("local")
	require.NoError(t, err)
	require.Equal(t, core.Environment{Name: "local"}, got, "the other is untouched")
	got, err = s.LoadEnvironment("staging")
	require.NoError(t, err)
	require.Equal(t, stagingEnv(), got, "nothing moved")
}

func TestRenameEnvironmentWhoseFileHasGone(t *testing.T) {
	s, _ := openAt(t)
	require.NoError(t, s.RenameEnvironment("ghost", core.Environment{Name: "real"}))
	_, err := s.LoadEnvironment("real")
	require.NoError(t, err)
}

func TestRenameEnvironmentFollowsTheConfig(t *testing.T) {
	s, _ := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "local"}))
	require.NoError(t, s.SaveConfig(store.Config{Environment: "staging", HistoryDays: 7}))

	require.NoError(t, s.RenameEnvironment("local", core.Environment{Name: "dev"}))
	cfg, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, store.Config{Environment: "staging", HistoryDays: 7}, cfg, "another environment: unchanged")

	renamed := stagingEnv()
	renamed.Name = "prod"
	require.NoError(t, s.RenameEnvironment("Staging", renamed))
	cfg, err = s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, store.Config{Environment: "prod", HistoryDays: 7}, cfg, "the active one follows its new name")
}

func TestRenameEnvironmentErrors(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	out := t.TempDir()
	require.NoError(t, os.Symlink(filepath.Join(out, "x.yaml"), filepath.Join(root, "environments", "linked.yaml")))
	require.ErrorIs(t, s.RenameEnvironment("staging", core.Environment{Name: "linked"}), store.ErrInvalidRef)
	require.ErrorIs(t, s.RenameEnvironment("linked", core.Environment{Name: "fresh"}), store.ErrInvalidRef)
	_, err := s.LoadEnvironment("fresh")
	require.ErrorIs(t, err, store.ErrNotFound, "nothing is written when the old file cannot be removed")

	put(t, root, "config.yaml", "- broken\n")
	require.Error(t, s.RenameEnvironment("staging", core.Environment{Name: "other"}))

	require.NoError(t, os.Remove(filepath.Join(root, "config.yaml")))
	readOnly(t, filepath.Join(root, "environments"), 0o500)
	require.Error(t, s.RenameEnvironment("staging", core.Environment{Name: "again"}))
}

func TestDeleteEnvironmentClearsTheConfig(t *testing.T) {
	s, _ := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "local"}))
	require.NoError(t, s.SaveConfig(store.Config{Environment: "Staging", HistoryDays: 9}))

	require.NoError(t, s.DeleteEnvironment("local"))
	cfg, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, store.Config{Environment: "Staging", HistoryDays: 9}, cfg)

	require.NoError(t, s.DeleteEnvironment("staging"))
	cfg, err = s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, store.Config{HistoryDays: 9}, cfg)
}

func TestDeleteEnvironmentBrokenConfig(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(stagingEnv()))
	put(t, root, "config.yaml", "- broken\n")
	require.Error(t, s.DeleteEnvironment("staging"))
	require.NoFileExists(t, filepath.Join(root, "environments", "staging.yaml"), "the environment is gone all the same")
}

func TestEnvironmentNamedInAnotherScript(t *testing.T) {
	s, root := openAt(t)
	env := core.Environment{Name: "本番", Variables: []core.Variable{{Name: "base_url", Value: "https://x"}}}
	require.NoError(t, s.RenameEnvironment("", env))
	require.FileExists(t, filepath.Join(root, "environments", "本番.yaml"))
	got, err := s.LoadEnvironment("本番")
	require.NoError(t, err)
	require.Equal(t, env, got)

	// another name in the same script is another environment
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "開発"}))
	names, err := s.Environments()
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"本番", "開発"}, names)

	// the same name, however it is spelled, is refused and named
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "Café"}))
	err = s.RenameEnvironment("", core.Environment{Name: "CAFÉ"})
	require.ErrorIs(t, err, store.ErrExists)
	var taken *store.TakenError
	require.ErrorAs(t, err, &taken)
	require.Equal(t, "CAFÉ", taken.Name)
	got, err = s.LoadEnvironment("café")
	require.NoError(t, err)
	require.Equal(t, "Café", got.Name)

	// config.yaml follows a rename and a delete
	require.NoError(t, s.SaveConfig(store.Config{Environment: "本番", HistoryDays: 30}))
	env.Name = "本番 2"
	require.NoError(t, s.RenameEnvironment("本番", env))
	require.FileExists(t, filepath.Join(root, "environments", "本番-2.yaml"))
	require.NoFileExists(t, filepath.Join(root, "environments", "本番.yaml"))
	c, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, "本番 2", c.Environment)
	require.NoError(t, s.DeleteEnvironment("本番 2"))
	c, err = s.LoadConfig()
	require.NoError(t, err)
	require.Empty(t, c.Environment)
}

// envFiles lists the files in environments/.
func envFiles(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "environments"))
	require.NoError(t, err)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// oddlyNamed is a workspace whose environments are in files their names
// do not give: one named by the rule that dropped letters outside a-z,
// one that rule called untitled, and one named by hand.
func oddlyNamed(t *testing.T) (*store.Store, string) {
	t.Helper()
	s, root := openAt(t)
	put(t, root, "environments/caf.yaml", "version: 1\nname: Café\nvariables:\n  - {name: a, value: '1'}\n")
	put(t, root, "environments/untitled.yaml", "version: 1\nname: 本番\n")
	put(t, root, "environments/prod.yaml", "version: 1\nname: Production\n")
	return s, root
}

func TestEnvironmentIsFoundByItsName(t *testing.T) {
	s, root := oddlyNamed(t)
	names, err := s.Environments()
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"Café", "本番", "Production"}, names)
	for _, name := range []string{"Café", "CAFÉ", "本番", "Production", "production"} {
		got, err := s.LoadEnvironment(name)
		require.NoError(t, err, name)
		require.Equal(t, fold(name), fold(got.Name))
	}
	for _, name := range []string{"caf", "untitled", "prod", "nope"} {
		_, err := s.LoadEnvironment(name)
		require.ErrorIs(t, err, store.ErrNotFound, "%q is a file name, not a name", name)
	}

	// saving it writes the file it is in
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "Production", Variables: []core.Variable{{Name: "x"}}}))
	require.ElementsMatch(t, []string{"caf.yaml", "untitled.yaml", "prod.yaml"}, envFiles(t, root))
	got, err := s.LoadEnvironment("Production")
	require.NoError(t, err)
	require.Len(t, got.Variables, 1)

	// creating one of the same name is refused
	err = s.RenameEnvironment("", core.Environment{Name: "PRODUCTION"})
	require.ErrorIs(t, err, store.ErrExists)
	require.ErrorIs(t, s.RenameEnvironment("本番", core.Environment{Name: "café"}), store.ErrExists)

	// deleting it removes that file, and config.yaml follows
	require.NoError(t, s.SaveConfig(store.Config{Environment: "本番", HistoryDays: 30}))
	require.NoError(t, s.DeleteEnvironment("本番"))
	require.ElementsMatch(t, []string{"caf.yaml", "prod.yaml"}, envFiles(t, root))
	c, err := s.LoadConfig()
	require.NoError(t, err)
	require.Empty(t, c.Environment)
	require.ErrorIs(t, s.DeleteEnvironment("本番"), store.ErrNotFound)
}

// fold spells a name as the store compares names, for the names used here.
func fold(name string) string { return strings.ToLower(norm.NFC.String(name)) }

func TestRenameEnvironmentInAFileItsNameDoesNotGive(t *testing.T) {
	s, root := oddlyNamed(t)
	require.NoError(t, s.SaveConfig(store.Config{Environment: "Café", HistoryDays: 30}))

	// saved under the same name: the file moves to the one the name gives
	env, err := s.LoadEnvironment("Café")
	require.NoError(t, err)
	env.Variables = append(env.Variables, core.Variable{Name: "b", Value: "2"})
	require.NoError(t, s.RenameEnvironment("Café", env))
	require.ElementsMatch(t, []string{"café.yaml", "untitled.yaml", "prod.yaml"}, envFiles(t, root))
	got, err := s.LoadEnvironment("Café")
	require.NoError(t, err)
	require.Equal(t, env, got)

	// renamed: the old file goes, and exactly one file holds it
	env.Name = "Bistro"
	require.NoError(t, s.RenameEnvironment("Café", env))
	require.ElementsMatch(t, []string{"bistro.yaml", "untitled.yaml", "prod.yaml"}, envFiles(t, root))
	c, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, "Bistro", c.Environment)

	require.NoError(t, s.RenameEnvironment("Production", core.Environment{Name: "Live"}))
	require.ElementsMatch(t, []string{"bistro.yaml", "untitled.yaml", "live.yaml"}, envFiles(t, root))
	require.NoError(t, s.RenameEnvironment("本番", core.Environment{Name: "本番 2"}))
	require.ElementsMatch(t, []string{"bistro.yaml", "本番-2.yaml", "live.yaml"}, envFiles(t, root))
}

func TestEnvironmentsWhoseNamesHaveTheSameSlug(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "🐦"}))
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "🚀", Variables: []core.Variable{{Name: "a"}}}))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "✨"}))
	require.Equal(t, []string{"untitled-2.yaml", "untitled-3.yaml", "untitled.yaml"}, envFiles(t, root))
	for name, vars := range map[string]int{"🐦": 0, "🚀": 1, "✨": 0} {
		got, err := s.LoadEnvironment(name)
		require.NoError(t, err, name)
		require.Equal(t, name, got.Name)
		require.Len(t, got.Variables, vars)
	}
	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "🚀"}), store.ErrExists, "the same name")

	// edited, it stays in its file; renamed to a name of the same slug too
	require.NoError(t, s.RenameEnvironment("🚀", core.Environment{Name: "🚀"}))
	require.NoError(t, s.RenameEnvironment("🚀", core.Environment{Name: "🛰"}))
	require.Equal(t, []string{"untitled-2.yaml", "untitled-3.yaml", "untitled.yaml"}, envFiles(t, root))
	got, err := s.LoadEnvironment("🛰")
	require.NoError(t, err)
	require.Equal(t, "🛰", got.Name)
	require.ErrorIs(t, s.RenameEnvironment("🛰", core.Environment{Name: "🐦"}), store.ErrExists)

	// deleting the first leaves the others where they are
	require.NoError(t, s.DeleteEnvironment("🐦"))
	require.Equal(t, []string{"untitled-2.yaml", "untitled-3.yaml"}, envFiles(t, root))
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "🌙"}))
	require.Equal(t, []string{"untitled-2.yaml", "untitled-3.yaml", "untitled.yaml"}, envFiles(t, root))
}

func TestEnvironmentLookupFailures(t *testing.T) {
	s, root := openAt(t)
	// a file that cannot be loaded is reported when asked for by its file name
	put(t, root, "environments/dev.yaml", "not: [valid")
	_, err := s.LoadEnvironment("dev")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "Dev"}), store.ErrExists, "its file is taken")
	require.NoError(t, s.DeleteEnvironment("dev"))

	readOnly(t, filepath.Join(root, "environments"), 0o000)
	_, err = s.LoadEnvironment("x")
	require.ErrorIs(t, err, os.ErrPermission)
	require.ErrorIs(t, s.SaveEnvironment(core.Environment{Name: "x"}), os.ErrPermission)
	require.ErrorIs(t, s.DeleteEnvironment("x"), os.ErrPermission)
	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "x"}), os.ErrPermission)
	require.ErrorIs(t, s.RenameEnvironment("x", core.Environment{Name: "y"}), os.ErrPermission)
}
