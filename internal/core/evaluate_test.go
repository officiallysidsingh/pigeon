package core_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func restResult(body string) core.Result {
	return core.Result{Kind: core.KindREST, Duration: 48*time.Millisecond + 300*time.Microsecond, REST: &core.RESTResult{
		Status: 201, Body: []byte(body), Size: 2049,
		Headers: []core.Pair{{Name: "Content-Type", Value: "text/html"}, {Name: "X-N", Value: "5"}, {Name: "x-n", Value: "6"}}}}
}

func grpcResult(messages ...string) core.Result {
	g := &core.GRPCResult{Code: "NOT_FOUND", Headers: []core.Pair{{Name: "h", Value: "1"}}, Trailers: []core.Pair{{Name: "tr", Value: "x"}}}
	g.Messages = []core.StreamMessage{{Direction: core.DirectionSent, JSON: `{"sent":true}`}}
	for _, m := range messages {
		g.Messages = append(g.Messages, core.StreamMessage{Direction: core.DirectionReceived, JSON: m})
	}
	return core.Result{Kind: core.KindGRPC, GRPC: g}
}

// one evaluates a single check against res.
func one(t *testing.T, c core.Check, res core.Result) core.CheckResult {
	t.Helper()
	out := core.Evaluate(core.Request{Kind: res.Kind, Expect: []core.Check{c}}, res).Checks
	require.Len(t, out, 1)
	require.Equal(t, c, out[0].Check)
	return out[0]
}

const doc = `{"s":"shipped","n":5,"f":2.50,"t":true,"z":null,"l":[1,"a",{"k":1}],"o":{"b":1,"a":"é"},"num":"5","id":1234567890123456789,"e":""}`

func TestConditions(t *testing.T) {
	const eq, ne, has, re, yes, no, of, lt, gt, length, typ = core.CondEquals, core.CondNotEquals, core.CondContains, core.CondMatches, core.CondExists,
		core.CondNotExists, core.CondOneOf, core.CondLessThan, core.CondGreaterThan, core.CondLength, core.CondType
	cases := []struct {
		path   string
		cond   core.Condition
		value  string
		reason string // "" passes
	}{
		{"$.s", eq, "shipped", ""}, {"$.s", eq, "pending", `got "shipped"`},
		{"$.n", eq, "5.0", ""}, {"$.num", eq, "5", `expected 5 (number), got "5" (text)`}, {"$.n", eq, `"5"`, `expected "5" (text), got 5 (number)`},
		{"$.z", eq, "null", ""}, {"$.o", eq, `{"a":"é","b":1.0}`, ""}, {"$.id", eq, "1234567890123456788", "got 1234567890123456789"},
		{"$.e", eq, `""`, ""},
		{"$.s", ne, "pending", ""}, {"$.s", ne, "shipped", `got "shipped"`},
		{"$.s", has, "hip", ""}, {"$.s", has, "x", `got "shipped"`}, {"$.l", has, "a", ""}, {"$.l", has, `{"k":1}`, ""},
		{"$.l", has, `"1"`, `got [1,"a",{"k":1}]`}, {"$.n", has, "5", "contains works on text and lists, got 5"},
		{"$.s", re, "^sh.*d$", ""}, {"$.s", re, "[0-9]", `got "shipped"`}, {"$.n", re, "5", "matches works on text, got 5"},
		{"$.z", yes, "", ""}, {"$.none", yes, "", "nothing found"}, {"$.none", no, "", ""}, {"$.z", no, "", "got null"},
		{"$.s", of, `["a","shipped"]`, ""}, {"$.s", of, `["a"]`, `got "shipped"`},
		{"$.n", lt, "6", ""}, {"$.n", lt, "5", "got 5"}, {"$.n", gt, "4.9", ""}, {"$.n", gt, "5", "got 5"},
		{"$.num", lt, "6", `less than works on numbers, got "5"`}, {"$.t", gt, "6", "greater than works on numbers, got true"},
		{"$.l", length, "3", ""}, {"$.o.a", length, "1", ""}, {"$.o", length, "2", ""}, {"$.l", length, "4", "got 3"},
		{"$.n", length, "1", "length works on text, lists and objects, got 5"},
		{"$.s", typ, "string", ""}, {"$.n", typ, "number", ""}, {"$.t", typ, "boolean", ""}, {"$.o", typ, "object", ""}, {"$.l", typ, "array", ""},
		{"$.z", typ, "null", ""}, {"$.z", typ, "string", "got null"}, {"$.n", typ, "string", "got number"},
		{"$.l[*]", length, "3", ""},
	}
	for _, c := range cases {
		got := one(t, check(core.SubjectBody, c.path, c.cond, c.value), restResult(doc))
		name := fmt.Sprintf("%s %s %s", c.path, c.cond, c.value)
		require.Equal(t, c.reason, got.Explain(), name)
		require.Equal(t, c.reason == "", got.State == core.CheckPassed, name)
	}
	for _, c := range []core.Condition{eq, ne, has, re, yes, of, lt, gt, length, typ} {
		value := map[core.Condition]string{of: "[1]", typ: "null", yes: ""}
		v, special := value[c]
		if !special {
			v = "1"
		}
		got := one(t, check(core.SubjectBody, "$.none", c, v), restResult(doc))
		require.Equal(t, core.CheckFailed, got.State, c)
		require.Equal(t, "nothing found", got.Explain(), c)
	}
}

