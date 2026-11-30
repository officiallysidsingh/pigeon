package tui

import (
	"path"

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
	// AuthSource says where the auth a request inherits comes from: kind
	// is collection or folder, and name its name, with typ the auth it
	// sets; kind is empty when nothing above the request sets auth.
	AuthSource(ref store.Ref) (kind, name string, typ core.AuthType, err error)
	// later tasks add Send, OpenStream, Discover, environments and history
}

// storeBackend is a Backend over the engine's store.
type storeBackend struct{ *store.Store }

// NewBackend returns a Backend that works on e's workspace.
func NewBackend(e *engine.Engine) Backend { return storeBackend{e.Store} }

// Config reads config.yaml.
func (b storeBackend) Config() (store.Config, error) { return b.LoadConfig() }

// AuthSource finds the first collection or folder above ref that sets
// auth, from the request's auth chain.
func (b storeBackend) AuthSource(ref store.Ref) (kind, name string, typ core.AuthType, err error) {
	chain, err := b.AuthChain(ref)
	if err != nil {
		return "", "", "", err
	}
	for i := 1; i < len(chain); i++ {
		if chain[i].Type == core.AuthInherit {
			continue
		}
		above := store.Ref(path.Dir(string(ref)))
		for range i - 1 {
			above = store.Ref(path.Dir(string(above)))
		}
		if i == len(chain)-1 {
			// AuthChain has just read it
			c, _ := b.LoadCollection(above)
			return "collection", c.Name, chain[i].Type, nil
		}
		f, _ := b.LoadFolder(above)
		return "folder", f.Name, chain[i].Type, nil
	}
	return "", "", "", nil
}
