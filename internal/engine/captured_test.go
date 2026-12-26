package engine_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func header(name, value string) core.Result {
	return core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Headers: []core.Pair{{Name: name, Value: value}}}}
}

// capturing makes, in two collections, a request that captures order_id from
// the header X-Id and one that uses it, with the environments staging and
// production.
func capturing(t *testing.T) (e *engine.Engine, fake *fakeSender, makes, uses, other store.Ref) {
	t.Helper()
	s := newStore(t)
	for _, name := range []string{"staging", "production"} {
		require.NoError(t, s.SaveEnvironment(core.Environment{Name: name}))
	}
	api := seed(t, s, core.Collection{})
	makes, uses = create(t, s, api, restReq("make", "http://x")), create(t, s, api, restReq("use", "http://x/{{order_id}}"))
	withChecks(t, s, makes, nil, []core.Capture{{Name: "order_id", From: core.SubjectHeader, Where: "X-Id", Enabled: true}})
	second, err := s.CreateCollection("second")
	require.NoError(t, err)
	other = create(t, s, second, restReq("use", "http://x/{{order_id}}"))
	fake = &fakeSender{res: header("X-Id", "ord-1")}
	return newRecorder(s, fake, nil), fake, makes, uses, other
}

// urlOf is the address a send of ref with env would use, or "" when a
// variable has no value.
func urlOf(t *testing.T, e *engine.Engine, ref store.Ref, env string) string {
	t.Helper()
	p, err := e.Prepare(engine.SendOptions{Ref: ref, Env: env})
	var missing *core.MissingVariablesError
	if errors.As(err, &missing) {
		return ""
	}
	require.NoError(t, err)
	return p.Resolved.Request.REST.URL
}

func sendWith(t *testing.T, e *engine.Engine, ref store.Ref, env string) core.Result {
	t.Helper()
	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref, Env: env})
	require.NoError(t, err)
	return res
}

func TestSendUsesCaptured(t *testing.T) {
	e, fake, makes, uses, other := capturing(t)
	sendWith(t, e, makes, "staging")
	require.Equal(t, "http://x/ord-1", urlOf(t, e, uses, "staging"))
	require.Empty(t, urlOf(t, e, uses, "production"), "another environment")
	require.Empty(t, urlOf(t, e, uses, ""), "no environment")
	require.Empty(t, urlOf(t, e, other, "staging"), "another collection")
	res, err := e.Resolver(uses, "staging")
	require.NoError(t, err)
	r, err := e.Store.LoadRequest(uses)
	require.NoError(t, err)
	require.Empty(t, res.Unresolved(r))

	fake.res = header("X-Id", "ord-2")
	sendWith(t, e, makes, "staging")
	sendWith(t, e, makes, "")
	require.Equal(t, "http://x/ord-2", urlOf(t, e, uses, "staging"), "the newest wins")
	require.Equal(t, "http://x/ord-2", urlOf(t, e, uses, ""))
	require.Empty(t, urlOf(t, &engine.Engine{Store: e.Store}, uses, "staging"), "nothing is on the disk")
}

func TestFailedCaptureKeepsTheOld(t *testing.T) {
	e, fake, makes, uses, _ := capturing(t)
	sendWith(t, e, makes, "")
	for _, res := range []core.Result{header("X-Other", "1"), {Kind: core.KindREST, Err: "refused"}} {
		fake.res = res
		require.False(t, sendWith(t, e, makes, "").Succeeded())
		require.Equal(t, "http://x/ord-1", urlOf(t, e, uses, ""))
	}
}

func TestStreamCaptures(t *testing.T) {
	e, ref := streamEngine(t, "Count", `{"n":3}`)
	withChecks(t, e.Store, ref, nil, []core.Capture{{Name: "n", From: core.SubjectMessage, Where: "$.number", Which: core.WhichLast, Enabled: true}})
	uses := create(t, e.Store, "api", restReq("use", "http://x/{{n}}"))
	_, sess, err := e.OpenStream(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	for ev := range sess.Events() {
		if ev.Done != nil {
			require.Equal(t, "http://x/3", urlOf(t, e, uses, ""), "there once its end is")
		}
	}
}

func TestCapturedSecretIsMasked(t *testing.T) {
	e, fake, makes, uses, _ := capturing(t)
	withChecks(t, e.Store, makes, nil, []core.Capture{{Name: "order_id", From: core.SubjectHeader, Where: "X-Id", Secret: true, Enabled: true}})
	fake.res = header("X-Id", "s3cr3t-id")
	sendWith(t, e, makes, "staging")
	fake.res = core.Result{Kind: core.KindREST, Err: "dial x/s3cr3t-id"}
	require.Equal(t, "dial x/***", sendWith(t, e, uses, "staging").Err)
	require.Equal(t, "http://x/s3cr3t-id", fake.got.REST.URL)
	require.NotContains(t, historyFile(t), "s3cr3t-id")
}

func TestForgetCaptured(t *testing.T) {
	for name, tt := range map[string]struct {
		forget               func(e *engine.Engine)
		staging, prod, other bool // still captured
	}{
		"an environment":                   {func(e *engine.Engine) { e.ForgetEnvironment("staging") }, false, true, false},
		"a variable of it":                 {func(e *engine.Engine) { e.ForgetEnvironment("staging", "order_id") }, false, true, false},
		"another variable of it":           {func(e *engine.Engine) { e.ForgetEnvironment("staging", "x") }, true, true, true},
		"a collection":                     {func(e *engine.Engine) { e.ForgetCollection("api") }, false, false, true},
		"a variable of a collection":       {func(e *engine.Engine) { e.ForgetCollection("api", "order_id") }, false, false, true},
		"another variable of a collection": {func(e *engine.Engine) { e.ForgetCollection("api", "x") }, true, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			e, _, makes, uses, other := capturing(t)
			second := create(t, e.Store, "second", restReq("make", "http://x"))
			withChecks(t, e.Store, second, nil, []core.Capture{{Name: "order_id", From: core.SubjectHeader, Where: "X-Id", Enabled: true}})
			sendWith(t, e, makes, "staging")
			sendWith(t, e, makes, "production")
			sendWith(t, e, second, "staging")
			tt.forget(e)
			require.Equal(t, tt.staging, urlOf(t, e, uses, "staging") != "")
			require.Equal(t, tt.prod, urlOf(t, e, uses, "production") != "")
			require.Equal(t, tt.other, urlOf(t, e, other, "staging") != "")
		})
	}
}

// TestCapturedValueHoldingASecretIsMasked captures, as an ordinary value, a
// link that holds a secret of the request. The next request does not use that
// secret itself, and the link must not take it to the history.
func TestCapturedValueHoldingASecretIsMasked(t *testing.T) {
	e, fake, makes, uses, _ := capturing(t)
	r, err := e.Store.LoadRequest(makes)
	require.NoError(t, err)
	r.Auth = core.Auth{Type: core.AuthBearer, Token: "s3cr3t-token"}
	require.NoError(t, e.Store.SaveRequest(makes, r))
	fake.res = header("X-Id", "next?key=s3cr3t-token")
	res := sendWith(t, e, makes, "staging")
	require.Equal(t, "next?key=***", res.Captures[0].Shown)
	require.True(t, res.Captures[0].HoldsSecret)
	fake.res = header("X-Id", "plain")
	sendWith(t, e, uses, "staging")
	require.Equal(t, "http://x/next?key=s3cr3t-token", fake.got.REST.URL)
	require.NotContains(t, historyFile(t), "s3cr3t-token")
}