func TestReasonHoldsNoValue(t *testing.T) {
	for _, c := range []core.Condition{core.CondEquals, core.CondContains, core.CondMatches, core.CondNotExists, core.CondOneOf, core.CondLessThan, core.CondType, core.CondLength} {
		value := map[core.Condition]string{core.CondOneOf: `["wanted"]`, core.CondLessThan: "1", core.CondLength: "1", core.CondType: "null"}[c]
		if value == "" {
			value = "wanted"
		}
		got := one(t, check(core.SubjectBody, "$.s", c, value), restResult(doc))
		require.Equal(t, core.CheckFailed, got.State, c)
		require.NotContains(t, got.Reason, "shipped", c)
		require.NotContains(t, got.Reason, "wanted", c)
	}
}

func TestExplainIsOneLine(t *testing.T) {
	got := one(t, check(core.SubjectBody, "", core.CondEquals, "x"), restResult("a\nb\u009b\u202e"))
	require.Equal(t, `got "a\nb\u009b\u202e"`, got.Explain())
	require.Equal(t, `body $.a equals a\u000ab`, check(core.SubjectBody, "$.a", core.CondEquals, "a\nb").String())
}

func TestCheckString(t *testing.T) {
	last := onMessage(core.WhichLast, core.CondNotExists, "ignored")
	for want, c := range map[string]core.Check{
		"status equals 201": check(core.SubjectStatus, "", core.CondEquals, "201"), "header X-A does not equal 1": check(core.SubjectHeader, "X-A", core.CondNotEquals, "1"),
		"trailer t exists": check(core.SubjectTrailer, "t", core.CondExists, ""), "body contains x": check(core.SubjectBody, "", core.CondContains, "x"),
		"time less than 500ms": check(core.SubjectDuration, "", core.CondLessThan, "500ms"), "size one of [1,2]": check(core.SubjectSize, "", core.CondOneOf, "[1,2]"),
		"message count equals 3": check(core.SubjectMessages, "", core.CondEquals, "3"), "last message $.n does not exist": last,
		"first message $.n equals 1": onMessage("", core.CondEquals, "1"), "every message $.n equals 1": onMessage("every", core.CondEquals, "1"),
		"body $.a equals": check(core.SubjectBody, "$.a", core.CondEquals, ""),
	} {
		require.Equal(t, want, c.String())
	}
}

