package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// captured opens Create order with the environment dev, which has the
// variables have, sends it, captures vars and turns to the Tests tab.
func captured(t *testing.T, have, vars []core.Variable) (Model, *fakeBackend) {
	t.Helper()
	f := sampleFake()
	f.envs = []core.Environment{{Name: "dev", Variables: have}, {Name: "qa"}}
	f.cfg.Environment = "dev"
	f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200}, Captures: capturedOf(vars...)}
	return press(t, sendPlain(t, f), "["), f
}

var orderID = core.Variable{Name: "order_id", Value: "ord_1"}

func TestSaveCaptured(t *testing.T) {
	long := core.Variable{Name: "order_id", Value: strings.Repeat("v", 3000)}
	token := core.Variable{Name: "token", Value: "s3cr3t", Secret: true}
	other := core.Variable{Name: "order_id", Value: "old"}
	for name, tt := range map[string]struct {
		have   []core.Variable
		take   core.Variable
		ask    string // in the question, or "" for none
		answer string
		want   []core.Variable
		says   string
	}{
		"a new name":      {nil, orderID, "", "", []core.Variable{orderID}, `Saved "order_id" to environment "dev"`},
		"over 1 KiB":      {nil, long, "", "", []core.Variable{long}, `Saved "order_id"`},
		"the same value":  {[]core.Variable{orderID}, orderID, "", "", []core.Variable{orderID}, `"order_id" is already saved in environment "dev"`},
		"replaced":        {[]core.Variable{other}, orderID, `Replace "order_id" in environment "dev"? y/n`, "y", []core.Variable{orderID}, `Saved "order_id"`},
		"not replaced":    {[]core.Variable{other}, orderID, `Replace "order_id"`, "n", []core.Variable{other}, ""},
		"a secret":        {nil, token, `Save "token" to environment "dev"? Its file will hold the real value. y/n`, "y", []core.Variable{token}, `Saved "token"`},
		"a secret, not":   {nil, token, `Save "token"`, "esc", nil, ""},
		"a secret's name": {[]core.Variable{{Name: "token", Value: "s3cr3t"}}, token, `Replace "token"`, "y", []core.Variable{token}, `Saved "token"`},
		"a saved secret":  {[]core.Variable{token}, token, "", "", []core.Variable{token}, "already saved"},
	} {
		t.Run(name, func(t *testing.T) {
			m, f := captured(t, tt.have, []core.Variable{tt.take})
			assert.Contains(t, footer(m), "s save")
			m = press(t, m, "s")
			if tt.ask == "" {
				require.Nil(t, m.dlg)
			} else {
				require.IsType(t, saveValueDialog{}, m.dlg)
				_, box := m.dlg.view(m.st, 54)
				assert.Contains(t, strings.Join(strings.Fields(strings.Join(box, " ")), " "), tt.ask)
				assert.NotContains(t, view(m), "s3cr3t")
				m = press(t, m, tt.answer)
				require.Nil(t, m.dlg)
			}
			assert.Equal(t, tt.want, f.envs[0].Variables)
			assert.Empty(t, f.envs[1].Variables)
			assert.Contains(t, footer(m), tt.says)
			assert.False(t, m.busy)
		})
	}
}

func TestSaveOneOfSeveral(t *testing.T) {
	newer := core.Variable{Name: "order_id", Value: "ord_2"}
	vars := []core.Variable{orderID, {Name: "next", Value: "n"}, newer}
	m, f := captured(t, nil, vars)
	m = press(t, m, "s")
	require.IsType(t, valueList{}, m.dlg)
	assert.Contains(t, view(m), "Save a value")
	assert.Equal(t, []string{"order_id", "next"}, m.dlg.(valueList).items, "of two of one name the later counts")
	assert.Nil(t, press(t, m, "esc").dlg)
	m = press(t, m, "x", "enter")
	assert.Equal(t, []core.Variable{newer}, f.envs[0].Variables)
	m = press(t, m, "s", "down", "enter")
	assert.Equal(t, []core.Variable{newer, vars[1]}, f.envs[0].Variables)
	assert.Contains(t, footer(m), `Saved "next"`)
}

// TestSaveValueHoldingASecret checks that a value which holds a secret of
// the request is not written without a question, though its capture does not
// say so.
func TestSaveValueHoldingASecret(t *testing.T) {
	m, f := captured(t, nil, []core.Variable{{Name: "link", Value: "http://x/s3cr3t"}})
	m.resp.res.Captures[0].HoldsSecret = true
	m = press(t, m, "s")
	require.IsType(t, saveValueDialog{}, m.dlg)
	press(t, m, "y")
	assert.Equal(t, []core.Variable{{Name: "link", Value: "http://x/s3cr3t", Secret: true}}, f.envs[0].Variables)
}

// TestSaveGoesWhereItWasSent switches the environment after the send, then
// renames and deletes the one it was sent with.
func TestSaveGoesWhereItWasSent(t *testing.T) {
	m, f := captured(t, nil, []core.Variable{orderID})
	m.env = "qa"
	m = press(t, m, "s")
	assert.Equal(t, []core.Variable{orderID}, f.envs[0].Variables)
	assert.Empty(t, f.envs[1].Variables)

	f.envs[0] = core.Environment{Name: "renamed"}
	m = send(t, m, envSavedMsg{old: "dev", env: f.envs[0]}).m
	m = press(t, m, "s")
	assert.Contains(t, footer(m), `Saved "order_id" to environment "renamed"`)

	f.envs = slices.Delete(f.envs, 0, 1)
	m = press(t, m, "s")
	assert.Contains(t, footer(m), `Environment "renamed", which this was sent with, is gone`)
}

