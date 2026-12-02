package tui

import (
	"path/filepath"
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
