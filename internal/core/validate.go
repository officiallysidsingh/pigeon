package core

import (
	"fmt"
	"strings"
)

// ValidationError lists every problem found in a request.
type ValidationError struct {
	Problems []string
}

// Error joins the problems into one line.
func (e *ValidationError) Error() string {
	return "invalid request: " + strings.Join(e.Problems, "; ")
}

// Validate reports every problem with the request, or nil when it is valid.
func (r Request) Validate() error {
	var p []string
	if r.Name == "" {
		p = append(p, "name is required")
	}
	switch r.Kind {
	case KindREST:
		p = append(p, validateREST(r.REST)...)
	case KindGRPC:
		p = append(p, validateGRPC(r.GRPC)...)
	default:
		p = append(p, "kind must be rest or grpc")
	}
	switch r.Auth.Type {
	case AuthInherit, AuthNone, AuthBearer, AuthBasic, AuthAPIKey:
	default:
		p = append(p, fmt.Sprintf("auth: unknown type %q", r.Auth.Type))
	}
	if len(p) == 0 {
		return nil
	}
	return &ValidationError{Problems: p}
}

func validateREST(s *RESTSpec) []string {
	if s == nil {
		s = &RESTSpec{Body: Body{Type: BodyNone}}
	}
	var p []string
	if s.Method == "" {
		p = append(p, "rest: method is required")
	}
	if s.URL == "" {
		p = append(p, "rest: url is required")
	}
	switch s.Body.Type {
	case BodyNone, BodyJSON, BodyText, BodyForm, BodyMultipart, BodyFile:
	default:
		p = append(p, fmt.Sprintf("rest: unknown body type %q", s.Body.Type))
	}
	return p
}

func validateGRPC(s *GRPCSpec) []string {
	if s == nil {
		s = &GRPCSpec{TLS: TLSPlaintext, Discovery: Discovery{Source: DiscoveryReflection}}
	}
	var p []string
	if s.Target == "" {
		p = append(p, "grpc: target is required")
	}
	switch s.TLS {
	case TLSPlaintext, TLSOn, TLSInsecure:
	default:
		p = append(p, fmt.Sprintf("grpc: unknown tls mode %q", s.TLS))
	}
	if s.Discovery.Source == DiscoveryProto && len(s.Discovery.ProtoFiles) == 0 {
		p = append(p, "grpc: proto discovery needs at least one proto file")
	}
	return p
}
