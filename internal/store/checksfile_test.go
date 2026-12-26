package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

const checksHead = "version: 1\nname: a\nkind: rest\nrest:\n  method: GET\n  url: http://x\nauth:\n  type: none\n"

// loadChecks loads a request file ending in tail.
func loadChecks(t *testing.T, tail string) (core.Request, error) {
	t.Helper()
	s, root := openAt(t)
	seed(t, s)
	put(t, root, "collections/c/a.yaml", checksHead+tail)
	return s.LoadRequest("c/a")
}

// saveChecks saves r and returns what follows the rest of its file, and the
// request as loaded again.
func saveChecks(t *testing.T, r core.Request) (string, core.Request) {
	t.Helper()
	s, root := openAt(t)
	seed(t, s)
	require.NoError(t, s.SaveRequest("c/b", r))
	b, err := os.ReadFile(filepath.Join(root, "collections", "c", "b.yaml"))
	require.NoError(t, err)
	again, err := s.LoadRequest("c/b")
	require.NoError(t, err, string(b))
	_, tail, _ := strings.Cut(string(b), "auth:\n  type: none\n")
	return tail, again
}

const exampleChecks = `expect:
  - {status: 201}
  - {header: {name: Content-Type, contains: application/json}}
  - {body: {path: $.status, equals: pending}}
  - {body: {path: $.items, length: 2}}
  - {body: {contains: ord_}, enabled: false}
  - {duration: {less_than: 500ms}}
  - {status: {one_of: [200, 201]}}
  - {status: {not_equals: 500}}
  - {trailer: {name: t, matches: '[0-9]+'}}
  - {message: {path: $.a, which: every, exists: true}}
  - {message: {path: $.a, exists: false}}
  - {size: {greater_than: 2KiB}}
  - {messages: {equals: 3}}
  - {body: {path: $.a, type: number}}
  - {status: {unfinished: less_than}}
capture:
  - {name: order_id, from: body, path: $.id}
  - {name: session, from: header, header: X-Session, secret: true}
  - {name: t, from: trailer, trailer: X-T, enabled: false}
  - {name: m, from: message, path: $.id, which: last}
`

func TestChecksRoundTrip(t *testing.T) {
	r, err := loadChecks(t, exampleChecks)
	require.NoError(t, err)
	on := func(s core.Subject, where string, c core.Condition, v string) core.Check {
		return core.Check{Subject: s, Where: where, Condition: c, Value: v, Enabled: true}
	}
	disabled := on(core.SubjectBody, "", core.CondContains, "ord_")
	disabled.Enabled = false
	every := on(core.SubjectMessage, "$.a", core.CondExists, "")
	every.Which = core.WhichEvery
	require.Equal(t, []core.Check{
		on(core.SubjectStatus, "", core.CondEquals, "201"),
		on(core.SubjectHeader, "Content-Type", core.CondContains, "application/json"),
		on(core.SubjectBody, "$.status", core.CondEquals, "pending"),
		on(core.SubjectBody, "$.items", core.CondLength, "2"),
		disabled,
		on(core.SubjectDuration, "", core.CondLessThan, "500ms"),
		on(core.SubjectStatus, "", core.CondOneOf, "[200,201]"),
		on(core.SubjectStatus, "", core.CondNotEquals, "500"),
		on(core.SubjectTrailer, "t", core.CondMatches, "[0-9]+"),
		every,
		on(core.SubjectMessage, "$.a", core.CondNotExists, ""),
		on(core.SubjectSize, "", core.CondGreaterThan, "2KiB"),
		on(core.SubjectMessages, "", core.CondEquals, "3"),
		on(core.SubjectBody, "$.a", core.CondType, "number"),
		on(core.SubjectStatus, "", core.CondLessThan, ""),
	}, r.Expect)
	require.Equal(t, []core.Capture{
		{Name: "order_id", From: core.SubjectBody, Where: "$.id", Enabled: true},
		{Name: "session", From: core.SubjectHeader, Where: "X-Session", Secret: true, Enabled: true},
		{Name: "t", From: core.SubjectTrailer, Where: "X-T"},
		{Name: "m", From: core.SubjectMessage, Where: "$.id", Which: core.WhichLast, Enabled: true},
	}, r.Capture)

	tail, again := saveChecks(t, r)
	require.Equal(t, exampleChecks, tail)
	require.Equal(t, r, again)
}

func TestCheckValuesKeepTheirType(t *testing.T) {
	for in, want := range map[string]string{
		"5": "5", `"5"`: `"5"`, `"true"`: `"true"`, "True": "true", `"null"`: `"null"`, "null": "null", "~": "null", `""`: `""`, "5.0": "5.0",
		"12345678901234567890123": "12345678901234567890123", "2024-01-01": "2024-01-01", "😀": "😀", "1e5": "1e5",
		`[1, "a", "2", null, []]`: `[1,"a","2",null,[]]`, `{z: 1, "a b": {y: [true]}}`: `{"z":1,"a b":{"y":[true]}}`, "{}": "{}",
		`"a: b, #c"`: "a: b, #c", `"a\nb"`: "a\nb", "NOT_FOUND": "NOT_FOUND", `"[x"`: "[x", `"{{id}}"`: "{{id}}",
	} {
		r, err := loadChecks(t, "expect:\n  - {body: {path: $.a, equals: "+in+"}}\n")
		require.NoError(t, err, in)
		require.Equal(t, want, r.Expect[0].Value, in)
		tail, again := saveChecks(t, r)
		require.Equal(t, r, again, tail)
	}
}

