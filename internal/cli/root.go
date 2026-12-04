package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"

	"github.com/officiallysidsingh/pigeon/internal/buildinfo"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rest"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
	"github.com/officiallysidsingh/pigeon/internal/tui"
)

// Deps is everything the command line takes from the outside world.
type Deps struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	HomeDir        func() (string, error)
	Build          buildinfo.Info
	NewEngine      func(root string, debug bool) (*engine.Engine, error)
	RunTUI         func(ctx context.Context, e *engine.Engine) error // nil prints the help
	// StdinIsTerminal reports whether Stdin is a terminal, so that someone
	// is typing what a stream reads. Nil means it is not.
	StdinIsTerminal func() bool

	feedDone func() // called when a stream's input goroutine returns; for tests
}

// app holds the dependencies and the persistent flags shared by every
// command.
type app struct {
	ctx   context.Context // set once by Execute
	d     Deps
	home  string
	debug bool
}

// errSilent marks a codeError whose exit code is the whole story: nothing is
// printed for it.
var errSilent = errors.New("exit status")

// codeError is an error that carries the process exit code.
type codeError struct {
	code int
	err  error
}

func (e *codeError) Error() string { return e.err.Error() }

func (e *codeError) Unwrap() error { return e.err }

// usageErr is a codeError with ExitUsage.
func usageErr(format string, args ...any) error {
	return &codeError{code: ExitUsage, err: fmt.Errorf(format, args...)}
}

// Execute runs pigeon with args and returns the process exit code. It never
// exits the process and reads nothing but what d gives it.
func Execute(ctx context.Context, d Deps, args []string) int {
	a := &app{ctx: ctx, d: d}
	cmd := a.rootCommand()
	if args == nil {
		args = []string{} // nil would make cobra read os.Args
	}
	cmd.SetArgs(args)
	cmd.SetIn(d.Stdin)
	cmd.SetOut(d.Stdout)
	cmd.SetErr(d.Stderr)
	err := cmd.ExecuteContext(ctx)
	if err == nil {
		return ExitOK
	}
	code := &codeError{}
	if !errors.As(err, &code) {
		code = &codeError{code: ExitUsage, err: err}
	}
	if !errors.Is(code.err, errSilent) {
		fmt.Fprintf(d.Stderr, "pigeon: %v\n", code)
	}
	return code.code
}

// Root returns the command tree Execute runs, built on d, without running
// it. The documentation tests walk it to keep the usage guide in step with
// the commands and flags.
func Root(d Deps) *cobra.Command {
	a := &app{ctx: context.Background(), d: d}
	return a.rootCommand()
}

func (a *app) rootCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pigeon",
		Short: "A terminal client for testing REST and gRPC APIs",
		Long: `A terminal client for testing REST and gRPC APIs.

Run pigeon with no command to open the interface. The commands below use the
same workspace without it, for scripts: pigeon list prints the saved requests
and pigeon run sends one.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE:          a.runRoot,
	}
	cmd.PersistentFlags().StringVar(&a.home, "home", "", "use the workspace in `dir` (overrides PIGEON_HOME)")
	cmd.PersistentFlags().BoolVar(&a.debug, "debug", false, "write a debug log to <workspace>/pigeon.log")
	cmd.AddCommand(a.runCommand(), a.listCommand(), a.versionCommand())
	return cmd
}

// runRoot starts the terminal UI, or prints the help when there is none.
func (a *app) runRoot(cmd *cobra.Command, _ []string) error {
	if a.d.RunTUI == nil {
		return cmd.Help()
	}
	e, err := a.engine()
	if err != nil {
		return err
	}
	if err := a.d.RunTUI(a.ctx, e); err != nil {
		return &codeError{code: ExitFailed, err: err}
	}
	return nil
}

// engine opens the workspace the flags and environment point at.
func (a *app) engine() (*engine.Engine, error) {
	root, err := store.ResolveRoot(a.home, a.d.Getenv, a.d.HomeDir)
	if err != nil {
		return nil, &codeError{code: ExitUsage, err: err}
	}
	e, err := a.d.NewEngine(root, a.debug)
	if err != nil {
		return nil, &codeError{code: ExitUsage, err: err}
	}
	e.PruneHistory()
	return e, nil
}

// DefaultEngine returns the function that opens the workspace at root and
// returns an engine that sends REST and gRPC requests over the network,
// naming build's version as the user agent. With debug set the engine logs
// one line per send to <root>/pigeon.log (mode 0600); otherwise it logs
// nothing. The log file stays open until the process exits.
func DefaultEngine(build buildinfo.Info) func(root string, debug bool) (*engine.Engine, error) {
	return func(root string, debug bool) (*engine.Engine, error) {
		st, err := store.Open(root)
		if err != nil {
			return nil, err
		}
		w := io.Discard
		if debug {
			f, err := os.OpenFile(filepath.Join(root, "pigeon.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			w = f
		}
		return &engine.Engine{
			Store: st,
			REST:  &rest.Client{UserAgent: build.UserAgent()},
			RPC:   &rpc.Client{UserAgent: build.UserAgent()},
			Log:   slog.New(slog.NewTextHandler(w, nil)),
		}, nil
	}
}

// IsTerminal reports whether f is a terminal.
func IsTerminal(f *os.File) bool { return term.IsTerminal(f.Fd()) }

// exitFor maps how a call ended to an exit code.
func exitFor(o core.Outcome) int {
	switch o {
	case core.OutcomeOK:
		return ExitOK
	case core.OutcomeErrorStatus:
		return ExitFailed
	}
	return ExitTransport
}

// exitForResult is the exit code of a result: a request that was refused
// before it was sent is a usage failure, any other as exitFor says.
func exitForResult(res core.Result) int {
	if res.Reason.NotSent() {
		return ExitUsage
	}
	return exitFor(res.Outcome())
}

// DefaultTUI returns the function that runs the terminal interface on d's
// standard input and output, in the Catppuccin Mocha theme, or without
// colour when NO_COLOR is set. It edits bodies with $VISUAL or $EDITOR and
// copies with the default clipboard.
func DefaultTUI(d Deps) func(ctx context.Context, e *engine.Engine) error {
	return func(ctx context.Context, e *engine.Engine) error {
		o := tui.Options{Backend: tui.NewBackend(e), NoColor: d.Getenv("NO_COLOR") != "", Getenv: d.Getenv}
		return tui.Run(ctx, o, d.Stdin, d.Stdout)
	}
}
