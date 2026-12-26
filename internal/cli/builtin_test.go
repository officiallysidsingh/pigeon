package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestRunBuiltinVariables(t *testing.T) {
	h := newHarness(t)
	r := core.NewREST("id")
	r.REST.URL = "https://example.test/{{$uuid}}?again={{$uuid}}&other={{$other}}"
	_, err := h.st.CreateRequest("demo", r)
	require.NoError(t, err)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/id"))
	require.Regexp(t, `^https://example\.test/([0-9a-f-]{36})\?again=[0-9a-f-]{36}&other=\{\{\$other\}\}$`, h.sender.got.REST.URL)
	first := h.sender.got.REST.URL
	require.Equal(t, first[21:57], first[64:100], "one value in a send")
	require.Equal(t, cli.ExitOK, h.run("run", "demo/id"))
	require.NotEqual(t, first, h.sender.got.REST.URL)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/id", "--var", "$uuid=mine"))
	require.Equal(t, "https://example.test/mine?again=mine&other={{$other}}", h.sender.got.REST.URL)
}

// TestRunBuiltinVariablesGRPC compares what the server echoed with the value
// of the same send, and uses one in the only message of a stream.
func TestRunBuiltinVariablesGRPC(t *testing.T) {
	h := streamHarness(t, "Echo", `{"text":"{{$uuid}}"}`)
	r, err := h.st.LoadRequest("demo/echo")
	require.NoError(t, err)
	r.Expect = []core.Check{{Subject: core.SubjectMessage, Where: "$.text", Which: core.WhichLast, Condition: core.CondEquals, Value: "{{$uuid}}", Enabled: true}}
	require.NoError(t, h.st.SaveRequest("demo/echo", r))
	require.Equal(t, cli.ExitOK, h.run("run", "demo/echo"), h.err.String())
	require.NotContains(t, h.out.String(), "$uuid")

	h = streamHarness(t, "Count", `{"n":{{$randomInt}}}`)
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count", "--var", "$randomInt=2"), h.err.String())
	require.Equal(t, "{\"number\":1}\n{\"number\":2}\n", h.out.String())
}
