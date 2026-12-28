package cli_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// senderFunc is a RESTSender made of a function.
type senderFunc func(ctx context.Context, r core.Request) core.Result

func (f senderFunc) Send(ctx context.Context, r core.Request) core.Result { return f(ctx, r) }

// server answers http://x/down with a refused connection, http://x/404 with
// that status, and every other address with 201 and a body.
func server(_ context.Context, r core.Request) core.Result {
	res := ok(201, "Created", `{"status":"shipped","token":"tok-123"}`)
	switch {
	case strings.Contains(r.REST.URL, "down"):
		res = core.Result{Kind: core.KindREST, Err: "dial", Reason: core.ReasonRefused}
	case strings.Contains(r.REST.URL, "404"):
		res = ok(404, "Not Found", "")
	}
	return res
}

// runHarness is a workspace whose collection "api" has a request for each of
// name=address, in that order.
func runHarness(t *testing.T, requests ...string) *harness {
	t.Helper()
	h := newHarness(t)
	h.rest = senderFunc(server)
	ref, err := h.st.CreateCollection("api")
	require.NoError(t, err)
	c := core.Collection{Name: "api"}
	for _, r := range requests {
		name, url, _ := strings.Cut(r, "=")
		req := core.NewREST(name)
		req.REST.URL = url
		_, err := h.st.CreateRequest(ref, req)
		require.NoError(t, err)
		c.Order = append(c.Order, name)
	}
	require.NoError(t, h.st.SaveCollection(ref, c))
	return h
}

// lines is what was printed, with the time the whole run took cut off.
func (h *harness) lines() string {
	h.t.Helper()
	out := h.out.String()
	i := strings.LastIndex(out, "   ")
	require.Positive(h.t, i, out)
	require.Regexp(h.t, `^   \d+ms\n$`, out[i:])
	return out[:i] + "\n"
}

func TestRunACollection(t *testing.T) {
	h := runHarness(t, "login=http://x/a", "health-check={{health_url}}", "gone=http://x/404", "down=http://x:81/down", "draft=")
	folder, err := h.st.CreateFolder("api", "orders")
	require.NoError(t, err)
	for _, name := range []string{"create-order", "get-order"} {
		r := core.NewREST(name)
		r.REST.URL = "http://x/" + name
		_, err := h.st.CreateRequest(folder, r)
		require.NoError(t, err)
	}
	c, err := h.st.LoadCollection("api")
	require.NoError(t, err)
	c.Order = []string{"login", "orders", "health-check", "gone", "down", "draft", "typo"}
	require.NoError(t, h.st.SaveCollection("api", c))
	created := check(core.SubjectStatus, "", core.CondEquals, "201")
	h.expect("api/login", []core.Check{created, created})
	h.expect("api/orders/create-order", []core.Check{created})
	h.expect("api/orders/get-order", []core.Check{created, check(core.SubjectBody, "$.status", core.CondEquals, "pending")},
		core.Capture{Name: "none", From: core.SubjectBody, Where: "$.none", Enabled: true})

	require.Equal(t, cli.ExitFailed, h.run("run", "api"))
	require.Equal(t, `  PASS  login                201    48ms   2 checks
  PASS  orders/create-order  201    48ms   1 check
  FAIL  orders/get-order     201    48ms
        check failed: body $.status equals pending: got "shipped"
        capture failed: none from body $.none: nothing found
  ERR   health-check         no value for {{health_url}}
  FAIL  gone                 404    48ms
  ERR   down                 could not connect to x:81: connection refused
  ERR   draft                url is required

7 requests: 2 passed, 5 failed
`, h.lines())
	require.Equal(t, "pigeon: collections/api/collection.yaml: order names \"typo\", which is not there\n", h.err.String())

	h.out.Reset()
	h.err.Reset()
	require.Equal(t, cli.ExitFailed, h.run("run", "api/orders/", "-o", "full"))
	require.Equal(t, `  PASS  create-order  201    48ms   1 check
        check passed: status equals 201
  FAIL  get-order     201    48ms
        check passed: status equals 201
        check failed: body $.status equals pending: got "shipped"
        capture failed: none from body $.none: nothing found

2 requests: 1 passed, 1 failed
`, h.lines())
	require.Empty(t, h.err.String())
}

