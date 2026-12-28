package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

type fakeSender struct {
	res   core.Result
	got   core.Request
	calls int
}

func (f *fakeSender) Send(_ context.Context, r core.Request) core.Result {
	f.calls++
	f.got = r
	return f.res
}

type harness struct {
	t        *testing.T
	root     string
	st       *store.Store
	sender   *fakeSender
	rpc      *fakeRPC
	out, err bytes.Buffer
	logs     bytes.Buffer // the engine's log
	env      map[string]string
	homeErr  error
	newErr   error
	engines  int
	gotRoot  string
	gotDebug bool
	in       io.Reader         // standard input; nil by default
	tty      func() bool       // whether standard input is a terminal; nil by default
	caller   engine.RPCCaller  // replaces rpc when set
	rest     engine.RESTSender // replaces sender when set
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, sender: &fakeSender{}, rpc: &fakeRPC{}, env: map[string]string{}}
	h.root = filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(h.root)
	require.NoError(t, err)
	h.st = st
	_, err = st.CreateCollection("demo")
	require.NoError(t, err)
	h.addRequest("get", "https://example.test/{{path}}")
	h.sender.res = ok(200, "OK", "hello")
	return h
}

func (h *harness) addRequest(name, url string) {
	h.t.Helper()
	r := core.NewREST(name)
	r.REST.URL = url
	_, err := h.st.CreateRequest("demo", r)
	require.NoError(h.t, err)
}

func (h *harness) deps() cli.Deps {
	var caller engine.RPCCaller = h.rpc
	if h.caller != nil {
		caller = h.caller
	}
	var sender engine.RESTSender = h.sender
	if h.rest != nil {
		sender = h.rest
	}
	return cli.Deps{
		Stdin:           h.in,
		StdinIsTerminal: h.tty,
		Stdout:          &h.out, Stderr: &h.err,
		Getenv:  func(k string) string { return h.env[k] },
		HomeDir: func() (string, error) { return "/nonexistent-home", h.homeErr },
		Build:   buildinfo.Info{Version: "1.2.3", Commit: "abc", Date: "today"},
		NewEngine: func(root string, debug bool) (*engine.Engine, error) {
			h.engines++
			h.gotRoot, h.gotDebug = root, debug
			if h.newErr != nil {
				return nil, h.newErr
			}
			return &engine.Engine{Store: h.st, REST: sender, RPC: caller,
				Log: slog.New(slog.NewTextHandler(&h.logs, nil))}, nil
		},
	}
}

func (h *harness) run(args ...string) int {
	h.t.Helper()
	return cli.Execute(context.Background(), h.deps(), args)
}

func ok(status int, text, body string) core.Result {
	return core.Result{Kind: core.KindREST, Duration: 48 * time.Millisecond, REST: &core.RESTResult{
		Status: status, StatusText: text, Proto: "HTTP/1.1", Body: []byte(body), Size: int64(len(body)),
	}}
}

func TestRunBody(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x"))
	require.Equal(t, "hello", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunFull(t *testing.T) {
	h := newHarness(t)
	h.sender.res = core.Result{Kind: core.KindREST, Duration: 48*time.Millisecond + 400*time.Microsecond,
		REST: &core.RESTResult{
			Status: 201, StatusText: "Created", Proto: "HTTP/1.1", Size: 212,
			Headers: []core.Pair{{Name: "Content-Type", Value: "application/json"}, {Name: "X-A", Value: "1"}},
			Body:    []byte("{\"a\":1}\n"),
		}}
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "--output", "full"))
	require.Equal(t, "HTTP/1.1 201 Created\nContent-Type: application/json\nX-A: 1\n\n{\"a\":1}\n", h.out.String())
	require.Equal(t, "48ms  212 B\n", h.err.String())
}

func TestRunFullSizes(t *testing.T) {
	for size, want := range map[int64]string{
		0: "0 B", 1023: "1023 B", 1024: "1.0 KiB", 1536: "1.5 KiB",
		1<<20 - 1: "1024.0 KiB", 5 << 20: "5.0 MiB",
	} {
		h := newHarness(t)
		h.sender.res.REST.Size = size
		require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "-o", "full"))
		require.Equal(t, "48ms  "+want+"\n", h.err.String())
	}
}

