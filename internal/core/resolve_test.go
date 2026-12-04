package core_test

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func testScope() core.Scope {
	return core.NewScope(nil, &core.Environment{Name: "e", Variables: []core.Variable{
		{Name: "host", Value: "api.test"},
		{Name: "tok", Value: "s3cret-token", Secret: true},
		{Name: "pw", Value: "hunter2", Secret: true},
		{Name: "user", Value: "ann"},
		{Name: "hn", Value: "X-Key"},
		{Name: "hv", Value: "key-value", Secret: true},
	}}, nil)
}

func restReq() core.Request {
	r := core.NewREST("r")
	r.REST.URL = "https://{{host}}/x"
	return r
}

func grpcReq() core.Request {
	r := core.NewGRPC("g")
	r.GRPC.Target = "{{host}}:443"
	return r
}

func TestResolveExpandsEveryString(t *testing.T) {
	r := core.Request{Name: "{{host}}", Kind: core.KindREST, REST: &core.RESTSpec{
		Method: "{{host}}", URL: "u-{{host}}",
		Params:  []core.Pair{{Name: "pn-{{host}}", Value: "pv-{{host}}", Enabled: true}},
		Headers: []core.Pair{{Name: "hn-{{host}}", Value: "hv-{{host}}", Enabled: false}},
		Body: core.Body{Type: core.BodyMultipart, Content: "c-{{host}}", File: "f-{{host}}",
			Form:  []core.Pair{{Name: "fn-{{host}}", Value: "fv-{{host}}", Enabled: true}},
			Parts: []core.Part{{Name: "pn-{{host}}", Value: "pv-{{host}}", File: "pf-{{host}}", Enabled: true}}},
	}}
	got, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, testScope())
	require.NoError(t, err)
	want := core.Request{Name: "{{host}}", Kind: core.KindREST, Auth: core.Auth{Type: core.AuthNone}, REST: &core.RESTSpec{
		Method: "{{host}}", URL: "http://u-api.test",
		Params:  []core.Pair{{Name: "pn-api.test", Value: "pv-api.test", Enabled: true}},
		Headers: []core.Pair{{Name: "hn-api.test", Value: "hv-api.test", Enabled: false}},
		Body: core.Body{Type: core.BodyMultipart, Content: "c-api.test", File: "f-api.test",
			Form:  []core.Pair{{Name: "fn-api.test", Value: "fv-api.test", Enabled: true}},
			Parts: []core.Part{{Name: "pn-api.test", Value: "pv-api.test", File: "pf-api.test", Enabled: true}}},
	}}
	require.Equal(t, want, got.Request)
}

func TestResolveExpandsGRPC(t *testing.T) {
	r := core.Request{Name: "{{host}}", Kind: core.KindGRPC, GRPC: &core.GRPCSpec{
		Target: "t-{{host}}", Service: "{{host}}", Method: "{{host}}", Message: "m-{{host}}",
		Metadata: []core.Pair{{Name: "n-{{host}}", Value: "v-{{host}}", Enabled: true}},
		Discovery: core.Discovery{Source: core.DiscoveryProto,
			ProtoFiles: []string{"p-{{host}}"}, ImportPaths: []string{"i-{{host}}"}},
	}}
	got, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, testScope())
	require.NoError(t, err)
	g := got.Request.GRPC
	require.Equal(t, "t-api.test", g.Target)
	require.Equal(t, "{{host}}", g.Service)
	require.Equal(t, "{{host}}", g.Method)
	require.Equal(t, "m-api.test", g.Message)
	require.Equal(t, []core.Pair{{Name: "n-api.test", Value: "v-api.test", Enabled: true}}, g.Metadata)
	require.Equal(t, []string{"p-api.test"}, g.Discovery.ProtoFiles)
	require.Equal(t, []string{"i-api.test"}, g.Discovery.ImportPaths)
	require.Equal(t, "{{host}}", got.Request.Name)
}

