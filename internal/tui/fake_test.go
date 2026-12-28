package tui

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// fakeBackend is an in-memory workspace. Methods named in fail return that
// error instead of doing anything.
type fakeBackend struct {
	mu    sync.Mutex
	nodes []store.Node
	reqs  map[store.Ref]core.Request
	cfg   store.Config
	fail  map[string]error
	calls []string
	// dupName names a duplicate; nil adds " copy".
	dupName func(string) string
	// sources says where each request's inherited auth comes from.
	sources map[store.Ref]store.AuthSource
	// result and sendErr are what Send returns; sendHook, when set, is
	// called instead.
	result   core.Result
	sendErr  error
	sendHook func(ctx context.Context) (core.Result, error)
	// captured are the values the engine holds, for every request.
	captured []core.Variable
	// sent, when set, is the request as Sent says it was sent.
	sent *core.Request
	// catalog and catalogErr are what Catalog returns; catalogHook, when
	// set, is called instead.
	catalog     *rpc.Catalog
	catalogErr  error
	catalogHook func(ctx context.Context) (*rpc.Catalog, error)
	// method and methodErr are what MethodOf returns; methodHook, when set,
	// is called instead.
	method     rpc.Method
	methodErr  error
	methodHook func(ctx context.Context) (rpc.Method, error)
	// stream and openErr are what OpenStream returns; openHook, when set,
	// is called instead.
	stream   *fakeStream
	openErr  error
	openHook func(ctx context.Context) (Stream, error)
	// envs are the environments, in the store's order.
	envs []core.Environment
	// collections and folders are the settings saved for each; one not
	// saved has its name and inherits.
	collections map[store.Ref]core.Collection
	folders     map[store.Ref]core.Folder
	// history is what History returns, newest first.
	history []core.HistoryEntry
	// deleteErr, when set, is what Delete returns once it has deleted.
	deleteErr error
	// skipped, when set, is the error History returns with its entries.
	skipped error
	// rows are what ReadData returns, and runs every run that was started.
	rows []engine.Row
	runs []*fakeRun
	// total, when more than history holds, is what HistoryCount says.
	total int
}

func newFake() *fakeBackend {
	return &fakeBackend{reqs: map[store.Ref]core.Request{}, fail: map[string]error{}, sources: map[store.Ref]store.AuthSource{},
		collections: map[store.Ref]core.Collection{}, folders: map[store.Ref]core.Folder{}}
}

// sampleFake is a workspace with two collections, a folder and four requests:
//
//	go-notify / Notify (gRPC)
//	orders-api / v1 / Get order (GET)
//	orders-api / List orders (GET), Create order (POST)
func sampleFake() *fakeBackend {
	f := newFake()
	must(f.CreateCollection("go-notify"))
	must(f.CreateRequest("go-notify", grpcReq("Notify", "localhost:50051", "notify.v1.Notifier", "Send")))
	must(f.CreateCollection("orders-api"))
	must(f.CreateFolder("orders-api", "v1"))
	must(f.CreateRequest("orders-api/v1", restReq("Get order", "GET", "https://example.test/orders/1")))
	must(f.CreateRequest("orders-api", restReq("List orders", "GET", "https://example.test/orders")))
	must(f.CreateRequest("orders-api", restReq("Create order", "POST", "https://example.test/orders")))
	f.calls = nil
	return f
}

func must(_ store.Ref, err error) {
	if err != nil {
		panic(err)
	}
}

func restReq(name, method, url string) core.Request {
	r := core.NewREST(name)
	r.REST.Method, r.REST.URL = method, url
	return r
}

func grpcReq(name, target, service, method string) core.Request {
	r := core.NewGRPC(name)
	r.GRPC.Target, r.GRPC.Service, r.GRPC.Method = target, service, method
	return r
}

func fakeSlug(name string) string { return strings.ReplaceAll(strings.ToLower(name), " ", "-") }

func (f *fakeBackend) called(name string, args ...string) error {
	f.calls = append(f.calls, strings.Join(append([]string{name}, args...), " "))
	return f.fail[name]
}

