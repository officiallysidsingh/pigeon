package core_test

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func capture(name string, from core.Subject, where string) core.Capture {
	return core.Capture{Name: name, From: from, Where: where, Enabled: true}
}

// take takes a single capture of res.
func take(t *testing.T, c core.Capture, res core.Result) core.CaptureResult {
	t.Helper()
	out := core.Evaluate(core.Request{Kind: res.Kind, Capture: []core.Capture{c}}, res)
	require.Empty(t, out.Checks)
	require.Len(t, out.Captures, 1)
	require.Equal(t, c, out.Captures[0].Capture)
	return out.Captures[0]
}

func TestCaptures(t *testing.T) {
	last := capture("a", core.SubjectMessage, "$.n")
	last.Which = core.WhichLast
	stream := grpcResult(`{"n":1}`, `{"n":2}`, `{"n":"three"}`)
	for _, c := range []struct {
		res  core.Result
		c    core.Capture
		want string
	}{
		{restResult(doc), capture("a", core.SubjectBody, "$.s"), "shipped"}, {restResult(doc), capture("a", core.SubjectBody, "$.id"), "1234567890123456789"},
		{restResult(doc), capture("a", core.SubjectBody, "$.o"), `{"a":"é","b":1}`}, {restResult(doc), capture("a", core.SubjectBody, "$.l[*]"), `[1,"a",{"k":1}]`},
		{restResult(doc), capture("a", core.SubjectBody, "$.e"), ""}, {restResult(" x\n"), capture("a", core.SubjectBody, ""), " x\n"},
		{restResult(doc), capture("a", core.SubjectHeader, "x-n"), "5"}, {stream, capture("a.b-c", core.SubjectTrailer, "tr"), "x"},
		{stream, capture("a", core.SubjectHeader, "h"), "1"}, {stream, capture("a", core.SubjectMessage, "$.n"), "1"}, {stream, last, "three"},
	} {
		got := take(t, c.c, c.res)
		require.Equal(t, core.CheckPassed, got.State, c.c)
		require.Equal(t, c.want, got.Value, c.c)
		require.Empty(t, got.Reason)
	}
}

func TestCapturesOfAStreamLongerThanIsKept(t *testing.T) {
	last := capture("last", core.SubjectMessage, "$.n")
	last.Which = core.WhichLast
	e := core.NewEvaluator(core.Request{Kind: core.KindGRPC, Capture: []core.Capture{capture("first", core.SubjectMessage, "$.n"), last}})
	e.Message(`{"n":"one"}`)
	for range 10500 {
		e.Message(`{}`)
	}
	e.Message(`{"n":"end"}`)
	got := e.Finish(grpcResult()).Captures
	require.Equal(t, "one", got[0].Value)
	require.Equal(t, "end", got[1].Value)
}

func TestCapturesThatFail(t *testing.T) {
	cut := restResult(doc)
	cut.REST.Truncated = true
	every := capture("a", core.SubjectMessage, "$.n")
	every.Which = core.WhichEvery
	for _, c := range []struct {
		res  core.Result
		c    core.Capture
		want string
	}{
		{restResult(doc), capture("a", core.SubjectBody, "$.none"), "nothing found"}, {restResult(doc), capture("a", core.SubjectBody, "$.z"), "found null"},
		{restResult(doc), capture("a", core.SubjectBody, "x"), "bad path: unexpected identifier at position 1"}, {cut, capture("a", core.SubjectBody, ""), "body too large to check"},
		{restResult("<p>"), capture("a", core.SubjectBody, "$.a"), "the body is not JSON"},
		{restResult(doc), capture("", core.SubjectBody, "$.s"), "no name"}, {restResult(doc), capture("1 a", core.SubjectBody, "$.s"), "a variable cannot have this name"},
		{restResult(doc), capture("a", core.SubjectTrailer, "t"), "trailer works on gRPC requests only"}, {restResult(doc), capture("a", core.SubjectHeader, ""), "no header name"},
		{restResult(doc), capture("a", core.SubjectStatus, ""), "a value is captured from the body, a header, a trailer or a message"},
		{grpcResult(), capture("a", core.SubjectMessage, "$.n"), "no message received"}, {grpcResult("{}"), every, "only the first or the last message can be captured"},
		{core.Result{Kind: core.KindREST}, capture("a", core.SubjectHeader, "x"), "no response"},
	} {
		got := take(t, c.c, c.res)
		require.Equal(t, core.CheckFailed, got.State, c.c)
		require.Equal(t, c.want, got.Reason, c.c)
		require.Empty(t, got.Value)
	}
	off := capture("a", core.SubjectBody, "$.s")
	off.Enabled = false
	require.Empty(t, core.Evaluate(core.Request{Kind: core.KindREST, Capture: []core.Capture{off}}, restResult(doc)).Captures)
	require.Equal(t, core.CheckNotChecked, take(t, capture("a", core.SubjectBody, "$.s"), core.Result{Kind: core.KindREST, Err: "refused"}).State)
	require.Equal(t, "order_id from body $.id", capture("order_id", core.SubjectBody, "$.id").String())
	require.Equal(t, "a from first message $.n", capture("a", core.SubjectMessage, "$.n").String())
	require.NotEmpty(t, capture("", core.SubjectBody, "").Problem(core.KindREST))
}

