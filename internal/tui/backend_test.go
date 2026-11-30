package tui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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

func TestAuthSource(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})
	col, err := b.CreateCollection("Orders API")
	require.NoError(t, err)
	dir, err := b.CreateFolder(col, "v1")
	require.NoError(t, err)
	inner, err := b.CreateFolder(dir, "admin")
	require.NoError(t, err)
	ref, err := b.CreateRequest(inner, core.NewREST("List"))
	require.NoError(t, err)

	kind, name, typ, err := b.AuthSource(ref)
	require.NoError(t, err)
	assert.Equal(t, []string{"", ""}, []string{kind, name})
	assert.Equal(t, core.AuthType(""), typ)

	require.NoError(t, st.SaveCollection(col, core.Collection{Name: "Orders API", Auth: core.Auth{Type: core.AuthBearer}}))
	kind, name, typ, err = b.AuthSource(ref)
	require.NoError(t, err)
	assert.Equal(t, []string{"collection", "Orders API"}, []string{kind, name})
	assert.Equal(t, core.AuthBearer, typ)

	require.NoError(t, st.SaveFolder(dir, core.Folder{Name: "v1", Auth: core.Auth{Type: core.AuthBasic}}))
	kind, name, typ, err = b.AuthSource(ref)
	require.NoError(t, err)
	assert.Equal(t, []string{"folder", "v1"}, []string{kind, name})
	assert.Equal(t, core.AuthBasic, typ)

	// the request's own setting does not count
	r, err := b.LoadRequest(ref)
	require.NoError(t, err)
	r.Auth = core.Auth{Type: core.AuthNone}
	require.NoError(t, b.SaveRequest(ref, r))
	kind, _, _, err = b.AuthSource(ref)
	require.NoError(t, err)
	assert.Equal(t, "folder", kind)

	_, _, _, err = b.AuthSource(col + "/missing")
	require.Error(t, err)
}

type fakeSender struct{ res core.Result }

func (f fakeSender) Send(context.Context, core.Request) core.Result { return f.res }

func TestBackendSend(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	want := core.Result{Kind: core.KindREST, Started: time.Unix(1, 0), REST: &core.RESTResult{Status: 201}}
	b := NewBackend(&engine.Engine{Store: st, REST: fakeSender{want}, NewID: func() string { return "id" }})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	r := core.NewREST("r")
	r.REST.URL = "https://example.test"
	ref, err := b.CreateRequest(col, r)
	require.NoError(t, err)

	got, err := b.Send(context.Background(), ref, "")
	require.NoError(t, err)
	assert.Equal(t, want, got)
	h, err := st.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1, "the send is recorded")
	assert.Equal(t, string(ref), h[0].Ref)

	_, err = b.Send(context.Background(), ref, "nowhere")
	require.ErrorContains(t, err, `environment "nowhere" not found`)
}