// find returns the slice holding ref and its index there, or nil.
func find(nodes *[]store.Node, ref store.Ref) (*[]store.Node, int) {
	for i := range *nodes {
		if (*nodes)[i].Ref == ref {
			return nodes, i
		}
		if s, j := find(&(*nodes)[i].Children, ref); s != nil {
			return s, j
		}
	}
	return nil, 0
}

func (f *fakeBackend) node(ref store.Ref) *store.Node {
	s, i := find(&f.nodes, ref)
	if s == nil {
		return nil
	}
	return &(*s)[i]
}

func copyNodes(in []store.Node) []store.Node {
	if in == nil {
		return nil
	}
	out := make([]store.Node, len(in))
	for i, n := range in {
		n.Children = copyNodes(n.Children)
		out[i] = n
	}
	return out
}

// insert puts n under parent: folders before requests.
func (f *fakeBackend) insert(parent store.Ref, n store.Node) error {
	p := f.node(parent)
	if p == nil || p.Type == store.NodeRequest {
		return store.ErrNotFound
	}
	if f.node(n.Ref) != nil {
		return store.ErrExists
	}
	at := len(p.Children)
	if n.Type == store.NodeFolder {
		at = slices.IndexFunc(p.Children, func(c store.Node) bool { return c.Type == store.NodeRequest })
		if at < 0 {
			at = len(p.Children)
		}
	}
	p.Children = slices.Insert(p.Children, at, n)
	return nil
}

// reref gives n a new reference, and its descendants and requests with it.
func (f *fakeBackend) reref(n *store.Node, ref store.Ref) {
	if r, ok := f.reqs[n.Ref]; ok {
		delete(f.reqs, n.Ref)
		f.reqs[ref] = r
	}
	n.Ref = ref
	for i := range n.Children {
		c := &n.Children[i]
		f.reref(c, ref+"/"+store.Ref(path.Base(string(c.Ref))))
	}
}

func (f *fakeBackend) Tree() ([]store.Node, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Tree"); err != nil {
		return nil, err
	}
	return copyNodes(f.nodes), nil
}

func (f *fakeBackend) LoadRequest(ref store.Ref) (core.Request, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("LoadRequest", string(ref)); err != nil {
		return core.Request{}, err
	}
	r, ok := f.reqs[ref]
	if !ok {
		return core.Request{}, store.ErrNotFound
	}
	return r, nil
}

func (f *fakeBackend) SaveRequest(ref store.Ref, r core.Request) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("SaveRequest", string(ref)); err != nil {
		return err
	}
	f.reqs[ref] = r
	if n := f.node(ref); n != nil && r.REST != nil {
		n.Label = r.REST.Method
	}
	return nil
}

func (f *fakeBackend) CreateRequest(parent store.Ref, r core.Request) (store.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("CreateRequest", string(parent), r.Name, string(r.Kind)); err != nil {
		return "", err
	}
	return f.createRequest(parent, r)
}

func (f *fakeBackend) createRequest(parent store.Ref, r core.Request) (store.Ref, error) {
	ref := parent + "/" + store.Ref(fakeSlug(r.Name))
	label := "gRPC"
	if r.Kind == core.KindREST {
		label = r.REST.Method
	}
	n := store.Node{Ref: ref, Name: r.Name, Type: store.NodeRequest, Kind: r.Kind, Label: label}
	if err := f.insert(parent, n); err != nil {
		return "", err
	}
	f.reqs[ref] = r
	return ref, nil
}

func (f *fakeBackend) CreateCollection(name string) (store.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("CreateCollection", name); err != nil {
		return "", err
	}
	ref := store.Ref(fakeSlug(name))
	if f.node(ref) != nil {
		return "", store.ErrExists
	}
	f.nodes = append(f.nodes, store.Node{Ref: ref, Name: name, Type: store.NodeCollection})
	return ref, nil
}

func (f *fakeBackend) CreateFolder(parent store.Ref, name string) (store.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("CreateFolder", string(parent), name); err != nil {
		return "", err
	}
	ref := parent + "/" + store.Ref(fakeSlug(name))
	return ref, f.insert(parent, store.Node{Ref: ref, Name: name, Type: store.NodeFolder})
}

