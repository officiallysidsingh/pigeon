package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// senderFunc is a RESTSender made of a function.
type senderFunc func(ctx context.Context, r core.Request) core.Result

func (f senderFunc) Send(ctx context.Context, r core.Request) core.Result { return f(ctx, r) }

// byPath answers http://x/<status> with that status, http://x/down with a
// call that did not complete, and http://x/bad with one that was refused.
func byPath(_ context.Context, r core.Request) core.Result {
	res := core.Result{Kind: core.KindREST}
	switch path := strings.TrimPrefix(r.REST.URL, "http://x/"); path {
	case "down":
		res.Err, res.Reason = "refused", core.ReasonRefused
	case "bad":
		res.Err, res.Reason = "invalid", core.ReasonInvalid
	case "404":
		res.REST = &core.RESTResult{Status: 404}
	default:
		res.REST = &core.RESTResult{Status: 200, Headers: []core.Pair{{Name: "X-Path", Value: path}}}
	}
	return res
}

// runner is an engine whose collection "api" has a request for each of
// paths, named r0, r1 and so on.
func runner(t *testing.T, send senderFunc, paths ...string) *engine.Engine {
	t.Helper()
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	for i, p := range paths {
		url := "http://x/" + p
		if p == "" {
			url = ""
		}
		create(t, s, col, restReq("r"+string(rune('0'+i)), url))
	}
	return &engine.Engine{Store: s, REST: send}
}

// run runs the collection "api" and returns the results.
func run(t *testing.T, ctx context.Context, e *engine.Engine, o engine.RunOptions) ([]engine.RunResult, engine.RunTotals) {
	t.Helper()
	plan, err := e.Plan("api", false)
	require.NoError(t, err)
	var got []engine.RunResult
	o.Iterations = max(o.Iterations, 1)
	totals, err := e.Run(ctx, plan, o, func(r engine.RunResult) { got = append(got, r) })
	require.NoError(t, err)
	return got, totals
}

func statuses(rs []engine.RunResult) []engine.RunStatus {
	var out []engine.RunStatus
	for _, r := range rs {
		out = append(out, r.Status)
	}
	return out
}

func TestRunStatuses(t *testing.T) {
	e := runner(t, byPath, "ok", "404", "down", "{{none}}", "", "bad", "404", "ok")
	withChecks(t, e.Store, "api/r6", []core.Check{check(core.SubjectStatus, "", core.CondEquals, "404")}, nil)
	withChecks(t, e.Store, "api/r7", nil, []core.Capture{{Name: "a", From: core.SubjectHeader, Where: "None", Enabled: true}})
	got, totals := run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, []engine.RunStatus{engine.RunPassed, engine.RunFailed, engine.RunError, engine.RunUnsent, engine.RunUnsent,
		engine.RunUnsent, engine.RunPassed, engine.RunFailed}, statuses(got))
	totals.Duration = 0
	require.Equal(t, engine.RunTotals{Requests: 8, Passed: 2, Failed: 2, Errors: 1, Unsent: 3}, totals)
	var missing *core.MissingVariablesError
	require.ErrorAs(t, got[3].Err, &missing)
	require.Equal(t, store.Ref("api/r3"), got[3].Ref)
	require.Equal(t, 404, got[1].Result.REST.Status)
	require.Equal(t, "http://x/404", got[1].Prepared.Resolved.Request.REST.URL)

	entries, err := e.Store.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 5, "what was sent is recorded")
	run(t, t.Context(), e, engine.RunOptions{NoHistory: true})
	entries, err = e.Store.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 5)
}

func TestRunBails(t *testing.T) {
	for _, path := range []string{"404", "down", "{{none}}"} {
		e := runner(t, byPath, "ok", path, "ok")
		got, totals := run(t, t.Context(), e, engine.RunOptions{Bail: true, Iterations: 2})
		require.Len(t, got, 2, path)
		require.Equal(t, 6, totals.Requests)
		require.Equal(t, 4, totals.NotRun)
		require.False(t, totals.Cancelled)
	}
}