func TestRunOfACollectionExitCodes(t *testing.T) {
	for _, tt := range []struct {
		name     string
		requests []string
		want     int
	}{
		{"all passed", []string{"a=http://x/a"}, cli.ExitOK},
		{"a status", []string{"a=http://x/404", "b=http://x/down"}, cli.ExitFailed},
		{"not sent", []string{"a={{none}}"}, cli.ExitFailed},
		{"not completed", []string{"a=http://x/a", "b=http://x/down"}, cli.ExitTransport},
	} {
		h := runHarness(t, tt.requests...)
		require.Equal(t, tt.want, h.run("run", "api"), tt.name)
	}
}

// file writes a file outside the workspace and returns its path.
func (h *harness) file(name, text string) string {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), name)
	require.NoError(h.t, os.WriteFile(path, []byte(text), 0o600))
	return path
}

func TestRunData(t *testing.T) {
	h := runHarness(t, "a=http://x/{{p}}")
	users := h.file("users.csv", "p,password\nok,hush\n404,hush\n")
	require.Equal(t, cli.ExitFailed, h.run("run", "api/a", "--data", users))
	require.Equal(t, "Row 1 of 2\n  PASS  api/a  201    48ms\n\nRow 2 of 2\n  FAIL  api/a  404    48ms\n\n2 requests: 1 passed, 1 failed\n", h.lines())

	h.out.Reset()
	require.Equal(t, cli.ExitOK, h.run("run", "api", "--data", h.file("one.json", `[{"p": "ok"}]`), "--iterations", "2"))
	require.Equal(t, `Iteration 1 of 2, row 1 of 1
  PASS  a  201    48ms

Iteration 2 of 2, row 1 of 1
  PASS  a  201    48ms

2 requests: 2 passed
`, h.lines())
	require.Empty(t, h.err.String())
}

func TestRunDataRefusals(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	h.rest = senderFunc(func(context.Context, core.Request) core.Result {
		t.Error("sent")
		return core.Result{}
	})
	h.fails(cli.ExitUsage, "nope.csv: no such file or directory", "run", "api", "--data", "nope.csv")
	h.fails(cli.ExitUsage, "give --data a .csv or .json file", "run", "api", "--data", "")
	bad := h.file("bad.csv", "a,b\nhush\n")
	h.fails(cli.ExitUsage, bad+": line 2 has 1 cell, not 2", "run", "api", "--data", bad)
}

// TestRunOfARequestThatHasNoReference: a file whose name no reference can
// have is listed, and sending it alone is refused as before, not run.
func TestRunOfARequestThatHasNoReference(t *testing.T) {
	h := runHarness(t)
	h.putFile("collections/api/a\\b.yaml", "version: 1\nname: x\nkind: rest\nrest: {method: GET, url: 'http://x/a'}\n")
	require.Equal(t, cli.ExitUsage, h.run("run", "api/a\\b"))
	require.Empty(t, h.out.String())
}

// TestRunWithoutAResponse: a result with nothing in it is no success.
func TestRunWithoutAResponse(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	h.rest = senderFunc(func(context.Context, core.Request) core.Result { return core.Result{Kind: core.KindREST} })
	require.Equal(t, cli.ExitTransport, h.run("run", "api"))
	require.Equal(t, "  ERR   a  no response\n\n1 request: 1 failed\n", h.lines())
}

func TestRunCancelled(t *testing.T) {
	h := runHarness(t, "a=http://x/404", "b=http://x/slow", "c=http://x/c", "d=http://x/d")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.rest = senderFunc(func(ctx context.Context, r core.Request) core.Result {
		if strings.HasSuffix(r.REST.URL, "slow") {
			cancel()
			return core.Result{Kind: core.KindREST, Err: "cancelled", Reason: core.ReasonCanceled}
		}
		return server(ctx, r)
	})
	require.Equal(t, cli.ExitTransport, cli.Execute(ctx, h.deps(), []string{"run", "api"}))
	require.Equal(t, "  FAIL  a  404    48ms\n  STOPPED  b\n\n4 requests: 1 failed, 1 stopped, 2 not run\n", h.lines())
}

