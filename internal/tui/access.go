package tui

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// what names a part of a REST request that the editor shows.
type what int

// The parts of a REST request.
const (
	wMethod what = iota
	wURL
	wBodyType
	wBodyText
	wBodyFile
	wParams
	wHeaders
	wForm
	wParts
	wAuthType
	wToken
	wUsername
	wPassword
	wKeyName
	wKeyValue
	wTimeout
	wFollow
	wVerify
)

// labels are the names shown before the rows that have one.
var labels = map[what]string{
	wBodyType: "Type", wBodyFile: "File", wAuthType: "Type", wToken: "Token", wUsername: "Username",
	wPassword: "Password", wKeyName: "Header", wKeyValue: "Value", wTimeout: "Timeout",
	wFollow: "Follow redirects", wVerify: "Verify TLS",
}

// text reads and writes one text of a request. set refuses a value that
// does not fit, leaving the request as it was.
type text struct {
	get func(r core.Request) string
	set func(r *core.Request, v string) error
}

// errTimeout is what a timeout that is not a duration reports.
var errTimeout = errors.New("timeout: use a duration such as 30s")

// texts are the texts of a request that are edited in a field.
var texts = map[what]text{
	wMethod: {func(r core.Request) string { return r.REST.Method },
		func(r *core.Request, v string) error { r.REST.Method = v; return nil }},
	wURL: {func(r core.Request) string { return r.REST.URL },
		func(r *core.Request, v string) error { r.REST.URL = v; return nil }},
	wBodyText: {func(r core.Request) string { return r.REST.Body.Content },
		func(r *core.Request, v string) error { r.REST.Body.Content = v; return nil }},
	wBodyFile: {func(r core.Request) string { return r.REST.Body.File },
		func(r *core.Request, v string) error { r.REST.Body.File = v; return nil }},
	wToken: {func(r core.Request) string { return r.Auth.Token },
		func(r *core.Request, v string) error { r.Auth.Token = v; return nil }},
	wUsername: {func(r core.Request) string { return r.Auth.Username },
		func(r *core.Request, v string) error { r.Auth.Username = v; return nil }},
	wPassword: {func(r core.Request) string { return r.Auth.Password },
		func(r *core.Request, v string) error { r.Auth.Password = v; return nil }},
	wKeyName: {func(r core.Request) string { return r.Auth.HeaderName },
		func(r *core.Request, v string) error { r.Auth.HeaderName = v; return nil }},
	wKeyValue: {func(r core.Request) string { return r.Auth.HeaderValue },
		func(r *core.Request, v string) error { r.Auth.HeaderValue = v; return nil }},
	wTimeout: {func(r core.Request) string { return r.REST.Timeout.String() }, setTimeout},
}

// setTimeout sets the timeout from text such as 30s.
func setTimeout(r *core.Request, v string) error {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil || d < 0 {
		return errTimeout
	}
	r.REST.Timeout = d
	return nil
}

// choice is a setting picked from a list of values.
type choice struct {
	values []string
	get    func(r core.Request) string
	set    func(r *core.Request, v string)
}

// methods are the methods the method row cycles through.
var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// choices are the settings picked from a list.
var choices = map[what]choice{
	wMethod: {methods, texts[wMethod].get, func(r *core.Request, v string) { r.REST.Method = v }},
	wBodyType: {[]string{"none", "json", "text", "form", "multipart", "file"},
		func(r core.Request) string { return string(r.REST.Body.Type) },
		func(r *core.Request, v string) { r.REST.Body.Type = core.BodyType(v) }},
	wAuthType: {[]string{"inherit", "none", "bearer", "basic", "api_key"},
		func(r core.Request) string { return string(r.Auth.Type) },
		func(r *core.Request, v string) { r.Auth.Type = core.AuthType(v) }},
}

// next is the value n places after cur in values, going round; a value
// not in the list goes to the first.
func next(values []string, cur string, n int) string {
	i := slices.Index(values, cur)
	if i < 0 {
		return values[0]
	}
	return values[(i+n+len(values))%len(values)]
}

// toggles are the yes or no settings.
var toggles = map[what]func(r *core.Request) *bool{
	wFollow: func(r *core.Request) *bool { return &r.REST.FollowRedirects },
	wVerify: func(r *core.Request) *bool { return &r.REST.VerifyTLS },
}

// cloneRequest copies r deeply enough that changing the copy's REST spec
// leaves r alone. Empty lists become nil, so that copies compare by what
// they hold.
func cloneRequest(r core.Request) core.Request {
	if r.REST != nil {
		s := *r.REST
		s.Params, s.Headers = cloneList(s.Params), cloneList(s.Headers)
		s.Body.Form, s.Body.Parts = cloneList(s.Body.Form), cloneList(s.Body.Parts)
		r.REST = &s
	}
	return r
}

func cloneList[T any](in []T) []T {
	if len(in) == 0 {
		return nil
	}
	return slices.Clone(in)
}
