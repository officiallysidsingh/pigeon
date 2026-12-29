package tui

import (
	"context"
	"errors"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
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
	// Shift moves the request or folder at ref one place up (-1) or down
	// (1) in the running order, and reports false when it is at that end.
	Shift(ref store.Ref, by int) (bool, error)
	Delete(ref store.Ref) error
	Config() (store.Config, error)
	SaveConfig(c store.Config) error
	// AuthSource says where the auth the request at ref would inherit is
	// set: a folder or the collection, or nowhere.
	AuthSource(ref store.Ref) (store.AuthSource, error)
	// Send sends the saved request at ref with the variables of the
	// environment env, which may be empty, and records it in the history.
	// An error means nothing was sent.
	Send(ctx context.Context, ref store.Ref, env string) (core.Result, error)
	// Sent is the saved request at ref as a send with env sends it: its
	// variables resolved and every secret replaced by ***; or as it is
	// saved when it cannot be resolved, and empty when it cannot be read.
	// It is what a failure is explained with.
	Sent(ref store.Ref, env string) core.Request
	// Catalog discovers the services of the server the saved gRPC request
	// at ref calls, with the variables of env, from the cache when it can.
	Catalog(ctx context.Context, ref store.Ref, env string) (*rpc.Catalog, error)
	// ForgetCatalog drops the cached discovery of the saved gRPC request
	// at ref, so that the next Catalog asks again.
	ForgetCatalog(ref store.Ref, env string) error
	// MethodOf discovers the method the saved gRPC request at ref calls,
	// with the variables of env, from the cache when it can.
	MethodOf(ctx context.Context, ref store.Ref, env string) (rpc.Method, error)
	// RecordFailure puts the gRPC request at ref, which could not be sent
	// because err stopped it in discovery, in the history as a call that did
	// not complete. A request that cannot be prepared is not recorded.
	RecordFailure(ref store.Ref, env string, err error) error
	// OpenStream opens a stream of the saved gRPC request at ref, which
	// calls a streaming method, with the variables of env. An error means
	// nothing was opened.
	OpenStream(ctx context.Context, ref store.Ref, env string) (Stream, error)
	// Environments lists the names of the environments, in the store's
	// order.
	Environments() ([]string, error)
	// LoadEnvironment reads the environment called name.
	LoadEnvironment(name string) (core.Environment, error)
	// SaveEnvironment writes e in place of the environment called old: old
	// empty creates it, and a changed name renames it, never replacing
	// another. When config.yaml names old, it names e afterwards.
	SaveEnvironment(old string, e core.Environment) error
	// KeepVariable writes v, taken from a response, to the environment
	// called env: in the place of its variable of that name, which stays
	// secret if it was, or as a new one. Unlike a change made by hand it
	// leaves the values captured as they are.
	KeepVariable(env string, v core.Variable) error
	// DeleteEnvironment removes the environment called name; when
	// config.yaml names it, it names none afterwards.
	DeleteEnvironment(name string) error
	// Resolver reads what resolving the request at ref with the
	// environment env takes, so that the variables with no value can be
	// worked out, without the disk, for the request as edited.
	Resolver(ref store.Ref, env string) (engine.Resolver, error)
	// History lists up to limit history entries, newest first. With a
	// store.HistorySkipped error the entries are those of the days that
	// could be read.
	History(limit int) ([]core.HistoryEntry, error)
	// HistoryEntry reads the entry with id; one that is not there is
	// store.ErrNotFound.
	HistoryEntry(id string) (core.HistoryEntry, error)
	// HistoryCount is how many entries the history holds.
	HistoryCount() (int, error)
	// CollectionHistoryCount is how many of them were sent from the
	// collection at ref, which deleting it deletes.
	CollectionHistoryCount(ref store.Ref) (int, error)
	// DeleteHistoryEntry deletes the entry with id; one already gone is
	// no error.
	DeleteHistoryEntry(id string) error
	// ClearHistory deletes every entry.
	ClearHistory() error
	LoadCollection(ref store.Ref) (core.Collection, error)
	SaveCollection(ref store.Ref, c core.Collection) error
	LoadFolder(ref store.Ref) (core.Folder, error)
	SaveFolder(ref store.Ref, f core.Folder) error
	// Plan lists what a run of the collection or folder at ref sends. The
	// error names the first file that cannot be read.
	Plan(ref store.Ref) (engine.Plan, error)
	// ReadData reads the data file at path.
	ReadData(path string) ([]engine.Row, error)
	// StartRun runs plan until its end, or until ctx is cancelled, whether
	// or not anyone asks for the results.
	StartRun(ctx context.Context, plan engine.Plan, o engine.RunOptions) Running
}

// storeBackend is a Backend over the engine and its store.
type storeBackend struct {
	*store.Store
	engine *engine.Engine
}

// NewBackend returns a Backend that works on e's workspace and sends with
// e.
func NewBackend(e *engine.Engine) Backend { return storeBackend{e.Store, e} }

