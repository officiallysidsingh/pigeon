package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// Running is a run that was started. Next waits until there are results, or the
// run has ended, and returns all there are; done is set with the last.
type Running interface {
	Next() (results []runLine, done *runEnd)
}

// runLine is what is kept of how one request of a run ended: what its line
// shows and the ID of its history entry. A response is not kept, so that a
// long run stays small.
type runLine struct {
	iteration int // from 1
	row       int // from 1; 0 without a data file
	ref       store.Ref
	status    engine.RunStatus
	code      string        // the status of the response; "" without one
	duration  time.Duration // 0 when nothing was sent
	note      string        // how its checks ended, or why it has no response
	entry     string        // its history entry; "" when it has none
	unsaved   string        // why the history could not take it
}

// failed reports whether the request failed, in whatever way.
func (l runLine) failed() bool {
	return l.status == engine.RunFailed || l.status == engine.RunError || l.status == engine.RunUnsent
}

// runEnd is how a run ended. With err nothing was sent.
type runEnd struct {
	totals engine.RunTotals
	err    error
}

// Plan asks the engine for what a run of ref sends.
func (b storeBackend) Plan(ref store.Ref) (engine.Plan, error) {
	plan, err := b.engine.Plan(ref, true)
	var broken *engine.BrokenFilesError
	if !errors.As(err, &broken) {
		return plan, b.plain(err)
	}
	first := b.plain(broken.Errs[0])
	if n := len(broken.Errs); n > 1 {
		return plan, fmt.Errorf("%d files cannot be read; the first: %w", n, first)
	}
	return plan, first
}

// ReadData reads the data file at path.
func (b storeBackend) ReadData(path string) ([]engine.Row, error) { return engine.ReadData(path) }

// StartRun runs plan with the engine.
func (b storeBackend) StartRun(ctx context.Context, plan engine.Plan, o engine.RunOptions) Running {
	r := &engineRun{}
	r.some.L = &r.mu
	go func() {
		totals, err := b.engine.Run(ctx, plan, o, func(res engine.RunResult) { r.add(b.lineOf(res)) })
		r.finish(runEnd{totals: totals, err: b.plain(err)})
	}()
	return r
}

// engineRun holds the results of a run until they are asked for.
type engineRun struct {
	mu    sync.Mutex
	some  sync.Cond // there are results, or the run has ended
	lines []runLine
	end   *runEnd
}

func (r *engineRun) add(l runLine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lines = append(r.lines, l)
	r.some.Broadcast()
}

func (r *engineRun) finish(end runEnd) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.end = &end
	r.some.Broadcast()
}

// Next waits for results.
func (r *engineRun) Next() ([]runLine, *runEnd) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(r.lines) == 0 && r.end == nil {
		r.some.Wait()
	}
	lines := r.lines
	r.lines = nil
	return lines, r.end
}

// lineOf is what is kept of r.
func (b storeBackend) lineOf(r engine.RunResult) runLine {
	l := runLine{iteration: r.Iteration, row: r.Row, ref: r.Ref, status: r.Status, duration: r.Result.Duration,
		note: b.noteOf(r), entry: r.EntryID}
	if r.Unsaved != nil {
		l.unsaved = friendly(b.plain(r.Unsaved))
	}
	switch res := r.Result; {
	case res.Err != "":
	case res.REST != nil:
		l.code = strconv.Itoa(res.REST.Status)
	case res.GRPC != nil:
		l.code = clean(res.GRPC.Code)
	}
	return l
}

// noteOf says of r how its checks ended or, in the words of the response
// pane, why there is no response.
func (b storeBackend) noteOf(r engine.RunResult) string {
	switch r.Status {
	case engine.RunSkipped:
		return clean(r.Skipped)
	case engine.RunPassed:
		if n := len(r.Result.Checks); n > 0 {
			return plural(n, "check")
		}
		return ""
	case engine.RunFailed:
		return testsOf(r.Result).failedText()
	}
	f := failure{res: r.Result, err: b.plain(r.Err), spec: r.Prepared.Saved}
	var missing *core.MissingVariablesError
	if errors.As(r.Err, &missing) { // the pane's advice is about its own environment
		return labelNotSent + ": " + friendly(missing) + "."
	}
	if r.Err == nil {
		f.spec = core.NewRedactor(r.Prepared.Resolved.Secrets).Request(r.Prepared.Resolved.Request)
	}
	x := explain(f)
	if strings.HasPrefix(x.text, x.label) {
		return x.text
	}
	return x.label + ": " + x.text
}
