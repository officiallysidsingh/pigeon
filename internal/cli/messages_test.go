package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// fails runs args and requires the exit code, nothing on standard output,
// and exactly one line on standard error: "pigeon: " and line.
func (h *harness) fails(code int, line string, args ...string) {
	h.t.Helper()
	h.out.Reset()
	h.err.Reset()
	require.Equal(h.t, code, h.run(args...), h.err.String())
	require.Equal(h.t, "pigeon: "+line+"\n", h.err.String())
	require.Empty(h.t, h.out.String())
}

// addEnvironments saves an empty environment under each name.
func (h *harness) addEnvironments(names ...string) {
	h.t.Helper()
	for _, n := range names {
		require.NoError(h.t, h.st.SaveEnvironment(core.Environment{Name: n}))
	}
}

// putFile writes a file below the workspace.
func (h *harness) putFile(rel, content string) {
	h.t.Helper()
	require.NoError(h.t, os.WriteFile(filepath.Join(h.root, filepath.FromSlash(rel)), []byte(content), 0o600))
}

func TestRunWithoutARequestSaysWhatToGive(t *testing.T) {
	h := newHarness(t)
	h.fails(cli.ExitUsage, "give a request to run, for example: pigeon run demo/hello (see: pigeon list)", "run")
	h.fails(cli.ExitUsage, "give one request to run, not 2 (see: pigeon run --help)", "run", "demo/get", "demo/other")
	require.Zero(t, h.engines, "the workspace is not opened")
}

func TestRunUnknownReference(t *testing.T) {
	h := newHarness(t)
	h.fails(cli.ExitUsage, `no request "demo/nope" (see: pigeon list)`, "run", "demo/nope")
	h.fails(cli.ExitUsage, `no request "nope/get" (see: pigeon list)`, "run", "nope/get")
	h.fails(cli.ExitUsage, `no request "demo/a\x1b[31mb" (see: pigeon list)`, "run", "demo/a\x1b[31mb")
	require.Zero(t, h.sender.calls)

	// one typo away from the only request it could be
	h.fails(cli.ExitUsage, `no request "demo/gte"; did you mean demo/get? (see: pigeon list)`, "run", "demo/gte")
	h.fails(cli.ExitUsage, `no request "demo/gett"; did you mean demo/get? (see: pigeon list)`, "run", "demo/gett")
	h.fails(cli.ExitUsage, `no request "dmo/get"; did you mean demo/get? (see: pigeon list)`, "run", "dmo/get")
	h.fails(cli.ExitUsage, `no request "demo/gets-all" (see: pigeon list)`, "run", "demo/gets-all")

	// two it could be: none is guessed
	h.addRequest("got", "https://example.test/")
	h.fails(cli.ExitUsage, `no request "demo/gxt" (see: pigeon list)`, "run", "demo/gxt")

	// nothing to compare with
	require.NoError(t, os.RemoveAll(filepath.Join(h.root, "collections")))
	h.fails(cli.ExitUsage, `no request "demo/get" (see: pigeon list)`, "run", "demo/get")
}

