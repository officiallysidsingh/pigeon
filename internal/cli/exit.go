package cli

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
