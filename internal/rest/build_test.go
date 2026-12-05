package rest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rest"
)

func spec(method, url string) core.RESTSpec {
	return core.RESTSpec{Method: method, URL: url, Body: core.Body{Type: core.BodyNone}}
}

func readAll(t *testing.T, req *http.Request) string {
	t.Helper()
	if req.Body == nil {
		return ""
	}
	b, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.NoError(t, req.Body.Close())
	return string(b)
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

func TestBuildMethodAndQuery(t *testing.T) {
	s := spec("POST", "https://example.com/items?a=1")
	s.Params = []core.Pair{
		{Name: "b", Value: "x y", Enabled: true},
		{Name: "off", Value: "no", Enabled: false},
		{Name: "c&", Value: "1=2", Enabled: true},
	}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, "POST", req.Method)
	require.Equal(t, "a=1&b=x+y&c%26=1%3D2", req.URL.RawQuery)
	require.Equal(t, "example.com", req.Host)
	require.Nil(t, req.Body)
}

func TestBuildQueryWithoutExisting(t *testing.T) {
	s := spec("GET", "https://example.com/")
	s.Params = []core.Pair{{Name: "a", Value: "1", Enabled: true}}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, "a=1", req.URL.RawQuery)
}

func TestBuildAllMethods(t *testing.T) {
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"} {
		req, err := rest.Build(context.Background(), spec(m, "http://example.com"))
		require.NoError(t, err, m)
		require.Equal(t, m, req.Method)
	}
}

// TestBuildAcceptsAnyMethodToken: any token of RFC 9110 is a method, and is
// sent in upper case.
func TestBuildAcceptsAnyMethodToken(t *testing.T) {
	for _, c := range [][2]string{{"get", "GET"}, {"TRACE", "TRACE"}, {"hello", "HELLO"}, {"m-search", "M-SEARCH"}, {" post ", "POST"}} {
		req, err := rest.Build(context.Background(), spec(c[0], "http://example.com"))
		require.NoError(t, err, c[0])
		require.Equal(t, c[1], req.Method, c[0])
	}
}

func TestBuildRefusesWhatIsNotAMethodToken(t *testing.T) {
	for _, m := range []string{"", "  ", "GE T", "GE\nT", "G(T", "ÄÖ", "a/b"} {
		_, err := rest.Build(context.Background(), spec(m, "http://example.com"))
		require.EqualError(t, err, fmt.Sprintf("unsupported method %q", strings.TrimSpace(m)))
	}
}

func TestBuildInvalidURL(t *testing.T) {
	for _, u := range []string{"", "http://", "http://[::1", "/relative", "a b"} {
		_, err := rest.Build(context.Background(), spec("GET", u))
		require.EqualError(t, err, `invalid URL "`+u+`"`)
	}
	// a URL for anything but http is refused, and never sent to a host made of its parts
	for _, u := range []string{"ftp://example.com", "ws://x", "file:///x", "mailto:a@b.c", "tel:+123", "data:text/plain,hi"} {
		_, err := rest.Build(context.Background(), spec("GET", u))
		require.ErrorIs(t, err, core.ErrURLScheme, u)
	}
}

// TestBuildAssumesHTTP checks that a URL with no scheme is sent over http,
// and that one with a scheme is left as it is.
func TestBuildAssumesHTTP(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1:8651/ok":              "http://127.0.0.1:8651/ok",
		"localhost/x":                    "http://localhost/x",
		"example.com":                    "http://example.com",
		"example.com/a?b=c":              "http://example.com/a?b=c",
		"https://x":                      "https://x",
		"HTTP://x":                       "http://x",
		"//example.com/x":                "http://example.com/x",
		"localhost:8080/x?next=http://y": "http://localhost:8080/x?next=http://y",
		"[::1]:8080/x":                   "http://[::1]:8080/x",
		"http://example.com/":            "http://example.com/",
	} {
		req, err := rest.Build(context.Background(), spec("GET", in))
		require.NoError(t, err, in)
		require.Equal(t, want, req.URL.String(), in)
	}
	req, err := rest.Build(context.Background(), spec("GET", "127.0.0.1:8651/ok"))
	require.NoError(t, err)
	require.Equal(t, "127.0.0.1:8651", req.Host)

	// a scheme that is not http is still refused
	_, err = rest.Build(context.Background(), spec("GET", "ftp://x"))
	require.EqualError(t, err, "the URL must start with http:// or https://")
}