func TestRunDisplayNameInsteadOfAReference(t *testing.T) {
	h := newHarness(t)
	h.addRequest("Get ok", "https://example.test/")
	h.fails(cli.ExitUsage, `"Get ok" is not a reference; did you mean demo/get-ok? (see: pigeon list)`, "run", "Get ok")
	h.fails(cli.ExitUsage, `"get OK" is not a reference; did you mean demo/get-ok? (see: pigeon list)`, "run", "get OK")
	h.fails(cli.ExitUsage, `"get" is not a reference; did you mean demo/get? (see: pigeon list)`, "run", "get")
	h.fails(cli.ExitUsage, `no request "demo/Get ok"; did you mean demo/get-ok? (see: pigeon list)`, "run", "demo/Get ok")

	// not a name either: the first reference there is shows what one looks like
	for _, arg := range []string{"Nothing here", "../x", "demo", "demo/collection", "/demo/get"} {
		h.fails(cli.ExitUsage, fmt.Sprintf(`%q is not a reference; references look like demo/get (see: pigeon list)`, arg), "run", arg)
	}

	// a name two requests have is not guessed at
	_, err := h.st.CreateCollection("other")
	require.NoError(t, err)
	r := core.NewREST("get OK")
	_, err = h.st.CreateRequest("other", r)
	require.NoError(t, err)
	h.fails(cli.ExitUsage, `"Get ok" is not a reference; references look like demo/get (see: pigeon list)`, "run", "Get ok")
	require.Zero(t, h.sender.calls)

	// a request named in another Unicode form is the same name
	h = newHarness(t)
	h.addRequest("Café menu", "https://example.test/")
	h.fails(cli.ExitUsage, "\"Café menu\" is not a reference; did you mean demo/café-menu? (see: pigeon list)",
		"run", "Café menu")

	// a workspace with no request
	require.NoError(t, h.st.Delete("demo"))
	h.fails(cli.ExitUsage, `"Get ok" is not a reference; references look like demo/hello (see: pigeon list)`, "run", "Get ok")
}

func TestRunUnresolvedVariables(t *testing.T) {
	h := newHarness(t)
	h.fails(cli.ExitUsage, "no value for {{path}}; pass --env <name> or --var path=…", "run", "demo/get")

	h.addEnvironments("staging", "local")
	h.fails(cli.ExitUsage, "no value for {{path}}; pass --env <name> (available: local, staging) or --var path=…",
		"run", "demo/get")
	h.fails(cli.ExitUsage, "no value for {{path}}; pass --env <name> (available: local, staging) or --var path=…",
		"run", "demo/get", "--env", "local")

	h.addRequest("two", "https://example.test/{{b}}/{{a}}")
	h.fails(cli.ExitUsage, "no value for {{a}}, {{b}}; pass --env <name> (available: local, staging) or --var a=…",
		"run", "demo/two")

	// at most five environments are listed
	h.addEnvironments("a", "b", "c")
	h.fails(cli.ExitUsage, "no value for {{path}}; pass --env <name> (available: a, b, c, local, staging) or --var path=…",
		"run", "demo/get")
	h.addEnvironments("d")
	h.fails(cli.ExitUsage, "no value for {{path}}; pass --env <name> (available: a, b, c, d, local, …) or --var path=…",
		"run", "demo/get")
	require.Zero(t, h.sender.calls, "nothing was sent")

	// a name is made safe to print
	h = newHarness(t)
	h.putFile("environments/odd.yaml", "version: 1\nname: \"a\\e[31mb\\nc\"\n")
	h.fails(cli.ExitUsage, `no value for {{path}}; pass --env <name> (available: a\x1b[31mb\nc) or --var path=…`,
		"run", "demo/get")

	// environments that cannot be listed are not offered
	require.NoError(t, os.RemoveAll(filepath.Join(h.root, "environments")))
	h.fails(cli.ExitUsage, "no value for {{path}}; pass --env <name> or --var path=…", "run", "demo/get")
}

func TestRunUnknownEnvironment(t *testing.T) {
	h := newHarness(t)
	h.fails(cli.ExitUsage, `no environment "nope"; this workspace has none`, "run", "demo/get", "--env", "nope", "--var", "path=x")
	h.addEnvironments("staging", "local")
	h.fails(cli.ExitUsage, `no environment "nope" (available: local, staging)`, "run", "demo/get", "--env", "nope", "--var", "path=x")
	h.fails(cli.ExitUsage, `no environment "a\x1b[31mb" (available: local, staging)`, "run", "demo/get", "--env", "a\x1b[31mb")
	require.Zero(t, h.sender.calls)
}

// refused is the result of a REST call whose connection was refused.
func refused() core.Result {
	return core.Result{Kind: core.KindREST, Duration: 3 * time.Millisecond, Reason: core.ReasonRefused,
		Err: "dial tcp 127.0.0.1:1: connect: connection refused"}
}

