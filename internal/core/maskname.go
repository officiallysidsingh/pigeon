package core

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// minSecret is the fewest characters of a value named as a secret that are
// replaced everywhere in a history entry: a shorter one is replaced in its
// own field only, so that it does not blank out unrelated text.
const minSecret = 3

// eachNamed gives f the name and the value of every field of r that a
// secret is usually sent under (see IsSecretName), and puts what f returns
// in its place when that differs: the headers, the Params, the query of
// the URL as it is written, the form fields and the text parts of a REST
// request, and the metadata of a gRPC one. A query value is given as it is
// written, percent-encoded. A request f changes nothing of is not written.
func eachNamed(r Request, f func(name, value string) string) {
	named := func(name, value string, set func(string)) {
		if !IsSecretName(name) {
			return
		}
		if v := f(name, value); v != value {
			set(v)
		}
	}
	pairs := func(ps []Pair) {
		for i := range ps {
			named(ps[i].Name, ps[i].Value, func(v string) { ps[i].Value = v })
		}
	}
	if g := r.GRPC; g != nil {
		pairs(g.Metadata)
	}
	rest := r.REST
	if rest == nil {
		return
	}
	pairs(rest.Params)
	pairs(rest.Headers)
	pairs(rest.Body.Form)
	for i := range rest.Body.Parts {
		if p := &rest.Body.Parts[i]; p.File == "" {
			named(p.Name, p.Value, func(v string) { p.Value = v })
		}
	}
	if u := mapQuery(rest.URL, f); u != rest.URL {
		rest.URL = u
	}
}

// mapQuery is the address raw with the value of every query parameter
// named as a secret replaced by what f returns for it. The query is split
// as it is written, so the rest of the address stays as typed, whether or
// not it is a valid one.
func mapQuery(raw string, f func(name, value string) string) string {
	front, fragment, hasFragment := strings.Cut(raw, "#")
	path, query, ok := strings.Cut(front, "?")
	if !ok {
		return raw
	}
	params := strings.Split(query, "&")
	for i, p := range params {
		key, value, ok := strings.Cut(p, "=")
		if !ok {
			continue
		}
		name, err := url.QueryUnescape(key)
		if err != nil {
			name = key
		}
		if IsSecretName(name) {
			params[i] = key + "=" + f(name, value)
		}
	}
	out := path + "?" + strings.Join(params, "&")
	if hasFragment {
		out += "#" + fragment
	}
	return out
}

// credential splits the value of a field named name into what is kept and
// the secret itself: an authorization header keeps its scheme word, as
// "Bearer " of "Bearer abc", and anything else keeps nothing.
func credential(name, value string) (kept, secret string) {
	switch secretKey(name) {
	case "authorization", "proxy-authorization":
		if scheme, rest, ok := strings.Cut(value, " "); ok && scheme != "" {
			return scheme + " ", rest
		}
	}
	return "", value
}

// namedSecrets are the values of the fields of r, a request as it is sent,
// that are named as secrets and are replaced everywhere in a history
// entry: those of minSecret characters or more. Each counts as it is
// written and as it decodes when it is percent-encoded, as a query value
// is, since a server may send back either.
func namedSecrets(r Request) []string {
	var out []string
	eachNamed(r, func(name, value string) string {
		_, secret := credential(name, value)
		if utf8.RuneCountInString(secret) >= minSecret {
			out = appendOnce(out, secret)
			if plain, err := url.QueryUnescape(secret); err == nil {
				out = appendOnce(out, plain)
			}
		}
		return value
	})
	return out
}

// maskNamed replaces by *** the value of every field of r that is named
// as a secret, changing r: one that is empty is left, and so is, with refs
// set, one that is only {{variables}}, which names the secret and does not
// hold it.
func maskNamed(r Request, refs bool) Request {
	eachNamed(r, func(name, value string) string {
		kept, secret := credential(name, value)
		if strings.TrimSpace(secret) == "" || refs && reference.ReplaceAllString(secret, "") == "" {
			return value
		}
		return kept + redacted
	})
	return r
}
