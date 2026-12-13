package cli_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestDefaultEngine(t *testing.T) {
	var agent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.Header.Get("User-Agent")
		_, _ = w.Write([]byte("pong"))
	}))
	t.Cleanup(srv.Close)
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	_, err = st.CreateCollection("demo")
	require.NoError(t, err)
	r := core.NewREST("ping")
	r.REST.URL = srv.URL
	_, err = st.CreateRequest("demo", r)
	require.NoError(t, err)

	var out, errb bytes.Buffer
	d := cli.Deps{
		Stdout: &out, Stderr: &errb,
		Getenv:    func(string) string { return "" },
		HomeDir:   func() (string, error) { return "", nil },
		NewEngine: cli.DefaultEngine(buildinfo.Info{Version: "1.2.3"}),
	}
	require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, []string{"--home", root, "run", "demo/ping"}))
	require.Equal(t, "pong", out.String())
	require.Equal(t, "pigeon/1.2.3", agent)
	require.NoFileExists(t, filepath.Join(root, "pigeon.log"))

	require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, []string{"--home", root, "--debug", "run", "demo/ping"}))
	info, err := os.Stat(filepath.Join(root, "pigeon.log"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	logged, err := os.ReadFile(filepath.Join(root, "pigeon.log"))
	require.NoError(t, err)
	require.Contains(t, string(logged), "ref=demo/ping")
	require.NotContains(t, string(logged), srv.URL)
}

func TestDefaultEngineSendsGRPC(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	e, err := cli.DefaultEngine(buildinfo.Info{Version: "1.2.3"})(root, false)
	require.NoError(t, err)
	require.Equal(t, &rpc.Client{UserAgent: "pigeon/1.2.3"}, e.RPC)
}

func TestDefaultEngineErrors(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err := cli.DefaultEngine(buildinfo.Info{})(filepath.Join(file, "ws"), false)
	require.Error(t, err)

	root := filepath.Join(base, "ws")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "pigeon.log"), 0o700))
	_, err = cli.DefaultEngine(buildinfo.Info{})(root, true)
	require.Error(t, err)
}

func TestDefaultTUI(t *testing.T) {
	for _, noColor := range []string{"", "1"} {
		h := newHarness(t)
		h.in = strings.NewReader("qy")
		h.env["NO_COLOR"] = noColor
		d := h.deps()
		d.RunTUI = cli.DefaultTUI(d)
		require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, nil), h.err.String())
		require.Contains(t, h.out.String(), "\x1b[?1049h", "the interface used the alternate screen")
		require.Contains(t, h.out.String(), "\x1b[?1049l", "and left it")
		require.Empty(t, h.err.String())
	}
}

// closedURL is the address of a server that no longer listens.
func closedURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close()
	return srv.URL
}

// historyBytes is every byte of the workspace's history files.
func historyBytes(t *testing.T, root string) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "history", "*.jsonl"))
	require.NoError(t, err)
	require.NotEmpty(t, files)
	var all []byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		all = append(all, b...)
	}
	return string(all)
}

func TestRunTransportErrorKeepsASecretInTheURLOut(t *testing.T) {
	const secret = "ab+cd/ef=="
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	col, err := st.CreateCollection("demo")
	require.NoError(t, err)
	require.NoError(t, st.SaveCollection(col, core.Collection{Name: "demo",
		Variables: []core.Variable{{Name: "token", Value: secret, Secret: true}}}))
	r := core.NewREST("ping")
	r.REST.URL = closedURL(t) + "/v1/{{token}}/x"
	r.REST.Params = []core.Pair{{Name: "key", Value: "{{token}}", Enabled: true}}
	_, err = st.CreateRequest("demo", r)
	require.NoError(t, err)

	var out, errb bytes.Buffer
	d := cli.Deps{
		Stdout: &out, Stderr: &errb,
		Getenv:    func(string) string { return "" },
		HomeDir:   func() (string, error) { return "", nil },
		NewEngine: cli.DefaultEngine(buildinfo.Info{}),
	}
	require.Equal(t, cli.ExitTransport, cli.Execute(context.Background(), d, []string{"--home", root, "run", "demo/ping"}))
	require.Contains(t, errb.String(), "connection refused")
	recorded := historyBytes(t, root)
	require.Contains(t, recorded, "connection refused")
	for _, form := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret), "ab%2B", "ef%3D"} {
		require.NotContains(t, errb.String(), form, "standard error")
		require.NotContains(t, out.String(), form, "standard output")
		require.NotContains(t, recorded, form, "the history file")
	}
}