// TestRunPassesCapturedValuesOn also checks that an iteration starts with
// none, and that the values the engine holds are neither used nor changed.
func TestRunPassesCapturedValuesOn(t *testing.T) {
	count := 0
	e := runner(t, func(ctx context.Context, r core.Request) core.Result {
		count++
		if count == 5 { // the first of the second iteration
			return core.Result{Kind: core.KindREST, Err: "refused"}
		}
		return byPath(ctx, r)
	}, "v1", "{{v}}")
	withChecks(t, e.Store, "api/r0", nil, []core.Capture{{Name: "v", From: core.SubjectHeader, Where: "X-Path", Enabled: true}})
	sendWith(t, e, "api/r0", "")
	require.Equal(t, "http://x/v1", urlOf(t, e, "api/r1", ""))
	r, err := e.Store.LoadRequest("api/r0")
	require.NoError(t, err)
	r.REST.URL = "http://x/v2"
	require.NoError(t, e.Store.SaveRequest("api/r0", r))

	count = 2
	got, totals := run(t, t.Context(), e, engine.RunOptions{Iterations: 2})
	require.Equal(t, []engine.RunStatus{engine.RunPassed, engine.RunPassed, engine.RunError, engine.RunUnsent}, statuses(got))
	require.Equal(t, "http://x/v2", got[1].Prepared.Resolved.Request.REST.URL)
	require.Equal(t, []int{1, 1, 2, 2}, []int{got[0].Iteration, got[1].Iteration, got[2].Iteration, got[3].Iteration})
	require.Equal(t, 4, totals.Requests)
	require.Equal(t, "http://x/v1", urlOf(t, e, "api/r1", ""))
}

func TestRunOptionsReachTheRequest(t *testing.T) {
	e := runner(t, byPath, "{{a}}/{{b}}")
	require.NoError(t, e.Store.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{{Name: "a", Value: "1"}, {Name: "b", Value: "2"}}}))
	got, _ := run(t, t.Context(), e, engine.RunOptions{Env: "dev", Vars: map[string]string{"b": "3"}})
	require.Equal(t, "http://x/1/3", got[0].Prepared.Resolved.Request.REST.URL)
	require.Equal(t, "dev", got[0].Prepared.Env)

	plan, err := e.Plan("api", false)
	require.NoError(t, err)
	_, err = e.Run(t.Context(), plan, engine.RunOptions{Env: "nope", Iterations: 1}, func(engine.RunResult) { t.Error("sent") })
	var unknown *engine.UnknownEnvironmentError
	require.ErrorAs(t, err, &unknown)
}

func TestRowsAreLookedUpInOrder(t *testing.T) {
	e := runner(t, byPath, "one", "{{a}}/{{b}}/{{c}}/{{d}}/{{e}}")
	c, err := e.Store.LoadCollection("api")
	require.NoError(t, err)
	c.Variables = []core.Variable{v("a", "col"), v("b", "col"), v("c", "col"), v("d", "col"), v("e", "col")}
	require.NoError(t, e.Store.SaveCollection("api", c))
	require.NoError(t, e.Store.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{v("a", "env"), v("b", "env"), v("c", "env"), v("d", "env")}}))
	var captures []core.Capture
	for _, name := range []string{"a", "b", "c"} {
		captures = append(captures, core.Capture{Name: name, From: core.SubjectHeader, Where: "X-Path", Enabled: true})
	}
	withChecks(t, e.Store, "api/r0", nil, captures)
	got, _ := run(t, t.Context(), e, engine.RunOptions{Env: "dev", Vars: map[string]string{"a": "var"}, Rows: []engine.Row{{v("a", "row"), v("b", "row")}}})
	require.Equal(t, "http://x/var/row/one/env/col", got[1].Prepared.Resolved.Request.REST.URL)
}