func TestBuildHeaders(t *testing.T) {
	s := spec("GET", "http://example.com")
	s.Headers = []core.Pair{
		{Name: "X-A", Value: "1", Enabled: true},
		{Name: "X-A", Value: "2", Enabled: true},
		{Name: "X-Off", Value: "3", Enabled: false},
		{Name: "Host", Value: "override.test", Enabled: true},
	}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, []string{"1", "2"}, req.Header.Values("X-A"))
	require.Empty(t, req.Header.Values("X-Off"))
	require.Equal(t, "override.test", req.Host)
}

func TestBuildContentTypeDefaults(t *testing.T) {
	jsonFile := writeFile(t, "data.json", `{}`)
	unknownFile := writeFile(t, "data.zzunknown", `x`)
	tests := []struct {
		name string
		body core.Body
		want string
		data string
	}{
		{"none", core.Body{Type: core.BodyNone}, "", ""},
		{"json", core.Body{Type: core.BodyJSON, Content: `{"a":1}`}, "application/json", `{"a":1}`},
		{"text", core.Body{Type: core.BodyText, Content: "hi"}, "text/plain; charset=utf-8", "hi"},
		{"form", core.Body{Type: core.BodyForm, Form: []core.Pair{
			{Name: "a", Value: "1 2", Enabled: true},
			{Name: "skip", Value: "x", Enabled: false},
			{Name: "b", Value: "&", Enabled: true},
		}}, "application/x-www-form-urlencoded", "a=1+2&b=%26"},
		{"file by extension", core.Body{Type: core.BodyFile, File: jsonFile}, "application/json", `{}`},
		{"file unknown extension", core.Body{Type: core.BodyFile, File: unknownFile}, "application/octet-stream", "x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := spec("POST", "http://example.com")
			s.Body = tt.body
			req, err := rest.Build(context.Background(), s)
			require.NoError(t, err)
			require.Equal(t, tt.want, req.Header.Get("Content-Type"))
			require.Equal(t, tt.data, readAll(t, req))
		})
	}
}

func TestBuildBodyLengths(t *testing.T) {
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyText, Content: "hello"}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.EqualValues(t, 5, req.ContentLength)
	require.NotNil(t, req.GetBody)
	again, err := req.GetBody()
	require.NoError(t, err)
	b, err := io.ReadAll(again)
	require.NoError(t, err)
	require.Equal(t, "hello", string(b))

	s.Body = core.Body{Type: core.BodyFile, File: writeFile(t, "f.txt", "12345678")}
	req, err = rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.EqualValues(t, 8, req.ContentLength)
	require.Equal(t, "12345678", readAll(t, req))
}

func TestBuildExplicitContentTypeWins(t *testing.T) {
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyJSON, Content: `{}`}
	s.Headers = []core.Pair{{Name: "content-type", Value: "application/vnd.api+json", Enabled: true}}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, []string{"application/vnd.api+json"}, req.Header.Values("Content-Type"))
}

func TestBuildDisabledContentTypeIsIgnored(t *testing.T) {
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyText, Content: "x"}
	s.Headers = []core.Pair{{Name: "Content-Type", Value: "x/y", Enabled: false}}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, "text/plain; charset=utf-8", req.Header.Get("Content-Type"))
}

func TestBuildInvalidJSONPosition(t *testing.T) {
	tests := []struct {
		name, body string
		line, col  int
	}{
		{"example", "{\"a\":\n  x}", 2, 3},
		{"first line", `{"a" 1}`, 1, 6},
		{"truncated", `{"a":`, 1, 5},
		{"trailing data", "{}\nx", 2, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := spec("POST", "http://example.com")
			s.Body = core.Body{Type: core.BodyJSON, Content: tt.body}
			req, err := rest.Build(context.Background(), s)
			require.Nil(t, req)
			var ibe *core.InvalidBodyError
			require.True(t, errors.As(err, &ibe))
			require.Equal(t, tt.line, ibe.Line)
			require.Equal(t, tt.col, ibe.Column)
			require.NotEmpty(t, ibe.Msg)
		})
	}
}

func TestBuildEmptyJSONBodyIsNotAnError(t *testing.T) {
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyJSON, Content: " \n\t"}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, "", readAll(t, req))
	require.Equal(t, "application/json", req.Header.Get("Content-Type"))
}

