package tui

import (
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// Backend is everything the interface asks of the workspace. The interface
// calls it only from commands, never from Update or View.
type Backend interface {
	Tree() ([]store.Node, error)
	LoadRequest(ref store.Ref) (core.Request, error)
	SaveRequest(ref store.Ref, r core.Request) error
	CreateRequest(parent store.Ref, r core.Request) (store.Ref, error)
	CreateCollection(name string) (store.Ref, error)
	CreateFolder(parent store.Ref, name string) (store.Ref, error)
	Rename(ref store.Ref, name string) (store.Ref, error)
	Move(ref, parent store.Ref) (store.Ref, error)
	Duplicate(ref store.Ref) (store.Ref, error)
	Delete(ref store.Ref) error
	Config() (store.Config, error)
	SaveConfig(c store.Config) error
	// later tasks add Send, OpenStream, Discover, environments and history
}

// storeBackend is a Backend over the engine's store.
type storeBackend struct{ *store.Store }

// NewBackend returns a Backend that works on e's workspace.
func NewBackend(e *engine.Engine) Backend { return storeBackend{e.Store} }

// Config reads config.yaml.
func (b storeBackend) Config() (store.Config, error) { return b.LoadConfig() }
