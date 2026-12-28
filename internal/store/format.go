package store

import (
	"cmp"
	"errors"
	"fmt"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The structures below are the on-disk shape of each file. They are separate
// from the model in core so the file format can be strict about unknown
// fields and tolerant about absent ones (pointers mean "absent takes the
// default").

type filePair struct {
	Name    string `yaml:"name"`
	Value   string `yaml:"value"`
	Enabled *bool  `yaml:"enabled"`
}

// MarshalYAML writes a pair as a flow map on one line.
func (p filePair) MarshalYAML() (any, error) {
	type plain filePair
	return flowNode(plain(p))
}

type filePart struct {
	Name    string `yaml:"name"`
	Value   string `yaml:"value,omitempty"`
	File    string `yaml:"file,omitempty"`
	Enabled *bool  `yaml:"enabled"`
}

// MarshalYAML writes a part as a flow map on one line.
func (p filePart) MarshalYAML() (any, error) {
	type plain filePart
	return flowNode(plain(p))
}

type fileVariable struct {
	Name   string `yaml:"name"`
	Value  string `yaml:"value"`
	Secret bool   `yaml:"secret,omitempty"`
}

// MarshalYAML writes a variable as a flow map on one line.
func (v fileVariable) MarshalYAML() (any, error) {
	type plain fileVariable
	return flowNode(plain(v))
}

func flowNode(v any) (any, error) {
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	n.Style = yaml.FlowStyle
	return n, nil
}

type fileAuth struct {
	Type        string `yaml:"type"`
	Token       string `yaml:"token,omitempty"`
	Username    string `yaml:"username,omitempty"`
	Password    string `yaml:"password,omitempty"`
	HeaderName  string `yaml:"header_name,omitempty"`
	HeaderValue string `yaml:"header_value,omitempty"`
}

type fileBody struct {
	Type    string     `yaml:"type"`
	Content string     `yaml:"content,omitempty"`
	Form    []filePair `yaml:"form,omitempty"`
	Parts   []filePart `yaml:"parts,omitempty"`
	File    string     `yaml:"file,omitempty"`
}

type fileREST struct {
	Method          string     `yaml:"method"`
	URL             string     `yaml:"url"`
	Params          []filePair `yaml:"params,omitempty"`
	Headers         []filePair `yaml:"headers,omitempty"`
	Body            *fileBody  `yaml:"body,omitempty"`
	Timeout         *string    `yaml:"timeout,omitempty"`
	FollowRedirects *bool      `yaml:"follow_redirects,omitempty"`
	VerifyTLS       *bool      `yaml:"verify_tls,omitempty"`
}

type fileDiscovery struct {
	Source      string   `yaml:"source"`
	ProtoFiles  []string `yaml:"proto_files"`
	ImportPaths []string `yaml:"import_paths"`
}

type fileGRPC struct {
	Target    string         `yaml:"target"`
	TLS       string         `yaml:"tls"`
	Discovery *fileDiscovery `yaml:"discovery,omitempty"`
	Service   string         `yaml:"service,omitempty"`
	Method    string         `yaml:"method,omitempty"`
	Metadata  []filePair     `yaml:"metadata,omitempty"`
	Message   string         `yaml:"message,omitempty"`
	Messages  []string       `yaml:"messages,omitempty"`
	Timeout   *string        `yaml:"timeout,omitempty"`
}

type requestFile struct {
	Version int         `yaml:"version"`
	Name    string      `yaml:"name"`
	Kind    string      `yaml:"kind"`
	REST    *fileREST   `yaml:"rest,omitempty"`
	GRPC    *fileGRPC   `yaml:"grpc,omitempty"`
	Auth    *fileAuth   `yaml:"auth,omitempty"`
	Expect  []yaml.Node `yaml:"expect,omitempty"`
	Capture []yaml.Node `yaml:"capture,omitempty"`
}

type collectionFile struct {
	Version     int            `yaml:"version"`
	Name        string         `yaml:"name"`
	Description string         `yaml:"description,omitempty"`
	Auth        *fileAuth      `yaml:"auth,omitempty"`
	Variables   []fileVariable `yaml:"variables,omitempty"`
	Order       []string       `yaml:"order,omitempty,flow"`
}

type folderFile struct {
	Version     int       `yaml:"version"`
	Name        string    `yaml:"name"`
	Description string    `yaml:"description,omitempty"`
	Auth        *fileAuth `yaml:"auth,omitempty"`
	Order       []string  `yaml:"order,omitempty,flow"`
}

type configFile struct {
	Version     int    `yaml:"version"`
	Environment string `yaml:"environment,omitempty"`
	HistoryDays *int   `yaml:"history_days"`
}

func (f *requestFile) version() int    { return f.Version }
func (f *collectionFile) version() int { return f.Version }
func (f *folderFile) version() int     { return f.Version }
func (f *configFile) version() int     { return f.Version }

func mapSlice[T, U any](in []T, f func(T) U) []U {
	if len(in) == 0 {
		return nil
	}
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = f(v)
	}
	return out
}