func TestRunRESTCannotConnect(t *testing.T) {
	const want = "could not connect to 127.0.0.1:1: connection refused"
	for _, mode := range []string{"body", "full"} {
		h := newHarness(t)
		h.addRequest("down", "http://127.0.0.1:1/x")
		h.sender.res = refused()
		h.fails(cli.ExitTransport, want, "run", "demo/down", "-o", mode)
		require.Equal(t, "dial tcp 127.0.0.1:1: connect: connection refused", h.history()[0].Result.Err,
			"the history keeps the engine's text and reason")
		require.Equal(t, core.ReasonRefused, h.history()[0].Result.Reason)
	}
	h := newHarness(t)
	h.addRequest("down", "http://127.0.0.1:1/x")
	h.sender.res = refused()
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/down", "-o", "json"))
	require.Equal(t, `{"kind":"rest","status":0,"status_text":"","headers":[],"body":"",`+
		`"size":0,"truncated":false,"duration_ms":3,"error":"`+want+`"}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
}

func TestRunRESTCannotConnectNamesTheHostOfTheRequest(t *testing.T) {
	cases := []struct {
		name, url string
		reason    core.Reason
		err, want string
	}{
		{"no scheme", "127.0.0.1:1/x", core.ReasonRefused, "dial tcp: refused", "could not connect to 127.0.0.1:1: connection refused"},
		{"no host", "https://nowhere.test/x", core.ReasonNoHost, "dial tcp: lookup nowhere.test: no such host",
			"could not connect to nowhere.test: no such host"},
		{"another cause", "https://127.0.0.1:1/x", core.ReasonConnect, "tls: handshake \x1b[31mfailure",
			`could not connect to 127.0.0.1:1: tls: handshake \x1b[31mfailure`},
		{"a secret host", "http://{{host}}/x", core.ReasonRefused, "dial tcp: refused", "could not connect to ***: connection refused"},
		{"a secret in the path", "http://127.0.0.1:1/{{host}}", core.ReasonRefused, "dial tcp: refused",
			"could not connect to 127.0.0.1:1: connection refused"},
		{"a host that is not one", "http://127.0.0.1:1\x1b[31m/x", core.ReasonRefused, "dial tcp: refused",
			"could not connect: connection refused"},
		{"timed out", "http://127.0.0.1:1/x", core.ReasonTimeout, "timed out after 2s", "timed out after 2s"},
		{"cancelled", "http://127.0.0.1:1/x", core.ReasonCanceled, "context canceled", "context canceled"},
		{"no reason", "http://127.0.0.1:1/x", "", "connection reset by peer", "connection reset by peer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			require.NoError(t, h.st.SaveCollection("demo", core.Collection{Name: "demo",
				Variables: []core.Variable{{Name: "host", Value: "internal.test:8443", Secret: true}}}))
			h.addRequest("down", c.url)
			h.sender.res = core.Result{Kind: core.KindREST, Reason: c.reason, Err: c.err}
			h.fails(cli.ExitTransport, c.want, "run", "demo/down")
			require.NotContains(t, h.err.String(), "internal.test")
		})
	}
}

func TestRunGRPCCannotConnect(t *testing.T) {
	const dialText = `connect to localhost:50051: connection error: desc = "transport: Error while dialing: ` +
		`dial tcp 127.0.0.1:50051: connect: connection refused"`
	cases := []struct {
		name      string
		reason    core.Reason
		err, want string
	}{
		{"refused", core.ReasonRefused, dialText, "could not connect to localhost:50051: connection refused"},
		{"no host", core.ReasonNoHost, "connect to localhost:50051: produced zero addresses",
			"could not connect to localhost:50051: no such host"},
		{"another cause", core.ReasonConnect,
			`connect to localhost:50051: connection error: desc = "transport: authentication handshake failed: EOF"`,
			"could not connect to localhost:50051: EOF"},
		{"timed out", core.ReasonTimeout, "timed out after 2s", "timed out after 2s"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := core.Result{Kind: core.KindGRPC, Duration: 2 * time.Millisecond, Reason: c.reason, Err: c.err}
			for _, mode := range []string{"body", "full"} {
				h := grpcHarness(t, res)
				h.fails(cli.ExitTransport, c.want, "run", "demo/rpc", "-o", mode)
				require.Equal(t, c.err, h.history()[0].Result.Err, "the history keeps the engine's text")
			}
			h := grpcHarness(t, res)
			require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc", "-o", "json"))
			require.Equal(t, `{"kind":"grpc","headers":[],"code":"","message":"","details":[],"trailers":[],"messages":[],`+
				`"duration_ms":2,"error":"`+c.want+`"}`+"\n", h.out.String())
			require.Empty(t, h.err.String())
		})
	}
}

// TestRunServerSentUnavailableIsNotReworded checks a status the server
// answered with is printed as the server's, whatever its code.
func TestRunServerSentUnavailableIsNotReworded(t *testing.T) {
	h := grpcHarness(t, core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{
		Code: "UNAVAILABLE", CodeNumber: 14, Message: "try later"}})
	h.fails(cli.ExitFailed, "UNAVAILABLE: try later", "run", "demo/rpc")
}