func TestSubjects(t *testing.T) {
	rest, grpc := restResult(doc), grpcResult(`{"a":1}`)
	cases := []struct {
		res    core.Result
		check  core.Check
		reason string
	}{
		{rest, check(core.SubjectStatus, "", core.CondEquals, "201"), ""},
		{rest, check(core.SubjectStatus, "", core.CondEquals, "200"), "got 201"},
		{rest, check(core.SubjectStatus, "", core.CondOneOf, "[200,201]"), ""},
		{grpc, check(core.SubjectStatus, "", core.CondEquals, "NOT_FOUND"), ""},
		{rest, check(core.SubjectHeader, "content-type", core.CondContains, "html"), ""},
		{rest, check(core.SubjectHeader, "X-N", core.CondEquals, "6"), ""},
		{rest, check(core.SubjectHeader, "X-N", core.CondEquals, "7"), `got "5"`},
		{rest, check(core.SubjectHeader, "X-N", core.CondNotExists, ""), `got "5"`},
		{rest, check(core.SubjectHeader, "X-None", core.CondNotExists, ""), ""},
		{rest, check(core.SubjectHeader, "X-N", core.CondOneOf, "[6]"), ""},
		{rest, check(core.SubjectHeader, "X-N", core.CondLessThan, "9"), `less than works on numbers, got "5"`},
		{grpc, check(core.SubjectHeader, "H", core.CondEquals, "1"), ""},
		{grpc, check(core.SubjectTrailer, "TR", core.CondEquals, "x"), ""},
		{rest, check(core.SubjectBody, "", core.CondContains, `"s":"shipped"`), ""},
		{restResult("5.0"), check(core.SubjectBody, "", core.CondEquals, "5.0"), ""},
		{restResult(`{"b":1, "a":2}`), check(core.SubjectBody, "", core.CondEquals, `{"b":1, "a":2}`), ""},
		{restResult(""), check(core.SubjectBody, "", core.CondNotExists, ""), ""},
		{restResult(""), check(core.SubjectBody, "", core.CondExists, ""), "nothing found"},
		{rest, check(core.SubjectDuration, "", core.CondLessThan, "500ms"), ""},
		{rest, check(core.SubjectDuration, "", core.CondLessThan, "48ms"), "got 48.3ms"},
		{rest, check(core.SubjectSize, "", core.CondGreaterThan, "2KiB"), ""},
		{rest, check(core.SubjectSize, "", core.CondEquals, "2KiB"), "got 2049 B"},
		{rest, check(core.SubjectSize, "", core.CondOneOf, "[1,2049]"), ""},
		{grpc, check(core.SubjectMessage, "$.a", core.CondEquals, "1"), ""},
		{grpc, check(core.SubjectMessages, "", core.CondEquals, "1"), ""},
	}
	for _, c := range cases {
		got := one(t, c.check, c.res)
		require.Equal(t, c.reason, got.Explain(), c.check)
		require.Equal(t, c.reason == "", got.State == core.CheckPassed, c.check)
	}
	require.Equal(t, "48ms", one(t, check(core.SubjectDuration, "", core.CondLessThan, "1s"), rest).Got)
	require.Equal(t, "2.0 KiB", one(t, check(core.SubjectSize, "", core.CondLessThan, "1MiB"), rest).Got)
	require.Equal(t, `"shipped"`, one(t, check(core.SubjectBody, "$.s", core.CondExists, ""), rest).Got)
	require.Equal(t, `"text/html"`, one(t, check(core.SubjectHeader, "content-type", core.CondExists, ""), rest).Got)
}

func TestAVariableIsComparedAsText(t *testing.T) {
	for _, c := range []struct {
		path  string
		cond  core.Condition
		value string
		pass  bool
	}{
		{"$.n", core.CondEquals, `"5"`, true}, {"$.num", core.CondEquals, `"5"`, true}, {"$.n", core.CondEquals, `"6"`, false},
		{"$.l", core.CondEquals, `["1","a",{"k":"1"}]`, true}, {"$.l", core.CondContains, `"1"`, true}, {"$.n", core.CondOneOf, `["5",6]`, true},
		{"$.n", core.CondNotEquals, `"5"`, false}, {"$.f", core.CondEquals, `["{{x}}",2.5]`, false}, {"$.f", core.CondOneOf, `["x",2.5]`, true},
		{"$.n", core.CondLessThan, `"6"`, true}, {"$.l", core.CondLength, `"3"`, true},
	} {
		k := check(core.SubjectBody, c.path, c.cond, c.value)
		k.AsText = true
		require.Equal(t, c.pass, one(t, k, restResult(doc)).State == core.CheckPassed, "%v", c)
	}
}