// fileProblem is the error of a file that could not be read, in the words
// the command line uses for it: the file below the workspace, the line and
// the problem. It keeps the error it stands for.
type fileProblem struct {
	text string
	err  error
}

func (e *fileProblem) Error() string { return e.text }
func (e *fileProblem) Unwrap() error { return e.err }

// plain is err in the words of the command line when it is a file that
// could not be read, and err as it is otherwise.
func (b storeBackend) plain(err error) error {
	var file *store.FileError
	if errors.As(err, &file) {
		return &fileProblem{text: b.Where(file), err: err}
	}
	return err
}

// Environments lists the names of the environments.
func (b storeBackend) Environments() ([]string, error) {
	names, err := b.Store.Environments()
	return names, b.plain(err)
}

// Config reads config.yaml.
func (b storeBackend) Config() (store.Config, error) {
	c, err := b.LoadConfig()
	return c, b.plain(err)
}

// LoadRequest reads the request at ref.
func (b storeBackend) LoadRequest(ref store.Ref) (core.Request, error) {
	r, err := b.Store.LoadRequest(ref)
	return r, b.plain(err)
}

// LoadCollection reads the collection at ref.
func (b storeBackend) LoadCollection(ref store.Ref) (core.Collection, error) {
	c, err := b.Store.LoadCollection(ref)
	return c, b.plain(err)
}

// LoadFolder reads the folder at ref.
func (b storeBackend) LoadFolder(ref store.Ref) (core.Folder, error) {
	f, err := b.Store.LoadFolder(ref)
	return f, b.plain(err)
}

// LoadEnvironment reads the environment called name.
func (b storeBackend) LoadEnvironment(name string) (core.Environment, error) {
	e, err := b.Store.LoadEnvironment(name)
	return e, b.plain(err)
}

// Tree reads the workspace's tree; a file of it that cannot be read is the
// error of its node.
func (b storeBackend) Tree() ([]store.Node, error) {
	nodes, err := b.Store.Tree()
	b.plainNodes(nodes)
	return nodes, b.plain(err)
}

// plainNodes words the error of every node of nodes and below.
func (b storeBackend) plainNodes(nodes []store.Node) {
	for i := range nodes {
		nodes[i].Err = b.plain(nodes[i].Err)
		b.plainNodes(nodes[i].Children)
	}
}

// AuthSource asks the store where the auth ref would inherit is set.
func (b storeBackend) AuthSource(ref store.Ref) (store.AuthSource, error) {
	src, err := b.AuthSourceAbove(ref)
	return src, b.plain(err)
}

// SaveEnvironment writes e in place of the environment called old, in one
// step of the store. A value captured under the name of a variable that
// changed is forgotten, or it would hide the change, and all of them are
// when the environment was renamed.
func (b storeBackend) SaveEnvironment(old string, e core.Environment) error {
	was, _ := b.Store.LoadEnvironment(old) // none for a new one
	if err := b.RenameEnvironment(old, e); err != nil {
		return err
	}
	if was.Name != e.Name {
		b.engine.ForgetEnvironment(e.Name)
		if was.Name != "" { // which would be what was captured with none
			b.engine.ForgetEnvironment(was.Name)
		}
		return nil
	}
	if names := changedNames(was.Variables, e.Variables); len(names) > 0 {
		b.engine.ForgetEnvironment(e.Name, names...)
	}
	return nil
}

// KeepVariable writes v to the environment called env.
func (b storeBackend) KeepVariable(env string, v core.Variable) error {
	e, err := b.LoadEnvironment(env)
	if err != nil {
		return err
	}
	e.Variables = withVariable(e.Variables, v)
	return b.Store.SaveEnvironment(e)
}

// DeleteEnvironment removes the environment called name, and forgets what
// was captured with it.
func (b storeBackend) DeleteEnvironment(name string) error {
	b.engine.ForgetEnvironment(name)
	return b.Store.DeleteEnvironment(name)
}

// SaveCollection writes the settings of the collection at ref. A value
// captured under the name of a variable that changed is forgotten.
func (b storeBackend) SaveCollection(ref store.Ref, c core.Collection) error {
	was, _ := b.Store.LoadCollection(ref) // all of its variables are new when it cannot be read
	if err := b.Store.SaveCollection(ref, c); err != nil {
		return err
	}
	if names := changedNames(was.Variables, c.Variables); len(names) > 0 {
		b.engine.ForgetCollection(ref, names...)
	}
	return nil
}

// Rename names what is at ref. What was captured in a collection is
// forgotten.
func (b storeBackend) Rename(ref store.Ref, name string) (store.Ref, error) {
	to, err := b.Store.Rename(ref, name)
	if err == nil {
		b.engine.ForgetCollection(ref) // of a folder or a request there is nothing
	}
	return to, err
}

