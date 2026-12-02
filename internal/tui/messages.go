package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// configMsg carries config.yaml, read at start-up, with the names of the
// environments when it names one.
type configMsg struct {
	cfg      store.Config
	err      error
	names    []string
	namesErr error
}

// errMsg reports a backend call that failed and changed nothing. change
// marks the failure of a change to the workspace.
type errMsg struct {
	err    error
	change bool
}

// loadConfig reads the configuration and, when it names an environment,
// lists the environments.
func loadConfig(b Backend) tea.Cmd {
	return func() tea.Msg {
		c, err := b.Config()
		if err != nil || c.Environment == "" {
			return configMsg{cfg: c, err: err}
		}
		names, err := b.Environments()
		return configMsg{cfg: c, names: names, namesErr: err}
	}
}

// friendly is the text the footer shows for err.
func friendly(err error) string {
	var taken *store.TakenError
	switch {
	case errors.As(err, &taken):
		return `"` + clean(taken.Name) + `" already exists here`
	case errors.Is(err, store.ErrExists):
		return "something with that name already exists here"
	case errors.Is(err, store.ErrReservedName):
		return "that name is reserved"
	case errors.Is(err, store.ErrInvalidRef):
		return "that name cannot be used"
	}
	return clean(err.Error())
}

// treeMsg carries the workspace tree. When sel is set the sidebar selects
// it, and when open is also set the request is opened. gen orders trees:
// an older one than the last shown is dropped. change marks the tree read
// after a change to the workspace; from is what sel was called before a
// rename or move.
type treeMsg struct {
	nodes  []store.Node
	err    error
	sel    store.Ref
	from   store.Ref
	open   bool
	gen    int
	change bool
}

// openedMsg carries a request loaded to be shown.
type openedMsg struct {
	ref store.Ref
	req core.Request
	err error
	gen int
}

// reload reads the tree, for selecting sel afterwards.
func reload(b Backend, sel store.Ref, open bool, gen int) treeMsg {
	nodes, err := b.Tree()
	return treeMsg{nodes: nodes, err: err, sel: sel, open: open, gen: gen}
}

// loadTree reads the tree.
func loadTree(b Backend) tea.Cmd {
	return func() tea.Msg { return reload(b, "", false, 0) }
}

// openRequest loads the request at ref, as load number gen.
func openRequest(b Backend, ref store.Ref, gen int) tea.Cmd {
	return func() tea.Msg {
		r, err := b.LoadRequest(ref)
		return openedMsg{ref: ref, req: r, err: err, gen: gen}
	}
}
