package rest_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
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
	require.Equal(t, "unexpected EOF", res.Err)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
	require.NotNil(t, res.REST, "what arrived is kept")
	require.Equal(t, 200, res.REST.Status)
	require.Equal(t, "100", headerValue(res.REST.Headers, "Content-Length"))
	require.Equal(t, "short", string(res.REST.Body))
	require.EqualValues(t, 5, res.REST.Size)
	require.False(t, res.REST.Truncated)
}

func TestSendBodyReadErrorKeepsWhatWasDecoded(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = io.WriteString(zw, strings.Repeat("decoded ", 1000))
	require.NoError(t, zw.Flush())
	sent := buf.Len()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(sent+100))
		_, _ = w.Write(buf.Bytes())
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{MaxBody: 16}).Send(context.Background(), newReq(srv.URL))
	require.Equal(t, "unexpected EOF", res.Err)
	require.Equal(t, "decoded decoded ", string(res.REST.Body))
	require.True(t, res.REST.Truncated)
	require.EqualValues(t, sent, res.REST.Size)
}

func TestSendTimeout(t *testing.T) {
	srv := blockingServer(t)
	r := newReq(srv.URL)
	r.REST.Timeout = 50 * time.Millisecond
	res := (&rest.Client{}).Send(context.Background(), r)
	require.Equal(t, "timed out after 50ms", res.Err)
	require.Nil(t, res.REST)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestSendCallerDeadlineIsNotTheTimeout(t *testing.T) {
	srv := blockingServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	t.Cleanup(cancel)
	res := (&rest.Client{}).Send(ctx, newReq(srv.URL))
	require.Equal(t, "context deadline exceeded", res.Err)
	require.Nil(t, res.REST)
}

func TestSendTimeoutCoversBody(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Early", "yes")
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
	require.Equal(t, "timed out after 50ms", res.Err)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
	require.NotNil(t, res.REST, "what arrived before the timeout is kept")
	require.Equal(t, 200, res.REST.Status)
	require.Equal(t, "OK", res.REST.StatusText)
	require.Equal(t, "yes", headerValue(res.REST.Headers, "X-Early"))
	require.Equal(t, "start", string(res.REST.Body))
	require.EqualValues(t, 5, res.REST.Size)
}

func headerValue(headers []core.Pair, name string) string {
	for _, h := range headers {
		if h.Name == name {
			return h.Value
		}
	}
	return ""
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
	res := (&rest.Client{}).Send(context.Background(), newReq(url+"/v1/path-part?key=query-part"))
	require.Contains(t, res.Err, "connection refused")
	require.NotContains(t, res.Err, "path-part", "the URL is not in the error")
	require.NotContains(t, res.Err, "query-part")
	require.Nil(t, res.REST)
}

func TestSendRedirectErrorOmitsTheURL(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/next-part?key=query-part", http.StatusFound)
			return
		}
		srv.CloseClientConnections()
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL+"/start"))
	require.NotEmpty(t, res.Err)
	require.NotContains(t, res.Err, "next-part", "the URL redirected to is not in the error")
	require.NotContains(t, res.Err, "query-part")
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
	require.Equal(t, "boom", res.Err)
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

func gz(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, err := w.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func gzHeader() http.Header { return http.Header{"Content-Encoding": {"gzip"}} }

func TestSendDecodesGzip(t *testing.T) {
	var accept string
	plain := []byte(`{"hello":"world"}`)
	z := gz(t, plain)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept-Encoding")
		w.Header().Set("Content-Encoding", "GZip")
		_, _ = w.Write(z)
	}))
	t.Cleanup(srv.Close)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.Empty(t, res.Err)
	require.Equal(t, "gzip", accept)
	require.Equal(t, string(plain), string(res.REST.Body))
	require.EqualValues(t, len(z), res.REST.Size)
	require.False(t, res.REST.Truncated)
	var enc, length string
	for _, h := range res.REST.Headers {
		switch h.Name {
		case "Content-Encoding":
			enc = h.Value
		case "Content-Length":
			length = h.Value
		}
	}
	require.Equal(t, "GZip", enc)
	require.Equal(t, strconv.Itoa(len(z)), length)
}

func TestSendGzipTruncatesDecodedBody(t *testing.T) {
	z := gz(t, []byte(strings.Repeat("a", 100)))
	srv := serveBytes(t, gzHeader(), z)
	res := (&rest.Client{MaxBody: 10}).Send(context.Background(), newReq(srv.URL))
	require.Empty(t, res.Err)
	require.Equal(t, strings.Repeat("a", 10), string(res.REST.Body))
	require.True(t, res.REST.Truncated)
	require.EqualValues(t, len(z), res.REST.Size)
}

