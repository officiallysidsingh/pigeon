package rest

import (
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const (
	defaultMaxBody   = 10 << 20
	defaultTimeout   = 30 * time.Second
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
// after <timeout>" when the request's timeout passed. A failure after the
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
		res.REST, res.Err = c.exchange(ctx, *r.REST)
	}
	res.Started = start
	res.Duration = now().Sub(start)
	return res
}

// exchange performs the HTTP call and reads the response. On failure the
// text is non-empty; the result is then nil unless the response had begun,
// in which case it holds what arrived before the failure.
func (c *Client) exchange(parent context.Context, spec core.RESTSpec) (*core.RESTResult, string) {
	timeout := spec.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	// explain is the text of a failure of the call: that it timed out when
	// its own deadline has passed, and otherwise the error.
	explain := func(err error) string {
		if ctx.Err() != nil && parent.Err() == nil {
			return fmt.Sprintf("timed out after %s", timeout)
		}
		return transportError(err)
	}

	req, err := Build(ctx, spec)
	if err != nil {
		return nil, err.Error()
	}
	setUserAgent(req, c.UserAgent)
	rt, done := c.transport(spec.VerifyTLS)
	defer done()
	hc := &http.Client{Transport: rt, CheckRedirect: redirectPolicy(spec.FollowRedirects)}
	resp, err := hc.Do(req)
	if err != nil {
		if errors.Is(err, errTooManyRedirects) {
			return nil, redirectLimitMsg
		}
		return nil, explain(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return c.collect(resp, explain)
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
// its end the result keeps what arrived before the failure, and the text
// says why: explain's account of a wire failure, or the gzip decoding error.
func (c *Client) collect(resp *http.Response, explain func(error) string) (*core.RESTResult, string) {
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
		return out, decode.Error()
	}
	return out, ""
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
