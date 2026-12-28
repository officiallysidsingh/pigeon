package core

import "sort"

// Resolved is a request ready to send: variables substituted and auth applied.
type Resolved struct {
	Request Request
	// Secrets holds every value that must not be stored or shown: the values
	// of secret variables that were substituted, the credentials auth
	// added, and the password in the user information of the URL or the
	// target, as http://user:password@host has one.
	Secrets []string
}

// Resolve expands every variable in r and in effective, then applies the
// auth. It does not change r or effective. When any variable has no value it
// returns a *MissingVariablesError naming all of them. The returned request's
// Auth is the expanded effective auth; "inherit" counts as "none". A REST URL
// that names no scheme gets http:// (see AssumeHTTP), so the request returned
// holds the URL that is used, and the method as it is sent (NormalizeMethod).
// It holds only the checks and captures that are on.
func Resolve(r Request, effective Auth, s Scope) (Resolved, error) {
	var c collector
	expand := func(in string) string {
		out, missing, secrets := s.Expand(in)
		c.missing = appendAll(c.missing, missing)
		c.secrets = appendAll(c.secrets, secrets)
		return out
	}
	r.Expect, r.Capture = activeChecks(r, s)
	out := mapRequest(r, expand)
	out.Auth = mapAuth(effective, expand)
	if len(c.missing) > 0 {
		sort.Strings(c.missing)
		return Resolved{}, &MissingVariablesError{Names: c.missing}
	}
	if out.REST != nil {
		out.REST.Method = NormalizeMethod(out.REST.Method)
		if _, err := ParseURL(out.REST.URL); err == nil {
			out.REST.URL = AssumeHTTP(out.REST.URL)
		}
	}
	c.secrets = appendAll(c.secrets, applyAuth(&out, out.Auth))
	if a := address(&out); a != nil {
		c.secrets = appendAll(c.secrets, urlSecrets(*a))
	}
	return Resolved{Request: out, Secrets: c.secrets}, nil
}

type collector struct{ missing, secrets []string }

func appendAll(list, more []string) []string {
	for _, v := range more {
		list = appendOnce(list, v)
	}
	return list
}

// mapRequest returns a deep copy of r with f applied to every string that
// holds user content. The name, the method, the service and the auth are left
// alone.
func mapRequest(r Request, f func(string) string) Request {
	out := r
	if r.REST != nil {
		out.REST = mapREST(r.REST, f)
	}
	if r.GRPC != nil {
		out.GRPC = mapGRPC(r.GRPC, f)
	}
	out.Expect, out.Capture = mapChecks(r.Expect, f), mapCaptures(r.Capture, f)
	return out
}

func mapREST(in *RESTSpec, f func(string) string) *RESTSpec {
	out := *in
	out.URL = f(in.URL)
	out.Params = mapPairs(in.Params, f)
	out.Headers = mapPairs(in.Headers, f)
	out.Body.Content = f(in.Body.Content)
	out.Body.File = f(in.Body.File)
	out.Body.Form = mapPairs(in.Body.Form, f)
	out.Body.Parts = mapParts(in.Body.Parts, f)
	return &out
}

func mapGRPC(in *GRPCSpec, f func(string) string) *GRPCSpec {
	out := *in
	out.Target = f(in.Target)
	out.Message = f(in.Message)
	out.Messages = mapStrings(in.Messages, f)
	out.Metadata = mapPairs(in.Metadata, f)
	out.Discovery.ProtoFiles = mapStrings(in.Discovery.ProtoFiles, f)
	out.Discovery.ImportPaths = mapStrings(in.Discovery.ImportPaths, f)
	return &out
}

func mapAuth(a Auth, f func(string) string) Auth {
	a.Token, a.Username, a.Password = f(a.Token), f(a.Username), f(a.Password)
	a.HeaderName, a.HeaderValue = f(a.HeaderName), f(a.HeaderValue)
	return a
}

func mapSlice[T any](in []T, f func(T) T) []T {
	if in == nil {
		return nil
	}
	out := make([]T, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func mapStrings(in []string, f func(string) string) []string { return mapSlice(in, f) }

func mapPairs(in []Pair, f func(string) string) []Pair {
	return mapSlice(in, func(p Pair) Pair { p.Name, p.Value = f(p.Name), f(p.Value); return p })
}

func mapParts(in []Part, f func(string) string) []Part {
	return mapSlice(in, func(p Part) Part {
		p.Name, p.Value, p.File = f(p.Name), f(p.Value), f(p.File)
		return p
	})
}