// TestSaveWaitsForTheChangeRunning answers the list and the question while a
// change is written: they stay open, and work once it has finished.
func TestSaveWaitsForTheChangeRunning(t *testing.T) {
	token := core.Variable{Name: "token", Value: "s3cr3t", Secret: true}
	m, f := captured(t, nil, []core.Variable{orderID, token})
	m = press(t, m, "s", "down")
	m.busy = true
	m = press(t, m, "enter")
	require.IsType(t, valueList{}, m.dlg)
	m.busy = false
	m = press(t, m, "enter")
	require.IsType(t, saveValueDialog{}, m.dlg)
	m.busy = true
	m = press(t, m, "y")
	require.IsType(t, saveValueDialog{}, m.dlg)
	assert.Empty(t, f.envs[0].Variables)
	m.busy = false
	press(t, m, "y")
	assert.Equal(t, []core.Variable{token}, f.envs[0].Variables)
}

// TestSaveDialogsLetQQuitWhenSmall checks that neither dialog takes text, so
// that q still quits in a window too small to show the list.
func TestSaveDialogsLetQQuitWhenSmall(t *testing.T) {
	for name, vars := range map[string][]core.Variable{
		"list":     {orderID, {Name: "next", Value: "n"}},
		"question": {{Name: "token", Value: "s3cr3t", Secret: true}},
	} {
		m, _ := captured(t, nil, vars)
		m = press(t, m, "s")
		require.NotNil(t, m.dlg, name)
		assert.True(t, m.quitsWhenSmall(), name)
	}
}

func TestSaveCapturedOfAStream(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	f.envs, f.cfg.Environment = []core.Environment{{Name: "dev"}}, "dev"
	m, read := openStream(t, f)
	s.end(core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK"}, Captures: capturedOf(orderID)})
	m = settle(t, m, read).m
	press(t, m, "[", "s")
	assert.Equal(t, []core.Variable{orderID}, f.envs[0].Variables)
}

func TestNothingToSave(t *testing.T) {
	// on another tab, and before a send
	m, f := captured(t, nil, []core.Variable{orderID})
	m = press(t, m, "]")
	assert.NotContains(t, footer(m), "s save")
	press(t, m, "s")
	press(t, press(t, plain(t, f), "tab", "tab"), "s")
	assert.Empty(t, f.envs[0].Variables)

	// nothing captured
	m, f = captured(t, nil, []core.Variable{orderID})
	f.result.Captures[0].State = core.CheckFailed
	m = press(t, m, "ctrl+s", "[")
	assert.NotContains(t, footer(m), "s save")
	assert.Contains(t, footer(press(t, m, "s")), "Nothing was captured")

	// no environment
	m, f = captured(t, nil, []core.Variable{orderID})
	m.env = ""
	m = press(t, m, "ctrl+s", "[", "s")
	assert.Contains(t, footer(m), "Sent with no environment to save it to; pick one (ctrl+e) and send again")
	assert.Empty(t, f.envs[0].Variables)

	// while a change is being written
	m, f = captured(t, nil, []core.Variable{orderID})
	m.busy = true
	press(t, m, "s")
	assert.Empty(t, f.envs[0].Variables)

	// a history entry
	e := tokenEntry()
	e.Result.Captures = capturedOf(orderID)
	e.Result.Captures[0].Value = ""
	f.history = []core.HistoryEntry{e}
	m = press(t, viewing(t, f), "tab", "tab", "[")
	assert.NotContains(t, footer(m), "s save")
	m = press(t, m, "s")
	assert.Contains(t, footer(m), "History holds no captured values to save; send the request again")
	assert.Empty(t, f.envs[0].Variables)
}

func TestSaveFailures(t *testing.T) {
	m, f := captured(t, nil, []core.Variable{orderID})
	f.fail["LoadEnvironment"] = errors.New("cannot read")
	m = press(t, m, "s")
	assert.Contains(t, footer(m), "cannot read")
	assert.False(t, m.busy)
	delete(f.fail, "LoadEnvironment")
	f.fail["KeepVariable"] = errors.New("disk full")
	m = press(t, m, "s")
	assert.Contains(t, footer(m), "disk full")
	assert.False(t, m.busy)
}

// TestSaveQuestionComesLate checks a question that arrives when another
// response is shown, or another dialog is open.
func TestSaveQuestionComesLate(t *testing.T) {
	m, f := captured(t, []core.Variable{{Name: "order_id", Value: "old"}}, []core.Variable{orderID})
	next, cmd := m.Update(keyMsg("s"))
	m = next.(Model)
	require.True(t, m.busy)
	later := m
	later.resp.gen++
	later = settle(t, later, cmd).m
	assert.Nil(t, later.dlg)
	assert.False(t, later.busy)
	busy := press(t, m, "ctrl+e")
	busy = settle(t, busy, cmd).m
	assert.IsNotType(t, saveValueDialog{}, busy.dlg)
	assert.Contains(t, footer(busy), refusedText)
	assert.Equal(t, "old", f.envs[0].Variables[0].Value)
}

// TestSaveKnowsTheEnvironmentOfTheSend switches the environment while the
// request is on its way.
func TestSaveKnowsTheEnvironmentOfTheSend(t *testing.T) {
	m, f := captured(t, nil, []core.Variable{orderID})
	f.sendHook = func(context.Context) (core.Result, error) { return f.result, nil }
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	res := m
	for cmd != nil && !res.resp.sending {
		n, c := res.Update(cmd())
		res, cmd = n.(Model), c
	}
	res.env = "qa"
	m = press(t, settle(t, res, cmd).m, "[", "s")
	assert.Equal(t, []core.Variable{orderID}, f.envs[0].Variables)
	assert.Empty(t, f.envs[1].Variables)
	assert.Contains(t, footer(m), `"dev"`)
}
