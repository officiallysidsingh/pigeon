package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/text/unicode/norm"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// maxNameColumn is the widest the column of names in the lines of a run
// gets. A longer name is printed whole and moves its own line only.
const maxNameColumn = 40

// checkRun says what is wrong with the flags of a run.
func (f runFlags) checkRun() error {
	switch {
	case f.iterations < 1:
		return usageErr("invalid --iterations %d: use 1 or more", f.iterations)
	case f.delay < 0:
		return usageErr("invalid --delay %s: use 0 or more", f.delay)
	}
	return nil
}

// planOf is the plan of what was typed as arg. A / at its end asks for a
// folder. Like a request, it is looked up as typed and then in Unicode's
// composed form.
func planOf(e *engine.Engine, arg string) (engine.Plan, error) {
	typed, folder := strings.CutSuffix(arg, "/")
	plan, err := e.Plan(store.Ref(typed), folder)
	if composed := norm.NFC.String(typed); composed != typed && errors.Is(err, store.ErrNotFound) {
		return e.Plan(store.Ref(composed), folder)
	}
	return plan, err
}

// runPlan runs what planOf found: it prints a line for each request as it
// ends, and then the totals.
func (a *app) runPlan(e *engine.Engine, plan engine.Plan, planErr error, f runFlags, vars map[string]string) error {
	if f.output == "json" {
		return usageErr("a run cannot print json: use --output body or full")
	}
	var broken *engine.BrokenFilesError
	switch {
	case errors.As(planErr, &broken):
		for _, err := range broken.Errs {
			fmt.Fprintf(a.d.Stderr, "pigeon: %s\n", describe(e.Store, err))
		}
		return usageErr("nothing was sent")
	case planErr != nil:
		return usageErr("%s", describe(e.Store, planErr))
	case len(plan.Requests) == 0:
		return usageErr("%s has no requests", shown(string(plan.Ref)))
	}
	for _, m := range plan.Absent {
		warnAbsent(a.d.Stderr, m)
	}
	l := newRunLines(a, e, plan, f)
	totals, err := e.Run(a.ctx, plan, engine.RunOptions{Env: f.env, Vars: vars, NoHistory: f.noHistory, Bail: f.bail,
		Iterations: f.iterations, Delay: f.delay}, l.result)
	if err != nil {
		return usageErr("%s", attempt{st: e.Store, env: f.env}.notSent(err))
	}
	l.totals(totals)
	return exitError(exitForRun(totals))
}

// exitForRun is the exit code of a run that ended with t.
func exitForRun(t engine.RunTotals) int {
	switch {
	case t.Cancelled:
		return ExitTransport
	case t.Failed+t.Unsent > 0:
		return ExitFailed
	case t.Errors > 0:
		return ExitTransport
	case t.Passed > 0:
		return ExitOK
	}
	return ExitUsage // nothing was sent
}

// runLines prints a run.
type runLines struct {
	a          *app
	st         *store.Store
	below      string // what every name leaves out: the reference of what is run and a /
	width      int    // of the column of names
	full       bool
	iterations int
	iteration  int // the one printed last
}

func newRunLines(a *app, e *engine.Engine, plan engine.Plan, f runFlags) *runLines {
	l := &runLines{a: a, st: e.Store, below: string(plan.Ref) + "/", full: f.output == "full", iterations: f.iterations}
	for _, ref := range plan.Requests {
		if w := ansi.StringWidth(l.name(ref)); w <= maxNameColumn {
			l.width = max(l.width, w)
		} else {
			l.width = maxNameColumn
		}
	}
	return l
}

// name is ref as the lines show it.
func (l *runLines) name(ref store.Ref) string { return clean(strings.TrimPrefix(string(ref), l.below)) }

// labels are the words the lines start with.
var labels = map[engine.RunStatus]string{engine.RunPassed: "PASS", engine.RunFailed: "FAIL", engine.RunError: "ERR ",
	engine.RunUnsent: "ERR ", engine.RunSkipped: "SKIP", engine.RunStopped: "STOPPED"}

// result prints how one request ended.
func (l *runLines) result(r engine.RunResult) {
	out := l.a.d.Stdout
	if l.iterations > 1 && r.Iteration != l.iteration {
		if l.iteration > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "Iteration %d of %d\n", r.Iteration, l.iterations)
		l.iteration = r.Iteration
	}
	name := l.name(r.Ref)
	name += strings.Repeat(" ", max(0, l.width-ansi.StringWidth(name)))
	fmt.Fprintln(out, strings.TrimRight("  "+labels[r.Status]+"  "+name+"  "+l.outcome(r), " "))
	if r.Status == engine.RunPassed && !l.full || r.Status == engine.RunStopped {
		return
	}
	for _, line := range resultLines(r.Result, l.full) {
		fmt.Fprintf(out, "        %s\n", line)
	}
}

// outcome is what the line of r says after its name.
func (l *runLines) outcome(r engine.RunResult) string {
	switch r.Status {
	case engine.RunSkipped:
		return r.Skipped
	case engine.RunStopped:
		return ""
	case engine.RunError, engine.RunUnsent:
		if r.Err != nil {
			return l.unsent(r.Err)
		}
		return clean(explained(normalize(r.Result), r.Prepared).Err)
	}
	text := fmt.Sprintf("%-3s  %6s", clean(statusOf(r.Result)), core.FormatDuration(r.Result.Duration))
	if n := len(r.Result.Checks); n > 0 && r.Status == engine.RunPassed {
		text += "   " + counted(n, "check")
	}
	return text
}

// unsent says in a few words why a request could not be sent.
func (l *runLines) unsent(err error) string {
	var invalid *core.ValidationError
	if !errors.As(err, &invalid) {
		return clean(describe(l.st, err))
	}
	return clean(strings.Join(invalid.Plain(), "; "))
}

// statusOf is the status of a response as the lines show it.
func statusOf(res core.Result) string {
	if res.GRPC != nil {
		return res.GRPC.Code
	}
	return strconv.Itoa(res.REST.Status)
}

// counted is n and what there are n of.
func counted(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// totals prints the last line.
func (l *runLines) totals(t engine.RunTotals) {
	var parts []string
	for _, c := range []struct {
		n    int
		what string
	}{{t.Passed, "passed"}, {t.Failed + t.Errors + t.Unsent, "failed"}, {t.Skipped, "skipped"}, {t.Stopped, "stopped"}, {t.NotRun, "not run"}} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	fmt.Fprintf(l.a.d.Stdout, "\n%s: %s   %s\n", counted(t.Requests, "request"), strings.Join(parts, ", "), core.FormatDuration(t.Duration))
}
