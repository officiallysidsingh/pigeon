package cli_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
		Build:     buildinfo.Info{},
		NewEngine: cli.DefaultEngine,
	}
	require.Equal(t, cli.ExitOK, cli.Execute(context.Background(), d, []string{"--home", root, "run", "demo/ping"}))
	require.Equal(t, "pong", out.String())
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
	e, err := cli.DefaultEngine(root, false)
	require.NoError(t, err)
	require.IsType(t, &rpc.Client{}, e.RPC)
}

func TestDefaultEngineErrors(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err := cli.DefaultEngine(filepath.Join(file, "ws"), false)
	require.Error(t, err)

	root := filepath.Join(base, "ws")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "pigeon.log"), 0o700))
	_, err = cli.DefaultEngine(root, true)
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
