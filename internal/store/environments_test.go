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
	_, err = s.LoadEnvironment("nope")
	require.ErrorIs(t, err, store.ErrNotFound)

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
	// only a name stands in the way of a new environment: it gets another file
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "Dev"}))
	require.Equal(t, []string{"dev-2.yaml", "dev.yaml"}, envFiles(t, root))
	// the name wins over the file name; then the file name is all there is
	require.NoError(t, s.DeleteEnvironment("dev"))
	require.Equal(t, []string{"dev.yaml"}, envFiles(t, root))
	require.NoError(t, s.DeleteEnvironment("dev"))
	require.Empty(t, envFiles(t, root))
	require.NoError(t, os.Remove(filepath.Join(root, "environments")))
	_, err = s.LoadEnvironment("x")
	require.ErrorIs(t, err, store.ErrNotFound, "no directory, so no environment")
	require.NoError(t, os.Mkdir(filepath.Join(root, "environments"), 0o700))

	readOnly(t, filepath.Join(root, "environments"), 0o000)
	_, err = s.LoadEnvironment("x")
	require.ErrorIs(t, err, os.ErrPermission)
	require.ErrorIs(t, s.SaveEnvironment(core.Environment{Name: "x"}), os.ErrPermission)
	require.ErrorIs(t, s.DeleteEnvironment("x"), os.ErrPermission)
	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "x"}), os.ErrPermission)
	require.ErrorIs(t, s.RenameEnvironment("x", core.Environment{Name: "y"}), os.ErrPermission)
}

func TestEnvironmentFileNameIsAcceptedWhenNoNameMatches(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "environments/prod.yaml", "version: 1\nname: Production\nvariables:\n  - {name: a, value: live}\n")
	for _, name := range []string{"Production", "production", "prod"} {
		got, err := s.LoadEnvironment(name)
		require.NoError(t, err, name)
		require.Equal(t, "Production", got.Name, name)
	}
	// a file name counts exactly as written: no other case, and no slug of it
	for _, name := range []string{"Prod", "PROD", "prod!", "pro"} {
		_, err := s.LoadEnvironment(name)
		require.ErrorIs(t, err, store.ErrNotFound, name)
	}
	put(t, root, "environments/untitled.yaml", "version: 1\nname: 🐦\n")
	_, err := s.LoadEnvironment("🚀")
	require.ErrorIs(t, err, store.ErrNotFound, "another name of the same slug is another environment")
	bird, err := s.LoadEnvironment("untitled")
	require.NoError(t, err)
	require.Equal(t, "🐦", bird.Name)
	require.NoError(t, s.DeleteEnvironment("untitled"))

	// a file name as typed, where the slug would be another
	put(t, root, "environments/My Env.yaml", "version: 1\nname: Mine\n")
	got, err := s.LoadEnvironment("My Env")
	require.NoError(t, err)
	require.Equal(t, "Mine", got.Name)
	for _, bad := range []string{"../config", "../environments/prod", "prod.yaml", "/etc/passwd", "."} {
		_, err := s.LoadEnvironment(bad)
		require.ErrorIs(t, err, store.ErrNotFound, bad)
	}
	require.NoError(t, s.DeleteEnvironment("My Env"))

	// a name always wins over a file name
	put(t, root, "environments/other.yaml", "version: 1\nname: prod\nvariables:\n  - {name: a, value: other}\n")
	got, err = s.LoadEnvironment("prod")
	require.NoError(t, err)
	require.Equal(t, "other", got.Variables[0].Value)
	got, err = s.LoadEnvironment("Production")
	require.NoError(t, err)
	require.Equal(t, "live", got.Variables[0].Value)

	// a file name does not stand in the way of a new environment, nor is it written over
	require.NoError(t, s.DeleteEnvironment("prod"))
	require.Equal(t, []string{"prod.yaml"}, envFiles(t, root), "the one called prod went, not the file prod.yaml")
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "prod"}))
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "PROD"}))
	require.Equal(t, []string{"prod-2.yaml", "prod.yaml"}, envFiles(t, root))
	got, err = s.LoadEnvironment("Production")
	require.NoError(t, err)
	require.Equal(t, "live", got.Variables[0].Value)
	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "production"}), store.ErrExists)
}

