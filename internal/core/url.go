package core

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// ErrURLScheme is why a URL for anything but HTTP is not sent.
var ErrURLScheme = errors.New("the URL must start with http:// or https://")

// schemed matches a URL that names its scheme, as in https://x or ftp://x.
var schemed = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// bareSchemes are the schemes written without //, as in mailto:a@b.c, that
// a URL might well start with. What comes before the first colon of any
// other URL without // is taken for a host, as in localhost:8080.
var bareSchemes = []string{"mailto", "tel", "data", "javascript", "file", "about", "blob", "urn", "sms"}

// ported matches what follows the colon after a host: a port, and then the
// end, a path, a query or a fragment.
var ported = regexp.MustCompile(`^[0-9]+($|[/?#])`)

// bareScheme reports whether raw starts with one of bareSchemes and a
// colon, and is not a host of that name with its port, as data:8080 is.
func bareScheme(raw string) bool {
	name, rest, found := strings.Cut(raw, ":")
	return found && slices.Contains(bareSchemes, strings.ToLower(name)) && !ported.MatchString(rest)
}

// AssumeHTTP is the URL raw as it is used. One that names no scheme gets
// http:// in front, as localhost:8080/health does, and one that starts with
// // gets http: alone. A URL that names a scheme, whichever it is, is
// returned as it is, and so are an empty one and one that starts with a
// scheme written without //, such as mailto:a@b.c: those are for ParseURL
// to refuse, never to send to a host made of their parts.
func AssumeHTTP(raw string) string {
	switch {
	case raw == "" || schemed.MatchString(raw) || bareScheme(raw):
		return raw
	case strings.HasPrefix(raw, "//"):
		return "http:" + raw
	}
	return "http://" + raw
}

// ParseURL is the URL a request for raw is sent to: AssumeHTTP's, parsed. A
// URL for another scheme than http or https is ErrURLScheme; anything else
// that is no URL with a host is an error that quotes raw as it was given.
func ParseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(AssumeHTTP(raw))
	switch {
	case bareScheme(raw), err == nil && u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https":
		return nil, ErrURLScheme
	case err != nil || u.Scheme == "" || u.Host == "":
		return nil, fmt.Errorf("invalid url %q", raw)
	}
	return u, nil
}

// Host is the server r names: the host and port of the URL a REST request
// is sent to, or the target of a gRPC request. It is empty when r names
// none.
func Host(r Request) string {
	switch {
	case r.GRPC != nil:
		return r.GRPC.Target
	case r.REST != nil:
		if u, err := url.Parse(AssumeHTTP(r.REST.URL)); err == nil {
			return u.Host
		}
	}
	return ""
}
