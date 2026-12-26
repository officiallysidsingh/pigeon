package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// render prints a result in the chosen mode and returns the exit status as
// an error. The response is printed exactly as received. A REST call that
// failed after its response began prints what arrived, then the error.
func (a *app) render(mode string, res core.Result) error {
	code := exitForResult(res)
	switch {
	case mode == "json":
		if err := writeJSON(a, res); err != nil {
			return err
		}
	case res.Err != "":
		writeArrived(a, mode, res)
		a.report(mode, res)
		return &codeError{code: code, err: fmt.Errorf("%s", res.Err)}
	case mode == "full":
		writeFull(a, res)
	default:
		writeBody(a, res)
	}
	a.report(mode, res)
	return exitError(code)
}

// exitError is nil for ExitOK and otherwise an error that only sets the
// exit code.
func exitError(code int) error {
	if code == ExitOK {
		return nil
	}
	return &codeError{code: code, err: errSilent}
}

// writeArrived prints what a failed REST call received before it failed, if
// anything, as the mode prints a response.
func writeArrived(a *app, mode string, res core.Result) {
	switch {
	case res.REST == nil:
	case mode == "full":
		writeRESTFull(a, res)
	default:
		writeRESTBody(a, res.REST)
	}
}

// writeRESTBody prints the body as received, and a warning on standard
// error when it was cut.
func writeRESTBody(a *app, r *core.RESTResult) {
	_, _ = a.d.Stdout.Write(r.Body)
	warnTruncated(a, r)
}

// warnTruncated says on standard error that the body was cut at the most
// the REST client keeps.
func warnTruncated(a *app, r *core.RESTResult) {
	if r.Truncated {
		fmt.Fprintln(a.d.Stderr, "pigeon: body truncated at 10 MiB")
	}
}

// writeBody prints just the response body. A gRPC error status has none: it
// is reported on standard error.
func writeBody(a *app, res core.Result) {
	if res.GRPC == nil {
		writeRESTBody(a, res.REST)
		return
	}
	writeGRPCBody(a, res.GRPC)
}

// writeFull prints the response with its status and headers to stdout and
// the timing line to stderr.
func writeFull(a *app, res core.Result) {
	if res.GRPC != nil {
		writeGRPCFull(a, res)
		return
	}
	writeRESTFull(a, res)
}

// writeRESTFull prints the status line, headers and body to stdout and the
// timing line to stderr, then a warning when the body was cut. A body that
// does not end its last line gets a newline; body mode never adds one.
func writeRESTFull(a *app, res core.Result) {
	r := res.REST
	fmt.Fprintln(a.d.Stdout, strings.TrimRight(fmt.Sprintf("%s %d %s", r.Proto, r.Status, r.StatusText), " "))
	for _, h := range r.Headers {
		fmt.Fprintf(a.d.Stdout, "%s: %s\n", h.Name, h.Value)
	}
	fmt.Fprintln(a.d.Stdout)
	_, _ = a.d.Stdout.Write(r.Body)
	if len(r.Body) > 0 && r.Body[len(r.Body)-1] != '\n' {
		fmt.Fprintln(a.d.Stdout) // so that the timing line, or a prompt, starts its own line
	}
	fmt.Fprintf(a.d.Stderr, "%s  %s\n", core.FormatDuration(res.Duration), core.FormatSize(r.Size))
	warnTruncated(a, r)
}

type jsonHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// jsonResult fixes the keys and their order of the json output.
type jsonResult struct {
	Kind         string       `json:"kind"`
	Status       int          `json:"status"`
	StatusText   string       `json:"status_text"`
	Headers      []jsonHeader `json:"headers"`
	Body         string       `json:"body"`
	BodyEncoding string       `json:"body_encoding,omitempty"`
	Size         int64        `json:"size"`
	Truncated    bool         `json:"truncated"`
	DurationMS   int64        `json:"duration_ms"`
	Error        string       `json:"error"`
	jsonResults
}

func newJSONResult(res core.Result) jsonResult {
	out := jsonResult{
		Kind:       string(res.Kind),
		Headers:    []jsonHeader{},
		DurationMS: res.Duration.Round(time.Millisecond).Milliseconds(),
		Error:      res.Err,

		jsonResults: newJSONResults(res),
	}
	r := res.REST
	if r == nil {
		return out
	}
	out.Status, out.StatusText, out.Size, out.Truncated = r.Status, r.StatusText, r.Size, r.Truncated
	for _, h := range r.Headers {
		out.Headers = append(out.Headers, jsonHeader{Name: h.Name, Value: h.Value})
	}
	if utf8.Valid(r.Body) {
		out.Body = string(r.Body)
	} else {
		out.Body, out.BodyEncoding = base64.StdEncoding.EncodeToString(r.Body), "base64"
	}
	return out
}

func writeJSON(a *app, res core.Result) error {
	if res.Kind == core.KindGRPC || res.GRPC != nil {
		return encodeJSON(a, newJSONGRPCResult(res))
	}
	return encodeJSON(a, newJSONResult(res))
}

// encodeJSON prints v as one line of JSON, with <, > and & as they are.
func encodeJSON(a *app, v any) error {
	enc := json.NewEncoder(a.d.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