func TestATypedValueIsSavedAsItsJSON(t *testing.T) {
	r, err := loadChecks(t, "expect:\n  - {status: 1}\n")
	require.NoError(t, err)
	r.Expect[0].Value = ` [ "😀" , 2 ] `
	tail, again := saveChecks(t, r)
	require.Equal(t, `["😀",2]`, again.Expect[0].Value, tail)
}

func TestUnfinishedChecks(t *testing.T) {
	for _, in := range []string{"{status: {unfinished: equals}}", "{status: {equals: }}", "{status: }"} {
		r, err := loadChecks(t, "expect:\n  - "+in+"\n")
		require.NoError(t, err, in)
		require.Equal(t, []core.Check{{Subject: core.SubjectStatus, Condition: core.CondEquals, Enabled: true}}, r.Expect, in)
		tail, again := saveChecks(t, r)
		require.Equal(t, "expect:\n  - {status: {unfinished: equals}}\n", tail)
		require.Equal(t, r, again)
	}
	r, err := loadChecks(t, "expect:\n  - {body: {matches: }}\n  - {body: {matches: \"\"}}\n")
	require.NoError(t, err)
	require.Equal(t, r.Expect[0], r.Expect[1])
	require.Empty(t, r.Expect[0].Value)
}

func TestBrokenChecks(t *testing.T) {
	cases := []struct{ entry, want string }{
		{"{statuss: 1}", `unknown subject "statuss"`},
		{"5", "must be a mapping, as in {status: 200}"},
		{"{}", "has no subject, as in {status: 200}"},
		{"{status: 1, size: {equals: 1}}", "has two subjects, status and size"},
		{"{status: 1, status: 2}", `"status" is given twice`},
		{"{[a]: 1}", "has a field whose name is not text"},
		{"{status: [1]}", "status takes a value or a condition"},
		{"{body: hello}", "body takes a condition, as in {contains: text}"},
		{"{status: {equal: 1}}", `unknown condition "equal"`},
		{"{status: {}}", "has no condition, as in {equals: 1}"},
		{"{status: {equals: 1, less_than: 3}}", "has two conditions, equals and less_than"},
		{"{status: {equals: 1, equals: 3}}", `"equals" is given twice`},
		{"{status: {name: a, equals: 1}}", `unknown condition "name"`},
		{"{body: {which: last, equals: 1}}", `unknown condition "which"`},
		{"{message: {which: second, equals: 1}}", "which must be first, last, any or every"},
		{"{header: {name: [a], equals: 1}}", "name must be text"},
		{"{status: {exists: maybe}}", "exists must be true or false"},
		{"{status: {unfinished: maybe}}", "unfinished must name a condition"},
		{"{status: {unfinished: exists}}", "unfinished must name a condition"},
		{"{status: 1, enabled: 3}", "enabled must be true or false"},
		{"{status: {matches: [a]}}", "matches must be text"},
		{"{status: {equals: 0x10}}", "numbers are written as JSON writes them, as in 16, 0.5 or 1000"},
		{"{status: {one_of: [1_000]}}", "numbers are written as JSON writes them, as in 16, 0.5 or 1000"},
		{"{status: {equals: {a: +5}}}", "numbers are written as JSON writes them, as in 16, 0.5 or 1000"},
		{"{status: {equals: {a: 1, a: 2}}}", `"a" is given twice`},
		{"{status: {equals: &a 1}, enabled: *a}", "aliases cannot be used here"},
		{"{status: {equals: &a [*a]}}", "aliases cannot be used here"},
	}
	for _, c := range cases {
		_, err := loadChecks(t, "expect:\n  - {status: 200}\n  - "+c.entry+"\n")
		var fe *store.FileError
		require.ErrorAs(t, err, &fe, c.entry)
		require.EqualError(t, fe.Err, "expect, entry 2: "+c.want, c.entry)
	}
}

func TestBrokenCaptures(t *testing.T) {
	cases := []struct{ entry, want string }{
		{"5", "must be a mapping, as in {name: id, from: body, path: $.id}"},
		{"{name: a}", "from must be body, header, trailer or message"},
		{"{name: a, from: status}", "from must be body, header, trailer or message"},
		{"{name: a, from: body, pth: 1}", `unknown field "pth"`},
		{"{name: a, from: body, header: x}", `unknown field "header"`},
		{"{name: a, from: body, which: last}", `unknown field "which"`},
		{"{name: a, from: message, which: any}", "which must be first or last"},
		{"{name: [a], from: body}", "name must be text"},
		{"{name: a, from: body, secret: x}", "secret must be true or false"},
		{"{name: a, from: body, enabled: x}", "enabled must be true or false"},
		{"{name: a, name: b}", `"name" is given twice`},
	}
	for _, c := range cases {
		_, err := loadChecks(t, "capture:\n  - "+c.entry+"\n")
		var fe *store.FileError
		require.ErrorAs(t, err, &fe, c.entry)
		require.EqualError(t, fe.Err, "capture, entry 1: "+c.want, c.entry)
	}
}

// TestBrokenChecksNeverRepeatAValue holds the rule every file error keeps:
// a value may be a secret.
func TestBrokenChecksNeverRepeatAValue(t *testing.T) {
	for _, entry := range []string{"{status: [sk-live]}", "{body: sk-live}", "{status: {exists: sk-live}}", "{message: {which: sk-live, exists: true}}",
		"{status: {unfinished: sk-live}}", "{status: 1, enabled: sk-live}"} {
		_, err := loadChecks(t, "expect:\n  - "+entry+"\n")
		require.Error(t, err)
		require.NotContains(t, err.Error(), "sk-live")
	}
}
