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
// an error. The response is printed exactly as received.
func (a *app) render(mode string, res core.Result) error {
	code := exitFor(res.Outcome())
	switch {
	case mode == "json":
		if err := writeJSON(a, res); err != nil {
			return err
		}
	case res.Err != "":
		return &codeError{code: code, err: fmt.Errorf("%s", res.Err)}
	case mode == "full":
		writeFull(a, res)
	default:
		if err := writeBody(a, res); err != nil {
			return err
		}
	}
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

// writeBody prints just the response body. A gRPC error status has none: it
// is returned as the error to report.
func writeBody(a *app, res core.Result) error {
	if res.GRPC == nil {
		_, _ = a.d.Stdout.Write(res.REST.Body)
		return nil
	}
	return writeGRPCBody(a, res.GRPC)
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
// timing line to stderr.
func writeRESTFull(a *app, res core.Result) {
	r := res.REST
	fmt.Fprintln(a.d.Stdout, strings.TrimRight(fmt.Sprintf("%s %d %s", r.Proto, r.Status, r.StatusText), " "))
	for _, h := range r.Headers {
		fmt.Fprintf(a.d.Stdout, "%s: %s\n", h.Name, h.Value)
	}
	fmt.Fprintln(a.d.Stdout)
	_, _ = a.d.Stdout.Write(r.Body)
	fmt.Fprintf(a.d.Stderr, "%dms  %s\n", res.Duration.Round(time.Millisecond).Milliseconds(), formatSize(r.Size))
}

// formatSize renders a byte count: bytes below 1024, then kB and MB (base
// 1024) with one decimal.
func formatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f kB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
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
}

func newJSONResult(res core.Result) jsonResult {
	out := jsonResult{
		Kind:       string(res.Kind),
		Headers:    []jsonHeader{},
		DurationMS: res.Duration.Round(time.Millisecond).Milliseconds(),
		Error:      res.Err,
	}
	r := res.REST
	if res.Err != "" {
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