func enabled(p *bool) bool { return p == nil || *p }

func pairToFile(p core.Pair) filePair {
	return filePair{Name: p.Name, Value: p.Value, Enabled: &p.Enabled}
}

func pairFromFile(p filePair) core.Pair {
	return core.Pair{Name: p.Name, Value: p.Value, Enabled: enabled(p.Enabled)}
}

func partToFile(p core.Part) filePart {
	return filePart{Name: p.Name, Value: p.Value, File: p.File, Enabled: &p.Enabled}
}

func partFromFile(p filePart) core.Part {
	return core.Part{Name: p.Name, Value: p.Value, File: p.File, Enabled: enabled(p.Enabled)}
}

func authToFile(a core.Auth) *fileAuth {
	return &fileAuth{Type: string(a.Type), Token: a.Token, Username: a.Username,
		Password: a.Password, HeaderName: a.HeaderName, HeaderValue: a.HeaderValue}
}

func authFromFile(a *fileAuth) core.Auth {
	if a == nil {
		return core.Auth{Type: core.AuthInherit}
	}
	return core.Auth{Type: core.AuthType(a.Type), Token: a.Token, Username: a.Username,
		Password: a.Password, HeaderName: a.HeaderName, HeaderValue: a.HeaderValue}
}

func bodyToFile(b core.Body) *fileBody {
	return &fileBody{Type: string(b.Type), Content: b.Content,
		Form: mapSlice(b.Form, pairToFile), Parts: mapSlice(b.Parts, partToFile), File: b.File}
}

func bodyFromFile(b *fileBody) core.Body {
	if b == nil {
		return core.Body{Type: core.BodyNone}
	}
	return core.Body{Type: core.BodyType(cmp.Or(b.Type, string(core.BodyNone))), Content: b.Content,
		Form: mapSlice(b.Form, pairFromFile), Parts: mapSlice(b.Parts, partFromFile), File: b.File}
}

// durationFromFile parses an optional duration string, using def when absent.
func durationFromFile(s *string, def time.Duration) (time.Duration, error) {
	if s == nil {
		return def, nil
	}
	d, err := time.ParseDuration(*s)
	if err != nil {
		return 0, fmt.Errorf("timeout: %w", err)
	}
	return d, nil
}

func restToFile(s *core.RESTSpec) *fileREST {
	timeout := s.Timeout.String()
	return &fileREST{
		Method: s.Method, URL: s.URL,
		Params: mapSlice(s.Params, pairToFile), Headers: mapSlice(s.Headers, pairToFile),
		Body: bodyToFile(s.Body), Timeout: &timeout,
		FollowRedirects: &s.FollowRedirects, VerifyTLS: &s.VerifyTLS,
	}
}

func restFromFile(f *fileREST) (*core.RESTSpec, error) {
	if f == nil {
		return core.NewREST("").REST, nil
	}
	timeout, err := durationFromFile(f.Timeout, 30*time.Second)
	if err != nil {
		return nil, err
	}
	return &core.RESTSpec{
		Method: cmp.Or(f.Method, "GET"), URL: f.URL,
		Params: mapSlice(f.Params, pairFromFile), Headers: mapSlice(f.Headers, pairFromFile),
		Body: bodyFromFile(f.Body), Timeout: timeout,
		FollowRedirects: f.FollowRedirects == nil || *f.FollowRedirects,
		VerifyTLS:       f.VerifyTLS == nil || *f.VerifyTLS,
	}, nil
}

