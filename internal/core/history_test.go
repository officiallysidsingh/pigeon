package core_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

var histAt = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

// secretSend is a request that used the secret s3cr3t in its URL, a header
// and auth, with the secret echoed back in every part of the response.
func secretSend() (core.Request, core.Resolved, core.Result) {
	saved := core.NewREST("get")
	saved.REST.URL = "https://x/{{token}}"
	saved.REST.Headers = []core.Pair{{Name: "X-Token", Value: "{{token}}", Enabled: true}}
	sent := core.NewREST("get")
	sent.REST.URL = "https://x/s3cr3t"
	sent.REST.Headers = []core.Pair{{Name: "X-Token", Value: "s3cr3t", Enabled: true}}
	sent.Auth = core.Auth{Type: core.AuthBearer, Token: "s3cr3t"}
	res := core.Result{
		Kind: core.KindREST, Started: histAt, Duration: time.Second, Err: "dial s3cr3t failed",
		REST: &core.RESTResult{
			Status: 200, StatusText: "OK s3cr3t", Proto: "HTTP/1.1", Size: 20,
			Headers: []core.Pair{{Name: "X-s3cr3t", Value: "v-s3cr3t", Enabled: true}},
			Body:    []byte(`{"echo":"s3cr3t"}`),
		},
	}
	return saved, core.Resolved{Request: sent, Secrets: []string{"s3cr3t"}}, res
}

func TestNewHistoryEntryRedactsEverywhere(t *testing.T) {
	saved, resolved, res := secretSend()
	res.GRPC = &core.GRPCResult{
		Code: "NOT_FOUND", CodeNumber: 5, Message: "no s3cr3t", Details: []string{`{"d":"s3cr3t"}`},
		Headers:  []core.Pair{{Name: "h-s3cr3t", Value: "s3cr3t"}},
		Trailers: []core.Pair{{Name: "t", Value: "trailer s3cr3t"}},
		Messages: []core.StreamMessage{{Direction: core.DirectionReceived, At: histAt, JSON: `{"m":"s3cr3t"}`}},
	}
	e := core.NewHistoryEntry("id1", histAt, "c/get", "dev", saved, resolved, res)

	require.Equal(t, "id1", e.ID)
	require.Equal(t, histAt, e.At)
	require.Equal(t, "c/get", e.Ref)
	require.Equal(t, "dev", e.Environment)
	require.Equal(t, "https://x/{{token}}", e.Saved.REST.URL)
	require.Equal(t, "{{token}}", e.Saved.REST.Headers[0].Value)
	require.Equal(t, "https://x/***", e.Sent.REST.URL)
	require.Equal(t, "***", e.Sent.REST.Headers[0].Value)
	require.Equal(t, "***", e.Sent.Auth.Token)

	r := e.Result
	require.Equal(t, "dial *** failed", r.Err)
	require.Equal(t, "OK ***", r.REST.StatusText)
	require.Equal(t, []core.Pair{{Name: "X-***", Value: "v-***", Enabled: true}}, r.REST.Headers)
	require.Equal(t, `{"echo":"***"}`, string(r.REST.Body))
	require.Equal(t, int64(20), r.REST.Size)
	require.Equal(t, "no ***", r.GRPC.Message)
	require.Equal(t, []string{`{"d":"***"}`}, r.GRPC.Details)
	require.Equal(t, []core.Pair{{Name: "h-***", Value: "***"}}, r.GRPC.Headers)
	require.Equal(t, []core.Pair{{Name: "t", Value: "trailer ***"}}, r.GRPC.Trailers)
	require.Equal(t, `{"m":"***"}`, r.GRPC.Messages[0].JSON)
	require.Equal(t, "NOT_FOUND", r.GRPC.Code)
}

