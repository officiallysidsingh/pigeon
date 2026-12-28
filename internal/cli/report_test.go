package cli_test

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/rpc/rpctest"
)

// reports runs args with both reports and returns the exit code, the JUnit
// report and the JSON one, with the times that change replaced.
func (h *harness) reports(args ...string) (code int, junit, jsonText string) {
	h.t.Helper()
	dir := h.t.TempDir()
	x, j := filepath.Join(dir, "r.xml"), filepath.Join(dir, "r.json")
	code = h.run(append(args, "--report", "junit="+x, "--report", "json="+j)...)
	entries, err := os.ReadDir(dir)
	require.NoError(h.t, err)
	require.Len(h.t, entries, 2, "the reports and nothing else: %s", h.err.String())
	require.NoError(h.t, xml.Unmarshal([]byte(read(h.t, x)), new(struct{})))
	require.True(h.t, json.Valid([]byte(read(h.t, j))))
	return code, steady(read(h.t, x)), steady(read(h.t, j))
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

// steady is a report with its dates replaced, and the time the whole run
// took.
func steady(s string) string {
	s = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z?`).ReplaceAllString(s, "DATE")
	return regexp.MustCompile(`("started":"DATE","duration_ms":)\d+(,"cancelled")`).ReplaceAllString(s, "${1}0${2}")
}

// stopAt answers as server does, but the address that ends in "slow" cancels
// the run.
func stopAt(cancel func()) senderFunc {
	return func(ctx context.Context, r core.Request) core.Result {
		if strings.HasSuffix(r.REST.URL, "slow") {
			cancel()
			return core.Result{Kind: core.KindREST, Err: "cancelled", Reason: core.ReasonCanceled}
		}
		return server(ctx, r)
	}
}

func TestReports(t *testing.T) {
	h := runHarness(t, "a=http://x/a", "b=http://x/404", "c={{none}}", "down=http://x:81/down", "e=http://x/e")
	created := check(core.SubjectStatus, "", core.CondEquals, "201")
	h.expect("api/a", []core.Check{created}, core.Capture{Name: "s", From: core.SubjectBody, Where: "$.status", Enabled: true})
	h.expect("api/e", []core.Check{created, check(core.SubjectBody, "$.status", core.CondEquals, "<&\x01>")})
	require.NoError(t, h.st.SaveEnvironment(core.Environment{Name: "dev"}))
	code, junit, jsonText := h.reports("run", "api", "--env", "dev")
	require.Equal(t, cli.ExitFailed, code)
	require.Contains(t, h.out.String(), "5 requests: 1 passed, 4 failed", "the lines are printed too")
	require.Equal(t, `<?xml version="1.0" encoding="UTF-8"?>
<testsuites name="api" tests="5" failures="2" errors="2" skipped="0" time="0.144">
  <testsuite name="api" tests="5" failures="2" errors="2" skipped="0" time="0.144" timestamp="DATE">
    <properties>
      <property name="environment" value="dev"></property>
    </properties>
    <testcase name="api/a" classname="api" time="0.048"></testcase>
    <testcase name="api/b" classname="api" time="0.048">
      <failure message="status 404">status 404</failure>
    </testcase>
    <testcase name="api/c" classname="api" time="0.000">
      <error message="no value for {{none}}">no value for {{none}}</error>
    </testcase>
    <testcase name="api/down" classname="api" time="0.000">
      <error message="could not connect to x:81: connection refused">could not connect to x:81: connection refused</error>
    </testcase>
    <testcase name="api/e" classname="api" time="0.048">
      <failure message="check failed: body $.status equals &lt;&amp;\u0001&gt;: got &#34;shipped&#34;">check failed: body $.status equals &lt;&amp;\u0001&gt;: got &#34;shipped&#34;</failure>
    </testcase>
  </testsuite>
</testsuites>
`, junit)
	ok := `{"subject":"status","where":"","condition":"equals","value":"201","state":"passed","got":"201","reason":""}`
	require.Equal(t, `{"version":1,"run":"api","environment":"dev","started":"DATE","duration_ms":0,"cancelled":false,`+
		`"totals":{"requests":5,"passed":1,"failed":2,"errors":2,"skipped":0,"stopped":0,"not_run":0},"iterations":[{"iteration":1,"requests":[`+
		`{"ref":"api/a","kind":"rest","method":"GET","address":"http://x/a","status":201,"result":"passed","reason":"","started":"DATE","duration_ms":48,`+
		`"checks":[`+ok+`],"captures":[{"name":"s","state":"passed","value":"shipped","reason":""}]},`+
		`{"ref":"api/b","kind":"rest","method":"GET","address":"http://x/404","status":404,"result":"failed","reason":"status 404","started":"DATE","duration_ms":48},`+
		`{"ref":"api/c","kind":"rest","result":"error","reason":"no value for {{none}}","duration_ms":0},`+
		`{"ref":"api/down","kind":"rest","method":"GET","address":"http://x:81/down","result":"error","reason":"could not connect to x:81: connection refused","started":"DATE","duration_ms":0},`+
		`{"ref":"api/e","kind":"rest","method":"GET","address":"http://x/e","status":201,"result":"failed",`+
		`"reason":"check failed: body $.status equals <&\\u0001>: got \"shipped\"","started":"DATE","duration_ms":48,`+
		`"checks":[`+ok+`,{"subject":"body","where":"$.status","condition":"equals","value":"<&\u0001>","state":"failed","got":"\"shipped\"","reason":""}]}]}]}`+"\n", jsonText)
}

func TestReportsOfRowsAndIterations(t *testing.T) {
	h := runHarness(t, "a=http://x/{{p}}")
	rows := h.file("rows.csv", "p\na\nb\n")
	code, junit, jsonText := h.reports("run", "api", "--data", rows, "--iterations", "2")
	require.Equal(t, cli.ExitOK, code)
	require.Equal(t, []string{"api, iteration 1 of 2, row 1 of 2", "api, iteration 1 of 2, row 2 of 2", "api, iteration 2 of 2, row 1 of 2", "api, iteration 2 of 2, row 2 of 2"},
		suites(junit))
	require.Contains(t, jsonText, `{"iteration":2,"row":1,"requests":[`)
	require.NotContains(t, junit, "<properties>", "no environment")
}

// suites are the names of the suites of a JUnit report.
func suites(junit string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`<testsuite name="([^"]*)"`).FindAllStringSubmatch(junit, -1) {
		out = append(out, m[1])
	}
	return out
}

