package core

import (
	"encoding/base64"
	"strings"
)

// EffectiveAuth returns the first setting in chain that is not inherit. The
// chain runs from the request up to its collection. When every entry inherits,
// or the chain is empty, there is no auth.
func EffectiveAuth(chain []Auth) Auth {
	for _, a := range chain {
		if a.Type != AuthInherit {
			return a
		}
	}
	return Auth{Type: AuthNone}
}

// authEntry turns an expanded auth setting into the header it sets and the
// values in it that must be kept secret. ok is false when the setting adds
// nothing.
func authEntry(a Auth) (h Pair, secrets []string, ok bool) {
	switch {
	case a.Type == AuthBearer && a.Token != "":
		h = Pair{Name: "Authorization", Value: "Bearer " + a.Token, Enabled: true}
		return h, []string{a.Token}, true
	case a.Type == AuthBasic && a.Username != "":
		cred := "Basic " + base64.StdEncoding.EncodeToString([]byte(a.Username+":"+a.Password))
		return Pair{Name: "Authorization", Value: cred, Enabled: true}, []string{a.Password, cred}, true
	case a.Type == AuthAPIKey && a.HeaderName != "":
		return Pair{Name: a.HeaderName, Value: a.HeaderValue, Enabled: true}, []string{a.HeaderValue}, true
	}
	return Pair{}, nil, false
}

// applyAuth adds the header for a to the request, as metadata (with a
// lower-case name) for gRPC. An enabled entry of the same name already on the
// request wins. It returns the secret values in the auth setting.
func applyAuth(r *Request, a Auth) []string {
	h, secrets, ok := authEntry(a)
	if !ok {
		return nil
	}
	if r.REST != nil {
		r.REST.Headers = withEntry(r.REST.Headers, h)
	}
	if r.GRPC != nil {
		h.Name = strings.ToLower(h.Name)
		r.GRPC.Metadata = withEntry(r.GRPC.Metadata, h)
	}
	return secrets
}

func withEntry(pairs []Pair, h Pair) []Pair {
	for _, p := range pairs {
		if p.Enabled && strings.EqualFold(p.Name, h.Name) {
			return pairs
		}
	}
	return append(pairs, h)
}