func TestResolveMarksSecretCaptures(t *testing.T) {
	written := capture("plain", core.SubjectBody, "")
	written.Secret = true
	r := core.NewREST("r")
	r.REST.URL = "http://x"
	r.Capture = []core.Capture{written, capture("Access_Token", core.SubjectBody, ""), capture("c", core.SubjectHeader, "set-cookie"),
		capture("marked", core.SubjectBody, ""), capture("id", core.SubjectBody, ""), capture("d", core.SubjectBody, "Set-Cookie")}
	res, err := core.Resolve(r, core.Auth{}, core.NewScope(nil, nil, []core.Variable{{Name: "marked", Secret: true}}))
	require.NoError(t, err)
	var secret []bool
	for _, c := range res.Request.Capture {
		secret = append(secret, c.Secret)
	}
	require.Equal(t, []bool{true, true, true, true, false, false}, secret)
	require.False(t, r.Capture[1].Secret, "the request given is not changed")
}

func TestSucceeded(t *testing.T) {
	pass, fail := core.CheckPassed, core.CheckFailed
	for _, c := range []struct {
		status           int
		checks, captures []core.CheckState
		err              string
		want             bool
	}{
		{status: 200, want: true}, {status: 404}, {status: 404, checks: []core.CheckState{pass}, want: true}, {status: 200, checks: []core.CheckState{pass, fail}},
		{status: 200, captures: []core.CheckState{pass}, want: true}, {status: 404, captures: []core.CheckState{pass}}, {status: 200, captures: []core.CheckState{fail}},
		{status: 404, checks: []core.CheckState{pass}, captures: []core.CheckState{fail}}, {status: 200, err: "cut off"},
		{status: 200, checks: []core.CheckState{pass}, err: "cut off"},
	} {
		r := core.Result{REST: &core.RESTResult{Status: c.status}, Err: c.err}
		for _, s := range c.checks {
			r.Checks = append(r.Checks, core.CheckResult{State: s})
		}
		for _, s := range c.captures {
			r.Captures = append(r.Captures, core.CaptureResult{State: s})
		}
		require.Equal(t, c.want, r.Succeeded(), "%+v", c)
	}
}

// evaluated resolves r and masks the results of its checks on res.
func evaluated(t *testing.T, r core.Request, s core.Scope, res core.Result) (core.Resolved, core.Result) {
	t.Helper()
	resolved, err := core.Resolve(r, r.Auth, s)
	require.NoError(t, err)
	return resolved, core.MaskResults(resolved, core.Evaluate(resolved.Request, res))
}

func TestResultsAreMasked(t *testing.T) {
	r := core.NewREST("r")
	r.REST.URL = "http://x"
	r.REST.Headers = []core.Pair{{Name: "X-Api-Key", Value: "typed-key", Enabled: true}}
	r.Expect = []core.Check{check(core.SubjectBody, "$.a", core.CondEquals, "{{s}}"), check(core.SubjectBody, "$['{{s}}']", core.CondExists, ""),
		check(core.SubjectBody, "$.a", core.CondMatches, "({{s}}"), check(core.SubjectBody, "$.long", core.CondEquals, "typed-key"),
		check(core.SubjectBody, "$.t", core.CondEquals, "1"), check(core.SubjectBody, "$.o", core.CondEquals, "1")}
	token, object := capture("access_token", core.SubjectBody, "$.t"), capture("o", core.SubjectBody, "$.o")
	object.Secret = true
	r.Capture = []core.Capture{token, object, capture("a", core.SubjectBody, "$['{{s}}']"), capture("long", core.SubjectBody, "$.long")}
	s := core.NewScope(nil, nil, []core.Variable{{Name: "s", Value: `sec"ret`, Secret: true}})
	long := strings.Repeat("x", 1018) + "typed-key"
	body := `{"a":"x sec\"ret","t":"captured-token","o":{"inner": "deep-secret", "n": 12},"long":"` + long + `"}`
	resolved, res := evaluated(t, r, s, restResult(body))

	all := ""
	for _, c := range res.Checks {
		all += c.Check.String() + " | " + c.Explain() + "\n"
		require.LessOrEqual(t, len(c.Got), core.MaxShownValue)
	}
	for _, c := range res.Captures {
		all += c.Capture.String() + c.Explain() + "\n"
	}
	for _, secret := range []string{"sec", "typed", "captured-token", "deep-secret"} {
		require.NotContains(t, all, secret)
	}
	require.Contains(t, all, `body $.a equals *** | got "x ***"`)
	require.Equal(t, "captured-token", res.Captures[0].Value, "a later request needs it")
	require.Equal(t, long, res.Captures[3].Value)
	require.Equal(t, res, core.MaskResults(resolved, res), "masking twice changes nothing")

	entry := core.NewHistoryEntry("id", time.Unix(0, 0), "c/r", "", r, resolved, res)
	require.Equal(t, res.Checks, entry.Result.Checks)
	require.Equal(t, "***", entry.Result.Captures[0].Shown)
	require.Equal(t, "***", entry.Result.Captures[1].Shown)
	require.Empty(t, entry.Result.Captures[0].Value)
	require.Equal(t, "***", res.Captures[0].Explain())
	require.LessOrEqual(t, len(entry.Result.Captures[3].Shown), core.MaxShownValue)
	for _, secret := range []string{"captured-token", "deep-secret", "typed-key"} {
		require.NotContains(t, string(entry.Result.REST.Body), secret)
	}
	require.Contains(t, string(entry.Result.REST.Body), `"n": 12`)
	require.Equal(t, "captured-token", res.Captures[0].Value, "the result given is not changed")
}

