package engine

import (
	"maps"
	"slices"
	"sync"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// captured holds the values captured from responses, for as long as the
// engine lives; they are never written to disk. Each belongs to the
// collection and the environment it was captured with. The zero value is
// ready to use, from any goroutine: a stream ends in its own.
type captured struct {
	mu   sync.Mutex
	vars map[capturedFor]map[string]core.Variable
}

// capturedFor is whose the values are: a collection's, sent with the
// environment of that name, or with none.
type capturedFor struct {
	collection store.Ref
	env        string
}

// keep holds what res, with its secrets masked, captured. One with a secret
// in it is a secret itself: the request that uses it may not use that secret. One that failed leaves the value captured
// before in place.
func (c *captured) keep(at capturedFor, res core.Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range res.Captures {
		if r.State != core.CheckPassed {
			continue
		}
		if c.vars == nil {
			c.vars = map[capturedFor]map[string]core.Variable{}
		}
		if c.vars[at] == nil {
			c.vars[at] = map[string]core.Variable{}
		}
		name := r.Capture.Name
		c.vars[at][name] = core.Variable{Name: name, Value: r.Value, Secret: r.HoldsSecret}
	}
}

// of is a copy of the values held for at.
func (c *captured) of(at capturedFor) []core.Variable {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Collect(maps.Values(c.vars[at]))
}

// forget drops the values called names, or all of them when none is given,
// of everything that matches.
func (c *captured) forget(matches func(capturedFor) bool, names []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for at, vars := range c.vars {
		switch {
		case !matches(at):
		case len(names) == 0:
			delete(c.vars, at)
		default:
			for _, name := range names {
				delete(vars, name)
			}
		}
	}
}

// ForgetEnvironment drops the values called names captured with the
// environment env, or all of them when no name is given: for a variable
// changed by hand, which a captured value would hide, and for an environment
// that was renamed or deleted, whose values a new one must not inherit.
func (e *Engine) ForgetEnvironment(env string, names ...string) {
	e.captured.forget(func(at capturedFor) bool { return at.env == env }, names)
}

// ForgetCollection is ForgetEnvironment for the values captured in the
// collection at ref, with any environment.
func (e *Engine) ForgetCollection(ref store.Ref, names ...string) {
	e.captured.forget(func(at capturedFor) bool { return at.collection == ref }, names)
}
