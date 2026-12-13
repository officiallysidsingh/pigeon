package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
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

func TestAuthSourceForwards(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})
	col, err := b.CreateCollection("Orders API")
	require.NoError(t, err)
	dir, err := b.CreateFolder(col, "v1")
	require.NoError(t, err)
	r := core.NewREST("List")
	r.Auth = core.Auth{Type: core.AuthNone}
	ref, err := b.CreateRequest(dir, r)
	require.NoError(t, err)
	require.NoError(t, st.SaveCollection(col, core.Collection{Name: "Orders API", Auth: core.Auth{Type: core.AuthBearer}}))

	// the request's own setting is left out: this is what it would inherit
	src, err := b.AuthSource(ref)
	require.NoError(t, err)
	assert.Equal(t, store.AuthSource{Kind: "collection", Name: "Orders API", Type: core.AuthBearer}, src)

	require.NoError(t, os.WriteFile(filepath.Join(root, "collections", "orders-api", "v1", "folder.yaml"),
		[]byte("- nope\n"), 0o600))
	_, err = b.AuthSource(ref)
	var fe *store.FileError
	require.ErrorAs(t, err, &fe, "a load error is reported")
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

func TestBackendSent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	require.NoError(t, b.SaveCollection(col, core.Collection{Name: "c",
		Variables: []core.Variable{{Name: "host", Value: "s3cr3t.test:8080", Secret: true}}}))
	r := core.NewREST("r")
	r.REST.URL = "{{host}}/orders"
	ref, err := b.CreateRequest(col, r)
	require.NoError(t, err)
	assert.Equal(t, "http://***/orders", b.Sent(ref, "").REST.URL, "resolved, with its secrets replaced")

	// one that cannot be resolved is given as saved, and one that cannot be read is empty
	assert.Equal(t, "{{host}}/orders", b.Sent(ref, "nowhere").REST.URL)
	assert.Equal(t, core.Request{}, b.Sent("c/none", ""))
}

func TestBackendCatalog(t *testing.T) {
	srv, target, dial := rpctest.StartServer(t, rpctest.WithReflection())
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{Dial: dial}})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	g := core.NewGRPC("g")
	g.GRPC.Target = target
	ref, err := b.CreateRequest(col, g)
	require.NoError(t, err)

	cat, err := b.Catalog(context.Background(), ref, "")
	require.NoError(t, err)
	m, err := cat.Method(echoService, "Chat")
	require.NoError(t, err)
	assert.Equal(t, rpc.Bidi, m.Kind)
	calls := srv.ReflectionCalls()
	require.NoError(t, b.ForgetCatalog(ref, ""))
	_, err = b.Catalog(context.Background(), ref, "")
	require.NoError(t, err)
	assert.Greater(t, srv.ReflectionCalls(), calls, "discovered again")

	_, err = b.Catalog(context.Background(), ref, "nowhere")
	require.ErrorContains(t, err, `environment "nowhere" not found`)
	require.ErrorContains(t, b.ForgetCatalog(ref, "nowhere"), `environment "nowhere" not found`)
}

func TestBackendMethodOf(t *testing.T) {
	_, target, dial := rpctest.StartServer(t, rpctest.WithReflection())
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{Dial: dial}})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	g := core.NewGRPC("g")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = target, echoService, "Count"
	ref, err := b.CreateRequest(col, g)
	require.NoError(t, err)

	m, err := b.MethodOf(context.Background(), ref, "")
	require.NoError(t, err)
	assert.Equal(t, rpc.ServerStream, m.Kind)
	assert.Equal(t, "CountRequest", string(m.Input.Name()))

	_, err = b.MethodOf(context.Background(), ref, "nowhere")
	require.ErrorContains(t, err, `environment "nowhere" not found`)
}

// TestBackendWordsAFileThatCannotBeRead: what the interface shows of a file it
// cannot read is what the command line says: the file below the workspace,
// the line and the problem, not the YAML library's text or the full path.
func TestBackendWordsAFileThatCannotBeRead(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	ref, err := b.CreateRequest(col, core.NewREST("broken"))
	require.NoError(t, err)
	bad := "version: 1\nname: broken\nkind: rest\nrest:\n  metod: GET\n"
	want := `collections/c/broken.yaml, line 5: unknown field "metod"`
	files := map[string]string{"collections/c/broken.yaml": bad,
		"collections/c/collection.yaml": "version: 1\nname: c\nmetod: x\n",
		"environments/e.yaml":           "version: 1\nname: e\nmetod: x\n",
		"config.yaml":                   "version: 1\nmetod: x\n"}
	for p, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(root, p), []byte(content), 0o600))
	}
	_, err = b.LoadRequest(ref)
	require.EqualError(t, err, want)
	var file *store.FileError
	assert.ErrorAs(t, err, &file, "the cause is kept")

	_, err = b.LoadCollection(col)
	assert.EqualError(t, err, `collections/c/collection.yaml, line 3: unknown field "metod"`)
	_, err = b.LoadEnvironment("e")
	assert.EqualError(t, err, `environments/e.yaml, line 3: unknown field "metod"`)
	_, err = b.Config()
	assert.EqualError(t, err, `config.yaml, line 2: unknown field "metod"`)

	tree, err := b.Tree()
	require.NoError(t, err)
	require.Len(t, tree, 1)
	assert.EqualError(t, tree[0].Err, `collections/c/collection.yaml, line 3: unknown field "metod"`)
	require.Len(t, tree[0].Children, 1)
	assert.EqualError(t, tree[0].Children[0].Err, want)

	_, err = b.LoadRequest("c/none")
	assert.EqualError(t, err, "collections/c/none.yaml: not found")
	assert.ErrorIs(t, err, store.ErrNotFound)
}

