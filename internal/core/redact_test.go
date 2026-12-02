package core_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestRedactorLongestFirst(t *testing.T) {
	r := core.NewRedactor([]string{"abc", "abcdef", "abc"})
	require.Equal(t, "*** and ***", r.String("abcdef and abc"))
	// Order of the input does not matter.
	r = core.NewRedactor([]string{"abcdef", "abc"})
	require.Equal(t, "***", r.String("abcdef"))
}

func TestRedactorIgnoresEmpty(t *testing.T) {
	r := core.NewRedactor([]string{"", "x"})
	require.Equal(t, "a*** b", r.String("ax b"))
	require.Equal(t, "plain", core.NewRedactor([]string{""}).String("plain"))
	require.Equal(t, "plain", core.NewRedactor(nil).String("plain"))
}

func TestRedactorZeroValue(t *testing.T) {
	require.Equal(t, "keep", core.Redactor{}.String("keep"))
}

func TestRedactRequest(t *testing.T) {
	const s = "TOPSECRET"
	r := core.NewRedactor([]string{s})
	rest := core.Request{Name: "n" + s, Kind: core.KindREST, REST: &core.RESTSpec{
		Method: "GET", URL: "u/" + s,
		Params:  []core.Pair{{Name: "pn" + s, Value: "pv" + s, Enabled: true}},
		Headers: []core.Pair{{Name: "hn" + s, Value: "hv" + s}},
		Body: core.Body{Content: "c" + s, File: "f" + s,
			Form:  []core.Pair{{Name: "fn" + s, Value: "fv" + s}},
			Parts: []core.Part{{Name: "an" + s, Value: "av" + s, File: "af" + s, Enabled: true}}},
	}, Auth: core.Auth{Type: core.AuthBasic, Token: "t" + s, Username: "u" + s, Password: "p" + s,
		HeaderName: "hn" + s, HeaderValue: "hv" + s}}
	grpc := core.Request{Kind: core.KindGRPC, GRPC: &core.GRPCSpec{
		Target: "t" + s, Service: "svc", Method: "m", Message: "m" + s,
		Metadata:  []core.Pair{{Name: "n" + s, Value: "v" + s, Enabled: true}},
		Discovery: core.Discovery{ProtoFiles: []string{"p" + s}, ImportPaths: []string{"i" + s}},
	}}

	got := r.Request(rest)
	require.Equal(t, "n"+s, got.Name, "the name is not content")
	require.Equal(t, "u/***", got.REST.URL)
	require.Equal(t, []core.Pair{{Name: "pn***", Value: "pv***", Enabled: true}}, got.REST.Params)
	require.Equal(t, []core.Pair{{Name: "hn***", Value: "hv***"}}, got.REST.Headers)
	require.Equal(t, "c***", got.REST.Body.Content)
	require.Equal(t, "f***", got.REST.Body.File)
	require.Equal(t, []core.Pair{{Name: "fn***", Value: "fv***"}}, got.REST.Body.Form)
	require.Equal(t, []core.Part{{Name: "an***", Value: "av***", File: "af***", Enabled: true}}, got.REST.Body.Parts)
	require.Equal(t, core.Auth{Type: core.AuthBasic, Token: "t***", Username: "u***", Password: "p***",
		HeaderName: "hn***", HeaderValue: "hv***"}, got.Auth)
	require.Contains(t, rest.REST.URL, s, "input is not changed")
	require.Contains(t, rest.REST.Params[0].Value, s)

	g := r.Request(grpc)
	require.Equal(t, "t***", g.GRPC.Target)
	require.Equal(t, "m***", g.GRPC.Message)
	require.Equal(t, "svc", g.GRPC.Service)
	require.Equal(t, []core.Pair{{Name: "n***", Value: "v***", Enabled: true}}, g.GRPC.Metadata)
	require.Equal(t, []string{"p***"}, g.GRPC.Discovery.ProtoFiles)
	require.Equal(t, []string{"i***"}, g.GRPC.Discovery.ImportPaths)
	require.Equal(t, "m"+s, grpc.GRPC.Message)
	require.Equal(t, "p"+s, grpc.GRPC.Discovery.ProtoFiles[0])
}

func TestRedactorBytes(t *testing.T) {
	r := core.NewRedactor([]string{"abc", "abcdef", ""})
	in := []byte{0xff, 'a', 'b', 'c', 'd', 'e', 'f', 0xfe, 'a', 'b', 'c'}
	keep := append([]byte(nil), in...)
	require.Equal(t, []byte{0xff, '*', '*', '*', 0xfe, '*', '*', '*'}, r.Bytes(in))
	require.Equal(t, keep, in, "the input is not changed")

	plain := []byte{0xff, 0x00, 'z'}
	out := core.Redactor{}.Bytes(plain)
	require.Equal(t, plain, out)
	out[0] = 0
	require.Equal(t, byte(0xff), plain[0], "the result is a copy")
	require.Equal(t, plain, core.NewRedactor([]string{"q"}).Bytes(plain))
}

func TestRedactorMatchesJSONEscapedSecrets(t *testing.T) {
	secret := `p"a\s<s&wörd`
	r := core.NewRedactor([]string{secret})
	require.Equal(t, `{"a":"***"}`, r.String(`{"a":"p\"a\\s\u003cs\u0026wörd"}`), "escaped as encoding/json does")
	require.Equal(t, `{"a":"***"}`, r.String(`{"a":"p\"a\\s<s&wörd"}`), "escaped without the HTML escapes")
	require.Equal(t, "***", r.String(secret))
}

func TestRedactorMatchesURLEncodedSecrets(t *testing.T) {
	r := core.NewRedactor([]string{"ab+cd/ef==", "plain"})
	require.Equal(t, "key=***", r.String("key=ab%2Bcd%2Fef%3D%3D"), "as a query value")
	require.Equal(t, "/v1/***/x", r.String("/v1/ab+cd%2Fef==/x"), "as a path segment")
	require.Equal(t, "/v1/***/x", r.String("/v1/ab+cd/ef==/x"))
	require.Equal(t, "*** text", r.String("plain text"))

	r = core.NewRedactor([]string{"top secret/x"})
	require.Equal(t, "q=***", r.String("q=top+secret%2Fx"), "as a query value")
	require.Equal(t, "/***", r.String("/top%20secret%2Fx"), "as a path segment")
	require.Equal(t, "/***", r.String("/top%20secret/x"), "as net/url writes it in a path")
}
