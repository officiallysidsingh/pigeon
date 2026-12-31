package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/text/unicode/norm"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// runLong is the long help of run.
const runLong = `Send a saved request and print the response, or every request of a collection
or folder and print how each one ended.

<request> is the request's path below collections/, without .yaml, as printed
by pigeon list. <folder> is the path of a collection or folder in the same way.
Variables are filled in from --var, then from the environment named by --env,
then from the collection.

A collection or folder is a run: its requests are sent in their running order,
and the values one captures are there for the next. With --bail, --iterations,
--delay, --data or --report a single request is a run too. A run fails, with
exit code 1, when a request in it fails or cannot be sent.

A client-streaming or bidirectional gRPC method is sent the messages listed in
the request's file or, without a list, those read from standard input, one JSON
object per line. A run never reads standard input: it skips such a request when
it has no list.`

// runExamples is the examples block of the help of run.
const runExamples = `  pigeon run demo/hello
  pigeon run demo/hello --env staging --var id=42
  pigeon run demo/hello -o json | jq .status
  pigeon run demo --env staging --bail`

// outputModes are the values of --output.
var outputModes = []string{"body", "full", "json"}

// runFlags are the flags of run.
type runFlags struct {
	env, output string
	vars        []string
	noHistory   bool
	bail        bool
	iterations  int
	delay       time.Duration
	data        string
	dataGiven   bool // --data, with whatever value
	reports     []string
	asRun       bool // one of the flags of a run was given
}

func (a *app) runCommand() *cobra.Command {
	var f runFlags
	cmd := &cobra.Command{
		Use:               "run <request or folder>",
		Short:             "Send a saved request, or all of a collection or folder",
		Long:              runLong,
		Example:           runExamples,
		Args:              oneRequest,
		ValidArgsFunction: a.completeFrom(runnable, true),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.dataGiven = cmd.Flags().Changed("data")
			for _, name := range []string{"bail", "iterations", "delay", "data", "report"} {
				f.asRun = f.asRun || cmd.Flags().Changed(name)
			}
			return a.run(args[0], f)
		},
	}
	cmd.SetUsageTemplate(cmd.UsageTemplate() + exitCodesHelp())
	a.addRunFlags(cmd, &f)
	return cmd
}

// addRunFlags defines the flags of run, which set f.
func (a *app) addRunFlags(cmd *cobra.Command, f *runFlags) {
	fs := cmd.Flags()
	fs.StringVar(&f.env, "env", "", "take variables from the environment called `name`")
	fs.StringArrayVar(&f.vars, "var", nil, "set a variable, `name=value` (repeatable)")
	fs.BoolVar(&f.noHistory, "no-history", false, "do not record what is sent in the history")
	fs.BoolVar(&f.bail, "bail", false, "stop the run at the first failure")
	fs.IntVar(&f.iterations, "iterations", 1, "run everything `n` times")
	fs.DurationVar(&f.delay, "delay", 0, "wait this `time` between requests, for example 500ms")
	fs.StringVar(&f.data, "data", "", "run once for each row of a .csv or .json `file`")
	fs.StringVarP(&f.output, "output", "o", "body", "output `mode`: body, full or json")
	fs.StringArrayVar(&f.reports, "report", nil, "write a report, `format=path`: junit or json")
	// the flags are defined just above, so registering cannot fail
	_ = cmd.MarkFlagFilename("data", "csv", "json")
	_ = cmd.RegisterFlagCompletionFunc("env", a.completeFrom(environmentNames, false))
	_ = cmd.RegisterFlagCompletionFunc("output", func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return offer(outputModes, toComplete)
	})
}

// oneRequest accepts exactly one argument, the request to run, and says
// what to give when there is none.
func oneRequest(_ *cobra.Command, args []string) error {
	switch len(args) {
	case 1:
		return nil
	case 0:
		return usageErr("give a request or folder to run, for example: pigeon run demo/hello" + seeList)
	}
	return usageErr("give one request or folder to run, not %d (see: pigeon run --help)", len(args))
}

func (a *app) run(arg string, f runFlags) error {
	if !slices.Contains(outputModes, f.output) {
		return usageErr("invalid --output %q: use body, full or json", f.output)
	}
	if err := f.checkRun(); err != nil {
		return err
	}
	vars, err := parseVars(f.vars)
	if err != nil {
		return err
	}
	e, err := a.engine()
	if err != nil {
		return err
	}
	if f.asRun || strings.HasSuffix(arg, "/") {
		plan, err := planOf(e, arg)
		if errors.Is(err, store.ErrNotFound) {
			return usageErr("%s", attempt{st: e.Store, arg: arg}.notSent(err))
		}
		return a.runPlan(e, plan, err, f, vars)
	}
	return a.runOne(e, arg, f, vars)
}

