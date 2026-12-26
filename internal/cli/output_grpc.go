package cli

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// statusText is the status as the first line of full output and the error
// line of body output: the code, then ": <message>" when there is one.
func statusText(g *core.GRPCResult) string {
	if g.Message == "" {
		return g.Code
	}
	return g.Code + ": " + g.Message
}

// statusLine reports an error status on standard error.
func (a *app) statusLine(g *core.GRPCResult) {
	fmt.Fprintf(a.d.Stderr, "pigeon: %s\n", statusText(g))
}

// writeGRPCBody prints each response message. An error status has no
// message, so it is reported instead.
func writeGRPCBody(a *app, g *core.GRPCResult) {
	if g.Code != "OK" {
		a.statusLine(g)
		return
	}
	for _, m := range g.Messages {
		fmt.Fprintln(a.d.Stdout, m.JSON)
	}
}

// writeGRPCFull prints the status, headers, trailers, a blank line, the
// messages and the details to stdout and the duration to stderr.
func writeGRPCFull(a *app, res core.Result) {
	g := res.GRPC
	w := a.d.Stdout
	fmt.Fprintf(w, "gRPC %s\n", statusText(g))
	for _, h := range g.Headers {
		fmt.Fprintf(w, "%s: %s\n", h.Name, h.Value)
	}
	if len(g.Trailers) > 0 {
		fmt.Fprintln(w, "trailers:")
	}
	for _, t := range g.Trailers {
		fmt.Fprintf(w, "%s: %s\n", t.Name, t.Value)
	}
	fmt.Fprintln(w)
	for _, m := range g.Messages {
		fmt.Fprintln(w, m.JSON)
	}
	for _, d := range g.Details {
		fmt.Fprintf(w, "detail: %s\n", d)
	}
	fmt.Fprintln(a.d.Stderr, core.FormatDuration(res.Duration))
}

// jsonMessage is one message of a gRPC call in the json output. JSON holds
// the message itself, not a string.
type jsonMessage struct {
	Direction string          `json:"direction"`
	At        string          `json:"at"`
	JSON      json.RawMessage `json:"json"`
}

// jsonGRPCResult fixes the keys and their order of the json output of a gRPC
// request. Dropped is set, and printed, only for a stream.
type jsonGRPCResult struct {
	Kind       string        `json:"kind"`
	Headers    []jsonHeader  `json:"headers"`
	Code       string        `json:"code"`
	Message    string        `json:"message"`
	Details    []string      `json:"details"`
	Trailers   []jsonHeader  `json:"trailers"`
	Messages   []jsonMessage `json:"messages"`
	Dropped    *int          `json:"dropped,omitempty"`
	DurationMS int64         `json:"duration_ms"`
	Error      string        `json:"error"`
	jsonResults
}

func newJSONGRPCResult(res core.Result) jsonGRPCResult {
	out := jsonGRPCResult{
		Kind:       string(res.Kind),
		Headers:    []jsonHeader{},
		Details:    []string{},
		Trailers:   []jsonHeader{},
		Messages:   []jsonMessage{},
		DurationMS: res.Duration.Round(time.Millisecond).Milliseconds(),
		Error:      res.Err,

		jsonResults: newJSONResults(res),
	}
	g := res.GRPC
	if res.Err != "" {
		return out
	}
	out.Code, out.Message = g.Code, g.Message
	out.Details = append(out.Details, g.Details...)
	out.Headers = jsonHeaders(g.Headers)
	out.Trailers = jsonHeaders(g.Trailers)
	out.Messages = jsonMessages(g.Messages)
	return out
}

// jsonMessages lists messages for the json output; never nil.
func jsonMessages(msgs []core.StreamMessage) []jsonMessage {
	out := []jsonMessage{}
	for _, m := range msgs {
		out = append(out, jsonMessage{
			Direction: string(m.Direction),
			At:        m.At.Format(time.RFC3339Nano),
			JSON:      json.RawMessage(m.JSON),
		})
	}
	return out
}

func jsonHeaders(pairs []core.Pair) []jsonHeader {
	out := []jsonHeader{}
	for _, p := range pairs {
		out = append(out, jsonHeader{Name: p.Name, Value: p.Value})
	}
	return out
}