func TestNewHistoryEntryDoesNotMutateInputs(t *testing.T) {
	saved, resolved, res := secretSend()
	res.GRPC = &core.GRPCResult{Message: "s3cr3t", Details: []string{"s3cr3t"},
		Messages: []core.StreamMessage{{JSON: "s3cr3t"}}}
	_ = core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)

	require.Equal(t, "https://x/s3cr3t", resolved.Request.REST.URL)
	require.Equal(t, "https://x/{{token}}", saved.REST.URL)
	require.Equal(t, "dial s3cr3t failed", res.Err)
	require.Equal(t, `{"echo":"s3cr3t"}`, string(res.REST.Body))
	require.Equal(t, "v-s3cr3t", res.REST.Headers[0].Value)
	require.Equal(t, "s3cr3t", res.GRPC.Message)
	require.Equal(t, "s3cr3t", res.GRPC.Details[0])
	require.Equal(t, "s3cr3t", res.GRPC.Messages[0].JSON)
}

func TestNewHistoryEntryKeepsBinaryBodyWithoutSecret(t *testing.T) {
	saved, resolved, res := secretSend()
	bin := []byte{0xff, 0xfe, 0x00, 'a'}
	res.REST.Body = bin
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Equal(t, bin, e.Result.REST.Body)
	e.Result.REST.Body[0] = 0
	require.Equal(t, byte(0xff), res.REST.Body[0], "the body is copied")
}

func TestNewHistoryEntryRedactsBinaryBody(t *testing.T) {
	saved, resolved, res := secretSend()
	bin := append([]byte{0xff, 0xfe}, "s3cr3t"...)
	bin = append(bin, 0xc3, 's', '3', 'c', 'r', '3', 't', 0x80)
	keep := append([]byte(nil), bin...)
	res.REST.Body = bin
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Equal(t, []byte{0xff, 0xfe, '*', '*', '*', 0xc3, '*', '*', '*', 0x80}, e.Result.REST.Body)
	require.NotContains(t, string(e.Result.REST.Body), "s3cr3t")
	require.Equal(t, keep, res.REST.Body, "the live body is not changed")
}

func TestNewHistoryEntryRedactsBinaryMetadata(t *testing.T) {
	saved, resolved, res := secretSend()
	raw := append([]byte{0xff, 0x00}, "s3cr3t"...)
	enc := base64.StdEncoding.EncodeToString(raw)
	clean := base64.StdEncoding.EncodeToString([]byte{0xff, 0x00, 1})
	res.GRPC = &core.GRPCResult{
		Headers: []core.Pair{{Name: "h-bin", Value: enc}, {Name: "ok-bin", Value: clean},
			{Name: "Odd-BIN", Value: "not base64 s3cr3t"}, {Name: "plain", Value: enc}},
		Trailers: []core.Pair{{Name: "t-bin", Value: enc}},
	}
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)

	want := base64.StdEncoding.EncodeToString(append([]byte{0xff, 0x00}, "***"...))
	g := e.Result.GRPC
	require.Equal(t, want, g.Headers[0].Value)
	require.Equal(t, clean, g.Headers[1].Value, "unchanged when nothing matched")
	require.Equal(t, "not base64 ***", g.Headers[2].Value)
	require.Equal(t, enc, g.Headers[3].Value, "only -bin keys are decoded")
	require.Equal(t, want, g.Trailers[0].Value)
	require.Equal(t, enc, res.GRPC.Trailers[0].Value, "the live result is not changed")
}

func TestNewHistoryEntryRedactsLiteralCredentialsInSaved(t *testing.T) {
	_, resolved, res := secretSend()
	for name, auth := range map[string]core.Auth{
		"bearer":  {Type: core.AuthBearer, Token: "s3cr3t"},
		"basic":   {Type: core.AuthBasic, Username: "u", Password: "s3cr3t"},
		"api_key": {Type: core.AuthAPIKey, HeaderName: "X-K", HeaderValue: "s3cr3t"},
	} {
		saved := core.NewREST("get")
		saved.Auth = auth
		e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
		b, err := json.Marshal(e.Saved)
		require.NoError(t, err)
		require.NotContains(t, string(b), "s3cr3t", name)
		require.Contains(t, string(b), "***", name)
		require.Equal(t, "s3cr3t", saved.Auth.Token+saved.Auth.Password+saved.Auth.HeaderValue, name+": input unchanged")
	}
	saved := core.NewREST("get")
	saved.Auth = core.Auth{Type: core.AuthBearer, Token: "{{token}}"}
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Equal(t, "{{token}}", e.Saved.Auth.Token)
}

