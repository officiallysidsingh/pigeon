package core

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReasonOf(t *testing.T) {
	base := errors.New("connect to x: refused")
	err := WithReason(ReasonRefused, base)
	assert.Equal(t, "connect to x: refused", err.Error(), "the text is unchanged")
	assert.Equal(t, ReasonRefused, ReasonOf(err))
	assert.Equal(t, ReasonRefused, ReasonOf(fmt.Errorf("reflection: %w", err)), "through wrapping")
	assert.ErrorIs(t, err, base)
	assert.Empty(t, ReasonOf(base))
	assert.Empty(t, ReasonOf(nil))
}

func TestReasonUnreachable(t *testing.T) {
	for r, want := range map[Reason]bool{ReasonRefused: true, ReasonNoHost: true, ReasonConnect: true,
		ReasonTimeout: false, ReasonCanceled: false, ReasonInvalid: false, ReasonInvalidBody: false, "": false} {
		assert.Equal(t, want, r.Unreachable(), r)
	}
}

func TestReasonNotSent(t *testing.T) {
	for r, want := range map[Reason]bool{ReasonInvalid: true, ReasonInvalidBody: true, ReasonScheme: true,
		ReasonRefused: false, ReasonNoHost: false, ReasonConnect: false, ReasonTimeout: false, ReasonCanceled: false, "": false} {
		assert.Equal(t, want, r.NotSent(), r)
	}
}

func TestValidationErrorPlain(t *testing.T) {
	e := &ValidationError{Problems: []string{"name is required", "rest: url is required", "grpc: target is required",
		`auth: unknown type "x"`}}
	assert.Equal(t, []string{"name is required", "url is required", "target is required", `auth: unknown type "x"`}, e.Plain())
	assert.Equal(t, "invalid request: name is required; rest: url is required; grpc: target is required; "+
		`auth: unknown type "x"`, e.Error(), "the error text keeps them")
}

func TestAssumeHTTP(t *testing.T) {
	for in, want := range map[string]string{
		// a host, with or without a port, gets http://
		"127.0.0.1:8651/ok":              "http://127.0.0.1:8651/ok",
		"localhost/x":                    "http://localhost/x",
		"example.com":                    "http://example.com",
		"localhost:8080/x":               "http://localhost:8080/x",
		"host:8080":                      "http://host:8080",
		"example.com:443/x":              "http://example.com:443/x",
		"127.0.0.1:8080":                 "http://127.0.0.1:8080",
		"[::1]:8080/x":                   "http://[::1]:8080/x",
		"localhost:8080/x?next=http://y": "http://localhost:8080/x?next=http://y",
		"/relative":                      "http:///relative",
		// a host may be called what a scheme is: a port after the colon tells them apart
		"data:8080":     "http://data:8080",
		"file:8080/x":   "http://file:8080/x",
		"sms:8080":      "http://sms:8080",
		"tel:8080":      "http://tel:8080",
		"urn:8080/x":    "http://urn:8080/x",
		"DATA:8080?a=b": "http://DATA:8080?a=b",
		"mailto:25#top": "http://mailto:25#top",
		"about:80/":     "http://about:80/",
		// two slashes in front get the scheme alone
		"//host/x": "http://host/x",
		// a scheme is left as it is, whichever it is
		"https://x":  "https://x",
		"HTTP://X":   "HTTP://X",
		"ftp://x":    "ftp://x",
		"ws://x":     "ws://x",
		"file:///x":  "file:///x",
		"a+b.c-d://": "a+b.c-d://",
		// and so is what starts with a scheme that takes no //
		"mailto:a@b.c":        "mailto:a@b.c",
		"MAILTO:a@b.c":        "MAILTO:a@b.c",
		"tel:+123":            "tel:+123",
		"data:text/plain,hi":  "data:text/plain,hi",
		"javascript:alert(1)": "javascript:alert(1)",
		"file:/etc/hosts":     "file:/etc/hosts",
		"file:/etc/passwd":    "file:/etc/passwd",
		"tel:8080x":           "tel:8080x",
		"data:80,hi":          "data:80,hi",
		"urn:8080:1":          "urn:8080:1",
		"tel:":                "tel:",
		"about:blank":         "about:blank",
		"blob:x":              "blob:x",
		"urn:isbn:1":          "urn:isbn:1",
		"sms:+123":            "sms:+123",
		"":                    "",
	} {
		assert.Equal(t, want, AssumeHTTP(in), in)
	}
}

func TestParseURL(t *testing.T) {
	for in, want := range map[string]string{
		"localhost:8080/x":               "http://localhost:8080/x",
		"host:8080":                      "http://host:8080",
		"example.com:443/x":              "http://example.com:443/x",
		"127.0.0.1:8080":                 "http://127.0.0.1:8080",
		"[::1]:8080/x":                   "http://[::1]:8080/x",
		"localhost:8080/x?next=http://y": "http://localhost:8080/x?next=http://y",
		"//host/x":                       "http://host/x",
		"data:8080":                      "http://data:8080",
		"file:8080/x":                    "http://file:8080/x",
		"sms:8080":                       "http://sms:8080",
		"tel:8080":                       "http://tel:8080",
		"urn:8080/x":                     "http://urn:8080/x",
		"DATA:8080?a=b":                  "http://DATA:8080?a=b",
		"mailto:25#top":                  "http://mailto:25#top",
		"HTTP://X":                       "http://X",
		"https://x":                      "https://x",
	} {
		u, err := ParseURL(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, u.String(), in)
	}
	for _, in := range []string{"mailto:a@b.c", "MAILTO:a@b.c", "tel:+123", "data:text/plain,hi", "javascript:alert(1)",
		"file:/etc/hosts", "file:/etc/passwd", "about:blank", "blob:x", "urn:isbn:1", "sms:+123", "ftp://x", "ws://x",
		"file:///x", "tel:8080x", "data:80,hi", "urn:8080:1", "tel:"} {
		_, err := ParseURL(in)
		require.ErrorIs(t, err, ErrURLScheme, in)
		require.EqualError(t, err, "the URL must start with http:// or https://", in)
	}
	// anything else that is no URL is quoted as it was typed, not as it was tried
	for _, in := range []string{"", "http://", "http://[::1", "/relative", "a b", "//", "host:port/x"} {
		_, err := ParseURL(in)
		require.EqualError(t, err, `invalid url "`+in+`"`, in)
		require.NotErrorIs(t, err, ErrURLScheme, in)
	}
}

func TestHost(t *testing.T) {
	rest := func(u string) Request {
		r := NewREST("r")
		r.REST.URL = u
		return r
	}
	for u, want := range map[string]string{
		"http://127.0.0.1:1/x?y=1":   "127.0.0.1:1",
		"https://api.example.test/v": "api.example.test",
		"localhost:8080/health":      "localhost:8080",
		"http://***/x":               "***",
		"http://[::1]:8080/x":        "[::1]:8080",
		"":                           "",
		"http://a b/":                "",
	} {
		require.Equal(t, want, Host(rest(u)), u)
	}
	g := NewGRPC("g")
	g.GRPC.Target = "dns:///svc.test:443"
	require.Equal(t, "dns:///svc.test:443", Host(g))
	require.Empty(t, Host(Request{}))
}
