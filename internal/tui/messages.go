package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// configMsg carries config.yaml, read at start-up. When it names an
// environment, active is the name of the one the store finds for it, as
// a send would, and is empty when there is none; namesErr is why the
// environments could not be listed.
type configMsg struct {
	cfg      store.Config
	err      error
	active   string
	namesErr error
}

// errMsg reports a backend call that failed and changed nothing. change
// marks the failure of a change to the workspace.
type errMsg struct {
	err    error
	change bool
	// retry is the prompt the change was asked for, which opens again, with
	// what was typed, when the change fails because the name is taken.
	retry dialog
}

// loadConfig reads the configuration and, when it names an environment,
// checks that the environments can be listed and asks the store which one
// it names: by its name or, failing that, by its file name.
func loadConfig(b Backend) tea.Cmd {
	return func() tea.Msg {
		c, err := b.Config()
		if err != nil || c.Environment == "" {
			return configMsg{cfg: c, err: err}
		}
		msg := configMsg{cfg: c}
		if _, msg.namesErr = b.Environments(); msg.namesErr != nil {
			return msg
		}
		if e, err := b.LoadEnvironment(c.Environment); err == nil {
			msg.active = e.Name
		}
		return msg
	}
}

// friendly is the text the footer shows for err.
func friendly(err error) string {
	var (
		taken   *store.TakenError
		missing *core.MissingVariablesError
		invalid *core.ValidationError
	)
	switch {
	case errors.As(err, &invalid):
		return problems(invalid)
	case errors.As(err, &missing):
		return sentence(noValueFor(missing.Names))
	case errors.Is(err, errIterations), errors.Is(err, errNothingToSend):
		return sentence(err.Error())
	case errors.Is(err, errTimeout):
		return notADuration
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
// rename or move; fresh marks sel as a request just created; note is what
// the footer says of the change, until the next key.
type treeMsg struct {
	fresh  bool
	note   string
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