func (f *fakeBackend) Rename(ref store.Ref, name string) (store.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Rename", string(ref), name); err != nil {
		return "", err
	}
	n := f.node(ref)
	n.Name = name
	to := store.Ref(fakeSlug(name))
	if dir := path.Dir(string(ref)); dir != "." {
		to = store.Ref(dir) + "/" + to
	}
	if r, ok := f.reqs[ref]; ok {
		r.Name = name
		f.reqs[ref] = r
	}
	f.reref(n, to)
	return to, nil
}

func (f *fakeBackend) Move(ref, parent store.Ref) (store.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Move", string(ref), string(parent)); err != nil {
		return "", err
	}
	s, i := find(&f.nodes, ref)
	n := (*s)[i]
	*s = slices.Delete(*s, i, i+1)
	f.reref(&n, parent+"/"+store.Ref(path.Base(string(ref))))
	return n.Ref, f.insert(parent, n)
}

func (f *fakeBackend) Duplicate(ref store.Ref) (store.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Duplicate", string(ref)); err != nil {
		return "", err
	}
	r := f.reqs[ref]
	r.Name += " copy"
	if f.dupName != nil {
		r.Name = f.dupName(r.Name)
	}
	return f.createRequest(store.Ref(path.Dir(string(ref))), r)
}

func (f *fakeBackend) Shift(ref store.Ref, by int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Shift", string(ref), strconv.Itoa(by)); err != nil {
		return false, err
	}
	s, i := find(&f.nodes, ref)
	if j := i + by; j < 0 || j >= len(*s) {
		return false, nil
	}
	(*s)[i], (*s)[i+by] = (*s)[i+by], (*s)[i]
	return true, nil
}

func (f *fakeBackend) Delete(ref store.Ref) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Delete", string(ref)); err != nil {
		return err
	}
	s, i := find(&f.nodes, ref)
	*s = slices.Delete(*s, i, i+1)
	return f.deleteErr
}

func (f *fakeBackend) Config() (store.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cfg, f.called("Config")
}

func (f *fakeBackend) SaveConfig(c store.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("SaveConfig"); err != nil {
		return err
	}
	f.cfg = c
	return nil
}

func (f *fakeBackend) AuthSource(ref store.Ref) (store.AuthSource, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("AuthSource", string(ref)); err != nil {
		return store.AuthSource{}, err
	}
	return f.sources[ref], nil
}

func (f *fakeBackend) Send(ctx context.Context, ref store.Ref, env string) (core.Result, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "Send "+string(ref)+" "+env)
	hook, res, err := f.sendHook, f.result, f.sendErr
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx)
	}
	return res, err
}

// Sent is the saved request, or sent when a test set one.
func (f *fakeBackend) Sent(ref store.Ref, _ string) core.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent != nil {
		return *f.sent
	}
	return f.reqs[ref]
}

func (f *fakeBackend) Catalog(ctx context.Context, ref store.Ref, env string) (*rpc.Catalog, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "Catalog "+string(ref)+" "+env)
	hook, cat, err := f.catalogHook, f.catalog, f.catalogErr
	f.mu.Unlock()
	switch {
	case hook != nil:
		return hook(ctx)
	case cat == nil && err == nil:
		return &rpc.Catalog{}, nil
	}
	return cat, err
}

func (f *fakeBackend) ForgetCatalog(ref store.Ref, env string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.called("ForgetCatalog", string(ref), env)
}

func (f *fakeBackend) MethodOf(ctx context.Context, ref store.Ref, env string) (rpc.Method, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "MethodOf "+string(ref)+" "+env)
	hook, mt, err := f.methodHook, f.method, f.methodErr
	f.mu.Unlock()
	if hook != nil {
		return hook(ctx)
	}
	return mt, err
}

func (f *fakeBackend) RecordFailure(ref store.Ref, env string, err error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.called("RecordFailure", string(ref), env, err.Error())
}

