package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// senderFunc is a REST sender made of a function.
type senderFunc func(ctx context.Context, r core.Request) core.Result

func (f senderFunc) Send(ctx context.Context, r core.Request) core.Result { return f(ctx, r) }

// answering answers http://x/<status> with that status, http://x/down as a
// server that is not running, and http://x/slow only once it is cancelled.
func answering(ctx context.Context, r core.Request) core.Result {
	res := core.Result{Kind: core.KindREST, Duration: 48 * time.Millisecond}
	switch {
	case strings.HasSuffix(r.REST.URL, "/down"):
		res.Err, res.Reason = "refused", core.ReasonRefused
	case strings.HasSuffix(r.REST.URL, "/slow"):
		<-ctx.Done()
		res.Err, res.Reason = ctx.Err().Error(), core.ReasonCanceled
	case strings.HasSuffix(r.REST.URL, "/404"):
		res.REST = &core.RESTResult{Status: 404}
	default:
		res.REST = &core.RESTResult{Status: 200, Body: []byte(`{"id":7}`)}
	}
	return res
}

// runBackend is a real backend whose collection "api" has a request r0, r1
// and so on for each of urls.
func runBackend(t *testing.T, send senderFunc, urls ...string) (Backend, *store.Store, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	b := NewBackend(&engine.Engine{Store: st, REST: send})
	must(b.CreateCollection("api"))
	for i, u := range urls {
		must(b.CreateRequest("api", restReq("r"+string(rune('0'+i)), "GET", u)))
	}
	return b, st, root
}

// checking gives the request at ref the checks.
func checking(t *testing.T, st *store.Store, ref store.Ref, checks ...core.Check) {
	t.Helper()
	r, err := st.LoadRequest(ref)
	require.NoError(t, err)
	r.Expect = checks
	require.NoError(t, st.SaveRequest(ref, r))
}

// drainRun reads r to its end.
func drainRun(r Running) ([]runLine, runEnd) {
	var all []runLine
	for {
		lines, done := r.Next()
		all = append(all, lines...)
		if done != nil {
			return all, *done
		}
	}
}

func runAll(t *testing.T, b Backend, o engine.RunOptions) ([]runLine, runEnd) {
	t.Helper()
	plan, err := b.Plan("api")
	require.NoError(t, err)
	o.Iterations = max(o.Iterations, 1)
	return drainRun(b.StartRun(t.Context(), plan, o))
}

func TestRunBackend(t *testing.T) {
	b, st, _ := runBackend(t, answering, "http://x/ok", "http://x/404", "http://x/down", "{{none}}")
	checking(t, st, "api/r0", core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "200", Enabled: true},
		core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "200", Enabled: true})
	checking(t, st, "api/r1", core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "200", Enabled: true})
	got, end := runAll(t, b, engine.RunOptions{Iterations: 2})
	require.NoError(t, end.err)
	require.Len(t, got, 8)
	end.totals.Duration = 0
	assert.Equal(t, engine.RunTotals{Requests: 8, Passed: 2, Failed: 2, Errors: 2, Unsent: 2}, end.totals)
	for i, want := range []runLine{
		{status: engine.RunPassed, code: "200", duration: 48 * time.Millisecond, note: "2 checks"},
		{status: engine.RunFailed, code: "404", duration: 48 * time.Millisecond, note: "1 check failed"},
		{status: engine.RunError, duration: 48 * time.Millisecond, note: "Failed: Could not connect to x: connection refused. Is the server running?"},
		{status: engine.RunUnsent, note: "Not sent: No value for {{none}}."},
	} {
		line := got[4+i]
		if i < 3 {
			entry, err := b.HistoryEntry(line.entry)
			require.NoError(t, err)
			assert.Equal(t, string(line.ref), entry.Ref)
		}
		want.iteration, want.ref, want.entry = 2, store.Ref("api/r"+string(rune('0'+i))), line.entry
		assert.Equal(t, want, line)
	}

	_, end = runAll(t, b, engine.RunOptions{Env: "nowhere"})
	require.EqualError(t, end.err, `environment "nowhere" not found`)
}