func TestResolveDoesNotMutateInputs(t *testing.T) {
	r := restReq()
	r.REST.Params = []core.Pair{{Name: "a", Value: "{{host}}", Enabled: true}}
	r.REST.Body.Form = []core.Pair{{Name: "a", Value: "{{host}}", Enabled: true}}
	r.REST.Body.Parts = []core.Part{{Name: "a", Value: "{{host}}", Enabled: true}}
	g := grpcReq()
	g.GRPC.Metadata = []core.Pair{{Name: "a", Value: "{{host}}", Enabled: true}}
	g.GRPC.Discovery.ProtoFiles = []string{"{{host}}"}
	g.GRPC.Discovery.ImportPaths = []string{"{{host}}"}
	auth := core.Auth{Type: core.AuthBearer, Token: "{{tok}}"}

	for _, req := range []core.Request{r, g} {
		before := req
		if req.REST != nil {
			c := *req.REST
			c.Params = append([]core.Pair(nil), req.REST.Params...)
			c.Body.Form = append([]core.Pair(nil), req.REST.Body.Form...)
			c.Body.Parts = append([]core.Part(nil), req.REST.Body.Parts...)
			before.REST = &c
		} else {
			c := *req.GRPC
			c.Metadata = append([]core.Pair(nil), req.GRPC.Metadata...)
			c.Discovery.ProtoFiles = append([]string(nil), req.GRPC.Discovery.ProtoFiles...)
			c.Discovery.ImportPaths = append([]string(nil), req.GRPC.Discovery.ImportPaths...)
			before.GRPC = &c
		}
		got, err := core.Resolve(req, auth, testScope())
		require.NoError(t, err)
		require.Equal(t, before, req)
		require.Equal(t, core.Auth{Type: core.AuthBearer, Token: "{{tok}}"}, auth)

		// Writing to the result must not reach the input either.
		if got.Request.REST != nil {
			got.Request.REST.URL = "changed"
			got.Request.REST.Params[0].Name = "changed"
			got.Request.REST.Headers[0].Name = "changed"
		} else {
			got.Request.GRPC.Target = "changed"
			got.Request.GRPC.Metadata[0].Name = "changed"
			got.Request.GRPC.Discovery.ProtoFiles[0] = "changed"
		}
		require.Equal(t, before, req)
	}
}

func TestResolveMissingListsAll(t *testing.T) {
	r := restReq()
	r.REST.URL = "{{zeta}}/{{alpha}}/{{zeta}}"
	r.REST.Headers = []core.Pair{{Name: "H", Value: "{{mid}}", Enabled: true}}
	auth := core.Auth{Type: core.AuthBasic, Username: "{{alpha}}", Password: "{{beta}}"}
	_, err := core.Resolve(r, auth, testScope())
	var miss *core.MissingVariablesError
	require.True(t, errors.As(err, &miss))
	require.Equal(t, []string{"alpha", "beta", "mid", "zeta"}, miss.Names)
	require.EqualError(t, err, "no value for {{alpha}}, {{beta}}, {{mid}}, {{zeta}}")
}

func TestResolveMissingNeverLeaksSecrets(t *testing.T) {
	r := restReq()
	r.REST.URL = "{{tok}}/{{nope}}"
	_, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, testScope())
	require.Error(t, err)
	require.NotContains(t, err.Error(), "s3cret-token")
}

func TestResolveAuthBearer(t *testing.T) {
	auth := core.Auth{Type: core.AuthBearer, Token: "{{tok}}"}
	want := []core.Pair{{Name: "Authorization", Value: "Bearer s3cret-token", Enabled: true}}

	got, err := core.Resolve(restReq(), auth, testScope())
	require.NoError(t, err)
	require.Equal(t, want, got.Request.REST.Headers)
	require.Equal(t, core.Auth{Type: core.AuthBearer, Token: "s3cret-token"}, got.Request.Auth)
	require.Equal(t, []string{"s3cret-token"}, got.Secrets)

	got, err = core.Resolve(grpcReq(), auth, testScope())
	require.NoError(t, err)
	want[0].Name = "authorization"
	require.Equal(t, want, got.Request.GRPC.Metadata)
}

