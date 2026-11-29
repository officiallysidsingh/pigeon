package cli

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func (a *app) runCommand() *cobra.Command {
	var env, output string
	var vars []string
	cmd := &cobra.Command{
		Use:   "run <ref>",
		Short: "Send a saved request and print the response",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.run(store.Ref(args[0]), env, vars, output)
		},
	}
	f := cmd.Flags()
	f.StringVar(&env, "env", "", "environment to take variables from")
	f.StringArrayVar(&vars, "var", nil, "set a variable, name=value (repeatable)")
	f.StringVarP(&output, "output", "o", "body", "what to print: body, full or json")
	return cmd
}

func (a *app) run(ref store.Ref, env string, vars []string, output string) error {
	if output != "body" && output != "full" && output != "json" {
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
	o := engine.SendOptions{Ref: ref, Env: env, Vars: overrides}
	p, err := e.Prepare(o)
	if err != nil {
		return usageErr("%v", err)
	}
	// When the method cannot be discovered, Send reports why.
	if streaming, err := e.IsStreaming(a.ctx, p); err == nil && streaming {
		return a.runStream(e, o, p, output)
	}
	_, res, err := e.Send(a.ctx, o)
	if err != nil {
		return usageErr("%v", err)
	}
	return a.render(output, normalize(res))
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
