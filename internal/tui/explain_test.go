package tui

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func failedResult(kind core.Kind, reason core.Reason, text string) core.Result {
	return core.Result{Kind: kind, Err: text, Reason: reason}
}

func TestExplainNoURL(t *testing.T) {
	spec := restReq("r", "GET", "")
	got := explain(failure{err: spec.Validate(), spec: spec})
	assert.Equal(t, explanation{label: "Not sent", text: "The request has no URL. Select the URL line and press enter."}, got)
}

func TestExplainNoTarget(t *testing.T) {
	spec := grpcReq("g", "", "pkg.Svc", "Do")
	got := explain(failure{err: spec.Validate(), spec: spec})
	assert.Equal(t, explanation{label: "Not sent",
		text: "The request has no server address. Select the target line and press enter."}, got)
}

func TestExplainUnresolved(t *testing.T) {
	got := explain(failure{err: &core.MissingVariablesError{Names: []string{"base_url", "trace"}}})
	assert.Equal(t, explanation{label: "Not sent",
		text: "No value for {{base_url}}, {{trace}}. Pick an environment (ctrl+e) or add them to one."}, got)

	got = explain(failure{err: &core.MissingVariablesError{Names: []string{"base\x1b_url"}}})
	assert.Equal(t, `No value for {{base\x1b_url}}. Pick an environment (ctrl+e) or add it to one.`, got.text)
}

func TestExplainInvalidJSONBody(t *testing.T) {
	text := (&core.InvalidBodyError{Line: 1, Column: 1, Msg: "invalid character 'x'"}).Error()
	got := explain(failure{res: failedResult(core.KindREST, core.ReasonInvalidBody, text)})
	assert.Equal(t, explanation{label: "Not sent",
		text: "The JSON body is not valid at line 1, column 1: invalid character 'x'. (Body tab)"}, got)
}

func TestExplainOtherInvalid(t *testing.T) {
	spec := restReq("", "", "https://x")
	got := explain(failure{err: spec.Validate(), spec: spec})
	assert.Equal(t, explanation{label: "Not sent", text: "Name is required; method is required"}, got)

	got = explain(failure{res: failedResult(core.KindREST, core.ReasonInvalid, `invalid URL "a b"`)})
	assert.Equal(t, explanation{label: "Not sent", text: `Invalid URL "a b".`}, got)
}

func TestExplainURLForAnotherScheme(t *testing.T) {
	got := explain(failure{res: failedResult(core.KindREST, core.ReasonScheme, core.ErrURLScheme.Error())})
	assert.Equal(t, explanation{label: "Not sent", text: "The URL must start with http:// or https://."}, got)
}

func TestExplainTimeout(t *testing.T) {
	spec := restReq("r", "GET", "https://x")
	spec.REST.Timeout = 2 * time.Second
	got := explain(failure{res: failedResult(core.KindREST, core.ReasonTimeout, "timed out after 2s"), spec: spec})
	assert.Equal(t, explanation{label: "Timed out",
		text: "No complete response after 2s. The timeout is in the Settings tab."}, got)

	// a request that sets none has its engine's
	got = explain(failure{res: failedResult(core.KindREST, core.ReasonTimeout, "timed out after 30s")})
	assert.Equal(t, "No complete response after 30s. The timeout is in the Settings tab.", got.text)
	g := grpcReq("g", "x:1", "pkg.Svc", "Do")
	got = explain(failure{res: failedResult(core.KindGRPC, core.ReasonTimeout, "timed out after 30s"), spec: g})
	assert.Equal(t, "No complete response after 30s. The timeout is in the Settings tab.", got.text)
	g.GRPC.Timeout = 1500 * time.Millisecond
	got = explain(failure{res: failedResult(core.KindGRPC, core.ReasonTimeout, "timed out after 1.5s"), spec: g})
	assert.Equal(t, "No complete response after 1.5s. The timeout is in the Settings tab.", got.text)
}

func TestExplainCancelled(t *testing.T) {
	res := failedResult(core.KindREST, core.ReasonCanceled, "context canceled")
	res.Duration = 1040 * time.Millisecond
	got := explain(failure{res: res, elapsed: 5 * time.Second})
	assert.Equal(t, explanation{label: "Cancelled", text: "Cancelled after 1.0s.", note: true}, got)

	// a discovery that was cancelled has no result to time it
	got = explain(failure{err: errors.New("anything"), cancelled: true, elapsed: 300 * time.Millisecond})
	assert.Equal(t, explanation{label: "Cancelled", text: "Cancelled after 300ms.", note: true}, got)
	got = explain(failure{err: core.WithReason(core.ReasonCanceled, errors.New("cancelled"))})
	assert.Equal(t, "Cancelled after 0ms.", got.text)
}

