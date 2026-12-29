package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// RunStreamTimeout bounds a stream in a run when its request sets no
// timeout: one that never ends would keep the run from ending.
const RunStreamTimeout = 30 * time.Second

// RunOptions says how to run a plan.
type RunOptions struct {
	Env        string
	Vars       map[string]string
	NoHistory  bool
	Bail       bool          // stop at the first failure
	Iterations int           // how often to run all of it, at least 1
	Rows       []Row         // run it once for each, in every iteration; none runs it once
	Delay      time.Duration // between one request and the next
}

// RunStatus is how a request of a run ended.
type RunStatus string

// The ways a request of a run ends.
const (
	RunPassed  RunStatus = "passed"  // see core.Result.Succeeded
	RunFailed  RunStatus = "failed"  // an error status, or a failed check or capture
	RunError   RunStatus = "error"   // sent, and did not complete
	RunUnsent  RunStatus = "unsent"  // could not be sent
	RunSkipped RunStatus = "skipped" // nothing to send
	RunStopped RunStatus = "stopped" // cancelled while it was running
)

// RunResult is how one request of a run ended.
type RunResult struct {
	Iteration int // from 1
	Row       int // from 1; 0 without a data file
	Ref       store.Ref
	Status    RunStatus
	Prepared  Prepared
	Result    core.Result // zero when nothing was sent
	Err       error       // why it could not be prepared
	Skipped   string      // why it was skipped
	EntryID   string      // its entry in the history; "" when it has none
	Unsaved   error       // why the history could not take it
}

// RunTotals counts how the requests of a run ended.
type RunTotals struct {
	Requests                                                 int // all there were to send
	Passed, Failed, Errors, Unsent, Skipped, Stopped, NotRun int
	Duration                                                 time.Duration // delays included
	Cancelled                                                bool          // the run was cancelled before its end
}

// Count adds a request that ended as s.
func (t *RunTotals) Count(s RunStatus) {
	counts := map[RunStatus]*int{RunPassed: &t.Passed, RunFailed: &t.Failed, RunError: &t.Errors,
		RunUnsent: &t.Unsent, RunSkipped: &t.Skipped, RunStopped: &t.Stopped}
	*counts[s]++
}

