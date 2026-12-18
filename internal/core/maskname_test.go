package core_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// rest is a REST request with url and headers.
func rest(url string, headers ...core.Pair) core.Request {
	r := core.NewREST("r")
	r.REST.URL = url
	r.REST.Headers = headers
	return r
}

func on(name, value string) core.Pair { return core.Pair{Name: name, Value: value, Enabled: true} }

// echo is a response whose body is body, with a header that holds it too.
func echo(body string) core.Result {
	return core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Body: []byte(body),
		Headers: []core.Pair{on("X-Echo", body)}}}
}

// entry is the history entry of saved sent as sent, with no secret of its
// own, and result.
func entry(saved, sent core.Request, result core.Result) core.HistoryEntry {
	return core.NewHistoryEntry("id", histAt, "c/r", "", saved, core.Resolved{Request: sent}, result)
}

func TestHistoryMasksNamedHeader(t *testing.T) {
	saved := rest("https://h/p", on("X-API-Key", "k-12345"), on("Accept", "k-12345/json"))
	sent := rest("https://h/p", on("X-API-Key", "k-12345"), on("Accept", "k-12345/json"))
	e := entry(saved, sent, echo(`{"key":"k-12345"}`))

	require.Equal(t, "***", e.Saved.REST.Headers[0].Value)
	require.Equal(t, "***", e.Sent.REST.Headers[0].Value)
	require.Equal(t, "***/json", e.Sent.REST.Headers[1].Value, "the same text anywhere in the entry")
	require.Equal(t, `{"key":"***"}`, string(e.Result.REST.Body))
	require.Equal(t, `{"key":"***"}`, e.Result.REST.Headers[0].Value)
	require.Equal(t, "X-API-Key", e.Sent.REST.Headers[0].Name)

	require.Equal(t, "k-12345", saved.REST.Headers[0].Value, "the requests passed in are not changed")
	require.Equal(t, "k-12345", sent.REST.Headers[0].Value)
}

func TestHistoryMasksAuthorizationKeepingItsScheme(t *testing.T) {
	saved := rest("https://h/p", on("Authorization", "Bearer abc123"), on("proxy_authorization", "abc999"))
	e := entry(saved, saved, echo(`token abc123 and abc999`))
	require.Equal(t, "Bearer ***", e.Saved.REST.Headers[0].Value)
	require.Equal(t, "Bearer ***", e.Sent.REST.Headers[0].Value)
	require.Equal(t, "***", e.Sent.REST.Headers[1].Value, "no scheme word")
	require.Equal(t, "token *** and ***", string(e.Result.REST.Body), "what follows the scheme is a secret alone too")

	// a scheme and nothing after it holds no secret
	bare := rest("https://h/p", on("Authorization", "Bearer "), on("Authorization", "  "))
	e = entry(bare, bare, echo("Bearer"))
	require.Equal(t, "Bearer ", e.Sent.REST.Headers[0].Value)
	require.Equal(t, "  ", e.Sent.REST.Headers[1].Value)
	require.Equal(t, "Bearer", string(e.Result.REST.Body))
}

func TestHistoryKeepsANamedVariable(t *testing.T) {
	saved := rest("https://h/p", on("Authorization", "Bearer {{token}}"), on("X-API-Key", "{{ key }}"))
	sent := rest("https://h/p", on("Authorization", "Bearer abc123"), on("X-API-Key", "k-12345"))
	e := entry(saved, sent, echo("abc123 k-12345"))
	require.Equal(t, "Bearer {{token}}", e.Saved.REST.Headers[0].Value)
	require.Equal(t, "{{ key }}", e.Saved.REST.Headers[1].Value)
	require.Equal(t, "Bearer ***", e.Sent.REST.Headers[0].Value)
	require.Equal(t, "***", e.Sent.REST.Headers[1].Value)
	require.Equal(t, "*** ***", string(e.Result.REST.Body), "the value a variable had is masked, secret or not")
}