func TestExplainCouldNotConnect(t *testing.T) {
	spec := restReq("r", "GET", "http://127.0.0.1:1/health")
	transport := `Get "http://10.9.9.9:1/health": dial tcp 10.9.9.9:1: connect: connection refused`
	got := explain(failure{res: failedResult(core.KindREST, core.ReasonRefused, transport), spec: spec})
	assert.Equal(t, explanation{label: "Failed",
		text: "Could not connect to 127.0.0.1:1: connection refused. Is the server running?"}, got)

	// the host is the request's, with or without a scheme, made safe to draw
	spec.REST.URL = "localhost:8080/x"
	got = explain(failure{res: failedResult(core.KindREST, core.ReasonRefused, transport), spec: spec})
	assert.Equal(t, "Could not connect to localhost:8080: connection refused. Is the server running?", got.text)

	g := grpcReq("g", "nope\x1b.invalid", "pkg.Svc", "Do")
	got = explain(failure{res: failedResult(core.KindGRPC, core.ReasonRefused, "x"), spec: g})
	assert.Equal(t, `Could not connect to nope\x1b.invalid: connection refused. Is the server running?`, got.text)

	g.GRPC.Target = "nope.invalid:443"
	got = explain(failure{err: core.WithReason(core.ReasonNoHost, errors.New("connect to x: no such host")), spec: g})
	assert.Equal(t, explanation{label: "Failed", text: "Could not connect to nope.invalid:443: no such host."}, got)

	got = explain(failure{res: failedResult(core.KindGRPC, core.ReasonConnect, "tls: bad\x1b certificate"), spec: g})
	assert.Equal(t, explanation{label: "Failed", text: `Could not connect to nope.invalid:443: tls: bad\x1b certificate`}, got)

	// a gRPC failure says the cause once: without the target the engine puts in front, or grpc-go's wrapping
	got = explain(failure{err: core.WithReason(core.ReasonConnect, errors.New("connect to nope.invalid:443: no route")), spec: g})
	assert.Equal(t, explanation{label: "Failed", text: "Could not connect to nope.invalid:443: no route"}, got)
	wrapped := `connect to nope.invalid:443: rpc error: code = Unavailable desc = connection error: desc = ` +
		`"transport: authentication handshake failed: tls: first record does not look like a TLS handshake"`
	got = explain(failure{res: failedResult(core.KindGRPC, core.ReasonConnect, wrapped), spec: g})
	assert.Equal(t, "Could not connect to nope.invalid:443: tls: first record does not look like a TLS handshake", got.text)

	// with no request to name the host, or a URL that names none, it is left out
	got = explain(failure{res: failedResult(core.KindREST, core.ReasonRefused, transport)})
	assert.Equal(t, "Could not connect: connection refused. Is the server running?", got.text)
	spec.REST.URL = "http://[::1"
	got = explain(failure{res: failedResult(core.KindREST, core.ReasonNoHost, transport), spec: spec})
	assert.Equal(t, "Could not connect: no such host.", got.text)
}

func TestExplainAnythingElse(t *testing.T) {
	got := explain(failure{res: failedResult(core.KindREST, "", "stopped after 10 redirects\x1b")})
	assert.Equal(t, explanation{label: "Failed", text: `stopped after 10 redirects\x1b`}, got)

	// nothing was sent, for a reason with no wording of its own
	got = explain(failure{err: errors.New("pkg.Svc/Watch is a streaming method; open a stream")})
	assert.Equal(t, explanation{label: "Not sent", text: "pkg.Svc/Watch is a streaming method; open a stream"}, got)
	got = explain(failure{err: errPickMethod})
	assert.Equal(t, explanation{label: "Not sent", text: "Pick a method first (ctrl+p)."}, got)
}

func TestFriendlyNamesVariablesWithNoValue(t *testing.T) {
	assert.Equal(t, "No value for {{a}}, {{b}}", friendly(&core.MissingVariablesError{Names: []string{"a", "b"}}))
}

func TestSentence(t *testing.T) {
	assert.Equal(t, "", sentence(""))
	assert.Equal(t, "Élan", sentence("élan"))
	assert.Equal(t, "URL is required", sentence("URL is required"))
}

func TestWithStop(t *testing.T) {
	assert.Equal(t, `Invalid URL "a b".`, withStop(`Invalid URL "a b"`))
	assert.Equal(t, "Nothing to send.", withStop("Nothing to send."), "one stop is enough")
}