// closedAddr is the address of a local port nothing listens on.
func closedAddr(t *testing.T) string {
	t.Helper()
	return strings.TrimPrefix(closedURL(t), "http://")
}

// realRun runs args on the workspace at root with the engine a release
// uses, which sends over the network.
func realRun(root string, args ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	d := cli.Deps{
		Stdout: &o, Stderr: &e,
		Getenv:    func(string) string { return "" },
		HomeDir:   func() (string, error) { return "", errors.New("no home") },
		NewEngine: cli.DefaultEngine(buildinfo.Info{}),
	}
	code = cli.Execute(context.Background(), d, append([]string{"--home", root}, args...))
	return code, o.String(), e.String()
}

func TestRunRefusedConnectionsOverTheNetwork(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	_, err = st.CreateCollection("demo")
	require.NoError(t, err)
	addr := closedAddr(t)
	r := core.NewREST("rest")
	r.REST.URL = addr + "/x"
	_, err = st.CreateRequest("demo", r)
	require.NoError(t, err)
	g := core.NewGRPC("unary")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = addr, "grpc.health.v1.Health", "Check"
	_, err = st.CreateRequest("demo", g)
	require.NoError(t, err)
	file, err := filepath.Abs("../../api/proto/pigeon/test/v1/test.proto")
	require.NoError(t, err)
	for method, name := range map[string]string{"Echo": "proto-unary", "Chat": "proto-stream"} {
		g = core.NewGRPC(name)
		g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = addr, echoService, method
		g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{file}}
		_, err = st.CreateRequest("demo", g)
		require.NoError(t, err)
	}

	for _, ref := range []string{"demo/rest", "demo/unary", "demo/proto-unary", "demo/proto-stream"} {
		code, out, errOut := realRun(root, "run", ref)
		require.Equal(t, cli.ExitTransport, code, ref)
		require.Equal(t, "pigeon: could not connect to "+addr+": connection refused\n", errOut, ref)
		require.Empty(t, out, ref)
	}
	code, out, errOut := realRun(root, "run", "demo/proto-stream", "-o", "json")
	require.Equal(t, cli.ExitTransport, code)
	require.Contains(t, out, `"error":"could not connect to `+addr+`: connection refused"`)
	require.Empty(t, errOut)
}

func TestRunStreamCannotOpenNamesTheTarget(t *testing.T) {
	h := protoHarness(t)
	h.fails(cli.ExitTransport, "could not connect to x:1: no route", "run", "demo/chat")
}

