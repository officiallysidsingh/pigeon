package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// grpcStates are the interface in each gRPC state, in a w by h window, in
// colour or not.
func grpcStates(t *testing.T, noColor bool, w, h int) map[string]Model {
	t.Helper()
	open := func(f *fakeBackend, keys ...string) Model {
		m := start(t, Options{Backend: f, NoColor: noColor}, w, h)
		return press(t, selectRef(t, m, notifyRef), append([]string{"enter", "tab"}, keys...)...)
	}
	out := map[string]Model{
		"picker":            open(grpcFake(), "ctrl+p"),
		"picker selected":   open(grpcFake(), "ctrl+p", "down"),
		"picker no matches": open(grpcFake(), "ctrl+p", "z", "z"),
		"picker empty":      open(sampleFake(), "ctrl+p"),
	}
	failing := grpcFake()
	failing.catalogErr = assert.AnError
	out["picker failed"] = open(failing, "ctrl+p")
	discovering := open(grpcFake())
	next, _ := discovering.Update(keyMsg("ctrl+p"))
	out["picker discovering"] = next.(Model)
	next, _ = discovering.Update(keyMsg("ctrl+s"))
	out["call discovering"] = next.(Model)
	out["template question"] = open(withMessage(grpcFake(), "{}"), "ctrl+g")

	ok := grpcFake()
	ok.result = grpcOK()
	out["unary"] = open(ok, "ctrl+s", "tab")
	out["unary headers"] = open(ok, "ctrl+s", "tab", "]")
	bad := grpcFake()
	bad.result = grpcNotFound()
	out["error status"] = open(bad, "ctrl+s", "tab")
	out["error status trailers"] = open(bad, "ctrl+s", "tab", "[")
	out["error status expanded"] = open(bad, "ctrl+s", "tab", "z")
	failed := grpcFake()
	failed.result = core.Result{Kind: core.KindGRPC, Err: "refused"}
	out["unary failed"] = open(failed, "ctrl+s")
	return out
}

func TestGRPCStatesArePainted(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for name, m := range grpcStates(t, false, size[0], size[1]) {
			assertPainted(t, name, m, size[0], size[1])
		}
	}
}

func TestGRPCStatesWithoutColour(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for name, m := range grpcStates(t, true, size[0], size[1]) {
			assert.NotContains(t, view(m), "\x1b", name)
		}
	}
}