func TestResolveAuthBasic(t *testing.T) {
	auth := core.Auth{Type: core.AuthBasic, Username: "{{user}}", Password: "{{pw}}"}
	cred := "Basic " + base64.StdEncoding.EncodeToString([]byte("ann:hunter2"))

	got, err := core.Resolve(restReq(), auth, testScope())
	require.NoError(t, err)
	require.Equal(t, []core.Pair{{Name: "Authorization", Value: cred, Enabled: true}}, got.Request.REST.Headers)
	require.Equal(t, []string{"hunter2", cred}, got.Secrets)

	got, err = core.Resolve(grpcReq(), auth, testScope())
	require.NoError(t, err)
	require.Equal(t, []core.Pair{{Name: "authorization", Value: cred, Enabled: true}}, got.Request.GRPC.Metadata)
}

func TestResolveAuthAPIKey(t *testing.T) {
	auth := core.Auth{Type: core.AuthAPIKey, HeaderName: "{{hn}}", HeaderValue: "{{hv}}"}

	got, err := core.Resolve(restReq(), auth, testScope())
	require.NoError(t, err)
	require.Equal(t, []core.Pair{{Name: "X-Key", Value: "key-value", Enabled: true}}, got.Request.REST.Headers)
	require.Equal(t, []string{"key-value"}, got.Secrets)

	got, err = core.Resolve(grpcReq(), auth, testScope())
	require.NoError(t, err)
	require.Equal(t, []core.Pair{{Name: "x-key", Value: "key-value", Enabled: true}}, got.Request.GRPC.Metadata)
}

func TestExplicitHeaderWinsOverAuth(t *testing.T) {
	auth := core.Auth{Type: core.AuthBearer, Token: "tok"}

	r := restReq()
	r.REST.Headers = []core.Pair{{Name: "authorization", Value: "mine", Enabled: true}}
	got, err := core.Resolve(r, auth, testScope())
	require.NoError(t, err)
	require.Equal(t, r.REST.Headers, got.Request.REST.Headers)

	g := grpcReq()
	g.GRPC.Metadata = []core.Pair{{Name: "AUTHORIZATION", Value: "mine", Enabled: true}}
	got, err = core.Resolve(g, auth, testScope())
	require.NoError(t, err)
	require.Equal(t, g.GRPC.Metadata, got.Request.GRPC.Metadata)
}

func TestDisabledHeaderDoesNotBlockAuth(t *testing.T) {
	r := restReq()
	r.REST.Headers = []core.Pair{{Name: "Authorization", Value: "off", Enabled: false}}
	got, err := core.Resolve(r, core.Auth{Type: core.AuthBearer, Token: "tok"}, testScope())
	require.NoError(t, err)
	require.Len(t, got.Request.REST.Headers, 2)
	require.Equal(t, core.Pair{Name: "Authorization", Value: "Bearer tok", Enabled: true}, got.Request.REST.Headers[1])
}

func TestResolveAuthAddsNothing(t *testing.T) {
	for _, a := range []core.Auth{
		{Type: core.AuthNone, Token: "x"},
		{Type: core.AuthInherit, Token: "x"},
		{Type: core.AuthBearer},
		{Type: core.AuthBasic, Password: "x"},
		{Type: core.AuthAPIKey, HeaderValue: "x"},
		{Type: "other"},
	} {
		got, err := core.Resolve(restReq(), a, testScope())
		require.NoError(t, err)
		require.Empty(t, got.Request.REST.Headers, a)
		got, err = core.Resolve(grpcReq(), a, testScope())
		require.NoError(t, err)
		require.Empty(t, got.Request.GRPC.Metadata, a)
	}
}