// brokenWorkspace is a workspace with a collection c whose request g is a
// gRPC call and whose request r is a REST one, with an environment e, the
// collection file and the folder file all holding a key no field has.
func brokenWorkspace(t *testing.T) (b Backend, root string, refs map[string]store.Ref) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	b = NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{}, REST: &fakeRest{}})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	dir, err := b.CreateFolder(col, "f")
	require.NoError(t, err)
	g := core.NewGRPC("g")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "127.0.0.1:1", echoService, "Count"
	gref, err := b.CreateRequest(dir, g)
	require.NoError(t, err)
	r := core.NewREST("r")
	r.REST.URL = "http://127.0.0.1:1/"
	rref, err := b.CreateRequest(dir, r)
	require.NoError(t, err)
	require.NoError(t, b.SaveEnvironment("", core.Environment{Name: "e"}))
	return b, root, map[string]store.Ref{"g": gref, "r": rref, "col": col, "dir": dir}
}

func breakFile(t *testing.T, root, rel, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(root, rel), []byte(content), 0o600))
}

// assertPlain checks err is worded as the command line words a file: the
// path below the workspace, and no Go, YAML library or absolute path.
func assertPlain(t *testing.T, err error, want, name string) {
	t.Helper()
	require.Error(t, err, name)
	assert.Equal(t, want, err.Error(), name)
	for _, bad := range []string{"yaml:", "store.", "construct errors", t.TempDir()[:4]} {
		assert.NotContains(t, err.Error(), bad, name)
	}
}

func TestBackendWordsABrokenEnvironmentOrContainerWhenSending(t *testing.T) {
	ctx := context.Background()
	b, root, refs := brokenWorkspace(t)
	bad := "version: 1\nname: e\nmetod: x\n"
	breakFile(t, root, "environments/e.yaml", bad)
	want := `environments/e.yaml, line 3: unknown field "metod"`

	_, err := b.Send(ctx, refs["r"], "e")
	assertPlain(t, err, want, "Send")
	_, err = b.Resolver(refs["r"], "e")
	assertPlain(t, err, want, "Resolver")
	_, err = b.MethodOf(ctx, refs["g"], "e")
	assertPlain(t, err, want, "MethodOf")
	_, err = b.Catalog(ctx, refs["g"], "e")
	assertPlain(t, err, want, "Catalog")
	assertPlain(t, b.ForgetCatalog(refs["g"], "e"), want, "ForgetCatalog")
	_, err = b.OpenStream(ctx, refs["g"], "e")
	assertPlain(t, err, want, "OpenStream")
	assertPlain(t, b.RecordFailure(refs["g"], "e", errors.New("x")), want, "RecordFailure")
	_, err = b.Environments()
	assert.NoError(t, err)

	breakFile(t, root, "collections/c/collection.yaml", "version: 1\nname: c\nmetod: x\n")
	wantCol := `collections/c/collection.yaml, line 3: unknown field "metod"`
	_, err = b.AuthSource(refs["r"])
	assertPlain(t, err, wantCol, "AuthSource")
	_, err = b.Send(ctx, refs["r"], "")
	assertPlain(t, err, wantCol, "Send with a broken collection")
}

// fakeRest answers every request with 200.
type fakeRest struct{}

func (fakeRest) Send(context.Context, core.Request) core.Result {
	return core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200}}
}

func TestBackendRecordFailure(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{}})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	g := core.NewGRPC("g")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "127.0.0.1:1", echoService, "Count"
	ref, err := b.CreateRequest(col, g)
	require.NoError(t, err)

	cause := core.WithReason(core.ReasonRefused, errors.New("connect to 127.0.0.1:1: refused"))
	require.NoError(t, b.RecordFailure(ref, "", cause))
	h, err := st.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1)
	assert.Equal(t, string(ref), h[0].Ref)
	assert.Equal(t, "connect to 127.0.0.1:1: refused", h[0].Result.Err)
	assert.Equal(t, core.ReasonRefused, h[0].Result.Reason)

	require.ErrorContains(t, b.RecordFailure(ref, "nowhere", cause), `environment "nowhere" not found`)
	h, err = st.History(10)
	require.NoError(t, err)
	assert.Len(t, h, 1, "a request that could not be prepared is not recorded")
}