// String is how the requests ended, as "2 passed, 1 failed".
func (t RunTotals) String() string {
	var parts []string
	for _, c := range []struct {
		n    int
		what string
	}{{t.Passed, "passed"}, {t.failures(), "failed"}, {t.Skipped, "skipped"}, {t.Stopped, "stopped"}, {t.NotRun, "not run"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	return strings.Join(parts, ", ")
}

// failures is how many requests failed, in whatever way.
func (t RunTotals) failures() int { return t.Failed + t.Errors + t.Unsent }

// Run sends the requests of plan one after another, as they are saved when
// their turn comes, and calls report as each ends, before the next is sent.
// Each iteration, and each row, starts without captured values; those the
// engine holds are neither used nor changed. Cancelling ctx ends the run. An
// error means that the environment cannot be read, and that nothing was sent.
func (e *Engine) Run(ctx context.Context, plan Plan, o RunOptions, report func(RunResult)) (RunTotals, error) {
	if _, err := e.environment(o.Env); err != nil {
		return RunTotals{}, err
	}
	rows, size := max(1, len(o.Rows)), len(plan.Requests)
	all := size * rows * o.Iterations
	totals, started := RunTotals{Requests: all, NotRun: all}, e.now()
	var values *captured
	for i := range all {
		if i%size == 0 {
			values = &captured{}
		}
		if !wait(ctx, i, o.Delay) {
			totals.Cancelled = true
			break
		}
		s := SendOptions{Ref: plan.Requests[i%size], Env: o.Env, Vars: o.Vars, NoHistory: o.NoHistory, values: values}
		row := 0
		if len(o.Rows) > 0 {
			row = i/size%rows + 1
			s.row = o.Rows[row-1]
		}
		r := e.runOne(ctx, s)
		r.Iteration, r.Row, r.Ref = i/(size*rows)+1, row, s.Ref
		totals.Count(r.Status)
		totals.NotRun--
		report(r)
		if o.Bail && totals.failures() > 0 {
			break
		}
	}
	totals.Cancelled = totals.Cancelled || totals.Stopped > 0
	totals.Duration = e.now().Sub(started)
	return totals, nil
}

// wait waits for d before request number i, but not before the first. It is
// false when ctx has ended.
func wait(ctx context.Context, i int, d time.Duration) bool {
	if i > 0 && d > 0 {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}
	return ctx.Err() == nil
}

// runOne sends one request of a run and says how it ended.
func (e *Engine) runOne(ctx context.Context, o SendOptions) RunResult {
	p, err := e.Prepare(o)
	if err != nil {
		return RunResult{Prepared: p, Status: RunUnsent, Err: err}
	}
	r := RunResult{Prepared: p}
	var messages []core.StreamMessage
	if p.Resolved.Request.Kind != core.KindGRPC {
		r.Result, r.Err = e.send(ctx, p)
	} else {
		messages = e.runGRPC(ctx, &r)
	}
	if r.Skipped != "" {
		r.Status = RunSkipped
		return r
	}
	if r.Err == nil && !o.NoHistory {
		r.EntryID, r.Unsaved = e.record(r.Prepared, r.Result, messages)
	}
	r.Status = statusOf(ctx, r)
	return r
}

// statusOf is how the request of r, which was not skipped, ended.
func statusOf(ctx context.Context, r RunResult) RunStatus {
	switch {
	case r.Err != nil || r.Result.Reason.NotSent():
		return RunUnsent
	case r.Result.Err != "" && ctx.Err() != nil:
		return RunStopped
	case r.Result.Err != "" || r.Result.REST == nil && r.Result.GRPC == nil:
		return RunError
	case r.Result.Succeeded():
		return RunPassed
	}
	return RunFailed
}

// runGRPC calls the method of the gRPC request r has prepared: a unary one
// as Send does, and a stream to its end, whose messages it returns. A method
// that takes a stream of messages is skipped when the request has none.
func (e *Engine) runGRPC(ctx context.Context, r *RunResult) []core.StreamMessage {
	started := e.now()
	m, err := e.Method(ctx, r.Prepared)
	switch {
	case err != nil:
		r.Result = e.undiscovered(r.Prepared, started, err)
	case m.Kind == rpc.Unary:
		r.Result, r.Err = e.send(ctx, r.Prepared)
	case m.Kind == rpc.ServerStream:
		return e.runStream(ctx, r, e.open)
	case len(r.Prepared.Resolved.Request.GRPC.Messages) > 0:
		return e.runStream(ctx, r, e.openMessages)
	default:
		r.Skipped = "no messages to send"
	}
	return nil
}

// runStream reads the stream of the request r has prepared, opened with
// open, to its end, and returns its messages.
func (e *Engine) runStream(ctx context.Context, r *RunResult, open func(context.Context, Prepared) (Session, error)) []core.StreamMessage {
	if g := *r.Prepared.Resolved.Request.GRPC; g.Timeout == 0 {
		g.Timeout = RunStreamTimeout
		r.Prepared.Resolved.Request.GRPC = &g
	}
	started := e.now()
	var w Window
	s, err := open(ctx, r.Prepared)
	if err != nil {
		r.Result = e.undiscovered(r.Prepared, started, err)
	} else {
		r.Result = collect(s, &w)
	}
	return w.Messages()
}

// collect reads s to its end, keeping its messages in w, and returns how it
// ended.
func collect(s Session, w *Window) core.Result {
	var done core.Result
	for ev := range s.Events() {
		if ev.Done != nil {
			done = *ev.Done
		} else {
			w.Add(*ev.Message)
		}
	}
	return done
}

// RoundName names one round of a run, in which each request is sent once: by
// its iteration when there are several, and by its row when there is a data
// file. It is "" for the only round of a run without one.
func RoundName(iteration, iterations, row, rows int) string {
	var parts []string
	if iterations > 1 {
		parts = append(parts, fmt.Sprintf("iteration %d of %d", iteration, iterations))
	}
	if rows > 0 {
		parts = append(parts, fmt.Sprintf("row %d of %d", row, rows))
	}
	return strings.Join(parts, ", ")
}
