package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func (a *app) listCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List every saved request",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			e, err := a.engine()
			if err != nil {
				return err
			}
			tree, err := e.Store.Tree()
			if err != nil {
				return usageErr("%v", err)
			}
			listNodes(a.d.Stdout, a.d.Stderr, tree)
			return nil
		},
	}
}

// listNodes prints the ref of every request, depth first, and reports every
// broken file on errw.
func listNodes(out, errw io.Writer, nodes []store.Node) {
	for _, n := range nodes {
		if n.Err != nil {
			fmt.Fprintf(errw, "pigeon: %v\n", n.Err)
		}
		switch {
		case n.Type != store.NodeRequest:
			listNodes(out, errw, n.Children)
		case n.Err == nil:
			fmt.Fprintln(out, n.Ref)
		}
	}
}
