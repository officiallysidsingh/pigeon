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
		Long: `Print the reference of every saved request, one per line.

A reference is the request's path below collections/, without .yaml. It is
what pigeon run takes.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			e, err := a.engine()
			if err != nil {
				return err
			}
			tree, err := e.Store.Tree()
			if err != nil {
				return usageErr("%s", describe(e.Store, err))
			}
			listNodes(a.d.Stdout, a.d.Stderr, e.Store, tree)
			return nil
		},
	}
}

// listNodes prints the ref of every request, depth first, and reports every
// broken file of the workspace st on errw.
func listNodes(out, errw io.Writer, st *store.Store, nodes []store.Node) {
	for _, n := range nodes {
		if n.Err != nil {
			fmt.Fprintf(errw, "pigeon: %s\n", describe(st, n.Err))
		}
		switch {
		case n.Type != store.NodeRequest:
			listNodes(out, errw, st, n.Children)
		case n.Err == nil:
			fmt.Fprintln(out, n.Ref)
		}
	}
}