func (f *fakeBackend) OpenStream(ctx context.Context, ref store.Ref, env string) (Stream, error) {
	f.mu.Lock()
	f.calls = append(f.calls, "OpenStream "+string(ref)+" "+env)
	hook, s, err := f.openHook, f.stream, f.openErr
	f.mu.Unlock()
	switch {
	case hook != nil:
		return hook(ctx)
	case err != nil:
		return nil, err
	}
	return s, nil
}

// fakeEnvironments are the environments of the fake, in the store's order.
func (f *fakeBackend) Environments() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Environments"); err != nil {
		return nil, err
	}
	names := []string{}
	for _, e := range f.envs {
		names = append(names, e.Name)
	}
	return names, nil
}

// envIndex is where the environment called name is, or -1.
func (f *fakeBackend) envIndex(name string) int {
	return slices.IndexFunc(f.envs, func(e core.Environment) bool { return strings.EqualFold(e.Name, name) })
}

func (f *fakeBackend) LoadEnvironment(name string) (core.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("LoadEnvironment", name); err != nil {
		return core.Environment{}, err
	}
	i := f.envIndex(name)
	if i < 0 {
		return core.Environment{}, store.ErrNotFound
	}
	e := f.envs[i]
	e.Variables = slices.Clone(e.Variables)
	return e, nil
}

func (f *fakeBackend) SaveEnvironment(old string, e core.Environment) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("SaveEnvironment", old, e.Name); err != nil {
		return err
	}
	at, to := f.envIndex(old), f.envIndex(e.Name)
	switch {
	case old == "" && to >= 0, old != "" && to >= 0 && to != at:
		return store.ErrExists
	case at >= 0:
		f.envs[at] = e
	default:
		f.envs = append(f.envs, e)
	}
	if old != "" && strings.EqualFold(f.cfg.Environment, old) {
		f.cfg.Environment = e.Name
	}
	return nil
}

// KeepVariable sets v in the environment.
func (f *fakeBackend) KeepVariable(env string, v core.Variable) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("KeepVariable", env, v.Name); err != nil {
		return err
	}
	i := f.envIndex(env)
	if i < 0 {
		return store.ErrNotFound
	}
	f.envs[i].Variables = withVariable(f.envs[i].Variables, v)
	return nil
}

func (f *fakeBackend) DeleteEnvironment(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("DeleteEnvironment", name); err != nil {
		return err
	}
	i := f.envIndex(name)
	if i < 0 {
		return store.ErrNotFound
	}
	f.envs = slices.Delete(f.envs, i, i+1)
	if strings.EqualFold(f.cfg.Environment, name) {
		f.cfg.Environment = ""
	}
	return nil
}

func (f *fakeBackend) Resolver(ref store.Ref, env string) (engine.Resolver, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Resolver", string(ref), env); err != nil {
		return engine.Resolver{}, err
	}
	var e *core.Environment
	if env != "" {
		i := f.envIndex(env)
		if i < 0 {
			return engine.Resolver{}, errors.New(`environment "` + env + `" not found`)
		}
		e = &f.envs[i]
	}
	var above []core.Auth
	for p := path.Dir(string(ref)); strings.Contains(p, "/"); p = path.Dir(p) {
		if fo, ok := f.folders[store.Ref(p)]; ok {
			above = append(above, fo.Auth)
		}
	}
	col, _, _ := strings.Cut(string(ref), "/")
	c, ok := f.collections[store.Ref(col)]
	if !ok {
		c.Auth = core.Auth{Type: core.AuthInherit}
	}
	scope := core.NewScope(nil, e, c.Variables).WithValues(f.captured).WithBuiltins(core.Builtins(time.Time{}, [24]byte{}))
	return engine.Resolver{Scope: scope, Above: append(above, c.Auth)}, nil
}

func (f *fakeBackend) History(limit int) ([]core.HistoryEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("History", fmt.Sprint(limit)); err != nil {
		return nil, err
	}
	return slices.Clone(f.history[:min(limit, len(f.history))]), f.skipped
}

// HistoryCount is how many entries the fake holds, or total when set.
func (f *fakeBackend) HistoryCount() (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return max(len(f.history), f.total), f.called("HistoryCount")
}