// Shift moves the request or folder at ref in the running order.
func (b storeBackend) Shift(ref store.Ref, by int) (bool, error) {
	moved, err := b.Store.Shift(ref, by)
	return moved, b.plain(err)
}

// Resolver asks the engine for what resolving the request at ref takes.
func (b storeBackend) Resolver(ref store.Ref, env string) (engine.Resolver, error) {
	r, err := b.engine.Resolver(ref, env)
	return r, b.plain(err)
}

// Send sends the request at ref through the engine, which records it.
func (b storeBackend) Send(ctx context.Context, ref store.Ref, env string) (core.Result, error) {
	_, res, err := b.engine.Send(ctx, engine.SendOptions{Ref: ref, Env: env})
	return res, b.plain(err)
}

// Sent prepares the request at ref and replaces its secrets.
func (b storeBackend) Sent(ref store.Ref, env string) core.Request {
	p, err := b.engine.Prepare(engine.SendOptions{Ref: ref, Env: env})
	if err != nil {
		return p.Saved
	}
	return core.NewRedactor(p.Resolved.Secrets).Request(p.Resolved.Request)
}

// Catalog prepares the request at ref and discovers its server's services.
func (b storeBackend) Catalog(ctx context.Context, ref store.Ref, env string) (*rpc.Catalog, error) {
	p, err := b.engine.Prepare(engine.SendOptions{Ref: ref, Env: env})
	if err != nil {
		return nil, b.plain(err)
	}
	return b.engine.Catalog(ctx, p)
}

// ForgetCatalog prepares the request at ref and forgets its discovery.
func (b storeBackend) ForgetCatalog(ref store.Ref, env string) error {
	p, err := b.engine.Prepare(engine.SendOptions{Ref: ref, Env: env})
	if err != nil {
		return b.plain(err)
	}
	return b.engine.Forget(p)
}

// MethodOf prepares the request at ref and discovers the method it calls.
func (b storeBackend) MethodOf(ctx context.Context, ref store.Ref, env string) (rpc.Method, error) {
	p, err := b.engine.Prepare(engine.SendOptions{Ref: ref, Env: env})
	if err != nil {
		return rpc.Method{}, b.plain(err)
	}
	return b.engine.Method(ctx, p)
}

// RecordFailure records the failure err of the gRPC request at ref as the
// engine records any call that did not complete.
func (b storeBackend) RecordFailure(ref store.Ref, env string, err error) error {
	p, perr := b.engine.Prepare(engine.SendOptions{Ref: ref, Env: env})
	if perr != nil {
		return b.plain(perr)
	}
	return b.engine.Record(p, p.NotCompleted(err), nil)
}

// Delete removes what is at ref. A collection takes its history with it, and
// what was captured in it.
func (b storeBackend) Delete(ref store.Ref) error {
	b.engine.ForgetCollection(ref)
	return b.plain(b.Store.Delete(ref))
}

// History lists the history, with a day that cannot be read worded as the
// command line words it.
func (b storeBackend) History(limit int) ([]core.HistoryEntry, error) {
	entries, err := b.Store.History(limit)
	return entries, b.plain(err)
}

// HistoryEntry reads the entry with id.
func (b storeBackend) HistoryEntry(id string) (core.HistoryEntry, error) {
	e, err := b.Store.HistoryEntry(id)
	return e, b.plain(err)
}

// HistoryCount counts the history.
func (b storeBackend) HistoryCount() (int, error) {
	n, err := b.Store.HistoryCount()
	return n, b.plain(err)
}

// CollectionHistoryCount counts the history of the collection at ref.
func (b storeBackend) CollectionHistoryCount(ref store.Ref) (int, error) {
	n, err := b.Store.CollectionHistoryCount(ref)
	return n, b.plain(err)
}

// DeleteHistoryEntry deletes the entry with id.
func (b storeBackend) DeleteHistoryEntry(id string) error {
	return b.plain(b.Store.DeleteHistoryEntry(id))
}

// ClearHistory deletes every entry.
func (b storeBackend) ClearHistory() error { return b.plain(b.Store.ClearHistory()) }

// OpenStream opens a stream of the request at ref through the engine. One
// that was prepared and then could not be opened is recorded as a call
// that did not complete.
func (b storeBackend) OpenStream(ctx context.Context, ref store.Ref, env string) (Stream, error) {
	p, s, err := b.engine.OpenStream(ctx, engine.SendOptions{Ref: ref, Env: env})
	if err != nil {
		_ = b.RecordFailure(ref, env, err)
		return nil, b.plain(err)
	}
	return engineStream{Session: s, engine: b.engine, prepared: p}, nil
}

// engineStream is an engine session with the send it opened, which Record
// gives to the engine.
type engineStream struct {
	engine.Session
	engine   *engine.Engine
	prepared engine.Prepared
}

// Record appends the stream to the history.
func (s engineStream) Record(result core.Result, messages []core.StreamMessage) error {
	return s.engine.Record(s.prepared, result, messages)
}
