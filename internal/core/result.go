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

// Direction says whether a message was sent or received.
type Direction string

// The directions.
const (
	DirectionSent     Direction = "sent"
	DirectionReceived Direction = "received"
)

// StreamMessage is one message of a gRPC call, rendered as JSON.
type StreamMessage struct {
	Direction Direction `json:"direction"`
	At        time.Time `json:"at"`
	JSON      string    `json:"json"`
}

// GRPCResult is the response to a gRPC call. Code is the canonical upper
// snake case status name (OK, NOT_FOUND, ...) and CodeNumber its number.
// Message and Details come from the server's status; each detail is one JSON
// string. Headers and Trailers hold one pair per value, binary values base64
// encoded.
type GRPCResult struct {
	Code       string          `json:"code"`
	CodeNumber int             `json:"code_number"`
	Message    string          `json:"message"`
	Details    []string        `json:"details"`
	Headers    []Pair          `json:"headers"`
	Trailers   []Pair          `json:"trailers"`
	Messages   []StreamMessage `json:"messages"`
}

// Result is what came back from sending a request.
type Result struct {
	Kind     Kind
	Started  time.Time
	Duration time.Duration
	REST     *RESTResult
	GRPC     *GRPCResult
	// Err is non-empty when the call did not complete. REST may then still
	// hold what arrived of a response that began.
	Err string
	// Reason says why the call did not complete, when Err is set and the
	// failure is one a front end words itself; Err holds the text whatever
	// the reason.
	Reason Reason
	// Checks and Captures say how each check and capture of the request
	// that is on ended, in order: see Evaluator.
	Checks   []CheckResult
	Captures []CaptureResult
}

// Succeeded reports whether the request did what it should. With checks, all
// of them pass, whatever the status; without, the status is not an error.
// Either way the call completed and every capture found its value.
func (r Result) Succeeded() bool {
	for _, c := range r.Checks {
		if c.State != CheckPassed {
			return false
		}
	}
	for _, c := range r.Captures {
		if c.State != CheckPassed {
			return false
		}
	}
	return r.Err == "" && (len(r.Checks) > 0 || r.Outcome() == OutcomeOK)
}

// Outcome classifies the result.
func (r Result) Outcome() Outcome {
	if r.Err != "" {
		return OutcomeTransport
	}
	if r.REST != nil && r.REST.Status >= 400 {
		return OutcomeErrorStatus
	}
	if r.GRPC != nil && r.GRPC.Code != "OK" {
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

// InvalidBodyPrefix is what the text of an InvalidBodyError starts with;
// where the problem is and what it is follow.
const InvalidBodyPrefix = "invalid JSON body"

func (e *InvalidBodyError) Error() string {
	return fmt.Sprintf("%s at line %d, column %d: %s", InvalidBodyPrefix, e.Line, e.Column, e.Msg)
}