func TestRunRows(t *testing.T) {
	e := runner(t, byPath, "{{p}}", "{{v}}")
	withChecks(t, e.Store, "api/r0", nil, []core.Capture{{Name: "v", From: core.SubjectHeader, Where: "X-Path", Enabled: true}})
	rows := []engine.Row{{v("p", "one")}, {v("p", "404")}, {}}
	got, totals := run(t, t.Context(), e, engine.RunOptions{Rows: rows, Iterations: 2})
	var where [][2]int
	for _, r := range got {
		where = append(where, [2]int{r.Iteration, r.Row})
	}
	require.Equal(t, [][2]int{{1, 1}, {1, 1}, {1, 2}, {1, 2}, {1, 3}, {1, 3}, {2, 1}, {2, 1}, {2, 2}, {2, 2}, {2, 3}, {2, 3}}, where)
	require.Equal(t, 12, totals.Requests)
	require.Equal(t, "http://x/one", got[1].Prepared.Resolved.Request.REST.URL)
	require.Equal(t, []engine.RunStatus{engine.RunPassed, engine.RunPassed, engine.RunFailed, engine.RunUnsent, engine.RunUnsent, engine.RunUnsent},
		statuses(got[:6]), "no row sees what the one before captured")

	got, totals = run(t, t.Context(), e, engine.RunOptions{Rows: rows, Iterations: 2, Bail: true})
	require.Len(t, got, 3)
	require.Equal(t, 9, totals.NotRun)
}

func TestSecretsOfARow(t *testing.T) {
	e := runner(t, func(_ context.Context, r core.Request) core.Result {
		return core.Result{Kind: core.KindREST, Err: "cannot reach " + r.REST.URL}
	}, "{{key}}/{{plain}}")
	require.NoError(t, e.Store.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{{Name: "key", Secret: true}}}))
	got, _ := run(t, t.Context(), e, engine.RunOptions{Env: "dev", Rows: []engine.Row{{v("key", "hush"), v("plain", "loud")}}})
	require.Equal(t, "cannot reach http://x/***/loud", got[0].Result.Err)
	entries, err := e.Store.History(0)
	require.NoError(t, err)
	require.Equal(t, "http://x/***/loud", entries[0].Sent.REST.URL)
}

func TestRunCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	e := runner(t, func(ctx context.Context, r core.Request) core.Result {
		if r.REST.URL == "http://x/slow" {
			cancel()
			return core.Result{Kind: core.KindREST, Err: ctx.Err().Error(), Reason: core.ReasonCanceled}
		}
		return byPath(ctx, r)
	}, "ok", "slow", "ok")
	got, totals := run(t, ctx, e, engine.RunOptions{Iterations: 2})
	require.Equal(t, []engine.RunStatus{engine.RunPassed, engine.RunStopped}, statuses(got))
	totals.Duration = 0
	require.Equal(t, engine.RunTotals{Requests: 6, Passed: 1, Stopped: 1, NotRun: 4, Cancelled: true}, totals)

	got, totals = run(t, ctx, e, engine.RunOptions{})
	require.Empty(t, got, "cancelled before the first")
	require.Equal(t, 3, totals.NotRun)
	require.True(t, totals.Cancelled)
}

// TestRunCancelledAfterTheLast: everything ran, so nothing was cut short.
func TestRunCancelledAfterTheLast(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	e := runner(t, func(ctx context.Context, r core.Request) core.Result {
		defer cancel()
		return byPath(ctx, r)
	}, "ok")
	_, totals := run(t, ctx, e, engine.RunOptions{})
	require.Equal(t, 1, totals.Passed)
	require.False(t, totals.Cancelled)
}

func TestRunDelay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var at []time.Duration
		e := runner(t, func(ctx context.Context, r core.Request) core.Result {
			at = append(at, time.Since(start))
			return byPath(ctx, r)
		}, "ok", "ok")
		_, totals := run(t, t.Context(), e, engine.RunOptions{Iterations: 2, Delay: time.Second})
		require.Equal(t, []time.Duration{0, time.Second, 2 * time.Second, 3 * time.Second}, at)
		require.Equal(t, 3*time.Second, totals.Duration)

		ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
		defer cancel()
		got, totals := run(t, ctx, e, engine.RunOptions{Iterations: 2, Delay: time.Second})
		require.Len(t, got, 2)
		require.Equal(t, 1500*time.Millisecond, totals.Duration, "a delay ends when the run is cancelled")
		require.True(t, totals.Cancelled)
	})
}