func TestNeverALuckyPass(t *testing.T) {
	cut := restResult(doc)
	cut.REST.Truncated = true
	cases := []struct {
		name   string
		res    core.Result
		check  core.Check
		reason string
	}{
		{"cut body", cut, check(core.SubjectBody, "$.none", core.CondNotExists, ""), "body too large to check"},
		{"cut text", cut, check(core.SubjectBody, "", core.CondContains, "s"), "body too large to check"},
		{"not JSON", restResult("<p>"), check(core.SubjectBody, "$.a", core.CondNotExists, ""), "the body is not JSON"},
		{"two values", restResult("1 2"), check(core.SubjectBody, "$", core.CondNotExists, ""), "the body is not JSON"},
		{"bad path", restResult(doc), check(core.SubjectBody, "none", core.CondNotExists, ""), "bad path: unexpected identifier at position 1"},
		{"bad pattern", restResult(doc), check(core.SubjectBody, "$.s", core.CondMatches, "("), "bad pattern: missing closing ): `(`"},
		{"no value", restResult(doc), check(core.SubjectStatus, "", core.CondNotEquals, ""), "no value"},
		{"trailer on REST", restResult(doc), check(core.SubjectTrailer, "x", core.CondNotExists, ""), "trailer works on gRPC requests only"},
		{"message on REST", restResult(doc), check(core.SubjectMessage, "$", core.CondNotExists, ""), "message works on gRPC requests only"},
		{"messages on REST", restResult(doc), check(core.SubjectMessages, "", core.CondEquals, "0"), "messages works on gRPC requests only"},
		{"body on gRPC", grpcResult(), check(core.SubjectBody, "$", core.CondNotExists, ""), "body works on REST requests only"},
		{"size on gRPC", grpcResult(), check(core.SubjectSize, "", core.CondLessThan, "1"), "size works on REST requests only"},
		{"no header name", restResult(doc), check(core.SubjectHeader, "", core.CondNotExists, ""), "no header name"},
		{"no trailer name", grpcResult(), check(core.SubjectTrailer, "", core.CondNotExists, ""), "no trailer name"},
		{"no path", grpcResult("{}"), check(core.SubjectMessage, "", core.CondNotExists, ""), "no path"},
		{"unknown type", restResult(doc), check(core.SubjectBody, "$.s", core.CondType, "text"), "type is string, number, boolean, object, array or null"},
		{"one of", restResult(doc), check(core.SubjectBody, "$.s", core.CondOneOf, "shipped"), "one of needs a list, as in [200, 201]"},
		{"less than", restResult(doc), check(core.SubjectBody, "$.n", core.CondLessThan, "ten"), "less than needs a number"},
		{"quoted", restResult(doc), check(core.SubjectBody, "$.n", core.CondLessThan, `"9"`), "less than needs a number"},
		{"length", restResult(doc), check(core.SubjectBody, "$.l", core.CondLength, "x"), "length needs a number"},
		{"bad time", restResult(doc), check(core.SubjectDuration, "", core.CondNotEquals, "5"), "write a time as 500ms or 2s"},
		{"negative time", restResult(doc), check(core.SubjectDuration, "", core.CondGreaterThan, "-5s"), "write a time as 500ms or 2s"},
		{"bad size", restResult(doc), check(core.SubjectSize, "", core.CondOneOf, "[1,x]"), "one of needs a list, as in [200, 201]"},
		{"bad size in a list", restResult(doc), check(core.SubjectSize, "", core.CondOneOf, `[1,"x"]`), "write a size as 2048, 2KiB or 1.5MiB"},
		{"time contains", restResult(doc), check(core.SubjectDuration, "", core.CondContains, "4"), "contains does not work on duration"},
		{"size type", restResult(doc), check(core.SubjectSize, "", core.CondType, "number"), "type does not work on size"},
		{"unknown subject", restResult(doc), check("colour", "", core.CondExists, ""), `unknown subject "colour"`},
		{"unknown condition", restResult(doc), check(core.SubjectStatus, "", "near", "1"), `unknown condition "near"`},
		{"no response", core.Result{Kind: core.KindREST}, check(core.SubjectStatus, "", core.CondNotExists, ""), "no response"},
		{"no gRPC response", core.Result{Kind: core.KindGRPC}, check(core.SubjectHeader, "x", core.CondNotExists, ""), "no response"},
	}
	for _, c := range cases {
		got := one(t, c.check, c.res)
		require.Equal(t, core.CheckFailed, got.State, c.name)
		require.Equal(t, c.reason, got.Reason, c.name)
	}
	require.Empty(t, check(core.SubjectStatus, "", core.CondEquals, "200").Problem(core.KindREST))
	require.Equal(t, "no value", check(core.SubjectStatus, "", core.CondEquals, "").Problem(core.KindREST))
}

func TestNotChecked(t *testing.T) {
	c := check(core.SubjectStatus, "", core.CondNotExists, "")
	got := core.Evaluate(core.Request{Kind: core.KindREST, Expect: []core.Check{c, off(c), check(core.SubjectStatus, "", core.CondEquals, "")}},
		core.Result{Kind: core.KindREST, Err: "refused", REST: &core.RESTResult{Status: 200}}).Checks
	require.Equal(t, []core.CheckResult{{Check: c, State: core.CheckNotChecked},
		{Check: check(core.SubjectStatus, "", core.CondEquals, ""), State: core.CheckNotChecked}}, got, "one off is left out")
	require.Equal(t, restResult(""), core.Evaluate(core.NewREST("r"), restResult("")))
}

func onMessage(w core.Which, c core.Condition, value string) core.Check {
	k := check(core.SubjectMessage, "$.n", c, value)
	k.Which = w
	return k
}

