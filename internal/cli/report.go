package cli

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// reportFile is a report to write.
type reportFile struct {
	path  string // as given
	at    string // path, or the file it is a symbolic link to
	write func(*runReport, engine.RunTotals) []byte
}

// reportFormats are the formats of --report.
var reportFormats = map[string]func(*runReport, engine.RunTotals) []byte{"junit": (*runReport).junit, "json": (*runReport).json}

// reportFiles reads the values of --report, and checks that each file can
// be written and replaces neither another report nor the data file.
func reportFiles(given []string, data string) ([]reportFile, error) {
	var out []reportFile
	for _, g := range given {
		format, path, _ := strings.Cut(g, "=")
		f := reportFile{path: path, at: path, write: reportFormats[format]}
		if f.write == nil || path == "" {
			return nil, usageErr("invalid --report %q: use junit=<path> or json=<path>", g)
		}
		if target, err := filepath.EvalSymlinks(path); err == nil {
			f.at = target
		}
		if data != "" && sameFile(f.at, data) {
			return nil, usageErr("the report %s would replace the data file", path)
		}
		for _, other := range out {
			if sameFile(f.at, other.at) {
				return nil, usageErr("the report %s would replace another one", path)
			}
		}
		if err := f.try(); err != nil {
			return nil, usageErr("%s", f.failed(err))
		}
		out = append(out, f)
	}
	return out, nil
}

// sameFile reports whether a and b name one file, which need not be there.
func sameFile(a, b string) bool {
	ai, aErr := os.Stat(a)
	bi, bErr := os.Stat(b)
	if aErr == nil && bErr == nil {
		return os.SameFile(ai, bi)
	}
	da, aErr := os.Stat(filepath.Dir(a))
	db, bErr := os.Stat(filepath.Dir(b))
	return aErr == nil && bErr == nil && os.SameFile(da, db) && filepath.Base(a) == filepath.Base(b)
}

// try finds out whether the report can be written, and changes nothing.
func (f reportFile) try() error {
	if info, err := os.Stat(f.at); err == nil && !info.Mode().IsRegular() {
		return errors.New("not an ordinary file")
	}
	tmp, err := f.temporary(nil)
	_ = os.Remove(tmp)
	return err
}

// temporary writes data to a new file beside the report and returns its
// name. Others may read it as far as the system's settings let them: a
// report is made to be read by another program.
func (f reportFile) temporary(data []byte) (string, error) {
	name := filepath.Join(filepath.Dir(f.at), "."+filepath.Base(f.at)+"-"+rand.Text()+".tmp")
	file, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return name, err
	}
	_, err = file.Write(data)
	return name, errors.Join(err, file.Close())
}

// save writes data to the report, which is replaced as a whole.
func (f reportFile) save(data []byte) error {
	tmp, err := f.temporary(data)
	if err == nil {
		err = os.Rename(tmp, f.at)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// failed says that the report cannot be written because of err, leaving out
// the name of the temporary file.
func (f reportFile) failed(err error) string {
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		err = pathErr.Err
	case errors.As(err, &linkErr):
		err = linkErr.Err
	}
	return fmt.Sprintf("cannot write the report %s: %s", f.path, err)
}

// writeReports writes every report. It says on standard error which cannot
// be written, and is then false.
func (a *app) writeReports(files []reportFile, rep *runReport, totals engine.RunTotals) bool {
	all := true
	for _, f := range files {
		if err := f.save(f.write(rep, totals)); err != nil {
			fmt.Fprintf(a.d.Stderr, "pigeon: %s\n", f.failed(err))
			all = false
		}
	}
	return all
}

// runReport collects what the reports say of a run. It keeps no response,
// and secrets only as ***.
type runReport struct {
	plan             engine.Plan
	env              string
	started          time.Time
	iterations, rows int
	rounds           []round // those that began, and always the first
}

// round is one time through the requests of a plan.
type round struct {
	iteration, row int // the row is 0 without a data file
	requests       []reported
}

// reported is one request of a run.
type reported struct {
	ref             store.Ref
	status          engine.RunStatus // notRun for one that was not reached
	reason          string           // why it did not pass
	kind            core.Kind
	method, address string // of a request that was sent, as the history has them
	code            string // of the answer: an HTTP status or a gRPC one
	started         time.Time
	duration        time.Duration
	results         jsonResults
}

// notRun is the status of a request a run did not get to.
const notRun engine.RunStatus = "not_run"

func newRunReport(plan engine.Plan, o engine.RunOptions) *runReport {
	return &runReport{plan: plan, env: o.Env, started: time.Now(), iterations: o.Iterations, rows: len(o.Rows),
		rounds: []round{{iteration: 1, row: min(1, len(o.Rows))}}}
}

// add notes how a request ended; why is what whyNot says of it.
func (rep *runReport) add(r engine.RunResult, why string) {
	last := &rep.rounds[len(rep.rounds)-1]
	if last.iteration != r.Iteration || last.row != r.Row {
		rep.rounds = append(rep.rounds, round{iteration: r.Iteration, row: r.Row})
		last = &rep.rounds[len(rep.rounds)-1]
	}
	out := reported{ref: r.Ref, status: r.Status, reason: why, kind: r.Prepared.Saved.Kind,
		started: r.Result.Started, duration: r.Result.Duration, results: maskedResults(r.Result)}
	if why == "" {
		out.code = statusOf(r.Result)
	}
	if r.Status == engine.RunFailed {
		out.reason = clean(strings.Join(resultLines(r.Result, false), "; "))
		if out.reason == "" {
			out.reason = "status " + clean(out.code)
		}
	}
	if r.Status != engine.RunUnsent && r.Status != engine.RunSkipped {
		out.method, out.address = addressOf(r)
	}
	last.requests = append(last.requests, out)
}

// addressOf is what the request of r was sent to, with its secrets replaced
// as the history does.
func addressOf(r engine.RunResult) (method, address string) {
	sent := core.NewHistoryEntry("", time.Time{}, "", "", r.Prepared.Saved, r.Prepared.Resolved, core.Result{Captures: r.Result.Captures}).Sent
	if g := sent.GRPC; g != nil {
		return "", g.Target + "/" + g.Service + "/" + g.Method
	}
	return sent.REST.Method, sent.REST.URL
}

// maskedResults is newJSONResults with each value captured as pigeon shows
// it: cut when it is long, and with every secret in it replaced.
func maskedResults(res core.Result) jsonResults {
	out := newJSONResults(res)
	for i, c := range res.Captures {
		out.Captures[i].Value = c.Shown
	}
	return out
}

// complete is the requests of r and, after them, those it did not get to.
func (rep *runReport) complete(r round) []reported {
	out := r.requests
	for _, ref := range rep.plan.Requests[len(r.requests):] {
		out = append(out, reported{ref: ref, status: notRun, reason: "not run"})
	}
	return out
}
