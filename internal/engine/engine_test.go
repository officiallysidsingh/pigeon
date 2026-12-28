package engine_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

type fakeSender struct {
	calls int
	got   core.Request
	res   core.Result
}

func (f *fakeSender) Send(_ context.Context, r core.Request) core.Result {
	f.calls++
	f.got = r
	return f.res
}

// root is the workspace directory of the store newStore returned last.
var root string

func newStore(t *testing.T) *store.Store {
	t.Helper()
	root = filepath.Join(t.TempDir(), "ws")
	s, err := store.Open(root)
	require.NoError(t, err)
	return s
}

func restReq(name, url string) core.Request {
	r := core.NewREST(name)
	r.REST.URL = url
	return r
}

// seed makes collection "api" and returns its ref.
func seed(t *testing.T, s *store.Store, c core.Collection) store.Ref {
	t.Helper()
	ref, err := s.CreateCollection("api")
	require.NoError(t, err)
	c.Name = "api"
	if c.Auth.Type == "" {
		c.Auth = core.Auth{Type: core.AuthInherit}
	}
	require.NoError(t, s.SaveCollection(ref, c))
	return ref
}

func create(t *testing.T, s *store.Store, parent store.Ref, r core.Request) store.Ref {
	t.Helper()
	ref, err := s.CreateRequest(parent, r)
	require.NoError(t, err)
	return ref
}

func TestPrepareResolvesVariablesAndAuth(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{
		Variables: []core.Variable{{Name: "host", Value: "col.example"}, {Name: "id", Value: "1"}},
		Auth:      core.Auth{Type: core.AuthBearer, Token: "{{tok}}"},
	})
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{
		{Name: "host", Value: "dev.example"},
		{Name: "tok", Value: "s3cr3t", Secret: true},
	}}))
	ref := create(t, s, col, restReq("get", "https://{{host}}/items/{{id}}"))

	e := &engine.Engine{Store: s}
	p, err := e.Prepare(engine.SendOptions{Ref: ref, Env: "dev", Vars: map[string]string{"id": "42"}})
	require.NoError(t, err)

	require.Equal(t, "dev", p.Env)
	require.Equal(t, "https://{{host}}/items/{{id}}", p.Saved.REST.URL)
	require.Equal(t, "https://dev.example/items/42", p.Resolved.Request.REST.URL)
	require.Contains(t, p.Resolved.Request.REST.Headers,
		core.Pair{Name: "Authorization", Value: "Bearer s3cr3t", Enabled: true})
	require.Contains(t, p.Resolved.Secrets, "s3cr3t")
}

func TestPrepareWithoutEnvironmentUsesCollectionVariables(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "host", Value: "col.example"}}})
	ref := create(t, s, col, restReq("get", "https://{{host}}/"))

	p, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "https://col.example/", p.Resolved.Request.REST.URL)
}

func TestPrepareCollectionWithoutFile(t *testing.T) {
	s := newStore(t)
	// A directory without collection.yaml is still a collection.
	require.NoError(t, os.Mkdir(filepath.Join(root, "collections", "bare"), 0o700))
	require.NoError(t, s.SaveRequest("bare/x", restReq("x", "https://x/")))
	p, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: "bare/x"})
	require.NoError(t, err)
	require.Equal(t, "https://x/", p.Resolved.Request.REST.URL)
}

func TestPrepareLoadErrors(t *testing.T) {
	s := newStore(t)
	seed(t, s, core.Collection{})
	e := &engine.Engine{Store: s}

	_, err := e.Prepare(engine.SendOptions{Ref: "../x"})
	require.ErrorIs(t, err, store.ErrInvalidRef)

	_, err = e.Prepare(engine.SendOptions{Ref: "api/missing"})
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestPrepareBrokenCollection(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://x/"))
	put(t, "collections/api/collection.yaml", "not: [valid")
	_, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref})
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
}

func TestPrepareBrokenFolder(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	folder, err := s.CreateFolder(col, "sub")
	require.NoError(t, err)
	ref := create(t, s, folder, restReq("get", "https://x/"))
	put(t, "collections/api/sub/folder.yaml", "not: [valid")
	_, err = (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref})
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
}