func TestResolveSecrets(t *testing.T) {
	r := restReq()
	r.REST.URL = "https://{{host}}/{{pw}}?t={{tok}}&again={{pw}}"
	auth := core.Auth{Type: core.AuthBearer, Token: "{{tok}}"}
	got, err := core.Resolve(r, auth, testScope())
	require.NoError(t, err)
	require.Equal(t, []string{"hunter2", "s3cret-token"}, got.Secrets)
	require.Equal(t, "https://api.test/hunter2?t=s3cret-token&again=hunter2", got.Request.REST.URL)

	// A request with no variables has no secrets.
	got, err = core.Resolve(restReq(), core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.Error(t, err)
	require.Empty(t, got.Secrets)
	got, err = core.Resolve(core.NewREST("x"), core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.NoError(t, err)
	require.Empty(t, got.Secrets)
}

func TestResolveRequestWithNoSpec(t *testing.T) {
	got, err := core.Resolve(core.Request{Name: "n"}, core.Auth{Type: core.AuthBearer, Token: "t"}, testScope())
	require.NoError(t, err)
	require.Nil(t, got.Request.REST)
	require.Nil(t, got.Request.GRPC)
	require.Equal(t, []string{"t"}, got.Secrets)
}

func TestEffectiveAuth(t *testing.T) {
	bearer := core.Auth{Type: core.AuthBearer, Token: "a"}
	basic := core.Auth{Type: core.AuthBasic, Username: "u"}
	none := core.Auth{Type: core.AuthNone}
	inherit := core.Auth{Type: core.AuthInherit}
	tests := []struct {
		name  string
		chain []core.Auth
		want  core.Auth
	}{
		{"empty", nil, none},
		{"all inherit", []core.Auth{inherit, inherit}, none},
		{"first wins", []core.Auth{bearer, basic}, bearer},
		{"skips inherit", []core.Auth{inherit, basic, bearer}, basic},
		{"none switches off", []core.Auth{inherit, none, bearer}, none},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, core.EffectiveAuth(tc.chain))
		})
	}
}

func TestResolveAssumesHTTP(t *testing.T) {
	for in, want := range map[string]string{
		"{{host}}/x":       "http://api.test/x",
		"{{base}}/x":       "https://api.test/v1/x",
		"localhost:8080":   "http://localhost:8080",
		"//{{host}}/x":     "http://api.test/x",
		"https://{{host}}": "https://api.test",
		// what cannot be sent stays as it was typed, for the error to quote
		"ftp://x":      "ftp://x",
		"mailto:a@b.c": "mailto:a@b.c",
		"a b":          "a b",
		"/relative":    "/relative",
		"":             "",
	} {
		r := core.NewREST("r")
		r.REST.URL = in
		scope := core.NewScope(map[string]string{"base": "https://api.test/v1"}, &core.Environment{Name: "e",
			Variables: []core.Variable{{Name: "host", Value: "api.test"}}}, nil)
		got, err := core.Resolve(r, core.Auth{Type: core.AuthNone}, scope)
		require.NoError(t, err)
		require.Equal(t, want, got.Request.REST.URL, in)
		require.Equal(t, in, r.REST.URL, "the saved request is not changed")
	}
}

// TestResolveNormalisesTheMethod: the method sent, recorded and shown is one:
// trimmed, and in upper case when it is a token.
func TestResolveNormalisesTheMethod(t *testing.T) {
	for in, want := range map[string]string{"get": "GET", " purge ": "PURGE", "M-Search": "M-SEARCH", "GE T": "GE T", " g e ": "g e", "": ""} {
		r := restReq()
		r.REST.Method = in
		got, err := core.Resolve(r, core.Auth{}, testScope())
		require.NoError(t, err)
		require.Equal(t, want, got.Request.REST.Method, "%q", in)
		require.Equal(t, in, r.REST.Method, "the request is not changed")
	}
}

func TestNormalizeMethodAndIsToken(t *testing.T) {
	require.Equal(t, "PATCH", core.NormalizeMethod("\tpatch "))
	require.True(t, core.IsToken("a!#$%&'*+-.^_`|~9"))
	for _, s := range []string{"", "a b", "a\nb", "é", "a/b"} {
		require.False(t, core.IsToken(s), "%q", s)
	}
}
