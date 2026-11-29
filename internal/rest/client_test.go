package rest_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rest"
)

func newReq(url string) core.Request {
	r := core.NewREST("t")
	r.REST.URL = url
	return r
}

// blockingServer starts a server whose handler blocks until the request is
// cancelled or the test ends.
func blockingServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	// Cleanups run last-in first-out: release the handlers, then close.
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	return srv
}

func TestSendOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "yes", r.Header.Get("X-In"))
		w.Header().Add("X-Multi", "b")
		w.Header().Add("X-Multi", "a")
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "hello")
	}))
	t.Cleanup(srv.Close)

	t0 := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var calls int
	c := &rest.Client{Now: func() time.Time {
		calls++
		return t0.Add(time.Duration(calls-1) * 250 * time.Millisecond)
	}}
	r := newReq(srv.URL)
	r.REST.Headers = []core.Pair{{Name: "X-In", Value: "yes", Enabled: true}}
	res := c.Send(context.Background(), r)

	require.Empty(t, res.Err)
	require.Equal(t, core.KindREST, res.Kind)
	require.Equal(t, t0, res.Started)
	require.Equal(t, 250*time.Millisecond, res.Duration)
	require.Equal(t, 2, calls)
	require.Equal(t, core.OutcomeOK, res.Outcome())

	got := res.REST
	require.NotNil(t, got)
	require.Equal(t, 201, got.Status)
	require.Equal(t, "Created", got.StatusText)
	require.Equal(t, "HTTP/1.1", got.Proto)
	require.Equal(t, "hello", string(got.Body))
	require.EqualValues(t, 5, got.Size)
	require.False(t, got.Truncated)

	var multi []string
	var names []string
	for _, h := range got.Headers {
		require.True(t, h.Enabled)
		names = append(names, h.Name)
		if h.Name == "X-Multi" {
			multi = append(multi, h.Value)
		}
	}
	require.Equal(t, []string{"b", "a"}, multi)
	require.IsNonDecreasing(t, names)
	require.Contains(t, names, "Content-Type")
}

func TestSendDefaultClock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	before := time.Now()
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.Empty(t, res.Err)
	require.False(t, res.Started.Before(before))
	require.GreaterOrEqual(t, res.Duration, time.Duration(0))
}

func TestSendNotREST(t *testing.T) {
	c := &rest.Client{}
	res := c.Send(context.Background(), core.NewGRPC("g"))
	require.Equal(t, "not a REST request", res.Err)
	require.Nil(t, res.REST)
	require.Equal(t, core.OutcomeTransport, res.Outcome())

	r := newReq("http://x")
	r.REST = nil
	require.Equal(t, "not a REST request", c.Send(context.Background(), r).Err)
}

func TestSendErrorStatusOutcome(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.Empty(t, res.Err)
	require.Equal(t, 404, res.REST.Status)
	require.Equal(t, "Not Found", res.REST.StatusText)
	require.Equal(t, core.OutcomeErrorStatus, res.Outcome())
}

func TestSendBuildErrors(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)

	r := newReq(srv.URL)
	r.REST.Method = "TRACE"
	res := (&rest.Client{}).Send(context.Background(), r)
	require.Equal(t, `unsupported method "TRACE"`, res.Err)
	require.Nil(t, res.REST)

	r = newReq(srv.URL)
	r.REST.Method = "POST"
	r.REST.Body = core.Body{Type: core.BodyJSON, Content: "{\"a\":\n  x}"}
	res = (&rest.Client{}).Send(context.Background(), r)
	require.Contains(t, res.Err, "invalid JSON body at line 2, column 3: ")
	require.EqualValues(t, 0, hits.Load())
}

func TestSendSendsBody(t *testing.T) {
	var got string
	var ctype string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got, ctype = string(b), r.Header.Get("Content-Type")
	}))
	t.Cleanup(srv.Close)

	r := newReq(srv.URL)
	r.REST.Method = "POST"
	r.REST.Body = core.Body{Type: core.BodyFile, File: writeFile(t, "p.json", `{"x":1}`)}
	res := (&rest.Client{}).Send(context.Background(), r)
	require.Empty(t, res.Err)
	require.Equal(t, `{"x":1}`, got)
	require.Equal(t, "application/json", ctype)
}

