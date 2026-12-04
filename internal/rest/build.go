package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// isToken reports whether s is a token of RFC 9110, section 5.6.2: one or
// more of the characters below, the form of every HTTP method.
func isToken(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// payload is an encoded request body.
type payload struct {
	// data holds the body unless file is set.
	data []byte
	// file is an open file streamed as the body; the HTTP transport closes it.
	file *os.File
	// size is the body length in bytes.
	size int64
	// contentType is the default Content-Type for the body, or empty.
	contentType string
}

// Build turns a resolved REST spec into an HTTP request bound to ctx. It
// makes no connection. Any method that is an HTTP token is sent, in upper
// case; anything else is refused. A URL that names no scheme, such as
// localhost:8080/health, is sent over http. A file body is opened here and
// closed by the transport when the request finishes.
func Build(ctx context.Context, spec core.RESTSpec) (*http.Request, error) {
	method := strings.TrimSpace(spec.Method)
	if !isToken(method) {
		return nil, fmt.Errorf("unsupported method %q", method)
	}
	spec.Method = strings.ToUpper(method)
	u, err := buildURL(spec)
	if err != nil {
		return nil, err
	}
	p, err := encodeBody(spec.Body)
	if err != nil {
		return nil, err
	}
	req := (&http.Request{
		Method: spec.Method,
		URL:    u,
		Proto:  "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: make(http.Header),
		Host:   u.Host,
	}).WithContext(ctx)
	setBody(req, p)
	applyHeaders(req, spec.Headers)
	if len(req.Header.Values("Accept-Encoding")) == 0 {
		// Asking explicitly stops the transport from decoding behind our back.
		req.Header.Set("Accept-Encoding", "gzip")
	}
	if req.Header.Get("Content-Type") == "" && p.contentType != "" {
		req.Header.Set("Content-Type", p.contentType)
	}
	return req, nil
}

// defaultUserAgent names the client when nothing more exact is known.
const defaultUserAgent = "pigeon"

// setUserAgent gives req the User-Agent ua, or pigeon when ua is empty,
// unless the request set a User-Agent header of its own, even an empty one.
func setUserAgent(req *http.Request, ua string) {
	if len(req.Header.Values("User-Agent")) > 0 {
		return
	}
	if ua == "" {
		ua = defaultUserAgent
	}
	req.Header.Set("User-Agent", ua)
}

func buildURL(spec core.RESTSpec) (*url.URL, error) {
	u, err := core.ParseURL(spec.URL)
	if err != nil {
		return nil, err
	}
	var extra []string
	for _, p := range spec.Params {
		if named(p) {
			extra = append(extra, url.QueryEscape(p.Name)+"="+url.QueryEscape(p.Value))
		}
	}
	if len(extra) > 0 {
		parts := extra
		if u.RawQuery != "" {
			parts = append([]string{u.RawQuery}, extra...)
		}
		u.RawQuery = strings.Join(parts, "&")
	}
	return u, nil
}

// named reports whether p is sent: it is enabled and has a name. A row
// with no name, which a file edited by hand can hold, is skipped: as a
// header it would fail the whole request, and in a query or a form it
// would add a stray "=".
func named(p core.Pair) bool { return p.Enabled && p.Name != "" }

func applyHeaders(req *http.Request, headers []core.Pair) {
	for _, h := range headers {
		if !named(h) {
			continue
		}
		if http.CanonicalHeaderKey(h.Name) == "Host" {
			req.Host = h.Value
			continue
		}
		req.Header.Add(h.Name, h.Value)
	}
}

func setBody(req *http.Request, p payload) {
	if p.file != nil {
		req.Body = p.file
		req.ContentLength = p.size
		return
	}
	if len(p.data) == 0 {
		return
	}
	req.Body = io.NopCloser(bytes.NewReader(p.data))
	req.ContentLength = p.size
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(p.data)), nil
	}
}

func encodeBody(b core.Body) (payload, error) {
	switch b.Type {
	case core.BodyJSON:
		return jsonPayload(b.Content)
	case core.BodyText:
		return bytesPayload([]byte(b.Content), "text/plain; charset=utf-8"), nil
	case core.BodyForm:
		return bytesPayload([]byte(formValues(b.Form).Encode()), "application/x-www-form-urlencoded"), nil
	case core.BodyMultipart:
		return multipartPayload(b.Parts)
	case core.BodyFile:
		return filePayload(b.File)
	}
	return payload{}, nil
}

func bytesPayload(data []byte, contentType string) payload {
	return payload{data: data, size: int64(len(data)), contentType: contentType}
}

func formValues(pairs []core.Pair) url.Values {
	v := url.Values{}
	for _, p := range pairs {
		if named(p) {
			v.Add(p.Name, p.Value)
		}
	}
	return v
}

func jsonPayload(content string) (payload, error) {
	if strings.TrimSpace(content) == "" {
		return bytesPayload(nil, "application/json"), nil
	}
	data := []byte(content)
	var raw json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		// A RawMessage never fails to decode, so this is always a syntax error.
		var se *json.SyntaxError
		errors.As(err, &se)
		line, col := position(data, se.Offset)
		return payload{}, &core.InvalidBodyError{Line: line, Column: col, Msg: se.Error()}
	}
	return bytesPayload(data, "application/json"), nil
}

// position converts the byte count a syntax error was found after into a
// 1-based line and column, counting bytes.
func position(data []byte, offset int64) (line, col int) {
	pos := int(max(offset-1, 0))
	before := data[:pos]
	return 1 + bytes.Count(before, []byte{'\n'}), pos - bytes.LastIndexByte(before, '\n')
}

func multipartPayload(parts []core.Part) (payload, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		if !p.Enabled || p.Name == "" {
			continue
		}
		if err := writePart(w, p); err != nil {
			return payload{}, err
		}
	}
	// Writing to a bytes.Buffer cannot fail.
	_ = w.Close()
	return bytesPayload(buf.Bytes(), w.FormDataContentType()), nil
}

func writePart(w *multipart.Writer, p core.Part) error {
	if p.File == "" {
		return w.WriteField(p.Name, p.Value)
	}
	data, err := os.ReadFile(p.File)
	if err != nil {
		return err
	}
	// Writing to a bytes.Buffer cannot fail.
	fw, _ := w.CreateFormFile(p.Name, filepath.Base(p.File))
	_, _ = fw.Write(data)
	return nil
}

func filePayload(path string) (payload, error) {
	f, err := os.Open(path)
	if err != nil {
		return payload{}, err
	}
	fi, err := f.Stat()
	if err == nil && fi.IsDir() {
		err = fmt.Errorf("%s is a directory", path)
	}
	if err != nil {
		_ = f.Close()
		return payload{}, err
	}
	ct := mime.TypeByExtension(filepath.Ext(path))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return payload{file: f, size: fi.Size(), contentType: ct}, nil
}