func TestBuildMultipart(t *testing.T) {
	path := writeFile(t, "note.txt", "file contents")
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyMultipart, Parts: []core.Part{
		{Name: "field", Value: "v", Enabled: true},
		{Name: "skipped", Value: "no", Enabled: false},
		{Name: "doc", File: path, Enabled: true},
	}}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)

	mt, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/form-data", mt)
	require.NotEmpty(t, params["boundary"])

	mr := multipart.NewReader(req.Body, params["boundary"])
	p1, err := mr.NextPart()
	require.NoError(t, err)
	require.Equal(t, "field", p1.FormName())
	require.Empty(t, p1.FileName())
	v, _ := io.ReadAll(p1)
	require.Equal(t, "v", string(v))

	p2, err := mr.NextPart()
	require.NoError(t, err)
	require.Equal(t, "doc", p2.FormName())
	require.Equal(t, "note.txt", p2.FileName())
	v, _ = io.ReadAll(p2)
	require.Equal(t, "file contents", string(v))

	_, err = mr.NextPart()
	require.ErrorIs(t, err, io.EOF)
	require.Greater(t, req.ContentLength, int64(0))
}

func TestBuildMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.bin")
	s := spec("POST", "http://example.com")

	s.Body = core.Body{Type: core.BodyFile, File: missing}
	_, err := rest.Build(context.Background(), s)
	require.ErrorContains(t, err, missing)

	s.Body = core.Body{Type: core.BodyMultipart, Parts: []core.Part{{Name: "f", File: missing, Enabled: true}}}
	_, err = rest.Build(context.Background(), s)
	require.ErrorContains(t, err, missing)
}

func TestBuildFileBodyIsDirectory(t *testing.T) {
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyFile, File: t.TempDir()}
	_, err := rest.Build(context.Background(), s)
	require.Error(t, err)
}

func TestBuildMultipartPartIsDirectory(t *testing.T) {
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyMultipart, Parts: []core.Part{{Name: "f", File: t.TempDir(), Enabled: true}}}
	_, err := rest.Build(context.Background(), s)
	require.Error(t, err)
}

func TestBuildAddsAcceptEncodingGzip(t *testing.T) {
	req, err := rest.Build(context.Background(), spec("GET", "http://example.com"))
	require.NoError(t, err)
	require.Equal(t, []string{"gzip"}, req.Header.Values("Accept-Encoding"))

	s := spec("GET", "http://example.com")
	s.Headers = []core.Pair{{Name: "Accept-Encoding", Value: "br", Enabled: false}}
	req, err = rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, []string{"gzip"}, req.Header.Values("Accept-Encoding"))
}

func TestBuildKeepsExplicitAcceptEncoding(t *testing.T) {
	s := spec("GET", "http://example.com")
	s.Headers = []core.Pair{{Name: "accept-encoding", Value: "br", Enabled: true}}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	require.Equal(t, []string{"br"}, req.Header.Values("Accept-Encoding"))
}

func TestBuildSkipsRowsWithNoName(t *testing.T) {
	spec := core.RESTSpec{Method: "POST", URL: "https://example.com/x",
		Params:  []core.Pair{{Value: "lost", Enabled: true}, {Name: "a", Value: "1", Enabled: true}, {Enabled: true}},
		Headers: []core.Pair{{Value: "lost", Enabled: true}, {Name: "X-A", Value: "1", Enabled: true}, {Enabled: true}},
		Body: core.Body{Type: core.BodyForm,
			Form: []core.Pair{{Value: "lost", Enabled: true}, {Name: "f", Value: "1", Enabled: true}, {Enabled: true}}}}
	req, err := rest.Build(context.Background(), spec)
	require.NoError(t, err)
	require.Equal(t, "a=1", req.URL.RawQuery)
	require.Equal(t, []string{"1"}, req.Header.Values("X-A"))
	_, empty := req.Header[""]
	require.False(t, empty, "no header with an empty name")
	body, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	require.Equal(t, "f=1", string(body))
}

func TestBuildSkipsPartsWithNoName(t *testing.T) {
	path := writeFile(t, "note.txt", "file contents")
	s := spec("POST", "http://example.com")
	s.Body = core.Body{Type: core.BodyMultipart, Parts: []core.Part{
		{Value: "lost", Enabled: true}, {File: path, Enabled: true}, {Name: "kept", Value: "v", Enabled: true},
	}}
	req, err := rest.Build(context.Background(), s)
	require.NoError(t, err)
	_, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	require.NoError(t, err)
	// ReadForm would leave out a part with no name itself, so the parts are counted.
	mr := multipart.NewReader(req.Body, params["boundary"])
	var names []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		names = append(names, p.FormName())
	}
	require.Equal(t, []string{"kept"}, names)
}
