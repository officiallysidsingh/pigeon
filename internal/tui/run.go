package tui

import (
	"context"
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"
)

// Run shows the interface on out, reading keys from in, until the user
// quits or ctx is cancelled. A panic inside the interface is recovered by
// Bubble Tea, which restores the terminal first; Run then returns the error.
func Run(ctx context.Context, o Options, in io.Reader, out io.Writer) error {
	return run(ctx, New(o), in, out)
}

// run runs any model the way Run runs the interface.
func run(ctx context.Context, m tea.Model, in io.Reader, out io.Writer) error {
	p := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out))
	_, err := p.Run()
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return nil
	}
	return err
}