func TestAShortCapturedSecretIsMaskedInItsOwnField(t *testing.T) {
	r := core.NewREST("r")
	r.REST.URL = "http://x"
	r.Capture = []core.Capture{capture("token", core.SubjectBody, "$.t")}
	resolved, res := evaluated(t, r, core.Scope{}, restResult(`{"t":"ab","other":"abc"}`))
	entry := core.NewHistoryEntry("id", time.Unix(0, 0), "c/r", "", r, resolved, res)
	require.Equal(t, "***", entry.Result.Captures[0].Shown)
	require.Equal(t, `{"t":"ab","other":"abc"}`, string(entry.Result.REST.Body))
}

// TestALargeSecretIsQuick: every text of a captured secret is masked, so a
// response must not be able to make that take minutes.
func TestALargeSecretIsQuick(t *testing.T) {
	secret := capture("token", core.SubjectBody, "$")
	secret.Secret = true
	mask := func(body string) core.CaptureResult {
		r := core.Request{Kind: core.KindREST, Capture: []core.Capture{secret}}
		start := time.Now()
		res := core.MaskResults(core.Resolved{Request: r}, core.Evaluate(r, restResult(body)))
		require.Less(t, time.Since(start), 5*time.Second)
		return res.Captures[0]
	}
	list := func(n int) string {
		var items []string
		for i := range n {
			items = append(items, fmt.Sprintf(`"text-%d"`, i))
		}
		return "[" + strings.Join(items, ",") + "]"
	}
	require.Equal(t, core.CheckPassed, mask(list(1000)).State)
	require.Equal(t, core.CheckPassed, mask(`"`+strings.Repeat("ab/", 1<<20)+`"`).State, "one long text")
	got := mask(list(20000))
	require.Equal(t, core.CheckFailed, got.State)
	require.Equal(t, "too many texts to keep secret", got.Reason)
	require.Empty(t, got.Value)
}

// TestAValueIsMaskedBeforeItIsCut has a secret across the place of the cut:
// cut first, half of it would show.
func TestAValueIsMaskedBeforeItIsCut(t *testing.T) {
	r := core.Request{Kind: core.KindREST, Expect: []core.Check{check(core.SubjectBody, "$", core.CondEquals, "1")},
		Capture: []core.Capture{capture("a", core.SubjectBody, "$")}}
	for pad := core.MaxShownValue - 40; pad < core.MaxShownValue+10; pad++ {
		long := strings.Repeat("é", pad/2) + strings.Repeat("x", pad%2) + "straddling-secret" + strings.Repeat("é", 500)
		res := core.MaskResults(core.Resolved{Request: r, Secrets: []string{"straddling-secret"}}, core.Evaluate(r, restResult(`"`+long+`"`)))
		for _, shown := range []string{res.Checks[0].Got, res.Captures[0].Shown} {
			require.NotContains(t, shown, "strad", pad)
			require.LessOrEqual(t, len(shown), core.MaxShownValue)
			require.Greater(t, len(shown), core.MaxShownValue-3)
			require.True(t, utf8.ValidString(shown))
			require.True(t, strings.HasSuffix(shown, "…"))
		}
		require.Equal(t, long, res.Captures[0].Value)
	}
}

func TestMaskResultsMarksValuesHoldingASecret(t *testing.T) {
	long := strings.Repeat("v", 2*core.MaxShownValue)
	for name, tt := range map[string]struct {
		value  string
		secret bool // its capture says so
		want   bool
	}{
		"plain":                 {"abc", false, false},
		"marked":                {"abc", true, true},
		"with one in it":        {"key=s3cr3t", false, true},
		"long":                  {long, false, false},
		"with one past the cut": {long + "s3cr3t", false, true},
	} {
		c := capture("a", core.SubjectBody, "")
		c.Secret = tt.secret
		res := core.Result{Captures: []core.CaptureResult{{Capture: c, State: core.CheckPassed, Value: tt.value, Shown: tt.value}}}
		got := core.MaskResults(core.Resolved{Secrets: []string{"s3cr3t"}}, res).Captures[0]
		require.Equal(t, tt.want, got.HoldsSecret, name)
		require.Equal(t, tt.value, got.Value, name)
		require.False(t, res.Captures[0].HoldsSecret, "the result given is not changed")
	}
}