func (f *fakeBackend) CollectionHistoryCount(ref store.Ref) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, e := range f.history {
		if col, _, _ := strings.Cut(e.Ref, "/"); col == string(ref) {
			n++
		}
	}
	return n, f.called("CollectionHistoryCount", string(ref))
}

func (f *fakeBackend) DeleteHistoryEntry(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("DeleteHistoryEntry", id); err != nil {
		return err
	}
	f.history = slices.DeleteFunc(f.history, func(e core.HistoryEntry) bool { return e.ID == id })
	return nil
}

func (f *fakeBackend) ClearHistory() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("ClearHistory"); err != nil {
		return err
	}
	f.history, f.total = nil, 0
	return nil
}

func (f *fakeBackend) LoadCollection(ref store.Ref) (core.Collection, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("LoadCollection", string(ref)); err != nil {
		return core.Collection{}, err
	}
	if c, ok := f.collections[ref]; ok {
		return c, nil
	}
	n := f.node(ref)
	if n == nil {
		return core.Collection{}, store.ErrNotFound
	}
	return core.Collection{Name: n.Name, Auth: core.Auth{Type: core.AuthInherit}}, nil
}

func (f *fakeBackend) SaveCollection(ref store.Ref, c core.Collection) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("SaveCollection", string(ref)); err != nil {
		return err
	}
	f.collections[ref] = c
	return nil
}

func (f *fakeBackend) LoadFolder(ref store.Ref) (core.Folder, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("LoadFolder", string(ref)); err != nil {
		return core.Folder{}, err
	}
	if c, ok := f.folders[ref]; ok {
		return c, nil
	}
	n := f.node(ref)
	if n == nil {
		return core.Folder{}, store.ErrNotFound
	}
	return core.Folder{Name: n.Name, Auth: core.Auth{Type: core.AuthInherit}}, nil
}

func (f *fakeBackend) SaveFolder(ref store.Ref, fo core.Folder) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("SaveFolder", string(ref)); err != nil {
		return err
	}
	f.folders[ref] = fo
	return nil
}

func (f *fakeBackend) HistoryEntry(id string) (core.HistoryEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("HistoryEntry", id); err != nil {
		return core.HistoryEntry{}, err
	}
	i := slices.IndexFunc(f.history, func(e core.HistoryEntry) bool { return e.ID == id })
	if i < 0 {
		return core.HistoryEntry{}, store.ErrNotFound
	}
	return f.history[i], nil
}

// Plan is every request below ref, in the order of the tree.
func (f *fakeBackend) Plan(ref store.Ref) (engine.Plan, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("Plan", string(ref)); err != nil {
		return engine.Plan{}, err
	}
	n := f.node(ref)
	if n == nil {
		return engine.Plan{}, store.ErrNotFound
	}
	p := engine.Plan{Ref: ref}
	var add func(nodes []store.Node)
	add = func(nodes []store.Node) {
		for _, c := range nodes {
			if c.Type == store.NodeRequest {
				p.Requests = append(p.Requests, c.Ref)
			}
			add(c.Children)
		}
	}
	add(n.Children)
	return p, nil
}

// ReadData returns the rows of the fake.
func (f *fakeBackend) ReadData(path string) ([]engine.Row, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("ReadData", path); err != nil {
		return nil, err
	}
	return f.rows, nil
}

// StartRun starts a run whose results the test adds: see fakeRun.
func (f *fakeBackend) StartRun(ctx context.Context, plan engine.Plan, o engine.RunOptions) Running {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = f.called("StartRun", string(plan.Ref))
	f.runs = append(f.runs, &fakeRun{ctx: ctx, plan: plan, options: o})
	return f.runs[len(f.runs)-1]
}

// fakeRun is a run of the fake. Its Next never waits: a test hands it
// results, and delivers them itself.
type fakeRun struct {
	ctx     context.Context
	plan    engine.Plan
	options engine.RunOptions
	lines   []runLine
	end     *runEnd
}

func (r *fakeRun) Next() ([]runLine, *runEnd) {
	lines := r.lines
	r.lines = nil
	return lines, r.end
}
