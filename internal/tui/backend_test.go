package tui

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestNewBackend(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})

	col, err := b.CreateCollection("Orders API")
	require.NoError(t, err)
	other, err := b.CreateCollection("Other")
	require.NoError(t, err)
	dir, err := b.CreateFolder(col, "v1")
	require.NoError(t, err)
	ref, err := b.CreateRequest(dir, core.NewREST("List orders"))
	require.NoError(t, err)

	r, err := b.LoadRequest(ref)
	require.NoError(t, err)
	r.REST.URL = "https://example.test"
	require.NoError(t, b.SaveRequest(ref, r))

	ref, err = b.Rename(ref, "All orders")
	require.NoError(t, err)
	dup, err := b.Duplicate(ref)
	require.NoError(t, err)
	moved, err := b.Move(dup, other)
	require.NoError(t, err)
	require.NoError(t, b.Delete(dir))

	tree, err := b.Tree()
	require.NoError(t, err)
	require.Len(t, tree, 2)
	assert.Empty(t, tree[0].Children)
	require.Len(t, tree[1].Children, 1)
	assert.Equal(t, moved, tree[1].Children[0].Ref)
	assert.Equal(t, "All orders copy", tree[1].Children[0].Name)

	require.NoError(t, b.SaveConfig(store.Config{Environment: "local", HistoryDays: 7}))
	cfg, err := b.Config()
	require.NoError(t, err)
	assert.Equal(t, store.Config{Environment: "local", HistoryDays: 7}, cfg)
}