func TestDeleteAndRenameThroughTheFileName(t *testing.T) {
	s, root := openAt(t)
	file := "version: 1\nname: Production\nvariables:\n  - {name: a, value: live}\n"
	put(t, root, "environments/prod.yaml", file)
	put(t, root, "environments/keep.yaml", "version: 1\nname: Keep\n")
	require.NoError(t, s.SaveConfig(store.Config{Environment: "Production", HistoryDays: 30}))

	// renamed by its file name: that file goes, and config.yaml follows
	require.NoError(t, s.RenameEnvironment("prod", core.Environment{Name: "Live"}))
	require.Equal(t, []string{"keep.yaml", "live.yaml"}, envFiles(t, root))
	c, err := s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, "Live", c.Environment)

	// config.yaml may name it by its file name too
	put(t, root, "environments/prod.yaml", file)
	require.NoError(t, s.SaveConfig(store.Config{Environment: "prod", HistoryDays: 30}))
	require.NoError(t, s.RenameEnvironment("Production", core.Environment{Name: "Stage"}))
	c, err = s.LoadConfig()
	require.NoError(t, err)
	require.Equal(t, "Stage", c.Environment)
	require.Equal(t, []string{"keep.yaml", "live.yaml", "stage.yaml"}, envFiles(t, root))

	// saved under its own name, it moves to the file that name gives
	put(t, root, "environments/prod.yaml", file)
	require.NoError(t, s.RenameEnvironment("prod", core.Environment{Name: "Production"}))
	require.Equal(t, []string{"keep.yaml", "live.yaml", "production.yaml", "stage.yaml"}, envFiles(t, root))
	require.NoError(t, s.DeleteEnvironment("Production"))

	// deleted by its file name: that file goes, and config.yaml names none
	put(t, root, "environments/prod.yaml", file)
	require.NoError(t, s.SaveConfig(store.Config{Environment: "Production", HistoryDays: 30}))
	require.NoError(t, s.DeleteEnvironment("prod"))
	require.Equal(t, []string{"keep.yaml", "live.yaml", "stage.yaml"}, envFiles(t, root))
	c, err = s.LoadConfig()
	require.NoError(t, err)
	require.Empty(t, c.Environment)
}

func TestEnvironmentFileWithoutAName(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "environments/Scratch.yaml", "version: 1\nvariables:\n  - {name: a, value: one}\n")
	names, err := s.Environments()
	require.NoError(t, err)
	require.Equal(t, []string{"Scratch"}, names, "listed under its file name")
	for _, name := range []string{"Scratch", "scratch"} {
		got, err := s.LoadEnvironment(name)
		require.NoError(t, err, name)
		require.Equal(t, "Scratch", got.Name)
		require.Equal(t, "one", got.Variables[0].Value)
	}
	require.ErrorIs(t, s.RenameEnvironment("", core.Environment{Name: "scratch"}), store.ErrExists, "it has that name")

	// saved, its name is written, in a file of the usual name
	got, err := s.LoadEnvironment("Scratch")
	require.NoError(t, err)
	require.NoError(t, s.RenameEnvironment("Scratch", got))
	require.Equal(t, []string{"scratch.yaml"}, envFiles(t, root))
	b, err := os.ReadFile(filepath.Join(root, "environments", "scratch.yaml"))
	require.NoError(t, err)
	require.Contains(t, string(b), "name: Scratch\n")
	require.NoError(t, s.DeleteEnvironment("Scratch"))
	require.Empty(t, envFiles(t, root))
}