func TestSendGzipExactlyMaxBodyIsNotTruncated(t *testing.T) {
	srv := serveBytes(t, gzHeader(), gz(t, []byte("12345678")))
	res := (&rest.Client{MaxBody: 8}).Send(context.Background(), newReq(srv.URL))
	require.Equal(t, "12345678", string(res.REST.Body))
	require.False(t, res.REST.Truncated)
}

func TestSendGzipTruncationKeepsRuneBoundary(t *testing.T) {
	srv := serveBytes(t, gzHeader(), gz(t, []byte("ab世cd")))
	res := (&rest.Client{MaxBody: 3}).Send(context.Background(), newReq(srv.URL))
	require.Equal(t, "ab", string(res.REST.Body))
	require.True(t, res.REST.Truncated)
}

func TestSendCorruptGzip(t *testing.T) {
	z := gz(t, []byte("hello gzip world"))
	bad := append([]byte(nil), z...)
	bad[len(bad)-5] ^= 0xff // damage the checksum
	srv := serveBytes(t, gzHeader(), bad)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.True(t, strings.HasPrefix(res.Err, "decode gzip body: "), res.Err)
	require.NotNil(t, res.REST)
	require.Equal(t, "hello gzip world", string(res.REST.Body))
	require.EqualValues(t, len(bad), res.REST.Size)
	require.Equal(t, core.OutcomeTransport, res.Outcome())
}

func TestSendNotActuallyGzip(t *testing.T) {
	srv := serveBytes(t, gzHeader(), []byte("this is plain text, not gzip"))
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.True(t, strings.HasPrefix(res.Err, "decode gzip body: "), res.Err)
	require.NotNil(t, res.REST)
	require.Empty(t, res.REST.Body)
}

func TestSendEmptyGzipBodyIsNotAnError(t *testing.T) {
	srv := serveBytes(t, gzHeader(), nil)
	res := (&rest.Client{}).Send(context.Background(), newReq(srv.URL))
	require.Empty(t, res.Err)
	require.Empty(t, res.REST.Body)
	require.EqualValues(t, 0, res.REST.Size)
}

func TestSendHeadWithGzipHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", "123")
	}))
	t.Cleanup(srv.Close)
	r := newReq(srv.URL)
	r.REST.Method = "HEAD"
	res := (&rest.Client{}).Send(context.Background(), r)
	require.Empty(t, res.Err)
	require.Empty(t, res.REST.Body)
	require.EqualValues(t, 0, res.REST.Size)
}

func TestSendLeavesOtherEncodingsAlone(t *testing.T) {
	z := gz(t, []byte("hello"))
	for _, enc := range []string{"br", "deflate", "zstd", "gzip, br"} {
		t.Run(enc, func(t *testing.T) {
			srv := serveBytes(t, http.Header{"Content-Encoding": {enc}}, z)
			res := (&rest.Client{MaxBody: 1000}).Send(context.Background(), newReq(srv.URL))
			require.Empty(t, res.Err)
			require.Equal(t, z, res.REST.Body)
			require.EqualValues(t, len(z), res.REST.Size)
		})
	}
	srv := serveBytes(t, http.Header{"Content-Encoding": {"br"}}, z)
	res := (&rest.Client{MaxBody: 4}).Send(context.Background(), newReq(srv.URL))
	require.Len(t, res.REST.Body, 4)
	require.True(t, res.REST.Truncated)
}

func TestSendExplicitAcceptEncodingIsKept(t *testing.T) {
	var accept string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept-Encoding")
	}))
	t.Cleanup(srv.Close)
	r := newReq(srv.URL)
	r.REST.Headers = []core.Pair{{Name: "Accept-Encoding", Value: "identity", Enabled: true}}
	require.Empty(t, (&rest.Client{}).Send(context.Background(), r).Err)
	require.Equal(t, "identity", accept)
}

func TestSendNamesPigeonAsTheUserAgent(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Values("User-Agent")
		if r.URL.Path == "/hop" {
			http.Redirect(w, r, "/", http.StatusFound)
		}
	}))
	t.Cleanup(srv.Close)
	send := func(c *rest.Client, path string, headers ...core.Pair) []string {
		got = nil
		r := newReq(srv.URL + path)
		r.REST.Headers = headers
		require.Empty(t, c.Send(context.Background(), r).Err)
		return got
	}

	require.Equal(t, []string{"pigeon"}, send(&rest.Client{}, "/"))
	named := &rest.Client{UserAgent: "pigeon/1.2.3"}
	require.Equal(t, []string{"pigeon/1.2.3"}, send(named, "/"))
	require.Equal(t, []string{"pigeon/1.2.3"}, send(named, "/hop"), "after a redirect too")
	require.Equal(t, []string{"pigeon/1.2.3"}, send(named, "/", core.Pair{Name: "User-Agent", Value: "off"}),
		"a header that is not enabled does not count")
	require.Equal(t, []string{"mine/1"}, send(named, "/", core.Pair{Name: "user-AGENT", Value: "mine/1", Enabled: true}),
		"the request's own header wins, however it is spelled")
	require.Empty(t, send(named, "/", core.Pair{Name: "User-Agent", Enabled: true}), "an empty one sends none")
}