func TestRunIterationsAndBail(t *testing.T) {
	h := runHarness(t, "a=http://x/a", "b=http://x/404")
	require.Equal(t, cli.ExitFailed, h.run("run", "api", "--iterations", "2", "--delay", "1ms"))
	require.Equal(t, `Iteration 1 of 2
  PASS  a  201    48ms
  FAIL  b  404    48ms

Iteration 2 of 2
  PASS  a  201    48ms
  FAIL  b  404    48ms

4 requests: 2 passed, 2 failed
`, h.lines())
	h.out.Reset()
	require.Equal(t, cli.ExitFailed, h.run("run", "api", "--iterations", "2", "--bail"))
	require.Equal(t, `Iteration 1 of 2
  PASS  a  201    48ms
  FAIL  b  404    48ms

4 requests: 1 passed, 1 failed, 2 not run
`, h.lines())
}

func TestRunOfOne(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	require.Equal(t, cli.ExitOK, h.run("run", "api/a", "--bail"))
	require.Equal(t, "  PASS  api/a  201    48ms\n\n1 request: 1 passed\n", h.lines())
	h.out.Reset()
	require.Equal(t, cli.ExitOK, h.run("run", "api/a"))
	require.Equal(t, `{"status":"shipped","token":"tok-123"}`, h.out.String(), "without the flags it is one send")

	// a request goes before a folder of its name, which a / asks for
	require.NoError(t, os.Mkdir(filepath.Join(h.root, "collections", "api", "a"), 0o700))
	h.putFile("collections/api/a/b.yaml", "version: 1\nname: b\nkind: rest\nrest: {method: GET, url: 'http://x/b'}\n")
	h.out.Reset()
	require.Equal(t, cli.ExitOK, h.run("run", "api/a/"))
	require.Equal(t, "  PASS  b  201    48ms\n\n1 request: 1 passed\n", h.lines())
}

func TestRunRefusals(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	for _, tt := range [][]string{
		{`invalid --iterations 0: use 1 or more`, "run", "api/a", "--iterations", "0"},
		{`invalid --delay -1s: use 0 or more`, "run", "api/a", "--delay", "-1s"},
		{`no environment "x"; this workspace has none`, "run", "api", "--env", "x"},
	} {
		h.fails(cli.ExitUsage, tt[0], tt[1:]...)
	}
	_, err := h.st.CreateFolder("api", "empty")
	require.NoError(t, err)
	h.fails(cli.ExitUsage, "api/empty has no requests", "run", "api/empty")

	h.putFile("collections/api/a.yaml", "nope: 1\n")
	h.putFile("collections/api/empty/folder.yaml", "nope: 1\n")
	h.out.Reset()
	h.err.Reset()
	require.Equal(t, cli.ExitUsage, h.run("run", "api"))
	require.Empty(t, h.out.String())
	require.Equal(t, `pigeon: collections/api/a.yaml, line 1: unknown field "nope"
pigeon: collections/api/empty/folder.yaml, line 1: unknown field "nope"
pigeon: nothing was sent
`, h.err.String())
}

func TestRunOfAWorkspaceThatCannotBeRead(t *testing.T) {
	h := runHarness(t)
	require.NoError(t, os.RemoveAll(filepath.Join(h.root, "collections")))
	h.fails(cli.ExitUsage, "collections: no such file or directory", "run", "api", "--bail")
}

// TestRunOfAComposedName finds a collection typed in Unicode's decomposed
// form, as a request is found.
func TestRunOfAComposedName(t *testing.T) {
	h := newHarness(t)
	ref, err := h.st.CreateCollection("café")
	require.NoError(t, err)
	_, err = h.st.CreateRequest(ref, core.NewREST("a"))
	require.NoError(t, err)
	require.Equal(t, cli.ExitFailed, h.run("run", "cafe\u0301"))
	require.Contains(t, h.out.String(), "url is required")
}

func TestRunHidesSecrets(t *testing.T) {
	h := runHarness(t, "login=http://x/a", "use=http://x/{{t}}", "down=http://{{key}}/down", "typo={{none}}/{{key}}")
	require.NoError(t, h.st.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{{Name: "key", Value: "s3cr3t", Secret: true}}}))
	h.expect("api/login", []core.Check{check(core.SubjectBody, "$.token", core.CondEquals, "s3cr3t")},
		core.Capture{Name: "t", From: core.SubjectBody, Where: "$.token", Secret: true, Enabled: true})
	h.expect("api/use", []core.Check{check(core.SubjectBody, "$.token", core.CondEquals, "{{key}}")})
	require.Equal(t, cli.ExitFailed, h.run("run", "api", "--env", "dev", "-o", "full"))
	require.Contains(t, h.out.String(), "captured: t from body $.token")
	require.Contains(t, h.out.String(), "could not connect to ***")
	require.NotContains(t, h.out.String()+h.err.String(), "tok-123")
}