func TestRunBackendSkipsAndMissesTheHistory(t *testing.T) {
	b, st := realBackend(t, "Chat", "")
	col, err := st.Tree()
	require.NoError(t, err)
	plan, err := b.Plan(col[0].Ref)
	require.NoError(t, err)
	got, _ := drainRun(b.StartRun(t.Context(), plan, engine.RunOptions{Iterations: 1}))
	assert.Equal(t, engine.RunSkipped, got[0].status)
	assert.Equal(t, "no messages to send", got[0].note)

	b, st = realBackend(t, "Echo", `{"text":"hi"}`)
	col, err = st.Tree()
	require.NoError(t, err)
	plan, err = b.Plan(col[0].Ref)
	require.NoError(t, err)
	got, _ = drainRun(b.StartRun(t.Context(), plan, engine.RunOptions{Iterations: 1}))
	assert.Equal(t, engine.RunPassed, got[0].status, got[0].note)
	assert.Equal(t, "OK", got[0].code)

	b, _, root := runBackend(t, answering, "http://x/ok")
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	got, _ = runAll(t, b, engine.RunOptions{})
	assert.Empty(t, got[0].entry)
	assert.NotEmpty(t, got[0].unsaved)
	assert.Equal(t, engine.RunPassed, got[0].status)
}

// TestRunGoesOnUnread: a run waits for nobody, results come together, and a
// cancel ends it with nothing left running, which synctest checks.
func TestRunGoesOnUnread(t *testing.T) {
	b, _, _ := runBackend(t, answering, "http://x/ok", "http://x/404", "http://x/slow", "http://x/ok")
	plan, err := b.Plan("api")
	require.NoError(t, err)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		r := b.StartRun(ctx, plan, engine.RunOptions{Iterations: 1})
		synctest.Wait()
		lines, done := r.Next()
		require.Nil(t, done)
		require.Len(t, lines, 2)
		cancel()
		synctest.Wait()
		lines, done = r.Next()
		require.Len(t, lines, 1)
		assert.Equal(t, engine.RunStopped, lines[0].status)
		assert.Equal(t, "Cancelled after 48ms.", lines[0].note)
		assert.NotEmpty(t, lines[0].entry, "what was cancelled is in the history")
		require.NotNil(t, done)
		assert.True(t, done.totals.Cancelled)
		assert.Equal(t, 1, done.totals.NotRun)
	})
}

func TestRunLineHidesSecrets(t *testing.T) {
	const secret = "s3cr3t"
	b, st, _ := runBackend(t, func(ctx context.Context, r core.Request) core.Result {
		if strings.HasSuffix(r.REST.URL, "/lost") {
			return core.Result{Kind: core.KindREST, Err: "lost " + r.REST.URL}
		}
		return answering(ctx, r)
	}, "http://{{key}}/down", "http://x/{{key}}/lost", "http://x/ok")
	require.NoError(t, b.SaveCollection("api", core.Collection{Name: "api", Variables: []core.Variable{{Name: "key", Value: secret, Secret: true}}}))
	checking(t, st, "api/r2", core.Check{Subject: core.SubjectBody, Condition: core.CondContains, Value: "{{key}}", Enabled: true})
	got, _ := runAll(t, b, engine.RunOptions{})
	assert.Contains(t, got[0].note, "Could not connect to ***")
	assert.Contains(t, got[1].note, "lost http://x/***/lost")
	for _, l := range got {
		assert.NotContains(t, l.note, secret)
	}
}

func TestRunLinesAreSafeToDraw(t *testing.T) {
	b, _, _ := runBackend(t, func(context.Context, core.Request) core.Result {
		return core.Result{Kind: core.KindREST, Err: "bad\x1b[31m\nthing"}
	}, "http://x/ok")
	got, _ := runAll(t, b, engine.RunOptions{})
	assert.NotContains(t, got[0].note, "\x1b")
	assert.NotContains(t, got[0].note, "\n")
}

func TestPlanSaysWhatCannotBeRead(t *testing.T) {
	b, _, root := runBackend(t, answering, "http://x/ok", "http://x/ok")
	dir := filepath.Join(root, "collections", "api")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "r0.yaml"), []byte("- nope\n"), 0o600))
	_, err := b.Plan("api")
	require.ErrorContains(t, err, "collections/api/r0.yaml, line 1: ")
	assert.NotContains(t, err.Error(), root)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "r1.yaml"), []byte("- nope\n"), 0o600))
	_, err = b.Plan("api")
	require.ErrorContains(t, err, "2 files cannot be read; the first: collections/api/r0.yaml, line 1: ")
	_, err = b.Plan("none")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestBackendReadsDataAndEntries(t *testing.T) {
	b, _, root := runBackend(t, answering)
	path := filepath.Join(t.TempDir(), "users.csv")
	require.NoError(t, os.WriteFile(path, []byte("a\n1\n2\n"), 0o600))
	rows, err := b.ReadData(path)
	require.NoError(t, err)
	assert.Len(t, rows, 2)
	_, err = b.HistoryEntry("none")
	require.ErrorIs(t, err, store.ErrNotFound)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	_, err = b.HistoryEntry("none")
	require.Error(t, err)
}