// TestReportsOfACancelledRun: what was stopped is an error, what was not
// reached is skipped, and iterations that never began are one entry.
func TestReportsOfACancelledRun(t *testing.T) {
	h := runHarness(t, "a=http://x/a", "b=http://x/slow", "c=http://x/c")
	for _, tt := range []struct {
		args   []string
		suites []string
	}{
		{nil, []string{"api"}},
		{[]string{"--iterations", "1000000000"}, []string{"api, iteration 1 of 1000000000", "api, 999999999 iterations not run"}},
		{[]string{"--data", h.file("r.csv", "p\n1\n2\n"), "--iterations", "2"}, []string{"api, iteration 1 of 2, row 1 of 2", "api, 3 rows not run"}},
		{[]string{"--iterations", "2"}, []string{"api, iteration 1 of 2", "api, 1 iteration not run"}},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		h.rest = stopAt(cancel)
		path := filepath.Join(t.TempDir(), "r.xml")
		h.out.Reset()
		require.Equal(t, cli.ExitTransport, cli.Execute(ctx, h.deps(), append([]string{"run", "api", "-o", "json", "--report", "junit=" + path}, tt.args...)))
		junit := read(t, path)
		require.Equal(t, tt.suites, suites(junit))
		require.Contains(t, junit, `<error message="cancelled">`)
		require.Equal(t, len(tt.suites), strings.Count(junit, "<skipped message=\"not run\">"), junit)
		var got struct {
			Cancelled  bool
			Totals     struct{ Requests, Passed, Stopped, NotRun int }
			Iterations []struct {
				Requests []struct{ Ref, Result, Address string }
			}
		}
		require.NoError(t, json.Unmarshal([]byte(strings.ReplaceAll(h.out.String(), "not_run", "NotRun")), &got))
		require.True(t, got.Cancelled)
		require.Equal(t, 1, got.Totals.Stopped)
		require.Equal(t, got.Totals.Requests, got.Totals.NotRun+2)
		require.Len(t, got.Iterations, 1)
		require.Len(t, got.Iterations[0].Requests, 3)
		require.Equal(t, "NotRun", got.Iterations[0].Requests[2].Result)
	}
}

