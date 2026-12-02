package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// TestBackendEnvironmentsAndSettings checks that the adapter forwards the
// environments, the variables a request sees, the history and the settings
// of collections and folders to the engine and the store.
func TestBackendEnvironmentsAndSettings(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, Now: func() time.Time { return time.Unix(100, 0) }})

	require.NoError(t, b.SaveEnvironment("", core.Environment{Name: "local", Variables: []core.Variable{{Name: "a", Value: "1"}}}))
	require.ErrorIs(t, b.SaveEnvironment("", core.Environment{Name: "local"}), store.ErrExists)
	require.NoError(t, b.SaveConfig(store.Config{Environment: "local", HistoryDays: 3}))
	require.NoError(t, b.SaveEnvironment("local", core.Environment{Name: "dev", Variables: []core.Variable{{Name: "a", Value: "2"}}}))
	names, err := b.Environments()
	require.NoError(t, err)
	assert.Equal(t, []string{"dev"}, names)
	cfg, err := b.Config()
	require.NoError(t, err)
	assert.Equal(t, "dev", cfg.Environment, "the rename follows the config in the same call")
	env, err := b.LoadEnvironment("dev")
	require.NoError(t, err)
	assert.Equal(t, "2", env.Variables[0].Value)

	col, err := b.CreateCollection("api")
	require.NoError(t, err)
	dir, err := b.CreateFolder(col, "v1")
	require.NoError(t, err)
	c, err := b.LoadCollection(col)
	require.NoError(t, err)
	c.Description = "# API"
	c.Variables = []core.Variable{{Name: "a", Value: "c"}, {Name: "b", Value: "d"}}
	require.NoError(t, b.SaveCollection(col, c))
	f, err := b.LoadFolder(dir)
	require.NoError(t, err)
	f.Auth = core.Auth{Type: core.AuthNone}
	require.NoError(t, b.SaveFolder(dir, f))
	f, err = b.LoadFolder(dir)
	require.NoError(t, err)
	assert.Equal(t, core.AuthNone, f.Auth.Type)
	ref, err := b.CreateRequest(dir, core.NewREST("get"))
	require.NoError(t, err)

	edited := core.NewREST("get")
	edited.REST.URL = "https://{{a}}/{{b}}/{{zz}}"
	res, err := b.Resolver(ref, "dev")
	require.NoError(t, err)
	assert.Equal(t, []string{"zz"}, res.Unresolved(edited))

	require.NoError(t, b.DeleteEnvironment("dev"))
	cfg, err = b.Config()
	require.NoError(t, err)
	assert.Empty(t, cfg.Environment, "deleting the active environment clears the config in the same call")

	require.NoError(t, st.AppendHistory(core.HistoryEntry{ID: "1", At: time.Unix(5, 0), Ref: string(ref), Sent: core.NewREST("r")}))
	h, err := b.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1)
	assert.Equal(t, "1", h[0].ID)
}

// urlSender is a REST sender that answers 200 and keeps the URL it was
// asked for.
type urlSender struct{ url string }

func (s *urlSender) Send(_ context.Context, r core.Request) core.Result {
	s.url = r.REST.URL
	return core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, StatusText: "OK"}}
}

// TestEnvironmentInAFileNamedByAnOlderRule drives the interface over a
// workspace on disk whose active environment, Café, is in caf.yaml, the
// file name the rule that dropped letters outside a-z gave it.
func TestEnvironmentInAFileNamedByAnOlderRule(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	envs := filepath.Join(root, "environments")
	require.NoError(t, os.WriteFile(filepath.Join(envs, "caf.yaml"),
		[]byte("version: 1\nname: Café\nvariables:\n  - {name: a, value: one}\n"), 0o600))
	require.NoError(t, st.SaveConfig(store.Config{Environment: "Café", HistoryDays: 30}))
	_, err = st.CreateCollection("c")
	require.NoError(t, err)
	_, err = st.CreateRequest("c", restReq("Get", "GET", "https://example.test/{{a}}"))
	require.NoError(t, err)
	sender := &urlSender{}
	m := plain(t, NewBackend(&engine.Engine{Store: st, REST: sender}))
	require.Contains(t, header(m), "env: Café")

	// the environment config.yaml names is the one a send uses
	m = press(t, selectRef(t, m, "c/get"), "enter", "ctrl+s")
	assert.Equal(t, "https://example.test/one", sender.url, strings.Join(responsePane(m), "\n"))

	// editing it saves it, in one file
	m = press(t, editEnv(t, m, 1), "down", "right", "enter", "ctrl+u")
	m = press(t, typeText(t, m, "two"), "enter", "ctrl+s")
	require.Nil(t, m.dlg)
	assert.Contains(t, footer(m), "Saved environment \"Café\"")
	entries, err := os.ReadDir(envs)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "café.yaml", entries[0].Name())
	m = press(t, m, "ctrl+s")
	assert.Equal(t, "https://example.test/two", sender.url)

	// and deleting it removes it
	m = press(t, m, "ctrl+e", "ctrl+d", "y")
	assert.Contains(t, footer(m), "Deleted environment \"Café\"")
	assert.Contains(t, header(m), "env: none")
	entries, err = os.ReadDir(envs)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