// TestRunCleansText: a name or an error cannot drive the terminal.
func TestRunCleansText(t *testing.T) {
	h := runHarness(t)
	h.putFile("collections/api/a\x1b[31m.yaml", "version: 1\nname: a\nkind: rest\nrest: {method: GET, url: 'http://x/a'}\n")
	h.rest = senderFunc(func(context.Context, core.Request) core.Result {
		return core.Result{Kind: core.KindREST, Err: "bad\x1b[31m\nthing"}
	})
	require.Equal(t, cli.ExitTransport, h.run("run", "api"))
	require.NotContains(t, h.out.String(), "\x1b")
	require.Contains(t, h.out.String(), `\nthing`)
}

// neverRead is standard input that must not be read.
type neverRead struct{ t *testing.T }

func (r neverRead) Read([]byte) (int, error) {
	r.t.Error("standard input was read")
	return 0, io.EOF
}

// addMethod saves the request api/<method> for method of the test server at
// target.
func (h *harness) addMethod(target, method, message string, messages ...string) {
	h.t.Helper()
	g := core.NewGRPC(strings.ToLower(method))
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = target, echoService, method, message
	g.GRPC.Messages = messages
	_, err := h.st.CreateRequest("api", g)
	require.NoError(h.t, err)
}

func TestRunStreams(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	h := runHarness(t)
	h.in, h.caller = neverRead{t}, &rpc.Client{Dial: dial}
	h.addMethod(target, "Chat", "")
	require.Equal(t, cli.ExitUsage, h.run("run", "api"), "nothing was sent")
	require.Equal(t, "  SKIP  chat  no messages to send\n\n1 request: 1 skipped\n", h.lines())
	h.out.Reset()
	h.addMethod(target, "Count", `{"n":2}`)
	require.Equal(t, cli.ExitOK, h.run("run", "api"))
	require.Regexp(t, `(?m)^  PASS  count  OK +\d+ms$`, h.out.String())
	require.Contains(t, h.out.String(), "2 requests: 1 passed, 1 skipped ")
}

// TestSingleSendWithMessages: the saved messages are sent, in place of
// standard input, and printed as a stream of standard input is.
func TestSingleSendWithMessages(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	h := runHarness(t)
	h.in, h.caller, h.tty = neverRead{t}, &rpc.Client{Dial: dial}, func() bool { return true }
	h.addMethod(target, "Collect", "", `{"text":"a"}`, `{"text":"{{x}}"}`)
	h.addMethod(target, "Count", `{"n":1}`, "ignored")
	h.addMethod(target, "Chat", "", `{"text":"a"}`, `{"hush":1}`)
	require.Equal(t, cli.ExitOK, h.run("run", "api/collect", "--var", "x=b"))
	require.Equal(t, `{"text":"a,b"}`+"\n", h.out.String())
	require.Empty(t, h.err.String())
	h.out.Reset()
	require.Equal(t, cli.ExitOK, h.run("run", "api/count"))
	require.Equal(t, `{"number":1}`+"\n", h.out.String())
	h.fails(cli.ExitTransport, "invalid message 2 at column 2", "run", "api/chat")

	h.out.Reset()
	require.Equal(t, cli.ExitTransport, h.run("run", "api", "--var", "x=b"))
	require.Contains(t, h.out.String(), "  ERR   chat     invalid message 2 at column 2\n")
	require.Contains(t, h.out.String(), "  PASS  collect  OK")
}

// TestRunLongName: a name longer than the column is printed whole.
func TestRunLongName(t *testing.T) {
	long := strings.Repeat("n", 50)
	h := runHarness(t, "a=http://x/a", long+"=http://x/b")
	require.Equal(t, cli.ExitOK, h.run("run", "api"))
	require.Contains(t, h.out.String(), "  PASS  a"+strings.Repeat(" ", 39)+"  201")
	require.Contains(t, h.out.String(), "  PASS  "+long+"  201")
	require.Equal(t, store.Ref("api/"+long), store.Ref(h.history()[0].Ref))
	require.Less(t, time.Duration(0), h.history()[0].Result.Duration)
}
