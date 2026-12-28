package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// RESTSender sends a resolved REST request.
type RESTSender interface {
	Send(ctx context.Context, r core.Request) core.Result
}

// RPCCaller discovers gRPC services and calls their methods.
type RPCCaller interface {
	Discover(ctx context.Context, spec core.GRPCSpec) (*rpc.Catalog, error)
	Forget(spec core.GRPCSpec)
	Unary(ctx context.Context, spec core.GRPCSpec) core.Result
	Stream(ctx context.Context, spec core.GRPCSpec) (*rpc.Stream, error)
	CheckMessages(ctx context.Context, spec core.GRPCSpec) error
}

// Engine sends saved requests.
type Engine struct {
	Store *store.Store
	REST  RESTSender
	RPC   RPCCaller
	Now   func() time.Time
	Log   *slog.Logger
	// NewID makes the ID of a history entry. Nil means 16 random bytes,
	// hex encoded.
	NewID func() string

	captured captured
}

// SendOptions says what to send.
type SendOptions struct {
	Ref  store.Ref
	Env  string
	Vars map[string]string
	// NoHistory stops Send from recording the request in the history.
	NoHistory bool
	// values holds the captured values to use and add to; nil means the
	// engine's own.
	values *captured
	// row holds the values of a data file for this send.
	row Row
}

// Prepared is a request ready to send.
type Prepared struct {
	Ref      store.Ref
	Saved    core.Request
	Resolved core.Resolved
	Env      string
	from     capturedFor // whose captured values it used, and adds to
	values   *captured   // where those are held
}

// Prepare loads the saved request, validates it, and resolves its variables
// and auth. Env "" means no environment; a named environment that does not
// exist is an error. A returned error always means nothing was sent, and its
// text never holds a secret value.
func (e *Engine) Prepare(o SendOptions) (Prepared, error) {
	saved, err := e.Store.LoadRequest(o.Ref)
	if err != nil {
		return Prepared{}, err
	}
	p := Prepared{Ref: o.Ref, Saved: saved, Env: o.Env}
	if err := saved.Validate(); err != nil {
		return p, err
	}
	if o.values == nil {
		o.values = &e.captured
	}
	p.values = o.values
	res, err := e.resolver(o)
	if err != nil {
		return p, err
	}
	p.from = res.from
	p.Resolved, err = res.resolve(saved)
	return p, err
}

// Resolver is what resolving a request needs besides the request: the
// scope its variables are looked up in, and the auth set above it, from
// its innermost folder out to its collection. It is read once and then
// used without touching the disk, for the request as saved or as edited.
type Resolver struct {
	Scope core.Scope
	Above []core.Auth
	from  capturedFor
}

// Resolver reads what resolving the request at ref with the environment
// env takes. Env "" means no environment; one that does not exist is an
// error.
func (e *Engine) Resolver(ref store.Ref, env string) (Resolver, error) {
	return e.resolver(SendOptions{Ref: ref, Env: env, values: &e.captured})
}

// resolver is Resolver for a send with o, whose values are set.
func (e *Engine) resolver(o SendOptions) (Resolver, error) {
	en, err := e.environment(o.Env)
	if err != nil {
		return Resolver{}, err
	}
	col, err := e.Store.LoadCollection(collectionOf(o.Ref))
	if err != nil {
		return Resolver{}, err
	}
	chain, err := e.Store.AuthChain(o.Ref)
	if err != nil {
		return Resolver{}, err
	}
	from := capturedFor{collection: collectionOf(o.Ref)}
	if en != nil {
		from.env = en.Name // o.Env may name its file
	}
	scope := core.NewScope(o.Vars, en, col.Variables).WithValues(o.values.of(from)).WithValues(o.row).WithBuiltins(e.builtins())
	return Resolver{Scope: scope, Above: chain[1:], from: from}, nil
}

