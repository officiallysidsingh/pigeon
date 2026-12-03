package cli

import (
	"fmt"
	"strings"
)

// The process exit codes.
const (
	// ExitOK means success.
	ExitOK = 0
	// ExitFailed means the call completed with an error status.
	ExitFailed = 1
	// ExitUsage means bad usage, a missing request, environment or variable,
	// or an invalid file.
	ExitUsage = 2
	// ExitTransport means the call could not be completed.
	ExitTransport = 3
)

// ExitCode is an exit code and what it means, in one line.
type ExitCode struct {
	Code    int
	Meaning string
}

// ExitCodes is every exit code in order. The help of run and the usage
// guide both list them in these words.
var ExitCodes = []ExitCode{
	{ExitOK, "The call completed: a status below 400 (REST) or OK (gRPC)."},
	{ExitFailed, "The call completed with an error status: 400 or more, or not OK."},
	{ExitUsage, "Bad usage: no such request or environment, a variable with no value."},
	{ExitTransport, "The call could not be completed: connection refused, timed out, cancelled."},
}

// exitCodesHelp is the block that ends the help of run.
func exitCodesHelp() string {
	var b strings.Builder
	b.WriteString("\nExit codes:\n")
	for _, c := range ExitCodes {
		fmt.Fprintf(&b, "  %d  %s\n", c.Code, c.Meaning)
	}
	return b.String()
}
