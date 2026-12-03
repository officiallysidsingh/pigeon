// Command pigeon is a terminal client for testing REST and gRPC APIs.
package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
	"github.com/officiallysidsingh/pigeon/internal/cli"
)

// Set at link time with -ldflags "-X main.version=...".
var version, commit, date = "dev", "none", "unknown"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	build := buildinfo.Info{Version: version, Commit: commit, Date: date}
	deps := cli.Deps{
		Stdin:     os.Stdin,
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		Getenv:    os.Getenv,
		HomeDir:   os.UserHomeDir,
		Build:     build,
		NewEngine: cli.DefaultEngine(build),

		StdinIsTerminal: func() bool { return cli.IsTerminal(os.Stdin) },
	}
	deps.RunTUI = cli.DefaultTUI(deps)
	code := cli.Execute(ctx, deps, os.Args[1:])
	stop()
	os.Exit(code)
}
