package core_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestValidateDraftAllowsNoURL(t *testing.T) {
	r := core.NewREST("Draft")
	require.NoError(t, r.ValidateDraft())
	require.EqualError(t, r.Validate(), "invalid request: rest: url is required", "it still cannot be sent")
}

func TestValidateDraftAllowsNoTarget(t *testing.T) {
	r := core.NewGRPC("Draft")
	require.Empty(t, r.GRPC.Service+r.GRPC.Method, "no method picked either")
	require.NoError(t, r.ValidateDraft())
	require.EqualError(t, r.Validate(), "invalid request: grpc: target is required", "it still cannot be sent")
}

func TestValidateDraftStillRejectsUnknownBodyType(t *testing.T) {
	r := core.NewREST("Draft")
	r.REST.Body.Type = "x"
	var ve *core.ValidationError
	require.ErrorAs(t, r.ValidateDraft(), &ve)
	require.Equal(t, []string{`rest: unknown body type "x"`}, ve.Problems)
}

func TestValidateDraftAllowsProtoDiscoveryWithoutFiles(t *testing.T) {
	r := core.NewGRPC("Draft")
	r.GRPC.Target = "localhost:1"
	r.GRPC.Discovery.Source = core.DiscoveryProto
	require.NoError(t, r.ValidateDraft(), "the source was just switched: the files come next")
	require.EqualError(t, r.Validate(), "invalid request: grpc: proto discovery needs at least one proto file",
		"it still cannot be sent or discovered")
}

// TestValidateDraftKeepsEveryOtherRule checks that a draft is refused for
// everything a request is, but what one still being written lacks: a URL,
// a target, the proto files.
func TestValidateDraftKeepsEveryOtherRule(t *testing.T) {
	rest := func(f func(r *core.Request)) core.Request {
		r := core.NewREST("x")
		f(&r)
		return r
	}
	grpc := func(f func(r *core.Request)) core.Request {
		r := core.NewGRPC("x")
		f(&r)
		return r
	}
	tests := []struct {
		name string
		req  core.Request
		want []string
	}{
		{"no name", rest(func(r *core.Request) { r.Name = "" }), []string{"name is required"}},
		{"bad kind", rest(func(r *core.Request) { r.Kind = "x" }), []string{"kind must be rest or grpc"}},
		{"no method", rest(func(r *core.Request) { r.REST.Method = "" }), []string{"rest: method is required"}},
		{"blank method", rest(func(r *core.Request) { r.REST.Method = "  " }), []string{"rest: method is required"}},
		{"bad tls", grpc(func(r *core.Request) { r.GRPC.TLS = "x" }), []string{`grpc: unknown tls mode "x"`}},
		{"bad auth", rest(func(r *core.Request) { r.Auth.Type = "x" }), []string{`auth: unknown type "x"`}},
		{"rest missing spec", core.Request{Name: "x", Kind: core.KindREST, Auth: core.Auth{Type: core.AuthNone}},
			[]string{"rest: method is required"}},
		{"grpc missing spec", core.Request{Name: "x", Kind: core.KindGRPC, Auth: core.Auth{Type: core.AuthNone}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.ValidateDraft()
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			var ve *core.ValidationError
			require.ErrorAs(t, err, &ve)
			require.Equal(t, tt.want, ve.Problems)
		})
	}
}
