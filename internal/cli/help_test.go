package cli_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
)

// help is what args print on standard output, which must succeed.
func help(t *testing.T, args ...string) string {
	t.Helper()
	h := newHarness(t)
	require.Equal(t, cli.ExitOK, h.run(args...), h.err.String())
	require.Empty(t, h.err.String())
	require.Zero(t, h.engines, "help does not open the workspace")
	return h.out.String()
}

func TestRootHelpSaysHowToOpenTheInterface(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"help"}, {}} {
		out := help(t, args...)
		require.Contains(t, out, "Run pigeon with no command to open the interface.")
		require.Contains(t, out, "--home dir ")
		require.NotContains(t, out, "--home string")
	}
}

func TestRunHelpHasExamplesAndExitCodes(t *testing.T) {
	out := help(t, "run", "--help")
	require.Contains(t, out, "Usage:\n  pigeon run <request or folder> [flags]\n")
	require.Contains(t, out, "<request> is the request's path below collections/, without .yaml, as printed\nby pigeon list.")
	require.Contains(t, out, "Examples:\n"+
		"  pigeon run demo/hello\n"+
		"  pigeon run demo/hello --env staging --var id=42\n"+
		"  pigeon run demo/hello -o json | jq .status\n")

	require.Contains(t, out, "--var name=value ")
	require.Contains(t, out, "--env name ")
	require.Regexp(t, `-o, --output mode +output mode: body, full or json \(default "body"\)`, out)
	require.NotContains(t, out, "stringArray")
	require.NotContains(t, out, " string ")

	block := "Exit codes:\n"
	for _, c := range cli.ExitCodes {
		block += fmt.Sprintf("  %d  %s\n", c.Code, c.Meaning)
	}
	require.True(t, strings.HasSuffix(out, "\n\n"+block), "the exit codes end the help:\n%s", out)
}

func TestExitCodesTableHasEveryCodeOnceInOrder(t *testing.T) {
	var codes []int
	for _, c := range cli.ExitCodes {
		codes = append(codes, c.Code)
		require.NotEmpty(t, c.Meaning)
	}
	require.Equal(t, []int{cli.ExitOK, cli.ExitFailed, cli.ExitUsage, cli.ExitTransport}, codes)
}

func TestRunHelpSaysWhereMessagesComeFrom(t *testing.T) {
	require.Contains(t, help(t, "run", "--help"), "A client-streaming or bidirectional gRPC method is sent the messages listed in\n"+
		"the request's file or, without a list, those read from standard input, one JSON\n"+
		"object per line. A run never reads standard input: it skips such a request when\n"+
		"it has no list.\n")
}

func TestListHelpSaysWhatAReferenceIs(t *testing.T) {
	out := help(t, "list", "--help")
	require.Contains(t, out, "pigeon run")
	require.Contains(t, out, "Usage:\n  pigeon list [flags]\n")
}

func TestEveryHelpScreenFitsIn80Columns(t *testing.T) {
	for _, args := range [][]string{
		{"--help"}, {"run", "--help"}, {"list", "--help"}, {"version", "--help"}, {"completion", "--help"},
	} {
		for _, line := range strings.Split(help(t, args...), "\n") {
			require.LessOrEqual(t, utf8.RuneCountInString(line), 80, "%v: %q", args, line)
		}
	}
}

// complete is what the shell is offered for the words typed after
// "pigeon", the last being the one under the cursor: the candidates, one
// per line, then ":4", cobra's sign that file names are not to be offered.
func (h *harness) complete(words ...string) string {
	h.t.Helper()
	h.out.Reset()
	h.err.Reset()
	require.Equal(h.t, cli.ExitOK, h.run(append([]string{"__complete"}, words...)...), h.err.String())
	require.Contains(h.t, h.err.String(), "ShellCompDirectiveNoFileComp")
	require.Zero(h.t, h.engines, "completing opens no engine: nothing is created or pruned")
	return h.out.String()
}

func TestCompleteRequestRefs(t *testing.T) {
	h := newHarness(t)
	h.addRequest("Get ok", "https://example.test/")
	folder, err := h.st.CreateFolder("demo", "admin")
	require.NoError(t, err)
	_, err = h.st.CreateRequest(folder, core.NewREST("cancel"))
	require.NoError(t, err)
	h.putFile("collections/demo/broken.yaml", "not: [valid")
	h.putFile("collections/demo/a\tb.yaml", "version: 1\nname: tab\nkind: rest\nrest: {method: GET, url: x}\n")

	const all = "demo\ndemo/admin\ndemo/admin/cancel\ndemo/get\ndemo/get-ok\n:4\n"
	require.Equal(t, all, h.complete("--home", h.root, "run", ""))
	require.Equal(t, "demo/get\ndemo/get-ok\n:4\n", h.complete("--home", h.root, "run", "demo/g"))
	require.Equal(t, ":4\n", h.complete("--home", h.root, "run", "nope"))
	require.Equal(t, ":4\n", h.complete("--home", h.root, "run", "demo/get", ""), "run takes one request")

	h.env["PIGEON_HOME"] = h.root
	require.Equal(t, all, h.complete("run", ""))
	h.env["PIGEON_HOME"] = filepath.Join(h.root, "elsewhere")
	require.Equal(t, all, h.complete("run", "--home", h.root, ""), "the flag wins, as it does for run")
}

func TestCompleteEnvNames(t *testing.T) {
	h := newHarness(t)
	h.addEnvironments("staging", "local", "Production EU")
	h.putFile("environments/broken.yaml", "not: [valid")
	h.putFile("environments/odd.yaml", "version: 1\nname: \"a\\tb\"\n")

	require.Equal(t, "local\nProduction EU\nstaging\n:4\n", h.complete("--home", h.root, "run", "demo/get", "--env", ""))
	require.Equal(t, "staging\n:4\n", h.complete("--home", h.root, "run", "--env", "st"))
	require.Equal(t, "staging\n:4\n", h.complete("--home", h.root, "run", "--env=st"))
	require.Equal(t, ":4\n", h.complete("--home", h.root, "run", "--env", "zz"))
}

func TestCompleteOutputModes(t *testing.T) {
	h := newHarness(t)
	require.Equal(t, "body\nfull\njson\n:4\n", h.complete("run", "demo/get", "-o", ""))
	require.Equal(t, "full\n:4\n", h.complete("run", "demo/get", "--output", "f"))
}

func TestCompletionOfAWorkspaceThatIsNotThereCreatesNothing(t *testing.T) {
	h := newHarness(t)
	base := t.TempDir()
	missing := filepath.Join(base, "none")
	for _, words := range [][]string{
		{"--home", missing, "run", ""},
		{"--home", missing, "run", "demo/get", "--env", ""},
	} {
		require.Equal(t, ":4\n", h.complete(words...))
		entries, err := os.ReadDir(base)
		require.NoError(t, err)
		require.Empty(t, entries, "%v made something", words)
	}

	// a directory that is not a workspace is left as it was
	require.Equal(t, ":4\n", h.complete("--home", base, "run", ""))
	require.Equal(t, ":4\n", h.complete("--home", base, "run", "--env", ""))
	entries, err := os.ReadDir(base)
	require.NoError(t, err)
	require.Empty(t, entries)

	// the default workspace, where the home directory has none
	require.Equal(t, ":4\n", h.complete("run", ""))
	require.NoDirExists(t, "/nonexistent-home")

	// no home directory at all
	h.homeErr = os.ErrNotExist
	require.Equal(t, ":4\n", h.complete("run", ""))
	require.Equal(t, ":4\n", h.complete("run", "--env", ""))
}