func TestNewHistoryEntryCapsBody(t *testing.T) {
	saved, resolved, res := secretSend()
	res.REST.Body = []byte(strings.Repeat("a", core.MaxHistoryBody+10))
	res.REST.Size = int64(len(res.REST.Body))
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Len(t, e.Result.REST.Body, core.MaxHistoryBody)
	require.True(t, e.Result.REST.Truncated)
	require.Equal(t, int64(core.MaxHistoryBody+10), e.Result.REST.Size)
	require.False(t, res.REST.Truncated)

	// Exactly at the cap is kept whole.
	res.REST.Body = []byte(strings.Repeat("a", core.MaxHistoryBody))
	e = core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Len(t, e.Result.REST.Body, core.MaxHistoryBody)
	require.False(t, e.Result.REST.Truncated)
}

func TestNewHistoryEntryCapsBodyOnRuneBoundary(t *testing.T) {
	saved, resolved, res := secretSend()
	// "é" is two bytes: the cut falls in the middle of the last one.
	res.REST.Body = []byte(strings.Repeat("a", core.MaxHistoryBody-1) + "é" + "tail")
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Equal(t, strings.Repeat("a", core.MaxHistoryBody-1), string(e.Result.REST.Body))
	require.True(t, e.Result.REST.Truncated)

	// A binary body is cut at the byte.
	res.REST.Body = append([]byte{0xff}, []byte(strings.Repeat("b", core.MaxHistoryBody))...)
	e = core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Len(t, e.Result.REST.Body, core.MaxHistoryBody)
}

func TestNewHistoryEntryKeepsTruncatedFlagAndEmptyBody(t *testing.T) {
	saved, resolved, res := secretSend()
	res.REST.Truncated = true
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.True(t, e.Result.REST.Truncated)

	res.REST.Body = []byte{}
	e = core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Nil(t, e.Result.REST.Body)
}

func TestNewHistoryEntryCapsStream(t *testing.T) {
	saved, resolved, res := secretSend()
	half := strings.Repeat("x", core.MaxHistoryBody/2)
	res.GRPC = &core.GRPCResult{Messages: []core.StreamMessage{
		{JSON: half}, {JSON: half}, {JSON: "y"}, {JSON: "z"},
	}}
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	// The first two fill the cap exactly; "y" would exceed it, and nothing
	// after it is kept even though "z"... would also exceed it.
	require.Len(t, e.Result.GRPC.Messages, 2)

	// A smaller message after the one that does not fit is dropped too.
	res.GRPC.Messages = []core.StreamMessage{{JSON: half}, {JSON: half + "!"}, {JSON: "a"}}
	e = core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Len(t, e.Result.GRPC.Messages, 1)
	require.Len(t, res.GRPC.Messages, 3)
}

func TestNewHistoryEntryStreamNilAndEmpty(t *testing.T) {
	saved, resolved, res := secretSend()
	res.GRPC = &core.GRPCResult{}
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.Nil(t, e.Result.GRPC.Messages)
	res.GRPC = &core.GRPCResult{Messages: []core.StreamMessage{}}
	e = core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	require.NotNil(t, e.Result.GRPC.Messages)
	require.Empty(t, e.Result.GRPC.Messages)
}

func TestNewHistoryEntryWithoutResponse(t *testing.T) {
	saved, resolved, _ := secretSend()
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved,
		core.Result{Kind: core.KindREST, Err: "boom s3cr3t"})
	require.Nil(t, e.Result.REST)
	require.Nil(t, e.Result.GRPC)
	require.Equal(t, "boom ***", e.Result.Err)
}