func TestBackendOpenStream(t *testing.T) {
	_, target, dial := rpctest.StartServer(t, rpctest.WithReflection())
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{Dial: dial}, NewID: func() string { return "id" }})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	g := core.NewGRPC("g")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = target, echoService, "Count", `{"n":2}`
	ref, err := b.CreateRequest(col, g)
	require.NoError(t, err)

	s, err := b.OpenStream(context.Background(), ref, "")
	require.NoError(t, err)
	var msgs []core.StreamMessage
	var done *core.Result
	for ev := range s.Events() {
		if ev.Done != nil {
			done = ev.Done
			continue
		}
		msgs = append(msgs, *ev.Message)
	}
	require.NotNil(t, done)
	assert.Equal(t, "OK", done.GRPC.Code)
	require.Len(t, msgs, 3, "the request sent, then two")
	require.NoError(t, s.Record(*done, msgs))
	h, err := st.History(10)
	require.NoError(t, err)
	require.Len(t, h, 1, "the stream is recorded")
	assert.Equal(t, string(ref), h[0].Ref)
	require.Len(t, h[0].Result.GRPC.Messages, 3)

	_, err = b.OpenStream(context.Background(), ref, "nowhere")
	require.ErrorContains(t, err, `environment "nowhere" not found`)
}

// TestBackendOpenStreamFailureIsRecorded: a stream that could not be opened
// is in the history as a call that did not complete, as pigeon run records
// it; one that could not be prepared is not.
func TestBackendOpenStreamFailureIsRecorded(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, RPC: &rpc.Client{}})
	col, err := b.CreateCollection("c")
	require.NoError(t, err)
	g := core.NewGRPC("g")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "127.0.0.1:1", echoService, "Count"
	ref, err := b.CreateRequest(col, g)
	require.NoError(t, err)

	_, err = b.OpenStream(context.Background(), ref, "")
	require.Error(t, err)
	h, err2 := st.History(10)
	require.NoError(t, err2)
	require.Len(t, h, 1)
	assert.Equal(t, string(ref), h[0].Ref)
	assert.Equal(t, err.Error(), h[0].Result.Err)
	assert.Equal(t, incomplete, entryStatus(h[0].Result))

	_, err = b.OpenStream(context.Background(), ref, "nowhere")
	require.ErrorContains(t, err, `environment "nowhere" not found`)
	h, err = st.History(10)
	require.NoError(t, err)
	assert.Len(t, h, 1, "a request that could not be prepared is not recorded")
}

// TestBackendHistoryRemoval: the backend counts and deletes history in the
// store, and words a day that cannot be read as the command line does.
func TestBackendHistoryRemoval(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st})
	day := time.Date(2026, 11, 20, 12, 0, 0, 0, time.Local)
	for i, ref := range []string{"c/a", "c/b", "d/a"} {
		require.NoError(t, st.AppendHistory(core.HistoryEntry{ID: fmt.Sprint(i), At: day, Ref: ref, Sent: core.NewREST("r")}))
	}
	n, err := b.HistoryCount()
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	n, err = b.CollectionHistoryCount("c")
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	require.NoError(t, b.DeleteHistoryEntry("0"))
	h, err := b.History(10)
	require.NoError(t, err)
	assert.Len(t, h, 2)

	if os.Getuid() != 0 {
		p := filepath.Join(root, "history", "2026-11-20.jsonl")
		require.NoError(t, os.Chmod(p, 0))
		const want = "history/2026-11-20.jsonl: "
		_, err = b.History(10)
		assert.ErrorContains(t, err, want)
		assert.NotContains(t, err.Error(), root)
		_, err = b.HistoryCount()
		assert.NotContains(t, err.Error(), root)
		_, err = b.CollectionHistoryCount("c")
		assert.NotContains(t, err.Error(), root)
		err = b.DeleteHistoryEntry("1")
		assert.NotContains(t, err.Error(), root)
		var skipped *store.HistorySkipped
		assert.ErrorAs(t, err, &skipped)
		require.NoError(t, os.Chmod(p, 0o600))
	}
	require.NoError(t, b.ClearHistory())
	n, err = b.HistoryCount()
	require.NoError(t, err)
	assert.Zero(t, n)
}

// TestScreenWordsABrokenEnvironmentWhenSending: what the response pane and
// the request pane's title say of an environment file that cannot be read.
func TestScreenWordsABrokenEnvironmentWhenSending(t *testing.T) {
	b, root, refs := brokenWorkspace(t)
	breakFile(t, root, "environments/e.yaml", "version: 1\nname: e\nmetod: x\n")
	m := plain(t, b)
	m.env = "e"
	m = press(t, selectRef(t, m, refs["r"]), "enter", "ctrl+s")
	screen := strings.Join(lines(m), "\n")
	flat := strings.Join(strings.Fields(screen), " ")
	assert.Contains(t, flat, `environments/e.yaml, line 3: unknown field "metod"`)
	for _, bad := range []string{"yaml:", "store.", "construct errors", root} {
		assert.NotContains(t, flat, bad)
	}
}