func TestRunBrokenFiles(t *testing.T) {
	const fields = "version: 1\nname: bad\nkind: rest\nrest:\n  metod: GET\n"
	h := newHarness(t)
	h.putFile("collections/demo/bad.yaml", fields)
	h.fails(cli.ExitUsage, `collections/demo/bad.yaml, line 5: unknown field "metod"`, "run", "demo/bad")
	require.NotContains(t, h.err.String(), h.root)

	h.putFile("collections/demo/bad.yaml", "")
	h.fails(cli.ExitUsage, "collections/demo/bad.yaml: file is empty", "run", "demo/bad")

	h.putFile("collections/demo/bad.yaml", "version: 1\n\"a\\e[31mb\": 1\n")
	h.fails(cli.ExitUsage, `collections/demo/bad.yaml, line 2: unknown field "a\x1b[31mb"`, "run", "demo/bad")

	h.putFile("environments/staging.yaml", "version: 1\nname: staging\nvariables: 3\n")
	h.fails(cli.ExitUsage, "environments/staging.yaml, line 3: cannot construct !!int `3`",
		"run", "demo/get", "--env", "staging")

	h.putFile("collections/demo/collection.yaml", "not: [valid")
	h.fails(cli.ExitUsage, "collections/demo/collection.yaml, line 2: did not find expected ',' or ']'",
		"run", "demo/get", "--var", "path=x")
	require.Zero(t, h.sender.calls)

}

func TestListReportsBrokenFilesByTheirPlaceInTheWorkspace(t *testing.T) {
	h := newHarness(t)
	h.putFile("collections/demo/broken.yaml", "version: 1\nname: bad\nkind: rest\nrest:\n  metod: GET\n")
	h.putFile("collections/demo/collection.yaml", "not: [valid")
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Equal(t, "demo/get\n", h.out.String())
	require.Equal(t, "pigeon: collections/demo/collection.yaml, line 2: did not find expected ',' or ']'\n"+
		"pigeon: collections/demo/broken.yaml, line 5: unknown field \"metod\"\n", h.err.String())

	require.NoError(t, os.RemoveAll(filepath.Join(h.root, "collections")))
	h.fails(cli.ExitUsage, "collections: no such file or directory", "list")
}

func TestStdinPromptOnlyOnATerminal(t *testing.T) {
	const note = "pigeon: reading messages from the terminal, one JSON object per line; ctrl+d to finish\n"
	yes, no := func() bool { return true }, func() bool { return false }
	for _, method := range []string{"Chat", "Collect"} {
		h := streamHarness(t, method, "")
		h.in = strings.NewReader("{\"text\":\"a\"}\n")
		h.tty = yes
		require.Equal(t, cli.ExitOK, h.run("run", "demo/"+strings.ToLower(method)), h.err.String())
		require.Equal(t, note, h.err.String(), "%s: once, and before anything else", method)
		require.NotEmpty(t, h.out.String())

		h = streamHarness(t, method, "")
		h.in = strings.NewReader("{\"text\":\"a\"}\n")
		h.tty = no
		require.Equal(t, cli.ExitOK, h.run("run", "demo/"+strings.ToLower(method)))
		require.Empty(t, h.err.String(), "%s: a pipe or a file is not announced", method)
	}

	// json output says it too: the note is on standard error
	h := streamHarness(t, "Chat", "")
	h.in = strings.NewReader("{\"text\":\"a\"}\n")
	h.tty = yes
	require.Equal(t, cli.ExitOK, h.run("run", "demo/chat", "-o", "json"))
	require.Equal(t, note, h.err.String())

	// standard input is not read for these
	h = streamHarness(t, "Count", `{"n":1}`)
	h.tty = yes
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count"))
	require.Empty(t, h.err.String(), "a server stream")
	h = streamHarness(t, "Echo", `{"text":"hi"}`)
	h.tty = yes
	require.Equal(t, cli.ExitOK, h.run("run", "demo/echo"))
	require.Empty(t, h.err.String(), "a unary call")

	// a stream that cannot be opened reads nothing
	h = protoHarness(t)
	h.tty = yes
	h.fails(cli.ExitTransport, "could not connect to x:1: no route", "run", "demo/chat")
}

func TestIsTerminalIsFalseForAFileAndAPipe(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "in"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	require.False(t, cli.IsTerminal(f))

	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = r.Close(); _ = w.Close() })
	require.False(t, cli.IsTerminal(r))
}
