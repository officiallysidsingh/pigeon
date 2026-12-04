package core

import (
	"errors"
	"strings"
)

// Reason says why a call did not complete, when it is one of the reasons a
// front end words itself instead of showing the error text. The empty
// reason is every other failure.
type Reason string

// The reasons.
const (
	// ReasonTimeout means the call's own timeout passed.
	ReasonTimeout Reason = "timeout"
	// ReasonCanceled means the caller cancelled the call.
	ReasonCanceled Reason = "canceled"
	// ReasonRefused means the server's address refused the connection.
	ReasonRefused Reason = "refused"
	// ReasonNoHost means the server's name has no address.
	ReasonNoHost Reason = "no_host"
	// ReasonConnect means the connection could not be made for another
	// reason, a failed TLS handshake included.
	ReasonConnect Reason = "connect"
	// ReasonInvalid means the request could not be built, so nothing was
	// sent.
	ReasonInvalid Reason = "invalid"
	// ReasonInvalidBody means the request's JSON body is not valid, so
	// nothing was sent; the error text is that of an InvalidBodyError.
	ReasonInvalidBody Reason = "invalid_body"
	// ReasonScheme means the request's URL is for another scheme than http
	// or https, so nothing was sent.
	ReasonScheme Reason = "scheme"
)

// Unreachable reports whether r is one of the reasons a connection could
// not be made.
func (r Reason) Unreachable() bool {
	return r == ReasonRefused || r == ReasonNoHost || r == ReasonConnect
}

// NotSent reports whether r is one of the reasons a request was refused
// before it was sent: it is no call, and no history keeps it.
func (r Reason) NotSent() bool {
	return r == ReasonInvalid || r == ReasonInvalidBody || r == ReasonScheme
}

// reasonError is an error with the reason it stands for.
type reasonError struct {
	reason Reason
	err    error
}

func (e *reasonError) Error() string { return e.err.Error() }

func (e *reasonError) Unwrap() error { return e.err }

// WithReason is err, with its text unchanged, marked with the reason r.
// ReasonOf finds the reason again, through any wrapping.
func WithReason(r Reason, err error) error { return &reasonError{reason: r, err: err} }

// ReasonOf is the reason err was marked with, or the empty reason.
func ReasonOf(err error) Reason {
	var re *reasonError
	if errors.As(err, &re) {
		return re.reason
	}
	return ""
}

// sections are what a problem of a ValidationError starts with to say which
// part of the file it is in.
var sections = []string{"rest: ", "grpc: "}

// Plain lists the problems without the name of the section of the file they
// are in, which a reader who is not looking at the file has no use for.
func (e *ValidationError) Plain() []string {
	out := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		for _, s := range sections {
			p = strings.TrimPrefix(p, s)
		}
		out[i] = p
	}
	return out
}