func TestRunWarnsWhenTheBodyWasTruncated(t *testing.T) {
	const limit = 10 << 20
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("#"), limit+1))
	}))
	t.Cleanup(srv.Close)
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	_, err = st.CreateCollection("demo")
	require.NoError(t, err)
	r := core.NewREST("big")
	r.REST.URL = srv.URL
	_, err = st.CreateRequest("demo", r)
	require.NoError(t, err)

	for mode, stdout := range map[string]int{"body": limit, "full": limit, "json": 0} {
		var out, errb bytes.Buffer
		d := cli.Deps{
			Stdout: &out, Stderr: &errb,
			Getenv:    func(string) string { return "" },
			HomeDir:   func() (string, error) { return "", nil },
			NewEngine: cli.DefaultEngine(buildinfo.Info{}),
		}
		args := []string{"--home", root, "run", "demo/big", "--no-history", "-o", mode}
		require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, args), mode)
		if mode == "json" {
			require.Contains(t, out.String(), `"truncated":true`)
			require.Empty(t, errb.String(), "json says so itself")
			continue
		}
		require.Equal(t, stdout, strings.Count(out.String(), "#"), mode)
		require.True(t, strings.HasSuffix(errb.String(), "pigeon: body truncated at 10 MiB\n"), "%s: %q", mode, errb.String())
		require.Equal(t, 1, strings.Count(errb.String(), "truncated"), mode)
	}
}

// TestRunKeepsAURLPasswordOut: the password in a URL's user information is
// sent to the server and is nowhere else, in no output mode: not on
// standard output or standard error, not in the history file and not in
// the debug log, as it is written or decoded.
func TestRunKeepsAURLPasswordOut(t *testing.T) {
	var user, pass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ = r.BasicAuth()
		_, _ = w.Write([]byte("pong"))
	}))
	t.Cleanup(srv.Close)
	with := func(base, path string) string {
		return strings.Replace(base, "http://", "http://ann:p%40ss-w0rd@", 1) + path
	}
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	_, err = st.CreateCollection("demo")
	require.NoError(t, err)
	for name, u := range map[string]string{"up": with(srv.URL, "/x"), "down": with(closedURL(t), "/x"),
		"bad": with(closedURL(t), "/%zz")} {
		r := core.NewREST(name)
		r.REST.URL = u
		_, err = st.CreateRequest("demo", r)
		require.NoError(t, err)
	}

	var out, errb bytes.Buffer
	d := cli.Deps{
		Stdout: &out, Stderr: &errb,
		Getenv:    func(string) string { return "" },
		HomeDir:   func() (string, error) { return "", nil },
		NewEngine: cli.DefaultEngine(buildinfo.Info{}),
	}
	for _, mode := range []string{"body", "full", "json"} {
		require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, []string{"--home", root, "--debug", "run", "demo/up", "-o", mode}))
		require.Equal(t, [2]string{"ann", "p@ss-w0rd"}, [2]string{user, pass}, "the server gets it")
		for _, ref := range []string{"demo/down", "demo/bad"} {
			code := cli.Execute(context.Background(), d, []string{"--home", root, "--debug", "run", ref, "-o", mode})
			require.NotEqual(t, cli.ExitOK, code, "%s %s", ref, mode)
		}
	}
	require.Contains(t, errb.String(), "connection refused")
	recorded := historyBytes(t, root)
	require.Contains(t, recorded, `http://ann:***@127.0.0.1:`)
	require.Contains(t, errb.String(), `invalid URL "http://ann:***@127.0.0.1:`)
	logged, err := os.ReadFile(filepath.Join(root, "pigeon.log"))
	require.NoError(t, err)
	for _, form := range []string{"p%40ss-w0rd", "p@ss-w0rd", "ss-w0rd"} {
		require.NotContains(t, errb.String(), form, "standard error")
		require.NotContains(t, out.String(), form, "standard output")
		require.NotContains(t, recorded, form, "the history file")
		require.NotContains(t, string(logged), form, "the debug log")
	}
	entries, err := st.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 6, "the sends up and down in three modes; bad was never sent")
}

// TestRunMasksTheBasicHeaderOfAURLPassword: net/http makes an Authorization
// header of a URL's user and password. A server that echoes it gets it
// into the response: pigeon run prints the response as it was received,
// as it does for basic auth, and the history keeps *** in its place.
func TestRunMasksTheBasicHeaderOfAURLPassword(t *testing.T) {
	const basic = "YW5uOnBAc3MtdzByZA==" // ann:p@ss-w0rd
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
		w.Header().Set("X-Echo", got)
		_, _ = w.Write([]byte("you sent " + got))
	}))
	t.Cleanup(srv.Close)
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	_, err = st.CreateCollection("demo")
	require.NoError(t, err)
	r := core.NewREST("echo")
	r.REST.URL = strings.Replace(srv.URL, "http://", "http://ann:p%40ss-w0rd@", 1)
	_, err = st.CreateRequest("demo", r)
	require.NoError(t, err)

	var out, errb bytes.Buffer
	d := cli.Deps{
		Stdout: &out, Stderr: &errb,
		Getenv:    func(string) string { return "" },
		HomeDir:   func() (string, error) { return "", nil },
		NewEngine: cli.DefaultEngine(buildinfo.Info{}),
	}
	require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, []string{"--home", root, "run", "demo/echo"}))
	require.Equal(t, "Basic "+basic, got)
	require.Equal(t, "you sent Basic "+basic, out.String(), "the response is printed as received")

	recorded := historyBytes(t, root)
	require.NotContains(t, recorded, basic)
	entries, err := st.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, "you sent ***", string(entries[0].Result.REST.Body))
	require.Contains(t, entries[0].Result.REST.Headers, core.Pair{Name: "X-Echo", Value: "***", Enabled: true})
}