func TestStreamChecks(t *testing.T) {
	none, single, three := []string(nil), []string{`{"n":1}`}, []string{`{"n":1}`, `{"n":2}`, `{"m":3}`}
	cases := []struct {
		messages []string
		check    core.Check
		reason   string
	}{
		{none, onMessage("", core.CondEquals, "1"), "no message received"}, {none, onMessage("first", core.CondNotExists, ""), ""},
		{none, onMessage("last", core.CondExists, ""), "no message received"}, {none, onMessage("any", core.CondExists, ""), "no message received"},
		{none, onMessage("every", core.CondNotExists, ""), "no message received"}, {none, onMessage("every", core.CondEquals, "1"), "no message received"},
		{none, check(core.SubjectMessages, "", core.CondEquals, "0"), ""},
		{single, onMessage("", core.CondEquals, "1"), ""}, {single, onMessage("last", core.CondEquals, "1"), ""},
		{single, onMessage("any", core.CondEquals, "1"), ""}, {single, onMessage("every", core.CondEquals, "1"), ""},
		{three, onMessage("first", core.CondEquals, "1"), ""}, {three, onMessage("first", core.CondEquals, "2"), "got 1"},
		{three, onMessage("last", core.CondNotExists, ""), ""}, {three, onMessage("last", core.CondEquals, "1"), "nothing found"},
		{three, onMessage("any", core.CondEquals, "2"), ""}, {three, onMessage("any", core.CondEquals, "9"), "no message passes; in the last, nothing found"},
		{three, onMessage("every", core.CondLessThan, "2"), "message 2: got 2"}, {three, onMessage("every", core.CondExists, ""), "message 3: nothing found"},
		{three, check(core.SubjectMessages, "", core.CondEquals, "3"), ""},
		{[]string{"{"}, onMessage("", core.CondNotExists, ""), "the message is not JSON"},
	}
	for _, c := range cases {
		got := one(t, c.check, grpcResult(c.messages...))
		require.Equal(t, c.reason, got.Explain(), "%v %v", c.messages, c.check)
		require.Equal(t, c.reason == "", got.State == core.CheckPassed)
	}
}

func TestStreamChecksSeeEveryMessage(t *testing.T) {
	e := core.NewEvaluator(core.Request{Kind: core.KindGRPC, Expect: []core.Check{
		onMessage("every", core.CondEquals, "1"), onMessage("any", core.CondEquals, "0"), onMessage("first", core.CondEquals, "0"),
		check(core.SubjectMessages, "", core.CondEquals, "10500")}})
	e.Message(`{"n":0}`)
	for range 10499 {
		e.Message(`{"n":1}`)
	}
	res := grpcResult() // what is kept of the stream does not hold them
	var states []string
	for _, r := range e.Finish(res).Checks {
		states = append(states, string(r.State))
	}
	require.Equal(t, "failed passed passed passed", strings.Join(states, " "))
}

// TestADeepResponseIsRefused guards memory: the places a path finds are kept
// to put them in order, and those in thousands of nested lists would take
// gigabytes.
func TestADeepResponseIsRefused(t *testing.T) {
	nest := func(n int) string { return strings.Repeat("[", n) + strings.Repeat("]", n) }
	deep := restResult(nest(9000))
	got := one(t, check(core.SubjectBody, "$..*", core.CondNotExists, ""), deep)
	require.Equal(t, "the body is nested too deeply for this path", got.Reason)
	require.Equal(t, core.CheckFailed, got.State)
	require.Equal(t, core.CheckPassed, one(t, check(core.SubjectBody, "$[0][0]", core.CondExists, ""), deep).State, "one place is no trouble")
	require.Equal(t, core.CheckPassed, one(t, check(core.SubjectBody, "$..*", core.CondExists, ""), restResult(nest(500))).State)
	many := restResult("[" + strings.TrimSuffix(strings.Repeat(`{"id":1,"a":[1,2]},`, 100000), ",") + "]")
	require.Equal(t, core.CheckPassed, one(t, check(core.SubjectBody, "$..id", core.CondLength, "100000"), many).State, "size alone is no trouble")
}

func TestAnotherTypeIsNamed(t *testing.T) {
	for path, want := range map[string]string{"$.s": `"shipped" (text)`, "$.n": "5 (number)", "$.t": "true (boolean)", "$.l": `[1,"a",{"k":1}] (list)`, "$.o": `{"a":"é","b":1} (object)`} {
		require.Equal(t, "expected null, got "+want, one(t, check(core.SubjectBody, path, core.CondEquals, "null"), restResult(doc)).Explain())
	}
}
