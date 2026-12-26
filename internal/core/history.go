package core

import (
	"bytes"
	"encoding/base64"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxHistoryBody is the most response body, and the most stream message
// text, that one history entry keeps.
const MaxHistoryBody = 1 << 20

// HistoryEntry is one sent request as history keeps it.
type HistoryEntry struct {
	ID          string
	At          time.Time
	Ref         string
	Environment string
	Saved       Request // as saved, variables unresolved; a credential typed literally is ***
	Sent        Request // resolved, secrets and a URL's password replaced by ***
	Result      Result  // secrets replaced by ***, bodies capped
}

// NewHistoryEntry builds an entry for a send: the saved request (its
// {{variables}} stay as written; a secret typed literally into it is
// replaced like any other), the resolved request and the result with every
// secret of res replaced by ***, and a response body or stream no larger
// than MaxHistoryBody. The password in the user information of a URL or a
// target, as http://user:password@host has one, is *** in both requests,
// wherever it came from and whether or not the URL parses. A value typed
// under a name a secret is usually sent under (see IsSecretName) is a secret
// too: it is *** in its field in both requests, unless the saved one holds
// only {{variables}} there, and everywhere else in the entry when it is
// three characters or more; so is a value captured as a secret, which is
// *** in its own field however short. It copies what it keeps and changes none of its
// arguments.
func NewHistoryEntry(id string, at time.Time, ref, env string, saved Request, res Resolved, result Result) HistoryEntry {
	red := historyRedactor(res, result)
	return HistoryEntry{
		ID: id, At: at, Ref: ref, Environment: env,
		Saved:  maskNamed(maskPassword(red.Request(saved), true), true),
		Sent:   maskNamed(maskPassword(red.Request(res.Request), false), false),
		Result: historyResult(red, result),
	}
}

// historyRedactor replaces the secrets of the request res, those named as
// secrets in it, and those captured from its result r.
func historyRedactor(res Resolved, r Result) Redactor {
	return NewRedactor(slices.Concat(res.Secrets, namedSecrets(res.Request), capturedSecrets(r)))
}

func historyResult(red Redactor, in Result) Result {
	out := in
	out.Err = red.String(in.Err)
	if in.REST != nil {
		out.REST = historyREST(red, in.REST)
	}
	if in.GRPC != nil {
		out.GRPC = historyGRPC(red, in.GRPC)
	}
	out.Checks = mapSlice(in.Checks, func(c CheckResult) CheckResult { return maskCheck(red, c) })
	out.Captures = mapSlice(in.Captures, func(c CaptureResult) CaptureResult { return maskCapture(red, c) })
	for i := range out.Captures {
		out.Captures[i].Value = ""
	}
	return out
}

func historyREST(red Redactor, in *RESTResult) *RESTResult {
	out := *in
	out.StatusText = red.String(in.StatusText)
	out.Headers = mapPairs(in.Headers, red.String)
	text := utf8.Valid(in.Body)
	body := red.Bytes(in.Body)
	if len(body) > MaxHistoryBody {
		body = cutBody(body[:MaxHistoryBody], text)
		out.Truncated = true
	}
	if len(body) == 0 {
		body = nil
	}
	out.Body = body
	return &out
}

// cutBody drops a rune cut in half at the end of text.
func cutBody(b []byte, text bool) []byte {
	for text && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return b
}

func historyGRPC(red Redactor, in *GRPCResult) *GRPCResult {
	out := *in
	out.Message = red.String(in.Message)
	out.Details = mapStrings(in.Details, red.String)
	out.Headers = historyMetadata(red, in.Headers)
	out.Trailers = historyMetadata(red, in.Trailers)
	out.Messages = historyMessages(red, in.Messages)
	return &out
}

// historyMessages keeps messages, in order, while their text totals at most
// MaxHistoryBody.
func historyMessages(red Redactor, in []StreamMessage) []StreamMessage {
	if in == nil {
		return nil
	}
	out := make([]StreamMessage, 0, len(in))
	total := 0
	for _, m := range in {
		m.JSON = red.String(m.JSON)
		total += len(m.JSON)
		if total > MaxHistoryBody {
			break
		}
		out = append(out, m)
	}
	return out
}

// historyMetadata redacts gRPC metadata. The value of a key ending in -bin is
// base64 of raw bytes, which are redacted as bytes; one that is not base64 is
// redacted as text.
func historyMetadata(red Redactor, in []Pair) []Pair {
	return mapSlice(in, func(p Pair) Pair {
		bin := strings.HasSuffix(strings.ToLower(p.Name), "-bin")
		p.Name = red.String(p.Name)
		if bin {
			p.Value = redactBinary(red, p.Value)
		} else {
			p.Value = red.String(p.Value)
		}
		return p
	})
}

// redactBinary redacts the bytes behind a base64 value, and writes the value
// again only when something was replaced.
func redactBinary(red Redactor, v string) string {
	raw, err := base64.StdEncoding.DecodeString(v)
	if err != nil {
		return red.String(v)
	}
	if out := red.Bytes(raw); !bytes.Equal(out, raw) {
		return base64.StdEncoding.EncodeToString(out)
	}
	return v
}
