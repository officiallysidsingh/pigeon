package rest

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// DefaultTimeout bounds a request whose spec sets no timeout.
const DefaultTimeout = 30 * time.Second

const (
	defaultMaxBody   = 10 << 20
	maxRedirects     = 10
	redirectLimitMsg = "stopped after 10 redirects"
)

var errTooManyRedirects = errors.New(redirectLimitMsg)

// Client sends REST requests.
type Client struct {
	// Transport carries the requests. Nil uses a clone of
	// http.DefaultTransport made for each call. An *http.Transport is cloned
	// when TLS verification is off, so the caller's transport is never
	// changed. A transport of any other type is used as is, so a request with
	// VerifyTLS false cannot be honoured with it.
	Transport http.RoundTripper
	// UserAgent is the User-Agent header of a request that does not set its
	// own. Empty means pigeon.
	UserAgent string
	// MaxBody is the most response body bytes kept. Zero means 10 MiB.
	MaxBody int64
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
}

// Send sends a resolved REST request and reports the outcome. It never
// returns an error: every failure is in Result.Err, which is "timed out
// after <timeout>" when the request's timeout passed, and Result.Reason
// says which kind of failure it was when it is one of core's reasons: the
// timeout, a cancelled context, a connection that could not be made, or a
// request that could not be built. A failure after the
// response began keeps the status, the headers and the body read so far in
// Result.REST. Response headers are returned exactly as received.
//
// Unless the request sets its own User-Agent header, Send names
// Client.UserAgent. Unless it sets its own Accept-Encoding, Send asks for gzip. A
// response with a single gzip Content-Encoding has its body decoded into
// RESTResult.Body, never past MaxBody bytes; any other encoding is left as
// received. RESTResult.Size counts the bytes that came over the wire. A
// corrupt gzip stream sets Err and keeps the bytes decoded before the error.
func (c *Client) Send(ctx context.Context, r core.Request) core.Result {
	now := c.Now
	if now == nil {
		now = time.Now
	}
	start := now()
	res := core.Result{Kind: r.Kind}
	if r.Kind != core.KindREST || r.REST == nil {
		res.Err = "not a REST request"
	} else {
		var f failed
		res.REST, f = c.exchange(ctx, *r.REST)
		res.Err, res.Reason = f.text, f.reason
	}
	res.Started = start
	res.Duration = now().Sub(start)
	return res
}

// failed is why a call did not complete: the text, and which of core's
// reasons it is, if any. The zero value is a call that completed.
type failed struct {
	text   string
	reason core.Reason
}

// exchange performs the HTTP call and reads the response. On failure the
// text is non-empty; the result is then nil unless the response had begun,
// in which case it holds what arrived before the failure.
func (c *Client) exchange(parent context.Context, spec core.RESTSpec) (*core.RESTResult, failed) {
	timeout := spec.Timeout
	if timeout == 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	// explain is the failure of the call: that it timed out when its own
	// deadline has passed, that it was cancelled when the caller's
	// context was, and otherwise the error.
	explain := func(err error) failed {
		switch {
		case ctx.Err() != nil && parent.Err() == nil:
			return failed{text: fmt.Sprintf("timed out after %s", timeout), reason: core.ReasonTimeout}
		case errors.Is(parent.Err(), context.Canceled):
			return failed{text: transportError(err), reason: core.ReasonCanceled}
		}
		return failed{text: transportError(err), reason: connectReason(err)}
	}

	req, err := Build(ctx, spec)
	if err != nil {
		return nil, failed{text: err.Error(), reason: buildReason(err)}
	}
	setUserAgent(req, c.UserAgent)
	rt, done := c.transport(spec.VerifyTLS)
	defer done()
	hc := &http.Client{Transport: rt, CheckRedirect: redirectPolicy(spec.FollowRedirects)}
	resp, err := hc.Do(req)
	if err != nil {
		if errors.Is(err, errTooManyRedirects) {
			return nil, failed{text: redirectLimitMsg}
		}
		return nil, explain(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return c.collect(resp, explain)
}

// buildReason is the reason of a request that could not be built: its JSON
// body is not valid, or anything else.
func buildReason(err error) core.Reason {
	var body *core.InvalidBodyError
	switch {
	case errors.As(err, &body):
		return core.ReasonInvalidBody
	case errors.Is(err, core.ErrURLScheme):
		return core.ReasonScheme
	}
	return core.ReasonInvalid
}

// connectReason is the reason of a call that failed because no connection
// could be made: the address refused it, the name has no address, dialling
// failed, or the server's certificate could not be verified. Any other
// failure has none; net/http's own errors, such as the one for a server
// that does not speak TLS, say what happened as they are.
func connectReason(err error) core.Reason {
	var (
		dns  *net.DNSError
		op   *net.OpError
		cert *tls.CertificateVerificationError
	)
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return core.ReasonRefused
	case errors.As(err, &dns) && dns.IsNotFound:
		return core.ReasonNoHost
	case errors.As(err, &op) && op.Op == "dial", errors.As(err, &cert):
		return core.ReasonConnect
	}
	return ""
}

// transportError is the text of a failed call without the URL that
// net/http puts in front of it: the URL as sent can hold a secret, percent
// encoded.
func transportError(err error) string {
	var ue *url.Error
	for errors.As(err, &ue) {
		err = ue.Err
	}
	return err.Error()
}

// collect turns a response into a result. When the body cannot be read to
// its end the result keeps what arrived before the failure, and the failure
// says why: explain's account of a wire failure, or the gzip decoding error.
func (c *Client) collect(resp *http.Response, explain func(error) failed) (*core.RESTResult, failed) {
	out := &core.RESTResult{
		Status:     resp.StatusCode,
		StatusText: strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode)+" "),
		Proto:      resp.Proto,
		Headers:    headerPairs(resp.Header),
	}
	limit := c.MaxBody
	if limit == 0 {
		limit = defaultMaxBody
	}
	wire, decode := readBody(out, resp.Header, resp.Body, limit)
	if wire != nil {
		return out, explain(wire)
	}
	if decode != nil {
		return out, failed{text: decode.Error()}
	}
	return out, failed{}
}

