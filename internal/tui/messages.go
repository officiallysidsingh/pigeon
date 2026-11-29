package tui

import (
	"errors"

	tea "charm.land/bubbletea/v2"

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
