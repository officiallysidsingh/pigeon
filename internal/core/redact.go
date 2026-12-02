package core

import (
	"bytes"
	"encoding/json"
	"net/url"
	"sort"
	"strings"
)

// redacted replaces every secret value.
const redacted = "***"

// Redactor replaces secret values in text with ***.
type Redactor struct {
	rep *strings.Replacer
}

// NewRedactor returns a Redactor for secrets. Empty strings are ignored.
// Each secret is matched as it is, as a JSON encoder writes it inside a
// string, and as it is percent-encoded in a URL. Longer secrets are replaced
// first, so one that contains another is hidden whole.
func NewRedactor(secrets []string) Redactor {
	var uniq []string
	for _, s := range secrets {
		if s == "" {
			continue
		}
		for _, form := range append(append([]string{s}, jsonForms(s)...), urlForms(s)...) {
			uniq = appendOnce(uniq, form)
		}
	}
	sort.SliceStable(uniq, func(i, j int) bool { return len(uniq[i]) > len(uniq[j]) })
	pairs := make([]string, 0, 2*len(uniq))
	for _, s := range uniq {
		pairs = append(pairs, s, redacted)
	}
	return Redactor{rep: strings.NewReplacer(pairs...)}
}

// jsonForms are the ways a JSON encoder may write s inside a string: with
// and without the HTML escapes of encoding/json.
func jsonForms(s string) []string {
	var forms []string
	for _, html := range []bool{true, false} {
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(html)
		_ = enc.Encode(s) // a string always encodes
		q := strings.TrimSuffix(b.String(), "\n")
		forms = append(forms, q[1:len(q)-1])
	}
	return forms
}

// urlForms are the ways s is percent-encoded in a URL: as a query value, as
// one path segment, and as net/url writes a path that holds it.
func urlForms(s string) []string {
	return []string{url.QueryEscape(s), url.PathEscape(s), (&url.URL{Path: s}).EscapedPath()}
}

// String returns s with every secret replaced. The zero Redactor changes
// nothing.
func (r Redactor) String(s string) string {
	if r.rep == nil {
		return s
	}
	return r.rep.Replace(s)
}

// Request returns a deep copy of req with every string of the request and its
// auth redacted, except the name, the method and the service.
func (r Redactor) Request(req Request) Request {
	out := mapRequest(req, r.String)
	out.Auth = mapAuth(req.Auth, r.String)
	return out
}

// Bytes returns a new slice holding b with every secret replaced, in any
// bytes, valid UTF-8 or not. b is not changed.
func (r Redactor) Bytes(b []byte) []byte { return []byte(r.String(string(b))) }