// timeLimits notes the timeout each stream is opened with.
type timeLimits struct {
	*rpc.Client
	got []time.Duration
}

func (c *timeLimits) Stream(ctx context.Context, spec core.GRPCSpec) (*rpc.Stream, error) {
	c.got = append(c.got, spec.Timeout)
	return c.Client.Stream(ctx, spec)
}

func TestRunServerStream(t *testing.T) {
	e, ref := streamEngine(t, "Count", `{"n":3}`)
	limits := &timeLimits{Client: e.RPC.(*rpc.Client)}
	e.RPC = limits
	withChecks(t, e.Store, ref, []core.Check{check(core.SubjectMessages, "", core.CondEquals, "3")},
		[]core.Capture{{Name: "n", From: core.SubjectMessage, Where: "$.number", Which: core.WhichLast, Enabled: true}})
	use := create(t, e.Store, "api", restReq("use", "http://x/{{n}}"))
	e.REST = senderFunc(byPath)
	got, _ := run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, []engine.RunStatus{engine.RunPassed, engine.RunPassed}, statuses(got))
	require.Equal(t, use, got[1].Ref)
	require.Equal(t, "http://x/3", got[1].Prepared.Resolved.Request.REST.URL)
	entries, err := e.Store.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Len(t, entries[1].Result.GRPC.Messages, 4, "the one sent and the three received")

	r, err := e.Store.LoadRequest(ref)
	require.NoError(t, err)
	r.GRPC.Timeout = time.Minute
	require.NoError(t, e.Store.SaveRequest(ref, r))
	run(t, t.Context(), e, engine.RunOptions{NoHistory: true})
	require.Equal(t, []time.Duration{engine.RunStreamTimeout, time.Minute}, limits.got)
	entries, err = e.Store.History(0)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

// setMessages gives the request at ref a list of messages.
func setMessages(t *testing.T, e *engine.Engine, ref store.Ref, messages ...string) {
	t.Helper()
	r, err := e.Store.LoadRequest(ref)
	require.NoError(t, err)
	r.GRPC.Messages = messages
	require.NoError(t, e.Store.SaveRequest(ref, r))
}

func TestRunSendsMessages(t *testing.T) {
	for _, tt := range []struct {
		method, last string
		all          int
	}{{"Collect", `"a,` + secret + `"`, 3}, {"Chat", `"` + secret + `"`, 4}} {
		e, ref := streamEngine(t, tt.method, "ignored")
		setMessages(t, e, ref, `{"text":"a"}`, `{"text":"{{k}}"}`)
		withChecks(t, e.Store, ref, []core.Check{{Subject: core.SubjectMessage, Where: "$.text", Which: core.WhichLast, Condition: core.CondEquals, Value: tt.last, Enabled: true}}, nil)
		got, _ := run(t, t.Context(), e, engine.RunOptions{})
		require.Equal(t, engine.RunPassed, got[0].Status, "%+v", got[0].Result)
		entries, err := e.Store.History(0)
		require.NoError(t, err)
		require.Len(t, entries[0].Result.GRPC.Messages, tt.all)
		require.Equal(t, []string{`{"text":"a"}`, `{"text":"{{k}}"}`}, entries[0].Saved.GRPC.Messages)
		require.Equal(t, []string{`{"text":"a"}`, `{"text":"***"}`}, entries[0].Sent.GRPC.Messages)
	}
}

// TestRunOfAChattyServer: answers are read while messages are sent, however
// many there are of both.
func TestRunOfAChattyServer(t *testing.T) {
	e, ref := streamEngine(t, "Chat", "")
	setMessages(t, e, ref, slices.Repeat([]string{`{"text":"` + strings.Repeat("x", 1000) + `"}`}, 2000)...)
	withChecks(t, e.Store, ref, []core.Check{check(core.SubjectMessages, "", core.CondEquals, "2000")}, nil)
	got, _ := run(t, t.Context(), e, engine.RunOptions{NoHistory: true})
	require.Equal(t, engine.RunPassed, got[0].Status, "%+v", got[0].Result.Checks)
}

