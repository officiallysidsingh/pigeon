package cli_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func (h *harness) history() []core.HistoryEntry {
	h.t.Helper()
	got, err := h.st.History(0)
	require.NoError(h.t, err)
	return got
}

func (h *harness) dropHistoryDir() {
	h.t.Helper()
	require.NoError(h.t, os.RemoveAll(filepath.Join(h.root, "history")))
}

func TestRunRecordsHistory(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x"))
	got := h.history()
	require.Len(t, got, 1)
	require.Equal(t, "demo/get", got[0].Ref)
	require.Equal(t, "https://example.test/{{path}}", got[0].Saved.REST.URL)
	require.Equal(t, "https://example.test/x", got[0].Sent.REST.URL)
	require.Equal(t, "hello", string(got[0].Result.REST.Body))
}

func TestRunVarOverridingASecretIsRedacted(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, h.st.SaveCollection("demo", core.Collection{Name: "demo",
		Variables: []core.Variable{{Name: "path", Value: "saved", Secret: true}}}))
	h.sender.res = ok(200, "OK", "you sent OVERRIDESECRET")
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=OVERRIDESECRET"))
	require.Equal(t, "https://example.test/OVERRIDESECRET", h.sender.got.REST.URL, "the override is what is sent")
	got := h.history()
	require.Len(t, got, 1)
	require.Equal(t, "https://example.test/***", got[0].Sent.REST.URL)
	require.Equal(t, "you sent ***", string(got[0].Result.REST.Body))
	files, err := filepath.Glob(filepath.Join(h.root, "history", "*.jsonl"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	raw, err := os.ReadFile(files[0])
	require.NoError(t, err)
	require.NotContains(t, string(raw), "OVERRIDESECRET")

	h.sender.res = core.Result{Kind: core.KindREST, Err: "dial OVERRIDESECRET: refused"}
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/get", "--var", "path=OVERRIDESECRET"))
	require.Equal(t, "pigeon: dial ***: refused\n", h.err.String())
}

func TestRunVarForAPlainVariableIsNotRedacted(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=PLAINVALUE"))
	require.Equal(t, "https://example.test/PLAINVALUE", h.history()[0].Sent.REST.URL)
}

func TestRunNoHistoryFlag(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x", "--no-history"))
	require.Equal(t, "hello", h.out.String())
	require.Empty(t, h.history())
}

func TestRunHistoryFailureDoesNotChangeTheResult(t *testing.T) {
	h := newHarness(t)
	h.dropHistoryDir()
	require.Equal(t, cli.ExitOK, h.run("run", "demo/get", "--var", "path=x"))
	require.Equal(t, "hello", h.out.String())
	require.Empty(t, h.err.String())
	require.Contains(t, h.logs.String(), "level=WARN")
}

func TestRunStreamRecordsHistory(t *testing.T) {
	for _, mode := range []string{"body", "full", "json"} {
		h := streamHarness(t, "Count", `{"n":3}`)
		require.Equal(t, cli.ExitOK, h.run("run", "demo/count", "-o", mode), mode)
		got := h.history()
		require.Len(t, got, 1, mode)
		require.Equal(t, "demo/count", got[0].Ref)
		require.Equal(t, "OK", got[0].Result.GRPC.Code)
		require.Len(t, got[0].Result.GRPC.Messages, 4, "%s: one sent and three received", mode)
		require.Equal(t, core.DirectionSent, got[0].Result.GRPC.Messages[0].Direction)
	}
}

func TestRunStreamNoHistory(t *testing.T) {
	for _, mode := range []string{"body", "full", "json"} {
		h := streamHarness(t, "Count", `{"n":3}`)
		require.Equal(t, cli.ExitOK, h.run("run", "demo/count", "-o", mode, "--no-history"), mode)
		require.Empty(t, h.history(), mode)
		if mode == "json" {
			require.Contains(t, h.out.String(), `"number":3`, "json output still has its messages")
		}
	}
}

func TestRunStreamHistoryFailureIsReported(t *testing.T) {
	h := streamHarness(t, "Count", `{"n":3}`)
	h.dropHistoryDir()
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count"))
	require.Equal(t, "{\"number\":1}\n{\"number\":2}\n{\"number\":3}\n", h.out.String())
	require.True(t, strings.HasPrefix(h.err.String(), "pigeon: history: "), h.err.String())
	require.Equal(t, 1, strings.Count(h.err.String(), "\n"))
}

func TestRunStreamCannotOpenIsRecorded(t *testing.T) {
	h := protoHarness(t)
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/chat"))
	got := h.history()
	require.Len(t, got, 1)
	require.Equal(t, "connect to x:1: no route", got[0].Result.Err)
	require.Equal(t, core.ReasonConnect, got[0].Result.Reason, "so that the interface can explain the entry")
	require.Equal(t, "demo/chat", got[0].Ref)

	h = protoHarness(t)
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/chat", "--no-history"))
	require.Empty(t, h.history())
}

func failingDial(h *harness) {
	h.caller = &rpc.Client{Dial: func(string, ...grpc.DialOption) (*grpc.ClientConn, error) {
		return nil, errors.New("no route")
	}}
}

func TestRunDiscoveryFailureIsRecorded(t *testing.T) {
	h := newHarness(t)
	failingDial(h)
	h.addGRPC("rpc")
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc"))
	got := h.history()
	require.Len(t, got, 1)
	require.Equal(t, "demo/rpc", got[0].Ref)
	require.Equal(t, core.KindGRPC, got[0].Result.Kind)
	require.Equal(t, "connect to localhost:50051: no route", got[0].Result.Err)
	require.Equal(t, core.ReasonConnect, got[0].Result.Reason, "so that the interface can explain the entry")
	require.False(t, got[0].Result.Started.IsZero())

	h = newHarness(t)
	failingDial(h)
	h.addGRPC("rpc")
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc", "--no-history"))
	require.Empty(t, h.history())
}

func TestRunDiscoveryFailureHistoryFailureIsReported(t *testing.T) {
	h := newHarness(t)
	failingDial(h)
	h.addGRPC("rpc")
	h.dropHistoryDir()
	require.Equal(t, cli.ExitTransport, h.run("run", "demo/rpc"))
	lines := strings.Split(strings.TrimSuffix(h.err.String(), "\n"), "\n")
	require.Len(t, lines, 2)
	require.True(t, strings.HasPrefix(lines[0], "pigeon: history: "), lines[0])
	require.Equal(t, "pigeon: could not connect to localhost:50051: no route", lines[1])
}

// oldDay is a day file far older than any retention.
const oldDay = "2000-01-01.jsonl"

func (h *harness) putHistory(name string) string {
	h.t.Helper()
	p := filepath.Join(h.root, "history", name)
	require.NoError(h.t, os.WriteFile(p, []byte("{}\n"), 0o600))
	return p
}

func TestCommandsPruneAtStart(t *testing.T) {
	for _, args := range [][]string{{"run", "demo/get", "--var", "path=x"}, {"list"}} {
		h := newHarness(t)
		old := h.putHistory(oldDay)
		notes := h.putHistory("notes.txt")
		recent := h.putHistory(time.Now().Format("2006-01-02") + ".jsonl")
		require.Equal(t, cli.ExitOK, h.run(args...), args[0])
		require.NoFileExists(t, old, args[0])
		require.FileExists(t, notes)
		require.FileExists(t, recent)
	}
}

func TestVersionDoesNotPrune(t *testing.T) {
	h := newHarness(t)
	old := h.putHistory(oldDay)
	require.Equal(t, cli.ExitOK, h.run("version"))
	require.Zero(t, h.engines)
	require.FileExists(t, old)
}

func TestPruneUsesConfiguredDays(t *testing.T) {
	h := newHarness(t)
	h.putHistory(time.Now().AddDate(0, 0, -10).Format("2006-01-02") + ".jsonl")
	require.NoError(t, h.st.SaveConfig(configDays(30)))
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Len(t, historyFiles(t, h), 1, "kept under 30 days")

	require.NoError(t, h.st.SaveConfig(configDays(5)))
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Empty(t, historyFiles(t, h), "removed under 5 days")

	h.putHistory(oldDay)
	require.NoError(t, h.st.SaveConfig(configDays(0)))
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Len(t, historyFiles(t, h), 1, "0 keeps everything")
}

func TestPruneFailuresAreLoggedNotFatal(t *testing.T) {
	h := newHarness(t)
	require.NoError(t, os.WriteFile(filepath.Join(h.root, "config.yaml"), []byte("not: [valid"), 0o600))
	old := h.putHistory(oldDay)
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Contains(t, h.logs.String(), "level=WARN")
	require.FileExists(t, old, "nothing is pruned without a readable config")
	require.Empty(t, h.err.String())

	h = newHarness(t)
	h.dropHistoryDir()
	require.NoError(t, os.WriteFile(filepath.Join(h.root, "history"), nil, 0o600))
	require.Equal(t, cli.ExitOK, h.run("list"))
	require.Contains(t, h.logs.String(), "level=WARN")
	require.Empty(t, h.err.String())
}

func configDays(n int) store.Config { return store.Config{HistoryDays: n} }

func historyFiles(t *testing.T, h *harness) []os.DirEntry {
	t.Helper()
	es, err := os.ReadDir(filepath.Join(h.root, "history"))
	require.NoError(t, err)
	return es
}