// TestNewHistoryEntryMasksURLPasswords: the password of a URL's userinfo
// is *** in what history keeps, as saved and as sent, while the request
// that is sent, and the one given, keep it.
func TestNewHistoryEntryMasksURLPasswords(t *testing.T) {
	scope := core.NewScope(nil, nil, []core.Variable{{Name: "pw", Value: "hunter2"}, {Name: "user", Value: "ann"}})
	for name, tt := range map[string]struct {
		url, saved, sent string
	}{
		"password":         {"http://ann:hunter2@127.0.0.1:8080/x?a=b", "http://ann:***@127.0.0.1:8080/x?a=b", "http://ann:***@127.0.0.1:8080/x?a=b"},
		"percent-encoded":  {"http://ann:p%40ss@127.0.0.1/x", "http://ann:***@127.0.0.1/x", "http://ann:***@127.0.0.1/x"},
		"raw @":            {"http://ann:p@ss@127.0.0.1/x", "http://ann:***@127.0.0.1/x", "http://ann:***@127.0.0.1/x"},
		"no scheme":        {"ann:hunter2@127.0.0.1/x", "ann:***@127.0.0.1/x", "http://ann:***@127.0.0.1/x"},
		"two slashes":      {"//ann:hunter2@127.0.0.1/x", "//ann:***@127.0.0.1/x", "http://ann:***@127.0.0.1/x"},
		"not a URL":        {"http://ann:hunter2@127.0.0.1:port/%zz", "http://ann:***@127.0.0.1:port/%zz", "http://ann:***@127.0.0.1:port/%zz"},
		"a variable":       {"http://{{user}}:{{pw}}@127.0.0.1/", "http://{{user}}:{{pw}}@127.0.0.1/", "http://ann:***@127.0.0.1/"},
		"half a variable":  {"http://ann:x{{pw}}@127.0.0.1/", "http://ann:***@127.0.0.1/", "http://ann:***@127.0.0.1/"},
		"no password":      {"http://ann@127.0.0.1/", "http://ann@127.0.0.1/", "http://ann@127.0.0.1/"},
		"empty password":   {"http://ann:@127.0.0.1/", "http://ann:@127.0.0.1/", "http://ann:@127.0.0.1/"},
		"@ in the path":    {"http://127.0.0.1:80/a:b@c", "http://127.0.0.1:80/a:b@c", "http://127.0.0.1:80/a:b@c"},
		"@ in the query":   {"http://127.0.0.1?x=a:b@c", "http://127.0.0.1?x=a:b@c", "http://127.0.0.1?x=a:b@c"},
		"a URL in a query": {"127.0.0.1/go?to=http://a:b@c/", "127.0.0.1/go?to=http://a:b@c/", "http://127.0.0.1/go?to=http://a:b@c/"},
	} {
		saved := core.NewREST("get")
		saved.REST.URL = tt.url
		resolved, err := core.Resolve(saved, core.Auth{Type: core.AuthNone}, scope)
		require.NoError(t, err, name)
		wire := resolved.Request.REST.URL
		e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, core.Result{Kind: core.KindREST})
		require.Equal(t, tt.saved, e.Saved.REST.URL, name)
		require.Equal(t, tt.sent, e.Sent.REST.URL, name)
		require.Equal(t, tt.url, saved.REST.URL, name+": the request given is not changed")
		require.Equal(t, wire, resolved.Request.REST.URL, name+": nor the one sent")
		require.Equal(t, tt.saved != tt.url || tt.sent != wire, strings.Contains(e.Sent.REST.URL, "***"), name)
	}
}

