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

// Validate reports every problem that keeps the request from being sent,
// or nil when it is valid.
func (r Request) Validate() error { return r.check(false) }

// ValidateDraft reports every problem that keeps the request from being
// saved, or nil when there is none: every rule of Validate but those a
// request still being written breaks, which are a REST request's URL, a
// gRPC request's target, and the proto files of one that discovers its
// methods from them.
func (r Request) ValidateDraft() error { return r.check(true) }

// check lists the problems of the request, as a draft or as one to send.
func (r Request) check(draft bool) error {
	var p []string
	if r.Name == "" {
		p = append(p, "name is required")
	}
	switch r.Kind {
	case KindREST:
		p = append(p, validateREST(r.REST, draft)...)
	case KindGRPC:
		p = append(p, validateGRPC(r.GRPC, draft)...)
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

func validateREST(s *RESTSpec, draft bool) []string {
	if s == nil {
		s = &RESTSpec{Body: Body{Type: BodyNone}}
	}
	var p []string
	if strings.TrimSpace(s.Method) == "" {
		p = append(p, "rest: method is required")
	}
	if s.URL == "" && !draft {
		p = append(p, "rest: url is required")
	}
	switch s.Body.Type {
	case BodyNone, BodyJSON, BodyText, BodyForm, BodyMultipart, BodyFile:
	default:
		p = append(p, fmt.Sprintf("rest: unknown body type %q", s.Body.Type))
	}
	return p
}

func validateGRPC(s *GRPCSpec, draft bool) []string {
	if s == nil {
		s = &GRPCSpec{TLS: TLSPlaintext, Discovery: Discovery{Source: DiscoveryReflection}}
	}
	var p []string
	if s.Target == "" && !draft {
		p = append(p, "grpc: target is required")
	}
	switch s.TLS {
	case TLSPlaintext, TLSOn, TLSInsecure:
	default:
		p = append(p, fmt.Sprintf("grpc: unknown tls mode %q", s.TLS))
	}
	if s.Discovery.Source == DiscoveryProto && len(s.Discovery.ProtoFiles) == 0 && !draft {
		p = append(p, "grpc: proto discovery needs at least one proto file")
	}
	return p
}
