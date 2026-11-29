package rest

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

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
	// MaxBody is the most response body bytes kept. Zero means 10 MiB.
	MaxBody int64
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
}

// Send sends a resolved REST request and reports the outcome. It never
// returns an error: every failure is in Result.Err. The response body and
// headers are returned exactly as received.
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
// result is nil and the text is non-empty.
func (c *Client) exchange(ctx context.Context, spec core.RESTSpec) (*core.RESTResult, string) {
	timeout := spec.Timeout
	if timeout == 0 {
		timeout = defaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := Build(ctx, spec)
	if err != nil {
		return nil, err.Error()
	}
	rt, done := c.transport(spec.VerifyTLS)
	defer done()
	hc := &http.Client{Transport: rt, CheckRedirect: redirectPolicy(spec.FollowRedirects)}
	resp, err := hc.Do(req)
	if err != nil {
		if errors.Is(err, errTooManyRedirects) {
			return nil, redirectLimitMsg
		}
		return nil, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()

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
	kept := &capWriter{limit: limit}
	out.Size, err = io.Copy(kept, resp.Body)
	if err != nil {
		return nil, err.Error()
	}
	out.Body, out.Truncated = kept.buf, out.Size > limit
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

// capWriter keeps the first limit bytes written and discards the rest.
type capWriter struct {
	buf   []byte
	limit int64
}

func (w *capWriter) Write(p []byte) (int, error) {
	if room := w.limit - int64(len(w.buf)); room > 0 {
		w.buf = append(w.buf, p[:min(int64(len(p)), room)]...)
	}
	return len(p), nil
}
