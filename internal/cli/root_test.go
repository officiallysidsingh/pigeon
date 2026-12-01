package cli_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
)

// TestRootHoldsTheCommandsExecuteRuns checks the command tree that Root
// returns is the one Execute runs: the three commands and the two
// persistent flags.
func TestRootHoldsTheCommandsExecuteRuns(t *testing.T) {
	root := cli.Root(cli.Deps{})
	require.Equal(t, "pigeon", root.Name())
	var names []string
	for _, c := range root.Commands() {
		names = append(names, c.Name())
	}
	require.ElementsMatch(t, []string{"run", "list", "version"}, names)
	require.NotNil(t, root.PersistentFlags().Lookup("home"))
	require.NotNil(t, root.PersistentFlags().Lookup("debug"))
}