func TestHistoryMasksAMixedValue(t *testing.T) {
	saved := rest("https://h/p", on("password", "abc{{x}}"), on("Authorization", "Bearer abc{{x}}"))
	sent := rest("https://h/p", on("password", "abcdef"), on("Authorization", "Bearer abcdef"))
	e := entry(saved, sent, echo(""))
	require.Equal(t, "***", e.Saved.REST.Headers[0].Value)
	require.Equal(t, "Bearer ***", e.Saved.REST.Headers[1].Value)
}

func TestHistoryMasksNamedParamsAndQuery(t *testing.T) {
	saved := rest("https://h/p?token=abc123&page=2#top")
	saved.REST.Params = []core.Pair{on("access_token", "zzz999"), on("page", "2")}
	e := entry(saved, saved, echo("abc123 zzz999 2"))
	require.Equal(t, "https://h/p?token=***&page=2#top", e.Saved.REST.URL)
	require.Equal(t, "https://h/p?token=***&page=2#top", e.Sent.REST.URL)
	require.Equal(t, []core.Pair{on("access_token", "***"), on("page", "2")}, e.Sent.REST.Params)
	require.Equal(t, "*** *** 2", string(e.Result.REST.Body))

	for _, c := range []struct{ saved, sent, wantSaved, wantSent string }{
		{"https://h/p?access_token={{t}}", "https://h/p?access_token=tok-1", "https://h/p?access_token={{t}}", "https://h/p?access_token=***"},
		{"https://h/p", "https://h/p", "https://h/p", "https://h/p"},
		{"https://h/p?token=", "https://h/p?token=", "https://h/p?token=", "https://h/p?token="},
		{"https://h/p?token&x=1", "https://h/p?token&x=1", "https://h/p?token&x=1", "https://h/p?token&x=1"},
		{"https://h/p?a=1&TOKEN=p%20q", "https://h/p?a=1&TOKEN=p%20q", "https://h/p?a=1&TOKEN=***", "https://h/p?a=1&TOKEN=***"},
		{"https://h/p?token=%zz9", "https://h/p?token=%zz9", "https://h/p?token=***", "https://h/p?token=***"},
		{"https://h/p?api%5Fkey=abcd", "https://h/p?api%5Fkey=abcd", "https://h/p?api%5Fkey=***", "https://h/p?api%5Fkey=***"},
		{"https://h/p?%zz=abcd#token=1", "https://h/p?%zz=abcd#token=1", "https://h/p?%zz=abcd#token=1", "https://h/p?%zz=abcd#token=1"},
		{"{{base}}/p?token=abcd", "https://h/p?token=abcd", "{{base}}/p?token=***", "https://h/p?token=***"},
	} {
		e := entry(rest(c.saved), rest(c.sent), echo(""))
		require.Equal(t, c.wantSaved, e.Saved.REST.URL, c.saved)
		require.Equal(t, c.wantSent, e.Sent.REST.URL, c.sent)
	}

	// the decoded value of a query parameter is the secret
	e = entry(rest("https://h/p?token=p%20q"), rest("https://h/p?token=p%20q"), echo(`got "p q" and p+q`))
	require.Equal(t, `got "***" and ***`, string(e.Result.REST.Body))
}