// TestReportsOfARunCancelledBeforeItBegan: nothing ran, and it says so.
func TestReportsOfARunCancelledBeforeItBegan(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	path := filepath.Join(t.TempDir(), "r.xml")
	require.Equal(t, cli.ExitTransport, cli.Execute(ctx, h.deps(), []string{"run", "api", "--report", "junit=" + path}))
	require.Contains(t, read(t, path), `tests="1" failures="0" errors="0" skipped="1"`)
}

func TestReportsOfGRPC(t *testing.T) {
	target, dial := rpctest.Start(t, rpctest.WithReflection())
	h := runHarness(t)
	h.caller = &rpc.Client{Dial: dial}
	h.addMethod(target, "Fail", `{"code":5}`)
	h.addMethod(target, "Chat", "")
	_, junit, jsonText := h.reports("run", "api")
	require.Contains(t, junit, `<failure message="status NOT_FOUND">`)
	require.Contains(t, junit, `<skipped message="no messages to send">`)
	require.Contains(t, jsonText, `"kind":"grpc","address":"`+target+`/`+echoService+`/Fail","code":"NOT_FOUND","result":"failed"`)
	require.Contains(t, jsonText, `"result":"skipped","reason":"no messages to send"`)
}

func TestReportsHideSecrets(t *testing.T) {
	h := runHarness(t, "a=http://u:userpass@x/a?token=querytok&k={{key}}&r={{password}}", "b=http://x/404?k={{t}}", "c=http://{{key}}/down")
	h.expect("api/a", []core.Check{check(core.SubjectBody, "$.token", core.CondEquals, "{{key}}"), check(core.SubjectBody, "$.token", core.CondEquals, "{{password}}")},
		core.Capture{Name: "t", From: core.SubjectBody, Where: "$.token", Secret: true, Enabled: true},
		core.Capture{Name: "all", From: core.SubjectBody, Enabled: true})
	require.NoError(t, h.st.SaveEnvironment(core.Environment{Name: "dev", Variables: []core.Variable{{Name: "key", Value: "envsecret", Secret: true}}}))
	h.rest = senderFunc(func(ctx context.Context, r core.Request) core.Result {
		res := server(ctx, r)
		if res.REST != nil {
			res.REST.Headers = []core.Pair{{Name: "X-Loud", Value: "headervalue"}}
			res.REST.Body = append(res.REST.Body, strings.Repeat(" ", 10)...)
		}
		return res
	})
	code, junit, jsonText := h.reports("run", "api", "--env", "dev", "--data", h.file("r.csv", "password\nrowsecret\n"))
	require.Equal(t, cli.ExitFailed, code)
	for _, secret := range []string{"userpass", "querytok", "envsecret", "rowsecret", "tok-123", "headervalue"} {
		require.NotContains(t, junit, secret)
		require.NotContains(t, jsonText, secret)
	}
	require.Contains(t, jsonText, `"address":"http://u:***@x/a?token=***&k=***&r=***"`)
	require.Contains(t, jsonText, `{"name":"t","state":"passed","value":"***","secret":true,"reason":""}`)
}

// TestReportIsWritten replaces an old report, also when the run bails.
func TestReportIsWritten(t *testing.T) {
	h := runHarness(t, "a=http://x/404", "b=http://x/b")
	old := h.file("r.xml", "old")
	require.Equal(t, cli.ExitFailed, h.run("run", "api", "--bail", "--report", "junit="+old))
	require.Contains(t, read(t, old), `skipped="1"`)
	info, err := os.Stat(old)
	require.NoError(t, err)
	plain := filepath.Join(t.TempDir(), "plain")
	f, err := os.OpenFile(plain, os.O_CREATE|os.O_WRONLY, 0o666)
	require.NoError(t, err)
	require.NoError(t, f.Close())
	want, err := os.Stat(plain)
	require.NoError(t, err)
	require.Equal(t, want.Mode(), info.Mode(), "as private as any new file")

	link := filepath.Join(t.TempDir(), "link.xml")
	require.NoError(t, os.Symlink(old, link))
	require.NoError(t, os.WriteFile(old, []byte("old"), 0o600))
	h.run("run", "api", "--report", "junit="+link)
	require.Contains(t, read(t, old), "<testsuites", "the file a link names is replaced, not the link")
}