func TestPrepareUnknownEnvironment(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://x/"))

	_, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref, Env: "nope"})
	require.EqualError(t, err, `environment "nope" not found`)
	var unknown *engine.UnknownEnvironmentError
	require.ErrorAs(t, err, &unknown, "a front end can tell it from a request that is not found")
	require.Equal(t, "nope", unknown.Name)
	require.NotErrorIs(t, err, store.ErrNotFound)
}

func TestPrepareBrokenEnvironment(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://x/"))
	put(t, "environments/dev.yaml", "not: [valid")

	_, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref, Env: "dev"})
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
}

func TestPrepareMissingVariables(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://{{host}}/{{id}}"))

	_, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref})
	var me *core.MissingVariablesError
	require.ErrorAs(t, err, &me)
	require.Equal(t, []string{"host", "id"}, me.Names)
}

func TestPrepareInvalidRequest(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	bad := restReq("bad", "")
	ref := create(t, s, col, bad)

	_, err := (&engine.Engine{Store: s}).Prepare(engine.SendOptions{Ref: ref})
	var ve *core.ValidationError
	require.ErrorAs(t, err, &ve)
}

func TestSendWithoutURLIsNotSent(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	draft := create(t, s, col, restReq("draft", ""))
	call := create(t, s, col, core.NewGRPC("call"))
	fake := &fakeSender{}
	rpcs := &fakeCaller{}
	e := &engine.Engine{Store: s, REST: fake, RPC: rpcs}

	for ref, want := range map[store.Ref]string{
		draft: "invalid request: rest: url is required",
		call:  "invalid request: grpc: target is required",
	} {
		_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
		var ve *core.ValidationError
		require.ErrorAs(t, err, &ve, ref)
		require.EqualError(t, err, want)
		require.Equal(t, core.Result{}, res, "nothing came back")
		_, _, err = e.OpenStream(context.Background(), engine.SendOptions{Ref: ref})
		require.EqualError(t, err, want)
	}
	require.Zero(t, fake.calls, "no request left")
	require.Zero(t, rpcs.calls, "no call was made")
	got, err := s.History(0)
	require.NoError(t, err)
	require.Empty(t, got, "what was not sent is not in the history")
}

func TestSendDispatchesREST(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://x/"))
	fake := &fakeSender{res: core.Result{Kind: core.KindREST, Duration: 5 * time.Millisecond,
		REST: &core.RESTResult{Status: 200}}}
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var logs bytes.Buffer
	e := &engine.Engine{Store: s, REST: fake, Now: func() time.Time { return now },
		Log: slog.New(slog.NewTextHandler(&logs, nil))}

	p, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref, Env: ""})
	require.NoError(t, err)
	require.Equal(t, 1, fake.calls)
	require.Equal(t, "https://x/", fake.got.REST.URL)
	require.Equal(t, "get", p.Saved.Name)
	require.Equal(t, 200, res.REST.Status)
	require.Equal(t, now, res.Started)
	require.Contains(t, logs.String(), "ref=api/get")
	require.Contains(t, logs.String(), "outcome=ok")
	require.Contains(t, logs.String(), "duration=5ms")
	require.NotContains(t, logs.String(), "https://x/")
}

func TestSendKeepsStartedFromSender(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://x/"))
	started := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	fake := &fakeSender{res: core.Result{Kind: core.KindREST, Started: started, REST: &core.RESTResult{Status: 500}}}
	e := &engine.Engine{Store: s, REST: fake}

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, started, res.Started)
	require.Equal(t, core.OutcomeErrorStatus, res.Outcome())
}

func TestSendDoesNotSendOnPrepareError(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "https://{{host}}/"))
	fake := &fakeSender{}
	e := &engine.Engine{Store: s, REST: fake}

	_, _, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.Error(t, err)
	require.Zero(t, fake.calls)
}

func TestSendGRPCNotConfigured(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "localhost:1"
	ref := create(t, s, col, g)
	fake := &fakeSender{}

	_, _, err := (&engine.Engine{Store: s, REST: fake}).Send(context.Background(), engine.SendOptions{Ref: ref})
	require.EqualError(t, err, "gRPC is not configured")
	require.Zero(t, fake.calls)
}