func redirectPolicy(follow bool) func(*http.Request, []*http.Request) error {
	return func(_ *http.Request, via []*http.Request) error {
		if !follow {
			return http.ErrUseLastResponse
		}
		if len(via) > maxRedirects {
			return errTooManyRedirects
		}
		return nil
	}
}

// transport picks the transport for one call and returns a function that
// releases any resources the call created.
func (c *Client) transport(verify bool) (http.RoundTripper, func()) {
	base := c.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	t, ok := base.(*http.Transport)
	if !ok || (c.Transport != nil && verify) {
		return base, func() {}
	}
	t = t.Clone()
	if !verify {
		cfg := t.TLSClientConfig.Clone()
		if cfg == nil {
			cfg = &tls.Config{}
		}
		cfg.InsecureSkipVerify = true //nolint:gosec // the user switched verification off for this request
		t.TLSClientConfig = cfg
	}
	return t, t.CloseIdleConnections
}

func headerPairs(h http.Header) []core.Pair {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	sort.Strings(names)
	var pairs []core.Pair
	for _, name := range names {
		for _, v := range h[name] {
			pairs = append(pairs, core.Pair{Name: name, Value: v, Enabled: true})
		}
	}
	return pairs
}

// decodedReader wraps the decoded stream; tests use it to observe how much
// the decoder is asked for.
var decodedReader = func(r io.Reader) io.Reader { return r }

// countReader counts the bytes read from the wire and remembers a failure.
type countReader struct {
	r   io.Reader
	n   int64
	err error
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if err != nil && err != io.EOF { //nolint:errorlint // io.EOF is returned unwrapped by contract
		c.err = err
	}
	return n, err
}

// readBody fills out.Body, Size and Truncated. Size counts the bytes received
// on the wire. A single gzip encoding is decoded, never past limit bytes;
// other encodings are kept as received. It returns a wire error, or a decode
// error when the gzip stream is bad; out.Body then holds what was read, or
// decoded, before the error.
func readBody(out *core.RESTResult, h http.Header, body io.Reader, limit int64) (wire, decode error) {
	cr := &countReader{r: body}
	src, err := bodySource(h, cr)
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(src, limit+1))
	}
	// Count the rest of the wire bytes without decoding them.
	_, _ = io.Copy(io.Discard, cr)
	out.Size = cr.n
	out.Truncated = int64(len(data)) > limit
	if out.Truncated {
		data = trimPartialRune(data[:limit])
	}
	out.Body = data
	if cr.err != nil {
		return cr.err, nil
	}
	if err != nil {
		decode = fmt.Errorf("decode gzip body: %w", err)
	}
	return nil, decode
}

// bodySource returns the reader the body is taken from: a gzip decoder when
// the response is gzip encoded, otherwise the wire itself.
func bodySource(h http.Header, wire io.Reader) (io.Reader, error) {
	enc := h.Values("Content-Encoding")
	if len(enc) != 1 || !strings.EqualFold(strings.TrimSpace(enc[0]), "gzip") {
		return wire, nil
	}
	zr, err := gzip.NewReader(wire)
	if errors.Is(err, io.EOF) {
		// An empty body, such as the answer to HEAD, has nothing to decode.
		return strings.NewReader(""), nil
	}
	if err != nil {
		return nil, err
	}
	return decodedReader(zr), nil
}

// trimPartialRune drops a trailing UTF-8 sequence that was cut short, so a
// body cut at a byte limit stays valid text.
func trimPartialRune(b []byte) []byte {
	for i := 1; i <= min(3, len(b)); i++ {
		tail := b[len(b)-i:]
		if utf8.RuneStart(tail[0]) {
			if utf8.FullRune(tail) {
				return b
			}
			return b[:len(b)-i]
		}
	}
	return b
}