func TestReportRefusals(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	h.rest = senderFunc(func(context.Context, core.Request) core.Result {
		t.Error("sent")
		return core.Result{}
	})
	dir := t.TempDir()
	data := h.file("d.json", `[{"a":1}]`)
	link := filepath.Join(dir, "link.json")
	require.NoError(t, os.Symlink(data, link))
	for _, tt := range [][]string{
		{"invalid --report \"xml=a\": use junit=<path> or json=<path>", "xml=a"},
		{"invalid --report \"junit\": use junit=<path> or json=<path>", "junit"},
		{"invalid --report \"json=\": use junit=<path> or json=<path>", "json="},
		{"cannot write the report " + dir + ": not an ordinary file", "json=" + dir},
		{"cannot write the report " + dir + "/none/r.xml: no such file or directory", "junit=" + dir + "/none/r.xml"},
		{"the report " + dir + "/./r would replace another one", "junit=" + dir + "/r", "json=" + dir + "/./r"},
		{"the report " + data + " would replace the data file", "json=" + data},
		{"the report " + link + " would replace the data file", "json=" + link},
	} {
		args := []string{"run", "api", "--data", data}
		for _, r := range tt[1:] {
			args = append(args, "--report", r)
		}
		h.fails(cli.ExitUsage, tt[0], args...)
	}
	require.Equal(t, `[{"a":1}]`, read(t, data))
	left, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, left, 1, "the link, and nothing from trying")
}

// TestReportThatCannotBeWritten: the folder goes away during the run. All
// passed is then no success, and a failed run keeps its exit code.
func TestReportThatCannotBeWritten(t *testing.T) {
	for _, tt := range []struct {
		url  string
		want int
	}{{"http://x/a", cli.ExitUsage}, {"http://x/404", cli.ExitFailed}} {
		for _, spoil := range []func(path string) error{
			func(path string) error { return os.Remove(filepath.Dir(path)) },
			func(path string) error { return os.MkdirAll(filepath.Join(path, "in the way"), 0o700) },
		} {
			h := runHarness(t, "a="+tt.url)
			path := filepath.Join(t.TempDir(), "out", "r.json")
			require.NoError(t, os.Mkdir(filepath.Dir(path), 0o700))
			h.rest = senderFunc(func(ctx context.Context, r core.Request) core.Result {
				require.NoError(t, spoil(path))
				return server(ctx, r)
			})
			other := filepath.Join(t.TempDir(), "r.xml")
			require.Equal(t, tt.want, h.run("run", "api", "--report", "json="+path, "--report", "junit="+other))
			require.Contains(t, h.err.String(), "pigeon: cannot write the report "+path+": ")
			require.FileExists(t, other, "the other one is written all the same")
			left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*"))
			require.Empty(t, left)
		}
	}
}

func TestRunOutputJSON(t *testing.T) {
	h := runHarness(t, "a=http://x/a")
	for _, args := range [][]string{{"run", "api", "-o", "json"}, {"run", "api/a", "--delay", "1ms", "-o", "json"}} {
		h.out.Reset()
		require.Equal(t, cli.ExitOK, h.run(args...))
		d := json.NewDecoder(strings.NewReader(h.out.String()))
		var got struct {
			Version    int
			Run        string
			Started    time.Time
			Iterations []any
		}
		require.NoError(t, d.Decode(&got))
		require.False(t, d.More())
		require.Equal(t, 1, got.Version)
		require.Equal(t, args[1], got.Run)
		require.WithinDuration(t, time.Now(), got.Started, time.Minute)
		require.Len(t, got.Iterations, 1)
	}
	require.Empty(t, h.err.String())
	h.out.Reset()
	require.Equal(t, cli.ExitOK, h.run("run", "api/a", "-o", "json"))
	require.True(t, strings.HasPrefix(h.out.String(), `{"kind":"rest","status":201,`), "one send prints as before")
}