func TestNewHistoryEntryMasksAURLPasswordInTheResult(t *testing.T) {
	// raw and percent-encoded, in the error and wherever it is echoed
	saved := core.NewREST("get")
	saved.REST.URL = "http://ann:p%40ss@127.0.0.1/x"
	resolved, err := core.Resolve(saved, core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.NoError(t, err)
	require.Equal(t, "http://ann:p%40ss@127.0.0.1/x", resolved.Request.REST.URL, "what is sent keeps it")
	// and the header net/http makes of it, with and without its scheme
	basic := base64.StdEncoding.EncodeToString([]byte("ann:p@ss"))
	require.ElementsMatch(t, []string{"p%40ss", "p@ss", basic, "Basic " + basic}, resolved.Secrets)
	res := core.Result{Kind: core.KindREST, Err: `Get "http://ann:p%40ss@127.0.0.1/x": no p@ss`,
		REST: &core.RESTResult{Status: 401, Body: []byte("bad p@ss"),
			Headers: []core.Pair{{Name: "X-Echo", Value: "Basic " + basic, Enabled: true}, {Name: "X-Raw", Value: basic, Enabled: true}}}}
	e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, res)
	b, err := json.Marshal(e)
	require.NoError(t, err)
	require.NotContains(t, string(b), "p%40ss")
	require.NotContains(t, string(b), "p@ss")
	require.Equal(t, `Get "http://ann:***@127.0.0.1/x": no ***`, e.Result.Err)
	require.Equal(t, "bad ***", string(e.Result.REST.Body))
	require.NotContains(t, string(b), basic)
	require.Equal(t, []core.Pair{{Name: "X-Echo", Value: "***", Enabled: true}, {Name: "X-Raw", Value: "***", Enabled: true}},
		e.Result.REST.Headers)

	// a password that is no valid percent-encoding is one as it is written
	saved.REST.URL = "http://ann:100%@127.0.0.1/x"
	resolved, err = core.Resolve(saved, core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.NoError(t, err)
	require.Equal(t, []string{"100%"}, resolved.Secrets, "such a URL is not sent, so no header is made of it")

	// the user is decoded as the password is
	saved.REST.URL = "http://a%20nn:pw@127.0.0.1/x"
	resolved, err = core.Resolve(saved, core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.NoError(t, err)
	basic = base64.StdEncoding.EncodeToString([]byte("a nn:pw"))
	require.Equal(t, []string{"pw", basic, "Basic " + basic}, resolved.Secrets)
	saved.REST.URL = "http://a%zz:pw@127.0.0.1/x"
	resolved, err = core.Resolve(saved, core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
	require.NoError(t, err)
	require.Equal(t, []string{"pw"}, resolved.Secrets)
}

func TestNewHistoryEntryMasksAGRPCTargetPassword(t *testing.T) {
	for target, want := range map[string]string{
		"ann:hunter2@127.0.0.1:50051":        "ann:***@127.0.0.1:50051",
		"dns://ann:hunter2@127.0.0.1/svc:80": "dns://ann:***@127.0.0.1/svc:80",
		"127.0.0.1:50051":                    "127.0.0.1:50051",
		"dns:///127.0.0.1:50051":             "dns:///127.0.0.1:50051",
	} {
		saved := core.NewGRPC("call")
		saved.GRPC.Target = target
		resolved, err := core.Resolve(saved, core.Auth{Type: core.AuthNone}, core.NewScope(nil, nil, nil))
		require.NoError(t, err, target)
		e := core.NewHistoryEntry("id", histAt, "r", "", saved, resolved, core.Result{Kind: core.KindGRPC, Err: "no hunter2"})
		require.Equal(t, want, e.Saved.GRPC.Target, target)
		require.Equal(t, want, e.Sent.GRPC.Target, target)
		require.Equal(t, target, resolved.Request.GRPC.Target, target)
		require.Equal(t, want != target, e.Result.Err == "no ***", target)
	}
	// an entry of a request with neither part is kept as it is
	e := core.NewHistoryEntry("id", histAt, "r", "", core.Request{Name: "n"}, core.Resolved{Request: core.Request{Name: "n"}}, core.Result{})
	require.Equal(t, core.Request{Name: "n"}, e.Saved)
}
