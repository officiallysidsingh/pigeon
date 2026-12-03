package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/text/unicode/norm"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// runLong is the long help of run.
const runLong = `Send a saved request and print the response.

<request> is the request's path below collections/, without .yaml, as printed
by pigeon list. Variables are filled in from --var, then from the environment
named by --env, then from the collection.

A client-streaming or bidirectional gRPC method reads its messages from
standard input, one JSON object per line.`

// runExamples is the examples block of the help of run.
const runExamples = `  pigeon run demo/hello
  pigeon run demo/hello --env staging --var id=42
  pigeon run demo/hello -o json | jq .status`

// outputModes are the values of --output.
var outputModes = []string{"body", "full", "json"}

func (a *app) runCommand() *cobra.Command {
	var env, output string
	var noHistory bool
	var vars []string
	cmd := &cobra.Command{
		Use:               "run <request>",
		Short:             "Send a saved request and print the response",
		Long:              runLong,
		Example:           runExamples,
		Args:              oneRequest,
		ValidArgsFunction: a.completeFrom(requestRefs, true),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.run(args[0], env, vars, output, noHistory)
		},
	}
	cmd.SetUsageTemplate(cmd.UsageTemplate() + exitCodesHelp())
	f := cmd.Flags()
	f.StringVar(&env, "env", "", "take variables from the environment called `name`")
	f.StringArrayVar(&vars, "var", nil, "set a variable, `name=value` (repeatable)")
	f.BoolVar(&noHistory, "no-history", false, "do not record this request in the history")
	f.StringVarP(&output, "output", "o", "body", "output `mode`: body, full or json")
	// the flags are defined just above, so registering cannot fail
	_ = cmd.RegisterFlagCompletionFunc("env", a.completeFrom(environmentNames, false))
	_ = cmd.RegisterFlagCompletionFunc("output", func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return offer(outputModes, toComplete)
	})
	return cmd
}

// oneRequest accepts exactly one argument, the request to run, and says
// what to give when there is none.
func oneRequest(_ *cobra.Command, args []string) error {
	switch len(args) {
	case 1:
		return nil
	case 0:
		return usageErr("give a request to run, for example: pigeon run demo/hello" + seeList)
	}
	return usageErr("give one request to run, not %d (see: pigeon run --help)", len(args))
}

func (a *app) run(arg, env string, vars []string, output string, noHistory bool) error {
	if !slices.Contains(outputModes, output) {
		return usageErr("invalid --output %q: use body, full or json", output)
	}
	overrides, err := parseVars(vars)
	if err != nil {
		return err
	}
	e, err := a.engine()
	if err != nil {
		return err
	}
	o := engine.SendOptions{Ref: store.Ref(arg), Env: env, Vars: overrides, NoHistory: noHistory}
	var p engine.Prepared
	o.Ref, p, err = prepare(o.Ref, func(ref store.Ref) (engine.Prepared, error) {
		o.Ref = ref
		return e.Prepare(o)
	})
	t := attempt{st: e.Store, arg: arg, ref: o.Ref, env: env, saved: p.Saved}
	if err != nil {
		return usageErr("%s", t.notSent(err))
	}
	if done, err := a.runGRPC(e, o, p, output); done {
		return err
	}
	_, res, err := e.Send(a.ctx, o)
	if err != nil {
		return usageErr("%s", t.notSent(err))
	}
	return a.render(output, explained(normalize(res), p))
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
		res := core.Result{Kind: core.KindGRPC, Err: err.Error(), Reason: core.ReasonOf(err)}
		a.record(e, o, p, res, nil)
		return true, a.render(output, explained(res, p))
	}
	if m.Kind == rpc.Unary {
		return false, nil
	}
	return true, a.runStream(e, o, m.Kind, output)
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
