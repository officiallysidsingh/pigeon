package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// configMsg carries config.yaml, read at start-up.
type configMsg struct {
	cfg store.Config
	err error
}

// errMsg reports a backend call that failed and changed nothing.
type errMsg struct{ err error }

// loadConfig reads the configuration.
func loadConfig(b Backend) tea.Cmd {
	return func() tea.Msg {
		c, err := b.Config()
		return configMsg{cfg: c, err: err}
	}
}

// friendly is the text the footer shows for err.
func friendly(err error) string {
	switch {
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
// it, and when open is also set the request is opened.
type treeMsg struct {
	nodes []store.Node
	err   error
	sel   store.Ref
	open  bool
}

// openedMsg carries a request loaded to be shown.
type openedMsg struct {
	ref store.Ref
	req core.Request
	err error
}

// reload reads the tree, for selecting sel afterwards.
func reload(b Backend, sel store.Ref, open bool) tea.Msg {
	nodes, err := b.Tree()
	return treeMsg{nodes: nodes, err: err, sel: sel, open: open}
}

// loadTree reads the tree.
func loadTree(b Backend) tea.Cmd {
	return func() tea.Msg { return reload(b, "", false) }
}

// openRequest loads the request at ref.
func openRequest(b Backend, ref store.Ref) tea.Cmd {
	return func() tea.Msg {
		r, err := b.LoadRequest(ref)
		return openedMsg{ref: ref, req: r, err: err}
	}
}
