package cli_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/cli"
	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func check(s core.Subject, where string, c core.Condition, value string) core.Check {
	return core.Check{Subject: s, Where: where, Condition: c, Value: value, Enabled: true}
}

func statusIs(value string) core.Check { return check(core.SubjectStatus, "", core.CondEquals, value) }

func (h *harness) expect(ref store.Ref, checks []core.Check, captures ...core.Capture) {
	h.t.Helper()
	r, err := h.st.LoadRequest(ref)
	require.NoError(h.t, err)
	r.Expect, r.Capture = checks, captures
	require.NoError(h.t, h.st.SaveRequest(ref, r))
}

func TestRunChecks(t *testing.T) {
	id := core.Capture{Name: "order_id", From: core.SubjectBody, Where: "$.id", Enabled: true}
	token := core.Capture{Name: "t", From: core.SubjectBody, Where: "$.token", Secret: true, Enabled: true}
	body := `{"id":"ord_1","token":"tok-123","status":"shipped"}`
	pending := check(core.SubjectBody, "$.status", core.CondEquals, "pending")
	refused := core.Result{Kind: core.KindREST, Err: "refused"}
	for _, c := range []struct {
		name       string
		res        core.Result
		checks     []core.Check
		captures   []core.Capture
		code       int
		body, full string // standard error, full after the timing line
	}{
		{"passes on a 404", ok(404, "Not Found", body), []core.Check{statusIs("404")}, []core.Capture{id, token}, cli.ExitOK, "",
			"pigeon: check passed: status equals 404\npigeon: captured: order_id from body $.id: ord_1\npigeon: captured: t from body $.token: ***\n"},
		{"fails on a 200", ok(200, "OK", body), []core.Check{statusIs("200"), pending}, nil, cli.ExitFailed,
			"pigeon: check failed: body $.status equals pending: got \"shipped\"\n",
			"pigeon: check passed: status equals 200\npigeon: check failed: body $.status equals pending: got \"shipped\"\n"},
		{"capture fails", ok(200, "OK", "{}"), nil, []core.Capture{id}, cli.ExitFailed,
			"pigeon: capture failed: order_id from body $.id: nothing found\n", "pigeon: capture failed: order_id from body $.id: nothing found\n"},
		{"captures on a 404", ok(404, "Not Found", body), nil, []core.Capture{id}, cli.ExitFailed, "", "pigeon: captured: order_id from body $.id: ord_1\n"},
		{"refused", refused, []core.Check{pending}, []core.Capture{id}, cli.ExitTransport, "pigeon: refused\n",
			"pigeon: not checked: body $.status equals pending\npigeon: not captured: order_id from body $.id\npigeon: refused\n"},
	} {
		for _, mode := range []string{"body", "full", "json"} {
			plain := newHarness(t)
			plain.sender.res = c.res
			plain.run("run", "demo/get", "--var", "path=x", "-o", mode)
			h := newHarness(t)
			h.sender.res = c.res
			h.expect("demo/get", c.checks, c.captures...)
			require.Equal(t, c.code, h.run("run", "demo/get", "--var", "path=x", "-o", mode), "%s %s", c.name, mode)
			if mode == "json" {
				require.Empty(t, h.err.String(), c.name)
				require.Contains(t, h.out.String(), plain.out.String()[:plain.out.Len()-2]+`,"c`, "the object only gains fields")
				continue
			}
			require.Equal(t, plain.out.String(), h.out.String(), c.name)
			want := c.body
			if mode == "full" {
				want = c.full
				if c.res.Err == "" {
					want = plain.err.String() + want
				}
			}
			require.Equal(t, want, h.err.String(), "%s %s", c.name, mode)
		}
	}
}