// runOne sends the request typed as arg. When there is no such request but
// a collection or folder, it runs that.
func (a *app) runOne(e *engine.Engine, arg string, f runFlags, vars map[string]string) error {
	o := engine.SendOptions{Ref: store.Ref(arg), Env: f.env, Vars: vars, NoHistory: f.noHistory}
	var p engine.Prepared
	var err error
	o.Ref, p, err = prepare(o.Ref, func(ref store.Ref) (engine.Prepared, error) {
		o.Ref = ref
		return e.Prepare(o)
	})
	t := attempt{st: e.Store, arg: arg, ref: o.Ref, env: f.env, saved: p.Saved}
	if err != nil {
		if noSuchRequest(err) {
			if plan, planErr := planOf(e, arg+"/"); found(planErr) {
				return a.runPlan(e, plan, planErr, f, vars)
			}
		}
		return usageErr("%s", t.notSent(err))
	}
	if done, err := a.runGRPC(e, o, p, f.output); done {
		return err
	}
	_, res, err := e.Send(a.ctx, o)
	if err != nil {
		return usageErr("%s", t.notSent(err))
	}
	return a.render(f.output, explained(normalize(res), p))
}

// found reports whether planOf, which returned err, found something to run.
func found(err error) bool {
	var broken *engine.BrokenFilesError
	return err == nil || errors.As(err, &broken)
}

// noSuchRequest reports whether err means that there is no request at the
// reference given, or that there could be none.
func noSuchRequest(err error) bool {
	return errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrInvalidRef) || errors.Is(err, store.ErrReservedName)
}

// prepare prepares the request at ref with try. The reference is looked
// up as typed, so that a file named by hand is found under the name it
// has; when nothing is there it is looked up once more in Unicode's
// composed form (NFC), the one pigeon names files in, because a terminal
// may pass the same text decomposed. It returns the reference that was
// found.
func prepare(ref store.Ref, try func(store.Ref) (engine.Prepared, error)) (store.Ref, engine.Prepared, error) {
	p, err := try(ref)
	if composed := store.Ref(norm.NFC.String(string(ref))); composed != ref && errors.Is(err, store.ErrNotFound) {
		ref = composed
		p, err = try(ref)
	}
	return ref, p, err
}

// runGRPC discovers the method of a gRPC request, once per run, and runs a
// streaming one. A method that cannot be discovered is a call that did not
// complete, reported here. done is false for a REST request, a unary method,
// or an engine without gRPC, which Send then handles; Send finds the method
// in the discovery cache.
func (a *app) runGRPC(e *engine.Engine, o engine.SendOptions, p engine.Prepared, output string) (done bool, err error) {
	if p.Resolved.Request.Kind != core.KindGRPC || e.RPC == nil {
		return false, nil
	}
	m, err := e.Method(a.ctx, p)
	if err != nil {
		res := p.NotCompleted(err)
		a.record(e, o, p, res, nil)
		return true, a.render(output, explained(res, p))
	}
	if m.Kind == rpc.Unary {
		return false, nil
	}
	return true, a.runStream(e, o, inputOf(m.Kind, p), output)
}

// input is where the messages a stream sends come from.
type input int

const (
	fromMessage  input = iota // the one message of a server stream
	fromMessages              // the messages of the request
	fromStdin
)

// inputOf is where the messages of p come from, whose method is of kind.
func inputOf(kind rpc.MethodKind, p engine.Prepared) input {
	switch {
	case kind == rpc.ServerStream:
		return fromMessage
	case len(p.Resolved.Request.GRPC.Messages) > 0:
		return fromMessages
	}
	return fromStdin
}

// record writes a result that Send did not produce to the history, unless o
// says not to. A failure is reported on standard error and changes nothing
// else.
func (a *app) record(e *engine.Engine, o engine.SendOptions, p engine.Prepared, res core.Result, messages []core.StreamMessage) {
	if o.NoHistory {
		return
	}
	if err := e.Record(p, res, messages); err != nil {
		fmt.Fprintf(a.d.Stderr, "pigeon: history: %v\n", err)
	}
}

// parseVars turns name=value flags into a map. A later flag wins.
func parseVars(vars []string) (map[string]string, error) {
	out := make(map[string]string, len(vars))
	for _, v := range vars {
		name, value, ok := strings.Cut(v, "=")
		if !ok {
			return nil, usageErr("invalid --var: use name=value")
		}
		if name == "" {
			return nil, usageErr("invalid --var: name is empty")
		}
		out[name] = value
	}
	return out, nil
}

// normalize makes a result that neither failed nor carries a response count
// as a transport failure, so printing never meets a missing response.
func normalize(res core.Result) core.Result {
	if res.Err == "" && res.REST == nil && res.GRPC == nil {
		res.Err = "no response"
	}
	return res
}
