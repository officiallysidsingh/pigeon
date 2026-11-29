package core

import (
	"fmt"
	"time"
)

// Outcome classifies how a call ended.
type Outcome int

// The outcomes.
const (
	// OutcomeOK means the call completed with a non-error status.
	OutcomeOK Outcome = iota
	// OutcomeErrorStatus means the call completed with a status of 400 or more.
	OutcomeErrorStatus
	// OutcomeTransport means the call did not complete.
	OutcomeTransport
)

// RESTResult is the response to a REST request. Headers are exactly as
// received. Body is the body as received, except that a gzip encoded body is
// decoded.
type RESTResult struct {
	Status     int
	StatusText string
	Proto      string
	Headers    []Pair
	Body       []byte
	// Size is the full number of body bytes received on the wire (the
	// compressed size for a gzip response); Body may hold fewer bytes.
	Size      int64
	Truncated bool
}

// Result is what came back from sending a request.
type Result struct {
	Kind     Kind
	Started  time.Time
	Duration time.Duration
	REST     *RESTResult // Task 7 adds the field GRPC *GRPCResult
	// Err is non-empty when the call did not complete.
	Err string
}

// Outcome classifies the result.
func (r Result) Outcome() Outcome {
	if r.Err != "" {
		return OutcomeTransport
	}
	if r.REST != nil && r.REST.Status >= 400 {
		return OutcomeErrorStatus
	}
	return OutcomeOK
}

// InvalidBodyError reports a request body that cannot be sent, with the
// 1-based position of the problem.
type InvalidBodyError struct {
	Line, Column int
	Msg          string
}

func (e *InvalidBodyError) Error() string {
	return fmt.Sprintf("invalid JSON body at line %d, column %d: %s", e.Line, e.Column, e.Msg)
}
