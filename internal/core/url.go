package core

import (
	"encoding/base64"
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
		return nil, fmt.Errorf("invalid URL %q", raw)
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

// address is where r is sent, to be read or changed: the URL of a REST
// request or the target of a gRPC one, and nil for a request with neither.
func address(r *Request) *string {
	switch {
	case r.REST != nil:
		return &r.REST.URL
	case r.GRPC != nil:
		return &r.GRPC.Target
	}
	return nil
}

// passwordOf finds the password in the user information of s, a URL or a
// gRPC target, whether or not it parses as one: what is between the first
// colon and the last @ of its authority. The authority is what follows the
// scheme and its ://, or two slashes, or else what s starts with, up to the
// first /, ? or #; from is where it starts, and so where the user name
// does. ok is false when there is no password, or an empty one.
func passwordOf(s string) (from, start, end int, ok bool) {
	from = len(schemed.FindString(s))
	if from == 0 && strings.HasPrefix(s, "//") {
		from = 2
	}
	authority := s[from:]
	if i := strings.IndexAny(authority, "/?#"); i >= 0 {
		authority = authority[:i]
	}
	colon, at := strings.Index(authority, ":"), strings.LastIndex(authority, "@")
	if colon < 0 || at <= colon+1 {
		return 0, 0, 0, false
	}
	return from, from + colon + 1, from + at, true
}

// urlSecrets are the forms of the password in the user information of s
// that must not be stored or shown: as it is written, decoded when it is
// percent-encoded, and in the Authorization header net/http makes of the
// decoded user and password, which a server may echo: its base64 alone and
// after "Basic ", as the credential of basic auth is kept.
func urlSecrets(s string) []string {
	from, start, end, ok := passwordOf(s)
	if !ok {
		return nil
	}
	out := []string{s[start:end]}
	password, err := url.PathUnescape(s[start:end])
	if err != nil {
		return out
	}
	out = appendOnce(out, password)
	if user, err := url.PathUnescape(s[from : start-1]); err == nil {
		cred := base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
		out = append(out, cred, "Basic "+cred)
	}
	return out
}

// maskPassword replaces the password in the user information of the
// address of r by ***, changing r. With refs set a password that is only
// {{variables}} is kept: it names the secret and does not hold it.
func maskPassword(r Request, refs bool) Request {
	a := address(&r)
	if a == nil {
		return r
	}
	_, start, end, ok := passwordOf(*a)
	if !ok || refs && reference.ReplaceAllString((*a)[start:end], "") == "" {
		return r
	}
	*a = (*a)[:start] + redacted + (*a)[end:]
	return r
}

// IsToken reports whether s is a token of RFC 9110, section 5.6.2: one or
// more of the characters below, the form of every HTTP method.
func IsToken(s string) bool {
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

// NormalizeMethod is the method as it is sent: without the white space
// around it and, when it is a token, in upper case. What is not a token is
// returned trimmed and otherwise as it is, for the error that names it.
func NormalizeMethod(m string) string {
	m = strings.TrimSpace(m)
	if IsToken(m) {
		return strings.ToUpper(m)
	}
	return m
}