// resolve resolves r with its own auth in front of the auth above it, as
// Prepare does.
func (r Resolver) resolve(req core.Request) (core.Resolved, error) {
	chain := append([]core.Auth{req.Auth}, r.Above...)
	return core.Resolve(req, core.EffectiveAuth(chain), r.Scope)
}

// Unresolved lists, sorted, the variables req needs that have no value:
// exactly the names of the *core.MissingVariablesError that resolving it
// reports, so for a saved request the names Prepare reports. None is nil.
// It touches no file.
func (r Resolver) Unresolved(req core.Request) []string {
	var missing *core.MissingVariablesError
	if _, err := r.resolve(req); errors.As(err, &missing) {
		return missing.Names
	}
	return nil
}

// collectionOf is the first segment of a reference.
func collectionOf(ref store.Ref) store.Ref {
	first, _, _ := strings.Cut(string(ref), "/")
	return store.Ref(first)
}

// UnknownEnvironmentError means no environment is called Name. It is not
// store.ErrNotFound, which is for the request.
type UnknownEnvironmentError struct{ Name string }

// Error says which environment was not found.
func (e *UnknownEnvironmentError) Error() string {
	return fmt.Sprintf("environment %q not found", e.Name)
}

// environment loads the named environment; nil means none.
func (e *Engine) environment(name string) (*core.Environment, error) {
	if name == "" {
		return nil, nil
	}
	env, err := e.Store.LoadEnvironment(name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, &UnknownEnvironmentError{Name: name}
	}
	if err != nil {
		return nil, err
	}
	return &env, nil
}

// Send prepares and sends a request. An error means nothing was sent; a
// streaming gRPC method is refused with "<service>/<method> is a streaming
// method; open a stream" (see OpenStream). The text of Result.Err has every
// secret value replaced by ***, and so do the results of the checks and
// captures; the response itself, and the values captured, are returned as
// received. Later requests of the collection and environment can use the
// values captured.
func (e *Engine) Send(ctx context.Context, o SendOptions) (Prepared, core.Result, error) {
	p, err := e.Prepare(o)
	if err != nil {
		return p, core.Result{}, err
	}
	res, err := e.send(ctx, p)
	if err == nil && !o.NoHistory {
		_, _ = e.record(p, res, nil)
	}
	return p, res, err
}

// send is Send for a request that is prepared, and leaves recording it to
// the caller.
func (e *Engine) send(ctx context.Context, p Prepared) (core.Result, error) {
	res, err := e.dispatch(ctx, p)
	if err != nil {
		return core.Result{}, err
	}
	if res.Started.IsZero() {
		res.Started = e.now()
	}
	res.Err = core.NewRedactor(p.Resolved.Secrets).String(res.Err)
	res = core.MaskResults(p.Resolved, core.Evaluate(p.Resolved.Request, res))
	p.values.keep(p.from, res)
	e.logger().Info("sent", "ref", string(p.Ref), "env", p.Env,
		"outcome", outcomeName(res.Outcome()), "duration", res.Duration)
	return res, nil
}

// finish is res with the answers of ev, which has seen its messages, and
// the secrets in them masked.
func (p Prepared) finish(ev *core.Evaluator, res core.Result) core.Result {
	return core.MaskResults(p.Resolved, ev.Finish(res))
}

// NotCompleted is the result of the gRPC request p when err stopped it
// before it was called: in discovery, or in opening its stream. Its checks
// are not checked.
func (p Prepared) NotCompleted(err error) core.Result {
	res := core.Result{Kind: core.KindGRPC, Err: err.Error(), Reason: core.ReasonOf(err)}
	return p.finish(core.NewEvaluator(p.Resolved.Request), res)
}

// dispatch sends p with the sender for its kind. A gRPC method that cannot
// be discovered is a call that did not complete.
func (e *Engine) dispatch(ctx context.Context, p Prepared) (core.Result, error) {
	r := p.Resolved.Request
	if r.Kind != core.KindGRPC {
		return e.REST.Send(ctx, r), nil
	}
	if e.RPC == nil {
		return core.Result{}, errNotConfigured
	}
	started := e.now()
	streaming, err := e.IsStreaming(ctx, p)
	if err != nil {
		return e.undiscovered(p, started, err), nil
	}
	if streaming {
		return core.Result{}, fmt.Errorf("%s/%s is a streaming method; open a stream", r.GRPC.Service, r.GRPC.Method)
	}
	return e.RPC.Unary(ctx, *r.GRPC), nil
}