func TestRunChecksJSON(t *testing.T) {
	h := newHarness(t)
	h.sender.res = ok(200, "OK", `{"n":"5","token":"tok-123"}`)
	h.expect("demo/get", []core.Check{check(core.SubjectBody, "$.n", core.CondEquals, "5")},
		core.Capture{Name: "n", From: core.SubjectBody, Where: "$.n", Enabled: true}, core.Capture{Name: "token", From: core.SubjectBody, Where: "$.token", Enabled: true},
		core.Capture{Name: "x", From: core.SubjectBody, Where: "$.x", Enabled: true})
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/get", "--var", "path=x", "-o", "json"))
	require.Contains(t, h.out.String(), `"error":"","checks":[{"subject":"body","where":"$.n","condition":"equals","value":"5","state":"failed","want":"5","got":"\"5\"","reason":""}],`+
		`"captures":[{"name":"n","state":"passed","value":"5","reason":""},{"name":"token","state":"passed","value":"***","secret":true,"reason":""},`+
		`{"name":"x","state":"failed","value":"","reason":"nothing found"}]}`)
}

func TestRunMasksChecks(t *testing.T) {
	for _, mode := range []string{"body", "full", "json"} {
		h := newHarness(t)
		col, err := h.st.LoadCollection("demo")
		require.NoError(t, err)
		col.Variables = []core.Variable{{Name: "s", Value: "hush-hush", Secret: true}}
		require.NoError(t, h.st.SaveCollection("demo", col))
		h.expect("demo/get", []core.Check{check(core.SubjectBody, "", core.CondEquals, "{{s}}")})
		require.Equal(t, cli.ExitFailed, h.run("run", "demo/get", "--var", "path=x", "-o", mode))
		require.NotContains(t, h.out.String()+h.err.String(), "hush")
		require.Contains(t, h.out.String()+h.err.String(), "***")
	}
}

func TestRunUnaryChecks(t *testing.T) {
	gone := core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "NOT_FOUND", Message: "gone"}}
	h := grpcHarness(t, gone)
	h.expect("demo/rpc", []core.Check{statusIs("NOT_FOUND")})
	require.Equal(t, cli.ExitOK, h.run("run", "demo/rpc"))
	require.Equal(t, "pigeon: NOT_FOUND: gone\n", h.err.String())
	require.Empty(t, h.out.String())

	h = grpcHarness(t, gone)
	h.expect("demo/rpc", []core.Check{statusIs("OK")})
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc"))
	require.Equal(t, "pigeon: NOT_FOUND: gone\npigeon: check failed: status equals OK: got NOT_FOUND\n", h.err.String())

	h = grpcHarness(t, gone)
	h.expect("demo/rpc", []core.Check{statusIs("OK")})
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/rpc", "-o", "json"))
	require.Contains(t, h.out.String(), `"checks":[{"subject":"status"`)
}

func TestRunStreamChecks(t *testing.T) {
	every := check(core.SubjectMessage, "$.number", core.CondLessThan, "3")
	every.Which = core.WhichEvery
	h := streamHarness(t, "Count", `{"n":3}`)
	h.expect("demo/count", []core.Check{every, statusIs("OK")})
	require.Equal(t, cli.ExitFailed, h.run("run", "demo/count"))
	require.Equal(t, "{\"number\":1}\n{\"number\":2}\n{\"number\":3}\n", h.out.String())
	require.Equal(t, "pigeon: check failed: every message $.number less than 3: message 3: got 3\n", h.err.String())

	h = streamHarness(t, "Count", `{"n":1}`)
	h.expect("demo/count", []core.Check{every})
	require.Equal(t, cli.ExitOK, h.run("run", "demo/count", "-o", "json"))
	require.Contains(t, h.out.String(), `"state":"passed","got":"1"`)
}

func TestRunRejectedLineWithChecks(t *testing.T) {
	for code, checks := range map[int][]core.Check{cli.ExitUsage: {statusIs("OK")}, cli.ExitFailed: {statusIs("NOT_FOUND")}} {
		h := streamHarness(t, "Collect", "")
		h.in = strings.NewReader("{\"text\":\"a\"}\n{bad\n")
		h.expect("demo/collect", checks)
		require.Equal(t, code, h.run("run", "demo/collect"))
	}
}