func TestSendTruncates(t *testing.T) {
	const maxBody = 16
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", maxBody+5))
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{MaxBody: maxBody}).Send(context.Background(), newReq(srv.URL))
	require.Empty(t, res.Err)
	require.Len(t, res.REST.Body, maxBody)
	require.EqualValues(t, maxBody+5, res.REST.Size)
	require.True(t, res.REST.Truncated)
}

func TestSendExactlyMaxBodyIsNotTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "12345678")
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{MaxBody: 8}).Send(context.Background(), newReq(srv.URL))
	require.Equal(t, "12345678", string(res.REST.Body))
	require.False(t, res.REST.Truncated)
}

func TestSendDefaultMaxBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("y", 1000))
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.Len(t, res.REST.Body, 1000)
	require.False(t, res.REST.Truncated)
}

func TestSendBodyReadError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "short")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.NotEmpty(t, res.Err)
	require.Nil(t, res.REST)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestSendTimeout(t *testing.T) {
	srv := blockingServer(t)
	r := newReq(srv.URL)
	r.REST.Timeout = 50 * time.Millisecond
	res := (&rest.Client{}).Send(context.Background(), r)
	require.Contains(t, res.Err, "deadline exceeded")
	require.Nil(t, res.REST)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestSendTimeoutCoversBody(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "start")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	r := newReq(srv.URL)
	r.REST.Timeout = 50 * time.Millisecond
	res := (&rest.Client{}).Send(context.Background(), r)
	require.NotEmpty(t, res.Err)
	require.Nil(t, res.REST)
}

func TestSendCancel(t *testing.T) {
	srv := blockingServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	res := (&rest.Client{}).Send(ctx, newReq(srv.URL))
	require.Contains(t, res.Err, "context canceled")
	require.Nil(t, res.REST)
}

func TestSendConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	res := (&rest.Client{}).Send(context.Background(), newReq(url))
	require.NotEmpty(t, res.Err)
	require.Nil(t, res.REST)
}

func redirectServer(t *testing.T, hops int) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/"))
		if n >= hops {
			_, _ = io.WriteString(w, "end")
			return
		}
		http.Redirect(w, r, srv.URL+"/"+strconv.Itoa(n+1), http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSendNoRedirect(t *testing.T) {
	srv := redirectServer(t, 3)
	r := newReq(srv.URL + "/0")
	r.REST.FollowRedirects = false
	res := (&rest.Client{}).Send(context.Background(), r)
	require.Empty(t, res.Err)
	require.Equal(t, 302, res.REST.Status)
	require.Equal(t, core.OutcomeOK, res.Outcome())
	var loc string
	for _, h := range res.REST.Headers {
		if h.Name == "Location" {
			loc = h.Value
		}
	}
	require.Equal(t, srv.URL+"/1", loc)
}

func TestSendFollowsRedirects(t *testing.T) {
	srv := redirectServer(t, 3)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL+"/0"))
	require.Empty(t, res.Err)
	require.Equal(t, 200, res.REST.Status)
	require.Equal(t, "end", string(res.REST.Body))
}

func TestSendRedirectLimit(t *testing.T) {
	srv := redirectServer(t, 1000)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL+"/0"))
	require.Equal(t, "stopped after 10 redirects", res.Err)
	require.Nil(t, res.REST)
	require.Equal(t, core.OutcomeTransport, res.Outcome())

	// Exactly 10 redirects is still allowed.
	srv = redirectServer(t, 10)
	res = (&rest.Client{}).Send(context.Background(), newReq(srv.URL+"/0"))
	require.Empty(t, res.Err)
	require.Equal(t, 200, res.REST.Status)
}

func TestSendInsecureTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "secure")
	}))
	t.Cleanup(srv.Close)

	r := newReq(srv.URL)
	r.REST.VerifyTLS = true
	res := (&rest.Client{}).Send(context.Background(), r)
	require.NotEmpty(t, res.Err)
	require.Nil(t, res.REST)

	r.REST.VerifyTLS = false
	res = (&rest.Client{}).Send(context.Background(), r)
	require.Empty(t, res.Err)
	require.Equal(t, "secure", string(res.REST.Body))
}

func TestSendInsecureTLSClonesCallerTransport(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)

	tr := &http.Transport{TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}}
	c := &rest.Client{Transport: tr}
	r := newReq(srv.URL)
	r.REST.VerifyTLS = false
	require.Empty(t, c.Send(context.Background(), r).Err)
	if tr.TLSClientConfig != nil {
		require.False(t, tr.TLSClientConfig.InsecureSkipVerify, "caller's transport must not be mutated")
	}

	// With verification on, the caller's transport is used as is and fails.
	r.REST.VerifyTLS = true
	require.NotEmpty(t, c.Send(context.Background(), r).Err)
}

func TestSendInsecureTLSKeepsExistingConfig(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.RootCAs = nil
	r := newReq(srv.URL)
	r.REST.VerifyTLS = false
	require.Empty(t, (&rest.Client{Transport: tr}).Send(context.Background(), r).Err)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSendCustomTransportUsedAsIs(t *testing.T) {
	c := &rest.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: 200, Status: "200 Fine", Proto: "HTTP/1.1",
			Header: http.Header{}, Body: io.NopCloser(strings.NewReader("custom")), Request: r,
		}, nil
	})}
	r := newReq("http://example.invalid/")
	r.REST.VerifyTLS = false
	res := c.Send(context.Background(), r)
	require.Empty(t, res.Err)
	require.Equal(t, "Fine", res.REST.StatusText)
	require.Equal(t, "custom", string(res.REST.Body))
}

func TestSendTransportError(t *testing.T) {
	c := &rest.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("boom")
	})}
	res := c.Send(context.Background(), newReq("http://example.invalid/"))
	require.Contains(t, res.Err, "boom")
	require.Nil(t, res.REST)
}

func TestSendZeroTimeoutUsesDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	r := newReq(srv.URL)
	r.REST.Timeout = 0
	require.Empty(t, (&rest.Client{}).Send(context.Background(), r).Err)
}

func serveBytes(t *testing.T, header http.Header, body []byte) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header()[k] = v
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSendTruncationKeepsRuneBoundary(t *testing.T) {
	// "ab" + "世" (3 bytes) + "cd": bytes a b E4 B8 96 c d.
	body := []byte("ab世cd")
	tests := []struct {
		name    string
		max     int64
		wantLen int
	}{
		{"cut after lead byte", 3, 2},
		{"cut after second byte", 4, 2},
		{"cut on rune end", 5, 5},
		{"cut before rune", 2, 2},
		{"not truncated", 100, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := serveBytes(t, nil, body)
			res := (&rest.Client{MaxBody: tt.max}).Send(context.Background(), newReq(srv.URL))
			require.Empty(t, res.Err)
			require.Len(t, res.REST.Body, tt.wantLen)
			require.True(t, utf8.Valid(res.REST.Body))
			require.EqualValues(t, len(body), res.REST.Size)
			require.Equal(t, tt.max < int64(len(body)), res.REST.Truncated)
			_, ok := rest.Format("text/plain; charset=utf-8", res.REST.Body)
			require.True(t, ok)
		})
	}
}

func TestSendTruncationLeavesInvalidBytesAlone(t *testing.T) {
	srv := serveBytes(t, nil, []byte("\x80\x80\x80\x80\x80"))
	res := (&rest.Client{MaxBody: 4}).Send(context.Background(), newReq(srv.URL))
	require.Equal(t, "\x80\x80\x80\x80", string(res.REST.Body))
	require.True(t, res.REST.Truncated)
}