// undiscovered is the result of p when err ended its discovery, which began
// at started.
func (e *Engine) undiscovered(p Prepared, started time.Time, err error) core.Result {
	res := p.NotCompleted(err)
	res.Started, res.Duration = started, e.now().Sub(started)
	return res
}

// builtins makes the built-in variables of one send.
func (e *Engine) builtins() map[string]string {
	var random [24]byte
	_, _ = rand.Read(random[:]) // never fails: see crypto/rand
	return core.Builtins(e.now(), random)
}

func (e *Engine) now() time.Time {
	if e.Now == nil {
		return time.Now()
	}
	return e.Now()
}

func (e *Engine) logger() *slog.Logger {
	if e.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return e.Log
}

func outcomeName(o core.Outcome) string {
	switch o {
	case core.OutcomeOK:
		return "ok"
	case core.OutcomeErrorStatus:
		return "error_status"
	}
	return "transport"
}

// Record appends the send p and its result to the history, with every
// secret replaced by ***, dated now when the result has no start time. For a
// stream, messages are the ones to keep and replace those of the result; nil
// keeps the result's own. The result is not changed. A request that was
// refused before it was sent (see core.Reason.NotSent) is not recorded.
func (e *Engine) Record(p Prepared, result core.Result, messages []core.StreamMessage) error {
	_, err := e.enter(p, result, messages)
	return err
}

// enter is Record, and returns the ID of the entry: "" when there is none.
func (e *Engine) enter(p Prepared, result core.Result, messages []core.StreamMessage) (string, error) {
	if result.Reason.NotSent() {
		return "", nil
	}
	if messages != nil {
		result = withMessages(result, messages)
	}
	at := e.now()
	if result.Started.IsZero() {
		result.Started = at
	}
	entry := core.NewHistoryEntry(e.newID(), at, string(p.Ref), p.Env, p.Saved, p.Resolved, result)
	if err := e.Store.AppendHistory(entry); err != nil {
		return "", err
	}
	return entry.ID, nil
}

// withMessages is r with a copy of its gRPC result holding messages.
func withMessages(r core.Result, messages []core.StreamMessage) core.Result {
	var g core.GRPCResult
	if r.GRPC != nil {
		g = *r.GRPC
	}
	g.Messages = messages
	r.GRPC = &g
	return r
}

// record is enter for Send and Run, which a failure does not end: it is
// logged.
func (e *Engine) record(p Prepared, res core.Result, messages []core.StreamMessage) (string, error) {
	id, err := e.enter(p, res, messages)
	if err != nil {
		e.logger().Warn("history", "ref", string(p.Ref), "err", err)
	}
	return id, err
}

func (e *Engine) newID() string {
	if e.NewID != nil {
		return e.NewID()
	}
	return randomID(rand.Reader, e.now())
}

// randomID is 16 bytes from r, hex encoded. When r fails it is made from
// now, so a send never fails for want of an ID.
func randomID(r io.Reader, now time.Time) string {
	b := make([]byte, 16)
	if _, err := io.ReadFull(r, b); err != nil {
		return fmt.Sprintf("t%x", now.UnixNano())
	}
	return hex.EncodeToString(b)
}

// PruneHistory deletes the history older than the history_days of config.yaml
// (30 by default). A failure is logged and goes no further.
func (e *Engine) PruneHistory() {
	cfg, err := e.Store.LoadConfig()
	if err == nil {
		err = e.Store.PruneHistory(e.now(), cfg.HistoryDays)
	}
	if err != nil {
		e.logger().Warn("prune history", "err", err)
	}
}