func TestHistoryMasksNamedBodyFields(t *testing.T) {
	form := rest("https://h/p")
	form.REST.Body = core.Body{Type: core.BodyForm, Form: []core.Pair{on("password", "hunter22"), on("user", "ann")}}
	e := entry(form, form, echo("hunter22"))
	require.Equal(t, []core.Pair{on("password", "***"), on("user", "ann")}, e.Sent.REST.Body.Form)
	require.Equal(t, "***", e.Saved.REST.Body.Form[0].Value)
	require.Equal(t, "***", string(e.Result.REST.Body))

	parts := rest("https://h/p")
	parts.REST.Body = core.Body{Type: core.BodyMultipart, Parts: []core.Part{
		{Name: "client_secret", Value: "cs-777", Enabled: true},
		{Name: "token", File: "/home/ann/token.txt", Enabled: true},
		{Name: "note", Value: "hi", Enabled: true},
		{Name: "passwd", Value: "pw", Enabled: true},
	}}
	e = entry(parts, parts, echo("cs-777 /home/ann/token.txt"))
	require.Equal(t, "***", e.Sent.REST.Body.Parts[0].Value)
	require.Equal(t, "/home/ann/token.txt", e.Sent.REST.Body.Parts[1].File, "a file is not a value")
	require.Equal(t, "hi", e.Sent.REST.Body.Parts[2].Value)
	require.Equal(t, "***", e.Sent.REST.Body.Parts[3].Value, "a short one, in its own field")
	require.Equal(t, "*** /home/ann/token.txt", string(e.Result.REST.Body))
	require.Equal(t, "cs-777", parts.REST.Body.Parts[0].Value)
}

func TestHistoryMasksNamedMetadata(t *testing.T) {
	g := core.NewGRPC("g")
	g.GRPC.Target = "localhost:1"
	g.GRPC.Metadata = []core.Pair{on("authorization", "Bearer abc123"), on("x-api-key", "k-12345"), on("trace", "t1")}
	res := core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK", Message: "abc123 k-12345"}}
	e := entry(g, g, res)
	require.Equal(t, []core.Pair{on("authorization", "Bearer ***"), on("x-api-key", "***"), on("trace", "t1")}, e.Sent.GRPC.Metadata)
	require.Equal(t, e.Sent.GRPC.Metadata, e.Saved.GRPC.Metadata)
	require.Equal(t, "*** ***", e.Result.GRPC.Message)
	require.Equal(t, "k-12345", g.GRPC.Metadata[1].Value)
}

func TestHistoryShortNamedValue(t *testing.T) {
	saved := rest("https://h/p?token=ab", on("password", "ab"), on("Authorization", "Bearer ab"), on("secret", ""))
	e := entry(saved, saved, echo(`{"tab":"cab"}`))
	require.Equal(t, "***", e.Sent.REST.Headers[0].Value)
	require.Equal(t, "Bearer ***", e.Sent.REST.Headers[1].Value)
	require.Equal(t, "", e.Sent.REST.Headers[2].Value, "an empty value is no secret")
	require.Equal(t, "https://h/p?token=***", e.Sent.REST.URL)
	require.Equal(t, `{"tab":"cab"}`, string(e.Result.REST.Body), "a value this short is masked in its own field only")
	require.Equal(t, "Bearer ab", saved.REST.Headers[1].Value)
}

func TestHistoryIgnoresOtherNames(t *testing.T) {
	saved := rest("https://h/p?tokens=abcdef", on("X-Token-Count", "12345"), on("Secret-Santa", "abcdef"))
	e := entry(saved, saved, echo("12345 abcdef"))
	require.Equal(t, saved, e.Saved)
	require.Equal(t, saved, e.Sent)
	require.Equal(t, "12345 abcdef", string(e.Result.REST.Body))
}

func TestHistoryMasksADisabledRow(t *testing.T) {
	saved := rest("https://h/p", core.Pair{Name: "X-API-Key", Value: "k-12345"})
	e := entry(saved, saved, echo("k-12345"))
	require.Equal(t, core.Pair{Name: "X-API-Key", Value: "***"}, e.Sent.REST.Headers[0])
	require.Equal(t, core.Pair{Name: "X-API-Key", Value: "***"}, e.Saved.REST.Headers[0])
}

// TestHistoryMasksByNameWithNoSpec: a request without the spec of its kind
// is left as it is.
func TestHistoryMasksByNameWithNoSpec(t *testing.T) {
	e := entry(core.Request{Kind: core.KindREST}, core.Request{Kind: core.KindREST}, echo("x"))
	require.Nil(t, e.Sent.REST)
}