// TestSendReasons checks the reason each kind of failure is given, which is
// what a front end words; the text stays as it was.
func TestSendReasons(t *testing.T) {
	failing := func(err error) *rest.Client {
		return &rest.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, err })}
	}
	send := func(c *rest.Client, r core.Request) core.Result { return c.Send(context.Background(), r) }

	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closed.Close()
	require.Equal(t, core.ReasonRefused, send(&rest.Client{}, newReq(closed.URL)).Reason)

	slow := newReq(blockingServer(t).URL)
	slow.REST.Timeout = 30 * time.Millisecond
	require.Equal(t, core.ReasonTimeout, send(&rest.Client{}, slow).Reason)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	res := (&rest.Client{}).Send(ctx, newReq(blockingServer(t).URL))
	require.Equal(t, core.ReasonCanceled, res.Reason)
	require.Contains(t, res.Err, "context canceled")

	// the caller's own deadline is neither the timeout nor a cancel
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Millisecond)
	t.Cleanup(stop)
	require.Empty(t, (&rest.Client{}).Send(ctx, newReq(blockingServer(t).URL)).Reason)

	lookup := &net.DNSError{Err: "no such host", Name: "nope.invalid", IsNotFound: true}
	res = send(failing(lookup), newReq("http://nope.invalid/"))
	require.Equal(t, core.ReasonNoHost, res.Reason)
	require.Equal(t, "lookup nope.invalid: no such host", res.Err)
	busy := &net.DNSError{Err: "server misbehaving", Name: "nope.invalid"}
	require.Empty(t, send(failing(busy), newReq("http://nope.invalid/")).Reason)

	dial := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("network is unreachable")}
	require.Equal(t, core.ReasonConnect, send(failing(dial), newReq("http://example.invalid/")).Reason)
	read := &net.OpError{Op: "read", Net: "tcp", Err: errors.New("connection reset by peer")}
	require.Empty(t, send(failing(read), newReq("http://example.invalid/")).Reason)
	require.Empty(t, send(failing(errors.New("boom")), newReq("http://example.invalid/")).Reason)

	// a certificate that cannot be verified; a server that is not TLS is
	// net/http's own error, which says what happened
	secure := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(secure.Close)
	verify := newReq(secure.URL)
	verify.REST.VerifyTLS = true
	require.Equal(t, core.ReasonConnect, send(&rest.Client{}, verify).Reason)
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(plain.Close)
	res = send(&rest.Client{}, newReq(strings.Replace(plain.URL, "http://", "https://", 1)))
	require.Empty(t, res.Reason)
	require.Equal(t, "http: server gave HTTP response to HTTPS client", res.Err)

	// a request that cannot be built
	bad := newReq("http://example.invalid/")
	bad.REST.Method = "TRACE"
	require.Equal(t, core.ReasonInvalid, send(&rest.Client{}, bad).Reason)
	res = send(&rest.Client{}, newReq("mailto:a@b.c"))
	require.Equal(t, core.ReasonScheme, res.Reason)
	require.Equal(t, "the URL must start with http:// or https://", res.Err)
	require.Equal(t, core.ReasonInvalid, send(&rest.Client{}, newReq("a b")).Reason)
	bad = newReq("http://example.invalid/")
	bad.REST.Body = core.Body{Type: core.BodyJSON, Content: "{"}
	res = send(&rest.Client{}, bad)
	require.Equal(t, core.ReasonInvalidBody, res.Reason)
	require.True(t, strings.HasPrefix(res.Err, core.InvalidBodyPrefix+" at line 1, column 1: "), res.Err)
	notREST := core.NewGRPC("g")
	require.Empty(t, send(&rest.Client{}, notREST).Reason)

	// a completed call has none
	require.Empty(t, send(&rest.Client{}, newReq(plain.URL)).Reason)
}

// TestSendReasonOfAPartialResponse checks that a response cut short keeps
// what arrived and still says why.
func TestSendReasonOfAPartialResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "begun")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	r := newReq(srv.URL)
	r.REST.Timeout = 80 * time.Millisecond
	res := (&rest.Client{}).Send(context.Background(), r)
	require.NotNil(t, res.REST)
	require.Equal(t, core.ReasonTimeout, res.Reason)
	require.Equal(t, "timed out after 80ms", res.Err)
}

func TestSendAssumesHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	t.Cleanup(srv.Close)
	res := (&rest.Client{}).Send(context.Background(), newReq(strings.TrimPrefix(srv.URL, "http://")+"/x"))
	require.Empty(t, res.Err)
	require.Equal(t, "ok", string(res.REST.Body))
}