// twoWithOneSlug is a workspace with the environments "A B", in a-b.yaml,
// and "a-b", in a-b-2.yaml, the second named by config.yaml.
func twoWithOneSlug(t *testing.T) (*store.Store, string) {
	t.Helper()
	s, root := openAt(t)
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "A B"}))
	require.NoError(t, s.RenameEnvironment("", core.Environment{Name: "a-b"}))
	require.Equal(t, []string{"a-b-2.yaml", "a-b.yaml"}, envFiles(t, root))
	require.NoError(t, s.SaveConfig(store.Config{Environment: "a-b", HistoryDays: 30}))
	return s, root
}

// active is the environment config.yaml names, as a send would find it.
func active(t *testing.T, s *store.Store) (configured, name string) {
	t.Helper()
	c, err := s.LoadConfig()
	require.NoError(t, err)
	e, err := s.LoadEnvironment(c.Environment)
	require.NoError(t, err)
	return c.Environment, e.Name
}

func TestConfigIsLeftAloneWhenItNamesAnotherEnvironment(t *testing.T) {
	// the file of "A B" is called a-b, which is the other's name
	s, _ := twoWithOneSlug(t)
	require.NoError(t, s.RenameEnvironment("A B", core.Environment{Name: "C"}))
	configured, name := active(t, s)
	require.Equal(t, []string{"a-b", "a-b"}, []string{configured, name}, "after renaming the other")

	s, _ = twoWithOneSlug(t)
	require.NoError(t, s.RenameEnvironment("A B", core.Environment{Name: "A B", Variables: []core.Variable{{Name: "x"}}}))
	configured, name = active(t, s)
	require.Equal(t, []string{"a-b", "a-b"}, []string{configured, name}, "after saving the other")

	s, _ = twoWithOneSlug(t)
	require.NoError(t, s.DeleteEnvironment("A B"))
	configured, name = active(t, s)
	require.Equal(t, []string{"a-b", "a-b"}, []string{configured, name}, "after deleting the other")
}

func TestConfigFollowsTheEnvironmentItNames(t *testing.T) {
	for _, tt := range []struct{ why, configured string }{
		{"by its name", "Production"},
		{"by its name in another case", "PRODUCTION"},
		{"by its file name", "prod"},
	} {
		s, root := openAt(t)
		put(t, root, "environments/prod.yaml", "version: 1\nname: Production\n")
		require.NoError(t, s.SaveEnvironment(core.Environment{Name: "local"}))
		cfg := store.Config{Environment: tt.configured, HistoryDays: 30}

		require.NoError(t, s.SaveConfig(cfg))
		require.NoError(t, s.RenameEnvironment("Production", core.Environment{Name: "Live"}))
		c, err := s.LoadConfig()
		require.NoError(t, err)
		require.Equal(t, "Live", c.Environment, "renamed, named %s", tt.why)

		put(t, root, "environments/prod.yaml", "version: 1\nname: Production\n")
		require.NoError(t, s.SaveConfig(cfg))
		require.NoError(t, s.DeleteEnvironment("production"))
		c, err = s.LoadConfig()
		require.NoError(t, err)
		require.Empty(t, c.Environment, "deleted, named %s", tt.why)

		// changing another leaves it
		put(t, root, "environments/prod.yaml", "version: 1\nname: Production\n")
		require.NoError(t, s.SaveConfig(cfg))
		require.NoError(t, s.RenameEnvironment("local", core.Environment{Name: "dev"}))
		require.NoError(t, s.DeleteEnvironment("dev"))
		c, err = s.LoadConfig()
		require.NoError(t, err)
		require.Equal(t, tt.configured, c.Environment, "another changed, named %s", tt.why)
	}

	// saved under the name config.yaml has for it, nothing is written
	s, root := openAt(t)
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "local"}))
	require.NoError(t, s.SaveConfig(store.Config{Environment: "local", HistoryDays: 30}))
	before, err := os.Stat(filepath.Join(root, "config.yaml"))
	require.NoError(t, err)
	require.NoError(t, s.RenameEnvironment("local", core.Environment{Name: "local", Variables: []core.Variable{{Name: "x"}}}))
	after, err := os.Stat(filepath.Join(root, "config.yaml"))
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after), "config.yaml was not rewritten")
}