func grpcToFile(s *core.GRPCSpec) *fileGRPC {
	f := &fileGRPC{
		Target: s.Target, TLS: string(s.TLS),
		Discovery: &fileDiscovery{Source: string(s.Discovery.Source),
			ProtoFiles: nonNil(s.Discovery.ProtoFiles), ImportPaths: nonNil(s.Discovery.ImportPaths)},
		Service: s.Service, Method: s.Method,
		Metadata: mapSlice(s.Metadata, pairToFile), Message: s.Message, Messages: s.Messages,
	}
	if s.Timeout != 0 {
		t := s.Timeout.String()
		f.Timeout = &t
	}
	return f
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func grpcFromFile(f *fileGRPC) (*core.GRPCSpec, error) {
	if f == nil {
		return core.NewGRPC("").GRPC, nil
	}
	timeout, err := durationFromFile(f.Timeout, 0)
	if err != nil {
		return nil, err
	}
	s := &core.GRPCSpec{
		Target: f.Target, TLS: core.TLSMode(cmp.Or(f.TLS, string(core.TLSPlaintext))),
		Discovery: core.Discovery{Source: core.DiscoveryReflection},
		Service:   f.Service, Method: f.Method,
		Metadata: mapSlice(f.Metadata, pairFromFile), Message: f.Message, Messages: f.Messages, Timeout: timeout,
	}
	if d := f.Discovery; d != nil {
		s.Discovery = core.Discovery{
			Source:      core.DiscoverySource(cmp.Or(d.Source, string(core.DiscoveryReflection))),
			ProtoFiles:  d.ProtoFiles,
			ImportPaths: d.ImportPaths,
		}
	}
	return s, nil
}

func requestToFile(r core.Request) (*requestFile, error) {
	f := &requestFile{Version: fileVersion, Name: r.Name, Kind: string(r.Kind), Auth: authToFile(r.Auth),
		Expect: mapSlice(r.Expect, checkToNode), Capture: mapSlice(r.Capture, captureToNode)}
	switch {
	case r.Kind == core.KindREST && r.REST != nil:
		f.REST = restToFile(r.REST)
	case r.Kind == core.KindGRPC && r.GRPC != nil:
		f.GRPC = grpcToFile(r.GRPC)
	default:
		return nil, errors.New("request needs kind rest or grpc and the matching spec")
	}
	return f, nil
}

func requestFromFile(f *requestFile) (core.Request, error) {
	r := core.Request{Name: f.Name, Kind: core.Kind(f.Kind), Auth: authFromFile(f.Auth)}
	var err error
	switch r.Kind {
	case core.KindREST:
		r.REST, err = restFromFile(f.REST)
	case core.KindGRPC:
		r.GRPC, err = grpcFromFile(f.GRPC)
	default:
		err = fmt.Errorf("unknown kind %q", f.Kind)
	}
	if err != nil {
		return r, err
	}
	if r.Expect, err = readEntries("expect", f.Expect, checkFromNode); err != nil {
		return r, err
	}
	r.Capture, err = readEntries("capture", f.Capture, captureFromNode)
	return r, err
}

func collectionToFile(c core.Collection) *collectionFile {
	return &collectionFile{Version: fileVersion, Name: c.Name, Description: c.Description,
		Auth: authToFile(c.Auth), Variables: mapSlice(c.Variables, func(v core.Variable) fileVariable {
			return fileVariable(v)
		}), Order: c.Order}
}

func collectionFromFile(f *collectionFile) core.Collection {
	return core.Collection{Name: f.Name, Description: f.Description, Auth: authFromFile(f.Auth), Order: f.Order,
		Variables: mapSlice(f.Variables, func(v fileVariable) core.Variable { return core.Variable(v) })}
}

func folderToFile(f core.Folder) *folderFile {
	return &folderFile{Version: fileVersion, Name: f.Name, Description: f.Description, Auth: authToFile(f.Auth), Order: f.Order}
}

func folderFromFile(f *folderFile) core.Folder {
	return core.Folder{Name: f.Name, Description: f.Description, Auth: authFromFile(f.Auth), Order: f.Order}
}

type environmentFile struct {
	Version   int            `yaml:"version"`
	Name      string         `yaml:"name"`
	Variables []fileVariable `yaml:"variables,omitempty"`
}

func (f *environmentFile) version() int { return f.Version }

func environmentToFile(e core.Environment) *environmentFile {
	return &environmentFile{Version: fileVersion, Name: e.Name, Variables: mapSlice(e.Variables,
		func(v core.Variable) fileVariable { return fileVariable(v) })}
}

func environmentFromFile(f *environmentFile) core.Environment {
	return core.Environment{Name: f.Name,
		Variables: mapSlice(f.Variables, func(v fileVariable) core.Variable { return core.Variable(v) })}
}