// TestRunOfAServerThatEndsFirst: what is left is not sent.
func TestRunOfAServerThatEndsFirst(t *testing.T) {
	e, ref := streamEngine(t, "Chat", "", rpctest.WithChatEndAfterFirst())
	setMessages(t, e, ref, slices.Repeat([]string{`{}`}, 1000)...)
	got, _ := run(t, t.Context(), e, engine.RunOptions{NoHistory: true})
	require.Equal(t, engine.RunPassed, got[0].Status, got[0].Result.Err)
}

func TestRunMessageInvalid(t *testing.T) {
	called := false
	e, ref := streamEngine(t, "Chat", "", rpctest.WithCallHook(func(context.Context, string) error { called = true; return nil }))
	setMessages(t, e, ref, `{"text":"a"}`, `{"{{k}}":"b"}`)
	got, _ := run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, engine.RunError, got[0].Status)
	require.Equal(t, "invalid message 2 at column 2", got[0].Result.Err)
	require.False(t, called, "nothing was sent")
}

func TestRunClientStreamTimeLimit(t *testing.T) {
	e, ref := streamEngine(t, "Chat", "")
	setMessages(t, e, ref, `{}`)
	limits := &timeLimits{Client: e.RPC.(*rpc.Client)}
	e.RPC = limits
	run(t, t.Context(), e, engine.RunOptions{})
	r, err := e.Store.LoadRequest(ref)
	require.NoError(t, err)
	r.GRPC.Timeout = time.Minute
	require.NoError(t, e.Store.SaveRequest(ref, r))
	run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, []time.Duration{engine.RunStreamTimeout, time.Minute}, limits.got)
}

func TestOpenMessages(t *testing.T) {
	e, ref := streamEngine(t, "Collect", "")
	setMessages(t, e, ref, `{"text":"a"}`, `{"text":"b"}`)
	_, sess, err := e.OpenMessages(t.Context(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	msgs, res := drain(t, sess)
	require.Len(t, msgs, 3)
	require.True(t, res.Succeeded())
	_, _, err = e.OpenMessages(t.Context(), engine.SendOptions{Ref: "api/none"})
	require.ErrorIs(t, err, store.ErrNotFound)
	e.RPC = failingStream{e.RPC.(*rpc.Client)}
	_, _, err = e.OpenMessages(t.Context(), engine.SendOptions{Ref: ref})
	require.EqualError(t, err, "no stream for ***")
	e.RPC = nil
	_, _, err = e.OpenMessages(t.Context(), engine.SendOptions{Ref: ref})
	require.EqualError(t, err, "gRPC is not configured")
}

func TestRunServerStreamThatNeverEnds(t *testing.T) {
	e, ref := streamEngine(t, "Count", `{"n":0}`)
	r, err := e.Store.LoadRequest(ref)
	require.NoError(t, err)
	r.GRPC.Timeout = 50 * time.Millisecond
	require.NoError(t, e.Store.SaveRequest(ref, r))
	got, _ := run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, engine.RunError, got[0].Status)
	require.Equal(t, core.ReasonTimeout, got[0].Result.Reason)
}

func TestRunGRPC(t *testing.T) {
	for _, tt := range []struct {
		method, message string
		want            engine.RunStatus
		entries         int
	}{
		{"Echo", `{"text":"a"}`, engine.RunPassed, 1},
		{"Fail", `{"code":5}`, engine.RunFailed, 1},
		{"Nope", "", engine.RunError, 1},
		{"Collect", "", engine.RunSkipped, 0},
		{"Chat", "", engine.RunSkipped, 0},
		{"Count", `{"n":"{{none}}"}`, engine.RunUnsent, 0},
		{"Count", `{"n":`, engine.RunError, 1},
	} {
		t.Run(tt.method, func(t *testing.T) {
			e, _ := streamEngine(t, tt.method, tt.message)
			got, totals := run(t, t.Context(), e, engine.RunOptions{Bail: true})
			require.Equal(t, tt.want, got[0].Status, got[0].Result.Err)
			require.Equal(t, 1, totals.Requests)
			entries, err := e.Store.History(0)
			require.NoError(t, err)
			require.Len(t, entries, tt.entries)
			if tt.want == engine.RunSkipped {
				require.Equal(t, "no messages to send", got[0].Skipped)
				require.Equal(t, 1, totals.Skipped)
			}
		})
	}
}

// failingStream discovers its methods and cannot open a stream of one.
type failingStream struct{ *rpc.Client }

func (failingStream) Stream(context.Context, core.GRPCSpec) (*rpc.Stream, error) {
	return nil, errors.New("no stream for " + secret)
}

func TestRunStreamThatCannotBeOpened(t *testing.T) {
	e, _ := streamEngine(t, "Count", `{"n":1}`, rpctest.WithReflection())
	e.RPC = failingStream{e.RPC.(*rpc.Client)}
	got, _ := run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, engine.RunError, got[0].Status)
	require.Equal(t, "no stream for ***", got[0].Result.Err)
	require.False(t, got[0].Result.Started.IsZero())
}

