package tui

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// what names a part of a request that the editor shows.
type what int

// The parts of a request.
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
	wTarget
	wRPC
	wMessage
	wMetadata
	wTLS
	wSource
	wProtoFiles
	wImportPaths
	wGRPCTimeout
	wChecks
	wCaptures
	wTabs // the tabs themselves, where left and right change tab
)

// labels are the names shown before the rows that have one.
var labels = map[what]string{
	wBodyType: "Type", wBodyFile: "File", wAuthType: "Type", wToken: "Token", wUsername: "Username",
	wPassword: "Password", wKeyName: "Header", wKeyValue: "Value", wTimeout: "Timeout",
	wFollow: "Follow redirects", wVerify: "Verify TLS", wTLS: "TLS", wSource: "Discovery", wGRPCTimeout: "Timeout",
}

// placeholders are what an empty field shows instead of its value.
var placeholders = map[what]string{
	wURL:         "Type a URL, e.g. https://api.example.com/users",
	wTarget:      "host:port, e.g. localhost:50051",
	wGRPCTimeout: "none for streams, 30s for unary",
}

// shorter are the shorter forms of a placeholder, longest first, for a
// field too narrow for it: the example is kept, and the words go.
var shorter = map[what][]string{
	wURL:    {"e.g. https://api.example.com/users", "https://api.example.com/users"},
	wTarget: {"e.g. localhost:50051", "localhost:50051"},
}

// placeholderFor is what the empty field w shows in width cells: its
// placeholder, or the longest shorter form that fits, or the shortest.
func placeholderFor(w what, width int) string {
	p := placeholders[w]
	for _, s := range shorter[w] {
		if displayWidth(p) <= width {
			break
		}
		p = s
	}
	return p
}

// text reads and writes one text of a request. set refuses a value that
// does not fit, leaving the request as it was.
type text struct {
	get func(r core.Request) string
	set func(r *core.Request, v string) error
}

// errTimeout is what a timeout that is not a duration reports, and
// notADuration what the footer says of it.
var errTimeout = errors.New("not a duration")

const notADuration = "Not a duration. Examples: 30s, 2m, 500ms"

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
	wTarget: {func(r core.Request) string { return r.GRPC.Target },
		func(r *core.Request, v string) error { r.GRPC.Target = v; return nil }},
	wMessage: {func(r core.Request) string { return r.GRPC.Message },
		func(r *core.Request, v string) error { r.GRPC.Message = v; return nil }},
	wGRPCTimeout: {grpcTimeout, setGRPCTimeout},
}

// setTimeout sets the timeout from text such as 30s.
func setTimeout(r *core.Request, v string) error {
	d, err := parseTimeout(v)
	if err != nil {
		return err
	}
	r.REST.Timeout = d
	return nil
}

// parseTimeout reads a timeout such as 30s.
func parseTimeout(v string) (time.Duration, error) {
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil || d < 0 {
		return 0, errTimeout
	}
	return d, nil
}

// grpcTimeout is the gRPC timeout as text: empty when there is none.
func grpcTimeout(r core.Request) string {
	if r.GRPC.Timeout == 0 {
		return ""
	}
	return r.GRPC.Timeout.String()
}

// setGRPCTimeout sets the gRPC timeout from text such as 30s; blank text
// means none.
func setGRPCTimeout(r *core.Request, v string) error {
	if strings.TrimSpace(v) == "" {
		r.GRPC.Timeout = 0
		return nil
	}
	d, err := parseTimeout(v)
	if err != nil {
		return err
	}
	r.GRPC.Timeout = d
	return nil
}

// choice is a setting picked from a list of values.
type choice struct {
	values []string
	get    func(r core.Request) string
	set    func(r *core.Request, v string)
}

// methods are the usual methods of a REST request, each with a colour of
// its own.
var methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// choices are the settings picked from a list.
var choices = map[what]choice{
	wBodyType: {[]string{"none", "json", "text", "form", "multipart", "file"},
		func(r core.Request) string { return string(r.REST.Body.Type) },
		func(r *core.Request, v string) { r.REST.Body.Type = core.BodyType(v) }},
	wAuthType: {[]string{"inherit", "none", "bearer", "basic", "api_key"},
		func(r core.Request) string { return string(r.Auth.Type) },
		func(r *core.Request, v string) { r.Auth.Type = core.AuthType(v) }},
	wTLS: {[]string{"plaintext", "tls", "tls_insecure"},
		func(r core.Request) string { return string(r.GRPC.TLS) },
		func(r *core.Request, v string) { r.GRPC.TLS = core.TLSMode(v) }},
	wSource: {[]string{"reflection", "proto"},
		func(r core.Request) string { return string(r.GRPC.Discovery.Source) },
		func(r *core.Request, v string) { r.GRPC.Discovery.Source = core.DiscoverySource(v) }},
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

// cloneRequest copies r deeply enough that changing the copy's REST or
// gRPC spec leaves r alone. Empty lists become nil, so that copies compare
// by what they hold.
func cloneRequest(r core.Request) core.Request {
	if r.REST != nil {
		s := *r.REST
		s.Params, s.Headers = cloneList(s.Params), cloneList(s.Headers)
		s.Body.Form, s.Body.Parts = cloneList(s.Body.Form), cloneList(s.Body.Parts)
		r.REST = &s
	}
	if r.GRPC != nil {
		g := *r.GRPC
		g.Metadata, g.Messages = cloneList(g.Metadata), cloneList(g.Messages)
		g.Discovery.ProtoFiles, g.Discovery.ImportPaths = cloneList(g.Discovery.ProtoFiles), cloneList(g.Discovery.ImportPaths)
		r.GRPC = &g
	}
	r.Expect, r.Capture = cloneList(r.Expect), cloneList(r.Capture)
	return r
}

func cloneList[T any](in []T) []T {
	if len(in) == 0 {
		return nil
	}
	return slices.Clone(in)
}
