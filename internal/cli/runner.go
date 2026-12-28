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
	case f.dataGiven && f.data == "":
		return usageErr("give --data a .csv or .json file")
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

// runPlan runs what planOf found.
func (a *app) runPlan(e *engine.Engine, plan engine.Plan, planErr error, f runFlags, vars map[string]string) error {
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
	o := engine.RunOptions{Env: f.env, Vars: vars, NoHistory: f.noHistory, Bail: f.bail, Iterations: f.iterations, Delay: f.delay}
	if f.data != "" {
		var err error
		if o.Rows, err = engine.ReadData(f.data); err != nil {
			return usageErr("%s", err)
		}
	}
	files, err := reportFiles(f.reports, f.data)
	if err != nil {
		return err
	}
	for _, m := range plan.Absent {
		warnAbsent(a.d.Stderr, m)
	}
	return a.runAll(e, plan, o, f.output, files)
}

// runAll sends the requests of plan. It prints a line for each as it ends
// and then the totals or, in json mode, only the report at the end; and it
// writes the reports.
func (a *app) runAll(e *engine.Engine, plan engine.Plan, o engine.RunOptions, output string, files []reportFile) error {
	l := newRunLines(a, plan, o, output == "full")
	rep := newRunReport(plan, o)
	keep := output == "json" || len(files) > 0
	totals, err := e.Run(a.ctx, plan, o, func(r engine.RunResult) {
		why := whyNot(e.Store, r)
		if output != "json" {
			l.result(r, why)
		}
		if keep {
			rep.add(r, why)
		}
	})
	if err != nil {
		return usageErr("%s", attempt{st: e.Store, env: o.Env}.notSent(err))
	}
	if output == "json" {
		_, _ = a.d.Stdout.Write(rep.json(totals))
	} else {
		l.totals(totals)
	}
	code := exitForRun(totals)
	if !a.writeReports(files, rep, totals) && code == ExitOK {
		code = ExitUsage
	}
	return exitError(code)
}

// whyNot says in a few words why the request of r did not complete, or was
// not sent. It is "" for one that was answered.
func whyNot(st *store.Store, r engine.RunResult) string {
	var invalid *core.ValidationError
	switch {
	case r.Status == engine.RunSkipped:
		return r.Skipped
	case r.Status == engine.RunStopped:
		return "cancelled"
	case errors.As(r.Err, &invalid):
		return clean(strings.Join(invalid.Plain(), "; "))
	case r.Err != nil:
		return clean(describe(st, r.Err))
	case r.Status == engine.RunError || r.Status == engine.RunUnsent:
		return clean(explained(normalize(r.Result), r.Prepared).Err)
	}
	return ""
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
	below      string // what every name leaves out: the reference of what is run and a /
	width      int    // of the column of names
	full       bool
	iterations int
	rows       int    // of the data file
	heading    string // the one printed last
}

func newRunLines(a *app, plan engine.Plan, o engine.RunOptions, full bool) *runLines {
	l := &runLines{a: a, below: string(plan.Ref) + "/", full: full, iterations: o.Iterations, rows: len(o.Rows)}
	for _, ref := range plan.Requests {
		if w := ansi.StringWidth(l.name(ref)); w <= maxNameColumn {
			l.width = max(l.width, w)
		} else {
			l.width = maxNameColumn
		}
	}
	return l
}

// roundName names one round of a run, in which each request is sent once: by
// its iteration when there are several, and by its row when there is a data
// file. It is "" for the only round of a run without one.
func roundName(iteration, iterations, row, rows int) string {
	var parts []string
	if iterations > 1 {
		parts = append(parts, fmt.Sprintf("iteration %d of %d", iteration, iterations))
	}
	if rows > 0 {
		parts = append(parts, fmt.Sprintf("row %d of %d", row, rows))
	}
	return strings.Join(parts, ", ")
}

// name is ref as the lines show it.
func (l *runLines) name(ref store.Ref) string { return clean(strings.TrimPrefix(string(ref), l.below)) }

// labels are the words the lines start with.
var labels = map[engine.RunStatus]string{engine.RunPassed: "PASS", engine.RunFailed: "FAIL", engine.RunError: "ERR ",
	engine.RunUnsent: "ERR ", engine.RunSkipped: "SKIP", engine.RunStopped: "STOPPED"}

// result prints how one request ended; why is what whyNot says of it.
func (l *runLines) result(r engine.RunResult, why string) {
	out := l.a.d.Stdout
	if h := roundName(r.Iteration, l.iterations, r.Row, l.rows); h != l.heading {
		if l.heading != "" {
			fmt.Fprintln(out)
		}
		fmt.Fprintln(out, strings.ToUpper(h[:1])+h[1:])
		l.heading = h
	}
	name := l.name(r.Ref)
	name += strings.Repeat(" ", max(0, l.width-ansi.StringWidth(name)))
	fmt.Fprintln(out, strings.TrimRight("  "+labels[r.Status]+"  "+name+"  "+outcome(r, why), " "))
	if r.Status == engine.RunPassed && !l.full || r.Status == engine.RunStopped {
		return
	}
	for _, line := range resultLines(r.Result, l.full) {
		fmt.Fprintf(out, "        %s\n", line)
	}
}

// outcome is what the line of r says after its name.
func outcome(r engine.RunResult, why string) string {
	switch {
	case r.Status == engine.RunStopped:
		return ""
	case why != "":
		return why
	}
	text := fmt.Sprintf("%-3s  %6s", clean(statusOf(r.Result)), core.FormatDuration(r.Result.Duration))
	if n := len(r.Result.Checks); n > 0 && r.Status == engine.RunPassed {
		text += "   " + counted(n, "check")
	}
	return text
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
