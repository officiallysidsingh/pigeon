package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// RESTSender sends a resolved REST request.
type RESTSender interface {
	Send(ctx context.Context, r core.Request) core.Result
}

// Engine sends saved requests.
type Engine struct {
	Store *store.Store
	REST  RESTSender
	Now   func() time.Time
	Log   *slog.Logger
}

// SendOptions says what to send.
type SendOptions struct {
	Ref  store.Ref
	Env  string
	Vars map[string]string
}

// Prepared is a request ready to send.
type Prepared struct {
	Saved    core.Request
	Resolved core.Resolved
	Env      string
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
	p := Prepared{Saved: saved, Env: o.Env}
	if err := saved.Validate(); err != nil {
		return p, err
	}
	env, err := e.environment(o.Env)
	if err != nil {
		return p, err
	}
	col, err := e.Store.LoadCollection(collectionOf(o.Ref))
	if err != nil {
		return p, err
	}
	chain, err := e.Store.AuthChain(o.Ref)
	if err != nil {
		return p, err
	}
	scope := core.NewScope(o.Vars, env, col.Variables)
	p.Resolved, err = core.Resolve(saved, core.EffectiveAuth(chain), scope)
	return p, err
}

// collectionOf is the first segment of a reference.
func collectionOf(ref store.Ref) store.Ref {
	first, _, _ := strings.Cut(string(ref), "/")
	return store.Ref(first)
}

// environment loads the named environment; nil means none.
func (e *Engine) environment(name string) (*core.Environment, error) {
	if name == "" {
		return nil, nil
	}
	env, err := e.Store.LoadEnvironment(name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("environment %q not found", name)
	}
	if err != nil {
		return nil, err
	}
	return &env, nil
}

// Send prepares and sends a request. An error means nothing was sent. The
// text of Result.Err has every secret value replaced by ***; the response
// itself is returned as received.
func (e *Engine) Send(ctx context.Context, o SendOptions) (Prepared, core.Result, error) {
	p, err := e.Prepare(o)
	if err != nil {
		return p, core.Result{}, err
	}
	if p.Saved.Kind != core.KindREST {
		return p, core.Result{}, errors.New("gRPC requests are not supported yet")
	}
	res := e.REST.Send(ctx, p.Resolved.Request)
	if res.Started.IsZero() {
		res.Started = e.now()
	}
	res.Err = core.NewRedactor(p.Resolved.Secrets).String(res.Err)
	e.logger().Info("sent", "ref", string(o.Ref), "env", o.Env,
		"outcome", outcomeName(res.Outcome()), "duration", res.Duration)
	return p, res, nil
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
