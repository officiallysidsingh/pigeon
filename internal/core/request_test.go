package core_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestNewRESTDefaults(t *testing.T) {
	r := core.NewREST("Create order")
	require.Equal(t, "Create order", r.Name)
	require.Equal(t, core.KindREST, r.Kind)
	require.Nil(t, r.GRPC)
	require.NotNil(t, r.REST)
	require.Equal(t, "GET", r.REST.Method)
	require.Equal(t, 30*time.Second, r.REST.Timeout)
	require.True(t, r.REST.FollowRedirects)
	require.True(t, r.REST.VerifyTLS)
	require.Equal(t, core.BodyNone, r.REST.Body.Type)
	require.Equal(t, core.AuthInherit, r.Auth.Type)
}

func TestNewGRPCDefaults(t *testing.T) {
	r := core.NewGRPC("Check")
	require.Equal(t, "Check", r.Name)
	require.Equal(t, core.KindGRPC, r.Kind)
	require.Nil(t, r.REST)
	require.NotNil(t, r.GRPC)
	require.Equal(t, core.TLSPlaintext, r.GRPC.TLS)
	require.Equal(t, core.DiscoveryReflection, r.GRPC.Discovery.Source)
	require.Equal(t, core.AuthInherit, r.Auth.Type)
}

func TestValidate(t *testing.T) {
	rest := func(f func(r *core.Request)) core.Request {
		r := core.NewREST("x")
		r.REST.URL = "http://x"
		f(&r)
		return r
	}
	grpc := func(f func(r *core.Request)) core.Request {
		r := core.NewGRPC("x")
		r.GRPC.Target = "localhost:1"
		f(&r)
		return r
	}
	tests := []struct {
		name string
		req  core.Request
		want []string
	}{
		{"valid rest", rest(func(*core.Request) {}), nil},
		{"valid grpc", grpc(func(*core.Request) {}), nil},
		{"no name", rest(func(r *core.Request) { r.Name = "" }), []string{"name is required"}},
		{"bad kind", rest(func(r *core.Request) { r.Kind = "x" }), []string{"kind must be rest or grpc"}},
		{"no method", rest(func(r *core.Request) { r.REST.Method = "" }), []string{"rest: method is required"}},
		{"no url", rest(func(r *core.Request) { r.REST.URL = "" }), []string{"rest: url is required"}},
		{"bad body", rest(func(r *core.Request) { r.REST.Body.Type = "x" }), []string{`rest: unknown body type "x"`}},
		{"no target", grpc(func(r *core.Request) { r.GRPC.Target = "" }), []string{"grpc: target is required"}},
		{"bad tls", grpc(func(r *core.Request) { r.GRPC.TLS = "x" }), []string{`grpc: unknown tls mode "x"`}},
		{"proto no files", grpc(func(r *core.Request) { r.GRPC.Discovery.Source = core.DiscoveryProto }),
			[]string{"grpc: proto discovery needs at least one proto file"}},
		{"proto with files", grpc(func(r *core.Request) {
			r.GRPC.Discovery.Source = core.DiscoveryProto
			r.GRPC.Discovery.ProtoFiles = []string{"a.proto"}
		}), nil},
		{"bad auth", rest(func(r *core.Request) { r.Auth.Type = "x" }), []string{`auth: unknown type "x"`}},
		{"two problems", rest(func(r *core.Request) { r.Name = ""; r.REST.URL = "" }),
			[]string{"name is required", "rest: url is required"}},
		{"rest missing spec", core.Request{Name: "x", Kind: core.KindREST, Auth: core.Auth{Type: core.AuthNone}},
			[]string{"rest: method is required", "rest: url is required"}},
		{"grpc missing spec", core.Request{Name: "x", Kind: core.KindGRPC, Auth: core.Auth{Type: core.AuthNone}},
			[]string{"grpc: target is required"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.req.Validate()
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			var ve *core.ValidationError
			require.ErrorAs(t, err, &ve)
			require.Equal(t, tt.want, ve.Problems)
			require.NotEmpty(t, ve.Error())
		})
	}
}
