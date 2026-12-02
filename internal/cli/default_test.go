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
		h.in = strings.NewReader("q")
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
