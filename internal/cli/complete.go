package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// completer offers a shell the words that may stand where the cursor is.
type completer = func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective)

// completeFrom offers what list reads from the workspace the flags and
// environment point at, for the first argument only when firstOnly is set.
// The workspace is only read: one that does not exist is not created, and
// one that cannot be read offers nothing, silently. File names are never
// offered.
func (a *app) completeFrom(list func(*store.Store) []string, firstOnly bool) completer {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if firstOnly && len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		root, err := store.ResolveRoot(a.home, a.d.Getenv, a.d.HomeDir)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		st, err := store.OpenExisting(root)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return offer(list(st), toComplete)
	}
}

// offer offers the names that start with what is typed so far, and never
// file names. A name with a control character cannot be handed to a shell
// and is left out.
func offer(names []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	var out []string
	for _, name := range names {
		if strings.HasPrefix(name, toComplete) && clean(name) == name {
			out = append(out, name)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// requestRefs is the reference of every request of the workspace that
// loads, as pigeon list prints them.
func requestRefs(st *store.Store) []string {
	tree, _ := st.Tree() // nothing to read: nothing to offer
	var out []string
	for _, r := range requests(tree) {
		out = append(out, string(r.ref))
	}
	return out
}

// environmentNames is the name of every environment of the workspace.
func environmentNames(st *store.Store) []string {
	names, _ := st.Environments() // nothing to read: nothing to offer
	return names
}
