package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
)

// requestTop is the request pane's top border.
func requestTop(m Model) string {
	l := m.layout.Request
	return cut(lines(m)[l.Y], l.X, l.X+l.W)
}

// ansiStrip is s without its escape sequences.
func ansiStrip(s string) string { return ansi.Strip(s) }

// varsFake is the sample workspace where List orders refers to host, path
// and $uuid, and to missing in a parameter, a header name and its body;
// the environment local has host, and full has host and path; the
// collection has id.
func varsFake() *fakeBackend {
	f := sampleFake()
	r := f.reqs[listOrders]
	r.REST.URL = "https://{{host}}/{{path}}/{{$uuid}}/{{id}}"
	r.REST.Params = []core.Pair{{Name: "q", Value: "{{ missing }}", Enabled: true}}
	r.REST.Headers = []core.Pair{{Name: "{{missing}}", Value: "{{host}}", Enabled: true}}
	r.REST.Body = core.Body{Type: core.BodyText, Content: "a {{missing}} and {{host}}"}
	f.reqs[listOrders] = r
	f.envs = []core.Environment{
		{Name: "local", Variables: []core.Variable{{Name: "host", Value: "localhost"}}},
		{Name: "full", Variables: []core.Variable{{Name: "host", Value: "h"}, {Name: "path", Value: "p"}, {Name: "missing", Value: "m"}}},
	}
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Variables: []core.Variable{{Name: "id", Value: "1"}}}
	return f
}

func TestUnresolvedVariableHighlighted(t *testing.T) {
	f := varsFake()
	m := start(t, Options{Backend: f}, 120, 30)
	m = press(t, selectRef(t, m, listOrders), "enter", "tab")
	st := m.st
	v := view(m)
	assert.Contains(t, v, st.variable.Render("{{id}}"), "known from the collection")
	for _, name := range []string{"{{host}}", "{{path}}"} {
		assert.Contains(t, v, st.unresolved.Render(name), name)
	}
	assert.NotContains(t, v, st.variable.Render("{{$uuid}}"), "a reference the engine leaves alone is not marked")
	assert.NotContains(t, v, st.unresolved.Render("{{$uuid}}"))
	assert.Contains(t, ansiStrip(requestTop(m)), "3 unresolved variables")
	assert.Contains(t, requestTop(m), st.unresolved.Render("3 unresolved variables"))

	m = press(t, m, "ctrl+e", "down", "enter")
	assert.Contains(t, f.calls, "Resolver orders-api/list-orders local", "a new environment reloads them")
	v = view(m)
	assert.Contains(t, v, st.variable.Render("{{host}}"))
	assert.Contains(t, v, st.unresolved.Render("{{path}}"))
	assert.Contains(t, ansiStrip(requestTop(m)), "2 unresolved variables")

	m = press(t, m, "ctrl+e", "down", "down", "enter")
	assert.NotContains(t, ansiStrip(requestTop(m)), "unresolved")
	assert.NotContains(t, view(m), st.unresolved.Render("{{path}}"))
}

func TestUnresolvedVariablesInEveryField(t *testing.T) {
	f := varsFake()
	m := openREST(t, f, listOrders)
	assert.Contains(t, requestTop(m), "3 unresolved variables")
	m.st = newStyles(false) // colour, to see the marks
	m = press(t, m, "]")
	assert.Contains(t, view(m), m.st.unresolved.Render("{{ missing }}"), "a parameter's value")
	m = press(t, m, "]")
	assert.Contains(t, view(m), m.st.unresolved.Render("{{missing}}"), "a header's name")
	m = press(t, m, "[", "[")
	assert.Contains(t, view(m), m.st.unresolved.Render("{{missing}}"), "the body's text")

	g := withAuth(varsFake(), listOrders, core.Auth{Type: core.AuthBearer, Token: "{{token}}"})
	m = press(t, openREST(t, g, listOrders), "[", "[")
	m.st = newStyles(false)
	assert.Contains(t, view(m), m.st.unresolved.Render("{{token}}"), "an auth field, which a single reference does not mask")
	assert.Contains(t, requestTop(m), "4 unresolved variables")

	// while a field is being edited its text is not marked
	m = press(t, m, "down", "down", "down", "enter")
	assert.NotContains(t, view(m), m.st.unresolved.Render("{{token}}"))
	m = press(t, m, "ctrl+u", "esc")
	assert.Contains(t, requestTop(m), "3 unresolved variables")
}

func TestUnresolvedVariablesInGRPC(t *testing.T) {
	f := sampleFake()
	r := f.reqs["go-notify/notify"]
	r.GRPC.Target = "{{target}}"
	r.GRPC.Metadata = []core.Pair{{Name: "k", Value: "{{md}}", Enabled: true}}
	r.GRPC.Message = `{"a": "{{msg}}"}`
	f.reqs["go-notify/notify"] = r
	m := openREST(t, f, "go-notify/notify")
	assert.Contains(t, requestTop(m), "3 unresolved variables")
	m.st = newStyles(false)
	assert.Contains(t, view(m), m.st.unresolved.Render("{{target}}"))
	assert.Contains(t, view(press(t, m, "]")), m.st.unresolved.Render("{{md}}"))
}

func TestOneUnresolvedVariable(t *testing.T) {
	f := sampleFake()
	r := f.reqs[listOrders]
	r.REST.URL = "https://{{only}}"
	f.reqs[listOrders] = r
	m := openREST(t, f, listOrders)
	assert.Contains(t, requestTop(m), "─ 1 unresolved variable ┐")
}