type fakeCaller struct {
	calls int
	got   core.GRPCSpec
	res   core.Result
}

// Discover describes the method spec names as a unary method.
func (f *fakeCaller) Discover(_ context.Context, spec core.GRPCSpec) (*rpc.Catalog, error) {
	return &rpc.Catalog{Services: []rpc.Service{{Name: spec.Service, Methods: []rpc.Method{
		{Service: spec.Service, Name: spec.Method, Kind: rpc.Unary},
	}}}}, nil
}

func (f *fakeCaller) Stream(context.Context, core.GRPCSpec) (*rpc.Stream, error) {
	return nil, errors.New("not used")
}

func (f *fakeCaller) Forget(core.GRPCSpec) {}

func (f *fakeCaller) Unary(_ context.Context, spec core.GRPCSpec) core.Result {
	f.calls++
	f.got = spec
	return f.res
}

func TestEngineDispatchesGRPC(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{
		{Name: "host", Value: "api.example:443"},
		{Name: "k", Value: "s3cr3t", Secret: true},
	}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "{{host}}"
	g.GRPC.Service, g.GRPC.Method = "pkg.Svc", "Get"
	g.GRPC.Message = `{"id":"{{k}}"}`
	g.GRPC.Metadata = []core.Pair{{Name: "x-api-key", Value: "{{k}}", Enabled: true}}
	ref := create(t, s, col, g)
	rest := &fakeSender{}
	caller := &fakeCaller{res: core.Result{
		Kind: core.KindGRPC, Duration: 7 * time.Millisecond,
		Err: "connect to api.example:443: key s3cr3t refused",
	}}
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	e := &engine.Engine{Store: s, REST: rest, RPC: caller, Now: func() time.Time { return now }}

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, 1, caller.calls)
	require.Zero(t, rest.calls)
	require.Equal(t, "api.example:443", caller.got.Target)
	require.Equal(t, `{"id":"s3cr3t"}`, caller.got.Message)
	require.Equal(t, "s3cr3t", caller.got.Metadata[0].Value)
	require.Equal(t, now, res.Started, "an unset start time is filled in")
	require.Equal(t, "connect to api.example:443: key *** refused", res.Err)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestEngineDoesNotRedactGRPCResponseData(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: "s3cr3t", Secret: true}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "x:1"
	g.GRPC.Metadata = []core.Pair{{Name: "x-api-key", Value: "{{k}}", Enabled: true}}
	ref := create(t, s, col, g)
	want := &core.GRPCResult{
		Code: "NOT_FOUND", CodeNumber: 5, Message: "no s3cr3t here", Details: []string{`{"k":"s3cr3t"}`},
		Headers:  []core.Pair{{Name: "echo-x-api-key", Value: "s3cr3t", Enabled: true}},
		Trailers: []core.Pair{{Name: "t", Value: "s3cr3t", Enabled: true}},
	}
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	caller := &fakeCaller{res: core.Result{Kind: core.KindGRPC, Started: started, GRPC: want}}

	_, res, err := (&engine.Engine{Store: s, RPC: caller}).Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, want, res.GRPC)
	require.Equal(t, started, res.Started)
	require.Equal(t, core.OutcomeErrorStatus, res.Outcome())
}

func TestTransportErrorTextIsRedacted(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: "s3cr3t", Secret: true}}})
	ref := create(t, s, col, restReq("get", "https://x/?k={{k}}"))
	fake := &fakeSender{res: core.Result{Kind: core.KindREST,
		Err: `Get "https://x/?k=s3cr3t": refused`}}
	var logs bytes.Buffer
	e := &engine.Engine{Store: s, REST: fake, Log: slog.New(slog.NewTextHandler(&logs, nil))}

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, `Get "https://x/?k=***": refused`, res.Err)
	require.NotContains(t, logs.String(), "s3cr3t")
	require.Contains(t, logs.String(), "outcome=transport")
}

func TestResponseIsNotRedacted(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: "s3cr3t", Secret: true}}})
	ref := create(t, s, col, restReq("get", "https://x/?k={{k}}"))
	fake := &fakeSender{res: core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Body: []byte("s3cr3t")}}}

	_, res, err := (&engine.Engine{Store: s, REST: fake}).Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "s3cr3t", string(res.REST.Body))
}

