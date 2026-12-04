package tui

import (
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rest"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// failure is a send that did not bring an answer: the result of a call
// that did not complete, or why nothing was sent.
type failure struct {
	res core.Result
	err error // nothing was sent
	// spec is the request as it was sent, resolved and with its secrets
	// replaced, or as saved when it could not be resolved; it may be empty.
	spec      core.Request
	cancelled bool          // the user cancelled it
	elapsed   time.Duration // how long it ran, when the result does not say
}

// explanation is what the response pane says about a failure: a short
// label and a sentence or two. A note is drawn as a note, not as an error.
type explanation struct {
	label, text string
	note        bool
}

// failed reports whether f is a failure at all: nothing was sent, or the
// call did not complete.
func (f failure) failed() bool { return f.err != nil || f.res.Err != "" }

// lines draw x, st styling it: its label on a line of its own, unless the
// text starts with it, then the text, wrapped to w cells when w is set.
func (x explanation) lines(st styles, w int) []string {
	look := st.err
	if x.note {
		look = st.busy
	}
	var out []string
	if x.label != "" && !strings.HasPrefix(x.text, x.label) {
		out = append(out, look.Render(x.label+":"))
	}
	text := []string{x.text}
	if w > 0 {
		text = wrapWords(x.text, w)
	}
	for _, l := range text {
		out = append(out, look.Render(l))
	}
	return out
}

// The labels of an explanation.
const (
	labelNotSent   = "Not sent"
	labelFailed    = "Failed"
	labelTimedOut  = "Timed out"
	labelCancelled = "Cancelled"
)

// explain says what went wrong with f and what to do next. It is the only
// place the response pane's words for a failure are chosen.
func explain(f failure) explanation {
	reason := f.res.Reason
	if f.err != nil {
		reason = core.ReasonOf(f.err)
	}
	switch {
	case f.cancelled || reason == core.ReasonCanceled:
		return explanation{label: labelCancelled, text: "Cancelled after " + core.FormatDuration(f.ran()) + ".", note: true}
	case reason == core.ReasonTimeout:
		return explanation{label: labelTimedOut,
			text: "No complete response after " + f.timeout().String() + ". The timeout is in the Settings tab."}
	case reason.Unreachable():
		return explanation{label: labelFailed, text: f.unreachable(reason)}
	case f.err != nil:
		return explanation{label: labelNotSent, text: f.notSent()}
	case reason == core.ReasonInvalidBody:
		return explanation{label: labelNotSent,
			text: "The JSON body is not valid" + clean(strings.TrimPrefix(f.res.Err, core.InvalidBodyPrefix)) + ". (Body tab)"}
	case reason == core.ReasonScheme:
		return explanation{label: labelNotSent, text: sentence(core.ErrURLScheme.Error()) + "."}
	case reason == core.ReasonInvalid:
		return explanation{label: labelNotSent, text: withStop(sentence(clean(f.res.Err)))}
	}
	return explanation{label: labelFailed, text: clean(f.res.Err)}
}

// ran is how long the call ran: as its result says, or else by the clock
// of the response pane.
func (f failure) ran() time.Duration {
	if f.res.Duration > 0 {
		return f.res.Duration
	}
	return f.elapsed
}

// timeout is the timeout the call ran with: the request's own, or its
// engine's when it sets none.
func (f failure) timeout() time.Duration {
	switch {
	case f.spec.REST != nil && f.spec.REST.Timeout > 0:
		return f.spec.REST.Timeout
	case f.spec.GRPC != nil && f.spec.GRPC.Timeout > 0:
		return f.spec.GRPC.Timeout
	case f.spec.GRPC != nil || f.res.Kind == core.KindGRPC:
		return rpc.DefaultUnaryTimeout
	}
	return rest.DefaultTimeout
}

// unreachable says that no connection could be made, to the host the
// request names: never one read from the transport's error, which is not
// made safe to show.
func (f failure) unreachable(reason core.Reason) string {
	text := "Could not connect"
	if h := f.host(); h != "" {
		text += " to " + h
	}
	switch reason {
	case core.ReasonRefused:
		return text + ": connection refused. Is the server running?"
	case core.ReasonNoHost:
		return text + ": no such host."
	}
	detail := f.res.Err
	if f.err != nil {
		detail = f.err.Error()
	}
	if f.spec.GRPC != nil {
		detail = rpc.ConnectCause(detail, f.spec.GRPC.Target)
	}
	return text + ": " + clean(detail)
}

// host is the server the request names, made safe to draw: the host and
// port of a URL, or a gRPC target. It is empty when there is none.
func (f failure) host() string { return clean(core.Host(f.spec)) }

// noTargetSentence is what a gRPC request with no server address is told.
const noTargetSentence = "The request has no server address. Select the target line and press enter."

// notSent says why nothing was sent, and for what the user can put right
// in the interface, where.
func (f failure) notSent() string {
	var (
		invalid *core.ValidationError
		missing *core.MissingVariablesError
	)
	switch {
	case errors.Is(f.err, errPickMethod):
		return "Pick a method first (" + keyFor(actPick) + ")."
	case errors.Is(f.err, errNoTarget):
		return noTargetSentence
	case errors.As(f.err, &missing):
		return unresolvedText(missing.Names)
	case !errors.As(f.err, &invalid):
		return friendly(f.err)
	case f.spec.REST != nil && f.spec.REST.URL == "":
		return "The request has no URL. Select the URL line and press enter."
	case f.spec.GRPC != nil && f.spec.GRPC.Target == "":
		return noTargetSentence
	}
	return sentence(clean(strings.Join(invalid.Plain(), "; ")))
}

// unresolvedText says that the variables called names have no value, and
// where to give them one.
func unresolvedText(names []string) string {
	them := "them"
	if len(names) == 1 {
		them = "it"
	}
	return friendly(&core.MissingVariablesError{Names: names}) + ". Pick an environment (" + keyFor(actEnvPicker) + ") or add " + them + " to one."
}

// noValueFor says that the variables called names have no value, naming
// each as it is written in a request.
func noValueFor(names []string) string {
	return clean((&core.MissingVariablesError{Names: names}).Error())
}

// withStop is s with a full stop at its end, unless it has one.
func withStop(s string) string {
	if strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// sentence is s starting with a capital letter.
func sentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