func TestVariablesThatCannotBeLoaded(t *testing.T) {
	f := varsFake()
	f.fail["Resolver"] = errors.New("collection.yaml: \x1b[31mbad")
	m := press(t, selectRef(t, plain(t, f), listOrders), "enter")
	assert.Contains(t, footer(m), `collection.yaml: \x1b[31mbad`)
	assert.NotContains(t, requestTop(m), "unresolved", "nothing is marked unresolved")
	m.st = newStyles(false)
	assert.Contains(t, view(m), m.st.variable.Render("{{host}}"))
}

func TestVariablesReloadedWhenTheyChange(t *testing.T) {
	f := varsFake()
	m := openREST(t, f, listOrders)
	known := func() int {
		return len(slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return !strings.HasPrefix(c, "Resolver") }))
	}
	require.Equal(t, 1, known())
	m = press(t, m, "ctrl+e", "down", "ctrl+t", "down", "a")
	m = typeText(t, m, "path")
	m = press(t, m, "enter", "ctrl+s")
	assert.Equal(t, 2, known(), "an environment saved")
	m = press(t, m, "ctrl+e", "down", "ctrl+d", "y")
	assert.Equal(t, 3, known(), "an environment deleted")

	// a late answer for an earlier load is dropped
	stale := engine.Resolver{Above: []core.Auth{{Type: core.AuthBearer, Token: "{{stale}}"}}}
	m = send(t, m, knownMsg{gen: m.known.gen - 1, res: stale}).m
	assert.False(t, m.known.names["stale"], "a stale look-up is dropped")
	m = send(t, m, knownMsg{gen: m.known.gen, res: stale}).m
	assert.True(t, m.known.names["stale"], "the latest is used")
	assert.True(t, m.known.names["host"], "with no scope, every variable has no value")
}

func TestUnresolvedVariablesWithoutColour(t *testing.T) {
	m := openREST(t, varsFake(), listOrders)
	for _, keys := range [][]string{nil, {"]"}, {"]", "]"}, {"ctrl+e", "down", "enter"}} {
		assert.NotContains(t, view(press(t, m, keys...)), "\x1b", "after %v", keys)
	}
}

func TestUnresolvedCountsInheritedAuthAndEdits(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthBearer, Token: "{{col_tok}}"}}
	m := openREST(t, f, listOrders)
	assert.Contains(t, requestTop(m), "─ 1 unresolved variable ┐", "the token the collection's auth needs")
	assert.Contains(t, f.calls, "Resolver orders-api/list-orders ")

	m = press(t, m, "down", "enter", "end")
	m = typeText(t, m, "/{{id}}")
	m = press(t, m, "enter")
	assert.Contains(t, requestTop(m), "2 unresolved variables", "the request as edited is counted")
}

// resolverCalls counts the variable look-ups f was asked for.
func resolverCalls(f *fakeBackend) int {
	n := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, "Resolver ") {
			n++
		}
	}
	return n
}

func TestTypingAsksTheBackendNothing(t *testing.T) {
	f := varsFake()
	m := openREST(t, f, listOrders)
	require.Equal(t, 1, resolverCalls(f))
	m = press(t, m, "down", "enter", "end")
	m.st = newStyles(false)
	for i, r := range "{{q}}{{id}}" {
		m = press(t, m, string(r))
		if i == 4 {
			assert.Contains(t, requestTop(m), "4 unresolved variables", "after {{q}}")
		}
	}
	m = press(t, m, "enter")
	assert.Equal(t, 1, resolverCalls(f), "typing looks up nothing")
	assert.Contains(t, requestTop(m), "4 unresolved variables")
	assert.Contains(t, view(m), m.st.unresolved.Render("{{q}}"))
	assert.Contains(t, view(m), m.st.variable.Render("{{id}}"))
}

func TestResolverLoadedOncePerCause(t *testing.T) {
	f := varsFake()
	m := openREST(t, f, listOrders)
	assert.Equal(t, 1, resolverCalls(f), "opening")
	m = press(t, m, "ctrl+e", "down", "enter")
	assert.Equal(t, 2, resolverCalls(f), "choosing an environment")
	m = press(t, m, "ctrl+e", "ctrl+t", "down", "a")
	m = typeText(t, m, "path")
	m = press(t, m, "enter", "ctrl+s")
	assert.Equal(t, 3, resolverCalls(f), "saving the environment")
	m = press(t, m, "shift+tab")
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "down", "right", "ctrl+s")
	assert.Equal(t, 4, resolverCalls(f), "saving the collection's settings")
	m = press(t, selectRef(t, m, listOrders), "r", "ctrl+u")
	m = typeText(t, m, "All orders")
	m = press(t, m, "enter")
	assert.Equal(t, 5, resolverCalls(f), "renaming the open request")
	assert.Equal(t, "orders-api/all-orders", string(m.open.ref))
}

func TestFailedResolverIsSaidOnce(t *testing.T) {
	f := varsFake()
	f.fail["Resolver"] = errors.New("collection.yaml: bad")
	m := press(t, selectRef(t, plain(t, f), listOrders), "enter")
	assert.Contains(t, footer(m), "collection.yaml: bad")
	assert.NotContains(t, requestTop(m), "unresolved")
	m = press(t, m, "tab", "down", "enter", "end", "x", "y")
	assert.NotContains(t, footer(m), "collection.yaml: bad", "typing does not repeat it")
	assert.Equal(t, 1, resolverCalls(f))
	assert.NotContains(t, requestTop(m), "unresolved")
}