// TestEnvironmentFileWithoutANameIsSelectedByConfig starts the interface
// on a workspace whose config.yaml names an environment file that has no
// name of its own, by its file name.
func TestEnvironmentFileWithoutANameIsSelectedByConfig(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "environments", "bare.yaml"),
		[]byte("version: 1\nvariables:\n  - {name: a, value: one}\n"), 0o600))
	require.NoError(t, st.SaveConfig(store.Config{Environment: "bare", HistoryDays: 30}))
	_, err = st.CreateCollection("c")
	require.NoError(t, err)
	_, err = st.CreateRequest("c", restReq("Get", "GET", "https://example.test/{{a}}"))
	require.NoError(t, err)
	sender := &urlSender{}
	m := plain(t, NewBackend(&engine.Engine{Store: st, REST: sender}))
	assert.Contains(t, header(m), "env: bare")
	assert.Contains(t, dialogText(press(t, m, "ctrl+e")), " > bare ✓")

	m = press(t, selectRef(t, m, "c/get"), "enter", "ctrl+s")
	assert.Equal(t, "https://example.test/one", sender.url, strings.Join(responsePane(m), "\n"))
}

// TestConfigNamingAnEnvironmentByItsFile starts the interface on a
// workspace whose config.yaml names the environment Production by the
// name of its file, prod.
func TestConfigNamingAnEnvironmentByItsFile(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "environments", "prod.yaml"),
		[]byte("version: 1\nname: Production\nvariables:\n  - {name: a, value: live}\n"), 0o600))
	require.NoError(t, st.SaveEnvironment(core.Environment{Name: "local"}))
	require.NoError(t, st.SaveConfig(store.Config{Environment: "prod", HistoryDays: 30}))
	_, err = st.CreateCollection("c")
	require.NoError(t, err)
	_, err = st.CreateRequest("c", restReq("Get", "GET", "https://example.test/{{a}}"))
	require.NoError(t, err)
	sender := &urlSender{}
	m := plain(t, NewBackend(&engine.Engine{Store: st, REST: sender}))

	assert.Equal(t, "Production", m.env, "the environment's own name")
	assert.Contains(t, header(m), "env: Production")
	assert.Contains(t, dialogText(press(t, m, "ctrl+e")), " > Production ✓")
	m = press(t, selectRef(t, m, "c/get"), "enter", "ctrl+s")
	assert.Equal(t, "https://example.test/live", sender.url, strings.Join(responsePane(m), "\n"))
	cfg, err := st.LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "prod", cfg.Environment, "config.yaml is left as it is")

	// a name in another case is the same name, shown as the environment has it
	require.NoError(t, st.SaveConfig(store.Config{Environment: "LOCAL", HistoryDays: 30}))
	again := plain(t, NewBackend(&engine.Engine{Store: st}))
	assert.Contains(t, header(again), "env: local")

	// one that is not there is none
	require.NoError(t, st.SaveConfig(store.Config{Environment: "Prod", HistoryDays: 30}))
	none := plain(t, NewBackend(&engine.Engine{Store: st}))
	assert.Contains(t, header(none), "env: none")
	assert.False(t, none.failed, footer(none))
}

// TestActiveEnvironmentStaysWhenAnotherOfItsFileNameChanges drives the
// interface over a workspace with the environments "A B", in a-b.yaml,
// and "a-b", the active one: changing the first leaves the second active.
func TestActiveEnvironmentStaysWhenAnotherOfItsFileNameChanges(t *testing.T) {
	for _, change := range []string{"rename", "delete"} {
		root := filepath.Join(t.TempDir(), "ws")
		st, err := store.Open(root)
		require.NoError(t, err)
		require.NoError(t, st.RenameEnvironment("", core.Environment{Name: "A B"}))
		require.NoError(t, st.RenameEnvironment("", core.Environment{Name: "a-b"}))
		require.NoError(t, st.SaveConfig(store.Config{Environment: "a-b", HistoryDays: 30}))
		backend := func() Backend { return NewBackend(&engine.Engine{Store: st}) }
		m := plain(t, backend())
		require.Contains(t, header(m), "env: a-b")
		m = press(t, m, "ctrl+e", "up", "up", "up", "down") // none, A B, a-b
		require.Contains(t, dialogText(m), " > A B")

		if change == "rename" {
			m = press(t, m, "ctrl+t", "enter", "ctrl+u")
			m = press(t, typeText(t, m, "C"), "enter", "ctrl+s")
			require.Contains(t, footer(m), `Saved environment "C"`)
		} else {
			m = press(t, m, "ctrl+d", "y")
			require.Contains(t, footer(m), `Deleted environment "A B"`)
		}
		assert.Contains(t, header(m), "env: a-b", change)
		assert.Contains(t, dialogText(press(t, m, "ctrl+e")), "a-b ✓", change)
		cfg, err := st.LoadConfig()
		require.NoError(t, err)
		assert.Equal(t, "a-b", cfg.Environment, change)

		// and at the next start
		again := plain(t, backend())
		assert.Contains(t, header(again), "env: a-b", change)
		assert.Contains(t, dialogText(press(t, again, "ctrl+e")), "a-b ✓", change)
	}
}