func TestRunJSON(t *testing.T) {
	h := newHarness(t)
	h.sender.res = core.Result{Kind: core.KindREST, Duration: 48 * time.Millisecond, REST: &core.RESTResult{
		Status: 201, StatusText: "Created", Proto: "HTTP/1.1", Size: 212, Truncated: true,
		Headers: []core.Pair{{Name: "Content-Type", Value: "application/json"}},
		Body:    []byte(`{"a":"<&>"}`),
	}}
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "--output", "json"))
	require.Equal(t, `{"kind":"rest","status":201,"status_text":"Created",`+
		`"headers":[{"name":"Content-Type","value":"application/json"}],`+
		`"body":"{\"a\":\"<&>\"}","size":212,"truncated":true,"duration_ms":48,"error":""}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunJSONBinaryBody(t *testing.T) {
	h := newHarness(t)
	h.sender.res.REST.Body = []byte{0xff, 0xfe, 0x00}
	h.sender.res.REST.Size = 3
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "--output", "json"))
	require.Equal(t, `{"kind":"rest","status":200,"status_text":"OK","headers":[],`+
		`"body":"//4A","body_encoding":"base64","size":3,"truncated":false,"duration_ms":48,"error":""}`+"\n",
		h.out.String())
}

func TestRunTransportFailure(t *testing.T) {
	transport := core.Result{Kind: core.KindREST, Duration: 3 * time.Millisecond, Err: "refused"}
	for _, mode := range []string{"body", "full"} {
		h := newHarness(t)
		h.sender.res = transport
		require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x", "-o", mode))
		require.Empty(t, h.out.String())
		require.Equal(t, "pigeon: refused\n", h.err.String())
	}
	h := newHarness(t)
	h.sender.res = transport
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x", "-o", "json"))
	require.Equal(t, `{"kind":"rest","status":0,"status_text":"","headers":[],"body":"",`+
		`"size":0,"truncated":false,"duration_ms":3,"error":"refused"}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunFailureAfterTheResponseBeganPrintsWhatArrived(t *testing.T) {
	partial := core.Result{Kind: core.KindREST, Duration: 2 * time.Second, Err: "timed out after 2s",
		REST: &core.RESTResult{Status: 200, StatusText: "OK", Proto: "HTTP/1.1", Size: 6,
			Headers: []core.Pair{{Name: "X-A", Value: "1"}}, Body: []byte("chunk\n")}}
	h := newHarness(t)
	h.sender.res = partial
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x"))
	require.Equal(t, "chunk\n", h.out.String())
	require.Equal(t, "pigeon: timed out after 2s\n", h.err.String())

	h = newHarness(t)
	h.sender.res = partial
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x", "-o", "full"))
	require.Equal(t, "HTTP/1.1 200 OK\nX-A: 1\n\nchunk\n", h.out.String())
	require.Equal(t, "2.0s  6 B\npigeon: timed out after 2s\n", h.err.String())

	h = newHarness(t)
	h.sender.res = partial
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x", "-o", "json"))
	require.Equal(t, `{"kind":"rest","status":200,"status_text":"OK","headers":[{"name":"X-A","value":"1"}],`+
		`"body":"chunk\n","size":6,"truncated":false,"duration_ms":2000,"error":"timed out after 2s"}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunNoResponseIsTransport(t *testing.T) {
	h := newHarness(t)
	h.sender.res = core.Result{Kind: core.KindREST}
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x"))
	require.Equal(t, "pigeon: no response\n", h.err.String())
}

func TestRunExitCodes(t *testing.T) {
	cases := []struct {
		name string
		res  core.Result
		args []string
		want int
	}{
		{"ok", ok(200, "OK", ""), []string{"run", "demo/get", "--var", "path=x"}, cli.ExitOK},
		{"redirect is ok", ok(302, "Found", ""), []string{"run", "demo/get", "--var", "path=x"}, cli.ExitOK},
		{"error status", ok(404, "Not Found", "no"), []string{"run", "demo/get", "--var", "path=x"}, cli.ExitFailed},
		{"transport", core.Result{Kind: core.KindREST, Err: "refused"}, []string{"run", "demo/get", "--var", "path=x"}, cli.ExitTransport},
		{"not sent", core.Result{Kind: core.KindREST, Err: `unsupported method "GE T"`, Reason: core.ReasonInvalid}, []string{"run", "demo/get", "--var", "path=x"}, cli.ExitUsage},
		{"missing request", ok(200, "OK", ""), []string{"run", "demo/nope"}, cli.ExitUsage},
		{"missing variable", ok(200, "OK", ""), []string{"run", "demo/get"}, cli.ExitUsage},
		{"unknown environment", ok(200, "OK", ""), []string{"run", "demo/get", "--env", "nope", "--var", "path=x"}, cli.ExitUsage},
		{"bad output", ok(200, "OK", ""), []string{"run", "demo/get", "--var", "path=x", "-o", "xml"}, cli.ExitUsage},
		{"unknown flag", ok(200, "OK", ""), []string{"run", "demo/get", "--nope"}, cli.ExitUsage},
		{"no ref", ok(200, "OK", ""), []string{"run"}, cli.ExitUsage},
		{"two refs", ok(200, "OK", ""), []string{"run", "a", "b"}, cli.ExitUsage},
		{"unknown command", ok(200, "OK", ""), []string{"frobnicate"}, cli.ExitUsage},
		{"unknown root flag", ok(200, "OK", ""), []string{"--nope"}, cli.ExitUsage},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			h.sender.res = c.res
			require.Equal(t, c.want, h.run(c.args...))
			if c.want == cli.ExitUsage {
				require.Empty(t, h.out.String())
				require.Regexp(t, `^pigeon: .+\n$`, h.err.String())
			}
		})
	}
}

func TestRunNotSentIsNotRecorded(t *testing.T) {
	h := newHarness(t)
	h.sender.res = core.Result{Kind: core.KindREST, Err: `unsupported method "GE T"`, Reason: core.ReasonInvalid}
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/get", "--var", "path=x", "-o", "json"))
	entries, err := h.st.History(0)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestRunUsageMessages(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitUsage, h.run("frobnicate"))
	require.Contains(t, h.err.String(), `pigeon: unknown command "frobnicate"`)

	h = newHarness(t)
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/get"))
	require.Equal(t, "pigeon: no value for {{path}}; pass --env <name> or --var path=…\n", h.err.String())
	require.Zero(t, h.sender.calls)

	h = newHarness(t)
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/get", "--env", "nope", "--var", "path=x"))
	require.Equal(t, "pigeon: no environment \"nope\"; this workspace has none\n", h.err.String())

	h = newHarness(t)
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/get", "-o", "xml"))
	require.Equal(t, "pigeon: invalid --output \"xml\": use body, full or json\n", h.err.String())
	require.Zero(t, h.engines)
}

func TestRunDraftExitsAsInvalid(t *testing.T) {
	h := newHarness(t)
	h.addRequest("draft", "")
	_, err := h.st.CreateRequest("demo", core.NewGRPC("call"))
	require.NoError(t, err)

	require.Equal(t, cli.ExitUsage, h.run("run", "demo/draft"))
	require.Equal(t, "pigeon: demo/draft has no URL; add one in collections/demo/draft.yaml or in the interface\n", h.err.String())
	require.Empty(t, h.out.String())
	h.err.Reset()
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/call"))
	require.Equal(t, "pigeon: demo/call has no target (host:port); add one in collections/demo/call.yaml or in the interface\n", h.err.String())
	require.Empty(t, h.out.String())

	require.Zero(t, h.sender.calls, "nothing was sent")
	entries, err := h.st.History(0)
	require.NoError(t, err)
	require.Empty(t, entries, "nor recorded")

	// the drafts are listed like any other request
	h.out.Reset()
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, "demo/call\ndemo/draft\ndemo/get\n", h.out.String())
}

func TestRunVarOverride(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=first", "--var", "path=a=b,c"))
	require.Equal(t, "https://example.test/a=b,c", h.sender.got.REST.URL)
}

func TestRunEnvFlag(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, h.st.SaveEnvironment(core.Environment{Name: "dev",
		Variables: []core.Variable{{Name: "path", Value: "from-env"}}}))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", "dev"))
	require.Equal(t, "https://example.test/from-env", h.sender.got.REST.URL)
}

func TestRunAndListNamesInAnyScript(t *testing.T) {
	h := newHarness(t)
	coll, err := h.st.CreateCollection("注文")
	require.NoError(t, err)
	r := core.NewREST("作成")
	r.REST.URL = "https://example.test/{{path}}"
	ref, err := h.st.CreateRequest(coll, r)
	require.NoError(t, err)
	require.Equal(t, store.Ref("注文/作成"), ref)
	require.NoError(t, h.st.SaveEnvironment(core.Environment{Name: "本番",
		Variables: []core.Variable{{Name: "path", Value: "from-env"}}}))

	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, "demo/get\n注文/作成\n", h.out.String())
	h.out.Reset()

	require.Equal(t, cli.ExitOK, h.run("run", "注文/作成", "--env", "本番"), h.err.String())
	require.Equal(t, "hello", h.out.String())
	require.Equal(t, "https://example.test/from-env", h.sender.got.REST.URL)

	// what a reference may not be has not changed
	for _, bad := range []string{"注文/../作成", "../注文/作成", "/注文/作成", `注文\作成`, "注文//作成", "注文/./作成", "注文/collection"} {
		h := newHarness(t)
		require.Equal(t, cli.ExitUsage, h.run("run", bad), bad)
		require.Zero(t, h.sender.calls, bad)
	}
}

func TestRunEnvIsFoundByItsName(t *testing.T) {
	file := "version: 1\nname: %s\nvariables:\n  - {name: path, value: %s}\n"
	for _, tt := range []struct{ rule, file, name, arg string }{
		{"the old rule", "caf.yaml", "Caf\u00e9", "Caf\u00e9"},
		{"the old rule, untitled", "untitled.yaml", "本番", "本番"},
		{"the new rule", "caf\u00e9.yaml", "Caf\u00e9", "Caf\u00e9"},
		{"another spelling", "caf\u00e9.yaml", "Caf\u00e9", "CAFE\u0301"},
		{"named by hand", "prod.yaml", "Production", "Production"},
	} {
		h := newHarness(t)
		path := filepath.Join(h.root, "environments", tt.file)
		require.NoError(t, os.WriteFile(path, fmt.Appendf(nil, file, tt.name, "from-env"), 0o600))
		require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", tt.arg), "%s: %s", tt.rule, h.err.String())
		require.Equal(t, "https://example.test/from-env", h.sender.got.REST.URL, tt.rule)
	}

	// its file name is accepted too, when no environment has that name
	h := newHarness(t)
	envs := filepath.Join(h.root, "environments")
	require.NoError(t, os.WriteFile(filepath.Join(envs, "prod.yaml"), fmt.Appendf(nil, file, "Production", "live"), 0o600))
	for _, arg := range []string{"prod", "Production"} {
		require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", arg), "%s: %s", arg, h.err.String())
		require.Equal(t, "https://example.test/live", h.sender.got.REST.URL, arg)
	}
	// a name wins over a file name
	require.NoError(t, os.WriteFile(filepath.Join(envs, "other.yaml"), fmt.Appendf(nil, file, "prod", "other"), 0o600))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", "prod"), h.err.String())
	require.Equal(t, "https://example.test/other", h.sender.got.REST.URL)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", "Production"), h.err.String())
	require.Equal(t, "https://example.test/live", h.sender.got.REST.URL)

	// a file with no name goes by its file name
	require.NoError(t, os.WriteFile(filepath.Join(envs, "bare.yaml"),
		[]byte("version: 1\nvariables:\n  - {name: path, value: bare}\n"), 0o600))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", "bare"), h.err.String())
	require.Equal(t, "https://example.test/bare", h.sender.got.REST.URL)

	// a file name counts exactly as written, and the slug of a name does not
	require.NoError(t, os.WriteFile(filepath.Join(envs, "untitled.yaml"), fmt.Appendf(nil, file, "🐦", "bird"), 0o600))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", "untitled"), h.err.String())
	require.Equal(t, "https://example.test/bird", h.sender.got.REST.URL)
	require.NoError(t, os.Remove(filepath.Join(envs, "other.yaml")))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--env", "prod"), h.err.String())
	require.Equal(t, "https://example.test/live", h.sender.got.REST.URL)
	for _, arg := range []string{"🚀", "Prod", "nope"} {
		h.err.Reset()
		calls := h.sender.calls
		require.Equal(t, cli.ExitUsage, h.run("run", "demo/get", "--env", arg), arg)
		require.Equal(t, "pigeon: no environment \""+arg+"\" (available: bare, Production, 🐦)\n", h.err.String())
		require.Equal(t, calls, h.sender.calls, "%s: nothing was sent", arg)
	}
}

func TestRunBadVar(t *testing.T) {
	for arg, want := range map[string]string{
		"s3cr3t":    "pigeon: invalid --var: use name=value\n",
		"=s3cr3t":   "pigeon: invalid --var: name is empty\n",
		"=":         "pigeon: invalid --var: name is empty\n",
		"novalue":   "pigeon: invalid --var: use name=value\n",
		"":          "pigeon: invalid --var: use name=value\n",
		"=a=s3cr3t": "pigeon: invalid --var: name is empty\n",
	} {
		h := newHarness(t)
		require.Equal(t, cli.ExitUsage, h.run("run", "demo/get", "--var", arg))
		require.Equal(t, want, h.err.String())
		require.NotContains(t, h.err.String()+h.out.String(), "s3cr3t")
		require.Zero(t, h.sender.calls)
		require.Zero(t, h.engines)
	}
}

func TestRunEscapingRefIsUsageError(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitUsage, h.run("run", "../x"))
	require.Zero(t, h.sender.calls)
	require.Contains(t, h.err.String(), "pigeon: ")
}

func TestList(t *testing.T) {
	h := newHarness(t)
	h.addRequest("alpha", "https://x/")
	_, err := h.st.CreateCollection("other")
	require.NoError(t, err)
	folder, err := h.st.CreateFolder("demo", "admin")
	require.NoError(t, err)
	_, err = h.st.CreateRequest(folder, core.NewREST("cancel"))
	require.NoError(t, err)
	r := core.NewREST("zed")
	r.REST.URL = "https://x/"
	_, err = h.st.CreateRequest("other", r)
	require.NoError(t, err)

	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, "demo/admin/cancel\ndemo/alpha\ndemo/get\nother/zed\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestListFollowsTheOrder(t *testing.T) {
	h := newHarness(t)
	h.addRequest("alpha", "https://x/")
	folder, err := h.st.CreateFolder("demo", "admin")
	require.NoError(t, err)
	_, err = h.st.CreateRequest(folder, core.NewREST("cancel"))
	require.NoError(t, err)
	c, err := h.st.LoadCollection("demo")
	require.NoError(t, err)
	c.Order = []string{"get", "admin", "logn"}
	require.NoError(t, h.st.SaveCollection("demo", c))
	f, err := h.st.LoadFolder(folder)
	require.NoError(t, err)
	f.Order = []string{"x\ty"}
	require.NoError(t, h.st.SaveFolder(folder, f))

	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, "demo/get\ndemo/admin/cancel\ndemo/alpha\n", h.out.String())
	require.Equal(t, `pigeon: collections/demo/collection.yaml: order names "logn", which is not there
pigeon: collections/demo/admin/folder.yaml: order names "x\ty", which is not there
`, h.err.String())
}

func TestListTreeError(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, os.RemoveAll(filepath.Join(h.root, "collections")))
	require.Equal(t, cli.ExitUsage, h.run("list"))
	require.Contains(t, h.err.String(), "pigeon: ")
	require.Empty(t, h.out.String())
}

func TestVersion(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("version"))
	require.Equal(t, "pigeon 1.2.3 (commit abc, built today)\n", h.out.String())
	require.Zero(t, h.engines)
}

func TestHomeFlagBeatsEnv(t *testing.T) {
	h := newHarness(t)
	h.env["PIGEON_HOME"] = "/from/env"
	require.Equal(t, cli.ExitOK, h.run("--home", "/from/flag", "list"))
	require.Equal(t, "/from/flag", h.gotRoot)
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, "/from/env", h.gotRoot)
}

func TestHomeDefault(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, filepath.Join("/nonexistent-home", "pigeon"), h.gotRoot)
}

func TestHomeDirError(t *testing.T) {
	h := newHarness(t)
	h.homeErr = errors.New("no home")
	require.Equal(t, cli.ExitUsage, h.run("list"))
	require.Equal(t, "pigeon: no home\n", h.err.String())
	require.Zero(t, h.engines)
}

func TestNewEngineError(t *testing.T) {
	h := newHarness(t)
	h.newErr = errors.New("cannot open")
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/get"))
	require.Equal(t, "pigeon: cannot open\n", h.err.String())
}

func TestDebugFlagReachesNewEngine(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.False(t, h.gotDebug)
	require.Equal(t, cli.ExitOK, h.run("--debug", "list"))
	require.True(t, h.gotDebug)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "--debug"))
	require.True(t, h.gotDebug)
}

func TestNoArgsWithoutTUIPrintsHelp(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run())
	require.Contains(t, h.out.String(), "Usage:")
	require.Contains(t, h.out.String(), "run")
	require.Contains(t, h.out.String(), "list")
	require.Contains(t, h.out.String(), "version")
	require.Empty(t, h.err.String())
	require.Zero(t, h.engines)
}

func TestHelpFlag(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("run", "--help"))
	require.Contains(t, h.out.String(), "--output")
}

func TestNoArgsRunsTUI(t *testing.T) {
	h := newHarness(t)
	d := h.deps()
	var got *engine.Engine
	d.RunTUI = func(_ context.Context, e *engine.Engine) error { got = e; return nil }
	require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, nil))
	require.NotNil(t, got)
	require.Empty(t, h.out.String())

	d.RunTUI = func(context.Context, *engine.Engine) error { return errors.New("boom") }
	require.Equal(t, cli.ExitFailed, cli.Execute(context.Background(), d, nil))
	require.Equal(t, "pigeon: boom\n", h.err.String())

	h.newErr = errors.New("cannot open")
	require.Equal(t, cli.ExitUsage, cli.Execute(context.Background(), d, nil))
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRunJSONWriteError(t *testing.T) {
	h := newHarness(t)
	d := h.deps()
	d.Stdout = failWriter{}
	code := cli.Execute(context.Background(), d, []string{"run", "demo/get", "--var", "path=x", "-o", "json"})
	require.Equal(t, cli.ExitUsage, code)
	require.Equal(t, "pigeon: disk full\n", h.err.String())
}

func TestExecuteNeverReadsOSArgs(t *testing.T) {
	saved := os.Args
	os.Args = []string{"pigeon", "definitely-not-a-command"}
	t.Cleanup(func() { os.Args = saved })
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), h.deps(), nil))
	require.Contains(t, h.out.String(), "Usage:")
	require.Empty(t, h.err.String())
}

func TestRunRefTypedInAnotherUnicodeForm(t *testing.T) {
	const nfc, nfd = "café", "café"
	body := "version: 1\nname: %s\nkind: rest\nrest:\n  method: GET\n  url: https://example.test/%s\n"

	// a file pigeon made, named in the composed form, and a reference typed
	// in the decomposed one, as a terminal may pass it
	h := newHarness(t)
	h.addRequest("Café", "https://example.test/made")
	require.FileExists(t, filepath.Join(h.root, "collections", "demo", nfc+".yaml"))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/"+nfd), h.err.String())
	require.Equal(t, "https://example.test/made", h.sender.got.REST.URL)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/"+nfc), h.err.String())

	// a file made by hand, named in the decomposed form, is found as typed:
	// the reference is not composed first
	h = newHarness(t)
	require.NoError(t, os.WriteFile(filepath.Join(h.root, "collections", "demo", nfd+".yaml"),
		fmt.Appendf(nil, body, "By hand", "hand"), 0o600))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/"+nfd), h.err.String())
	require.Equal(t, "https://example.test/hand", h.sender.got.REST.URL)

	// in a collection whose name is typed in another form, too
	h = newHarness(t)
	coll, err := h.st.CreateCollection("Café")
	require.NoError(t, err)
	r := core.NewREST("Menü")
	r.REST.URL = "https://example.test/menu"
	_, err = h.st.CreateRequest(coll, r)
	require.NoError(t, err)
	require.Equal(t, cli.ExitOK, h.run("run", nfd+"/menü"), h.err.String())
	require.Equal(t, "https://example.test/menu", h.sender.got.REST.URL)

	// what is in neither form is still not found, and nothing is sent
	h = newHarness(t)
	require.Equal(t, cli.ExitUsage, h.run("run", "demo/"+nfd))
	require.Zero(t, h.sender.calls)
}

// TestPrepareTriesTheComposedFormSecond checks the order of the lookups
// with a store that, like ext4, tells the two forms apart.
func TestPrepareTriesTheComposedFormSecond(t *testing.T) {
	const nfc, nfd = "demo/café", "demo/café"
	lookup := func(have ...store.Ref) (func(store.Ref) (engine.Prepared, error), *[]store.Ref) {
		var asked []store.Ref
		return func(ref store.Ref) (engine.Prepared, error) {
			asked = append(asked, ref)
			if slices.Contains(have, ref) {
				return engine.Prepared{Ref: ref}, nil
			}
			return engine.Prepared{}, &store.FileError{Path: string(ref), Err: store.ErrNotFound}
		}, &asked
	}

	try, asked := lookup(nfc)
	ref, p, err := cli.Prepare(nfd, try)
	require.NoError(t, err)
	require.Equal(t, store.Ref(nfc), ref)
	require.Equal(t, store.Ref(nfc), p.Ref)
	require.Equal(t, []store.Ref{nfd, nfc}, *asked, "as typed first")

	try, asked = lookup(nfd, nfc)
	ref, _, err = cli.Prepare(nfd, try)
	require.NoError(t, err)
	require.Equal(t, store.Ref(nfd), ref, "a file named in the decomposed form is found as typed")
	require.Equal(t, []store.Ref{nfd}, *asked)

	try, asked = lookup()
	_, _, err = cli.Prepare(nfd, try)
	require.ErrorIs(t, err, store.ErrNotFound)
	require.Equal(t, []store.Ref{nfd, nfc}, *asked, "once more, and no more")

	try, asked = lookup()
	_, _, err = cli.Prepare(nfc, try)
	require.ErrorIs(t, err, store.ErrNotFound)
	require.Equal(t, []store.Ref{nfc}, *asked, "already composed: nothing else to try")

	// another failure is not tried again
	calls := 0
	_, _, err = cli.Prepare(nfd, func(store.Ref) (engine.Prepared, error) {
		calls++
		return engine.Prepared{}, errors.New("no value for {{a}}")
	})
	require.EqualError(t, err, "no value for {{a}}")
	require.Equal(t, 1, calls)
}

func TestRunFullEndsTheBodyWithANewline(t *testing.T) {
	head := "HTTP/1.1 200 OK\n\n"
	for body, want := range map[string]string{
		`{"a":1}`:      "{\"a\":1}\n",
		"{\"a\":1}\n":  "{\"a\":1}\n",
		"a\n\n":        "a\n\n",
		"":             "",
		"\x00\x01\xff": "\x00\x01\xff\n",
	} {
		for mode, out := range map[string]string{"full": head + want, "body": body} {
			h := newHarness(t)
			h.sender.res = core.Result{Kind: core.KindREST, Duration: time.Millisecond,
				REST: &core.RESTResult{Status: 200, StatusText: "OK", Proto: "HTTP/1.1", Size: int64(len(body)), Body: []byte(body)}}
			require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "-o", mode))
			require.Equal(t, out, h.out.String(), "%s of %q", mode, body)
		}
	}

	// what arrived before a failure ends with one too
	h := newHarness(t)
	h.sender.res = core.Result{Kind: core.KindREST, Err: "timed out after 2s", Reason: core.ReasonTimeout,
		REST: &core.RESTResult{Status: 200, StatusText: "OK", Proto: "HTTP/1.1", Body: []byte("half")}}
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=x", "-o", "full"))
	require.Equal(t, head+"half\n", h.out.String())
}