// TestRunNamesItsEntries: each result that was recorded says which entry of
// the history it is, and one that could not be says why.
func TestRunNamesItsEntries(t *testing.T) {
	e := runner(t, byPath, "ok", "down", "{{none}}", "bad")
	got, _ := run(t, t.Context(), e, engine.RunOptions{})
	for i, sent := range []bool{true, true, false, false} {
		require.NoError(t, got[i].Unsaved)
		if !sent {
			require.Empty(t, got[i].EntryID)
			continue
		}
		entry, err := e.Store.HistoryEntry(got[i].EntryID)
		require.NoError(t, err)
		require.Equal(t, string(got[i].Ref), entry.Ref)
	}
	got, _ = run(t, t.Context(), e, engine.RunOptions{NoHistory: true})
	require.Empty(t, got[0].EntryID)

	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	got, _ = run(t, t.Context(), e, engine.RunOptions{})
	require.Error(t, got[0].Unsaved)
	require.Empty(t, got[0].EntryID)
	require.Equal(t, engine.RunPassed, got[0].Status, "the request itself went well")
	require.NoError(t, got[2].Unsaved, "it had nothing to record")
}

func TestRunNamesItsEntriesOfGRPC(t *testing.T) {
	for _, method := range []string{"Echo", "Count", "Collect", "Chat", "Nope"} {
		e, ref := streamEngine(t, method, `{}`)
		setMessages(t, e, ref, `{}`)
		got, _ := run(t, t.Context(), e, engine.RunOptions{})
		entry, err := e.Store.HistoryEntry(got[0].EntryID)
		require.NoError(t, err, method)
		require.Equal(t, string(ref), entry.Ref)
	}
	e, _ := streamEngine(t, "Chat", "")
	got, _ := run(t, t.Context(), e, engine.RunOptions{})
	require.Equal(t, engine.RunSkipped, got[0].Status)
	require.Empty(t, got[0].EntryID)
}

func TestRunTotalsInWords(t *testing.T) {
	totals := engine.RunTotals{Requests: 15, NotRun: 5}
	for s, n := range map[engine.RunStatus]int{engine.RunPassed: 1, engine.RunFailed: 1, engine.RunError: 1, engine.RunUnsent: 1,
		engine.RunSkipped: 2, engine.RunStopped: 4} {
		for range n {
			totals.Count(s)
		}
	}
	require.Equal(t, "1 passed, 3 failed, 2 skipped, 4 stopped, 5 not run", totals.String())
	require.Empty(t, engine.RunTotals{}.String())
}

func TestRoundName(t *testing.T) {
	require.Empty(t, engine.RoundName(1, 1, 0, 0))
	require.Equal(t, "iteration 2 of 3", engine.RoundName(2, 3, 0, 0))
	require.Equal(t, "row 1 of 4", engine.RoundName(1, 1, 1, 4))
	require.Equal(t, "iteration 2 of 3, row 1 of 4", engine.RoundName(2, 3, 1, 4))
}