// put writes a file below the workspace root.
func put(t *testing.T, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o700))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
}

// TestURLPasswordIsKeptOutOfHistory: the password of a URL's user
// information is sent as it is, and is *** in the history file, in both
// copies of the request and in the error, raw or percent-encoded.
func TestURLPasswordIsKeptOutOfHistory(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	ref := create(t, s, col, restReq("get", "http://ann:p%40ss@127.0.0.1:1/x"))
	fake := &fakeSender{res: core.Result{Kind: core.KindREST,
		Err: `Get "http://ann:p%40ss@127.0.0.1:1/x": refused p@ss`}}
	var logs bytes.Buffer
	e := &engine.Engine{Store: s, REST: fake, Log: slog.New(slog.NewTextHandler(&logs, nil))}

	p, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "http://ann:p%40ss@127.0.0.1:1/x", fake.got.REST.URL, "what is sent keeps it")
	require.Equal(t, "http://ann:p%40ss@127.0.0.1:1/x", p.Saved.REST.URL)
	require.Equal(t, `Get "http://ann:***@127.0.0.1:1/x": refused ***`, res.Err)
	require.NotContains(t, logs.String(), "p@ss")
	require.NotContains(t, logs.String(), "p%40ss")

	entries, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "http://ann:***@127.0.0.1:1/x", entries[0].Saved.REST.URL)
	require.Equal(t, "http://ann:***@127.0.0.1:1/x", entries[0].Sent.REST.URL)
	require.Equal(t, res.Err, entries[0].Result.Err)
	files, err := filepath.Glob(filepath.Join(root, "history", "*.jsonl"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.NotContains(t, string(raw), "p@ss")
	require.NotContains(t, string(raw), "p%40ss")
	require.Contains(t, string(raw), "ann:***@127.0.0.1")

	// the request's own file is as the user wrote it
	saved, err := s.LoadRequest(ref)
	require.NoError(t, err)
	require.Equal(t, "http://ann:p%40ss@127.0.0.1:1/x", saved.REST.URL)
}

// TestNamedSecretIsMaskedOnlyInHistory: a key typed under a name a secret
// is sent under is sent as it is, comes back to the caller as the server
// answered, stays in the request's own file, and is *** in the history.
func TestNamedSecretIsMaskedOnlyInHistory(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	r := restReq("get", "http://127.0.0.1:1/x?token=q-98765")
	r.REST.Headers = []core.Pair{{Name: "X-API-Key", Value: "k-12345", Enabled: true}}
	ref := create(t, s, col, r)
	fake := &fakeSender{res: core.Result{Kind: core.KindREST,
		REST: &core.RESTResult{Status: 200, Body: []byte(`{"key":"k-12345","token":"q-98765"}`)}}}
	e := &engine.Engine{Store: s, REST: fake}

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "k-12345", fake.got.REST.Headers[0].Value, "what is sent keeps it")
	require.Equal(t, "http://127.0.0.1:1/x?token=q-98765", fake.got.REST.URL)
	require.Equal(t, `{"key":"k-12345","token":"q-98765"}`, string(res.REST.Body), "and so does what the caller gets")

	entries, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	for _, req := range []core.Request{entries[0].Saved, entries[0].Sent} {
		require.Equal(t, "***", req.REST.Headers[0].Value)
		require.Equal(t, "http://127.0.0.1:1/x?token=***", req.REST.URL)
	}
	require.Equal(t, `{"key":"***","token":"***"}`, string(entries[0].Result.REST.Body))
	files, err := filepath.Glob(filepath.Join(root, "history", "*.jsonl"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.NotContains(t, string(raw), "k-12345")
	require.NotContains(t, string(raw), "q-98765")

	saved, err := s.LoadRequest(ref)
	require.NoError(t, err)
	require.Equal(t, "k-12345", saved.REST.Headers[0].Value, "the request's own file is as the user wrote it")
	require.Equal(t, "http://127.0.0.1:1/x?token=q-98765", saved.REST.URL)
}

func (f *fakeCaller) CheckMessages(context.Context, core.GRPCSpec) error {
	return errors.New("not used")
}
