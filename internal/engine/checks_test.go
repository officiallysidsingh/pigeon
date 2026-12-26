package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// withChecks saves the request at ref with checks and captures added.
func withChecks(t *testing.T, s *store.Store, ref store.Ref, checks []core.Check, captures []core.Capture) {
	t.Helper()
	r, err := s.LoadRequest(ref)
	require.NoError(t, err)
	r.Expect, r.Capture = checks, captures
	require.NoError(t, s.SaveRequest(ref, r))
}

func check(s core.Subject, where string, c core.Condition, value string) core.Check {
	return core.Check{Subject: s, Where: where, Condition: c, Value: value, Enabled: true}
}

func historyFile(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(root, "history", "*.jsonl"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	b, err := os.ReadFile(files[0])
	require.NoError(t, err)
	return string(b)
}

func TestSendEvaluates(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	withChecks(t, s, ref, []core.Check{check(core.SubjectStatus, "", core.CondEquals, "200"), check(core.SubjectBody, "", core.CondEquals, "you sent nothing")},
		[]core.Capture{{Name: "echo", From: core.SubjectHeader, Where: "x-echo", Secret: true, Enabled: true}})
	e := newRecorder(s, &fakeSender{res: echoResult()}, nil)
	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, core.CheckPassed, res.Checks[0].State)
	require.Equal(t, `got "you sent ***"`, res.Checks[1].Explain())
	require.Equal(t, "s3cr3t", res.Captures[0].Value)
	require.False(t, res.Succeeded())
	entries, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, res.Checks, entries[0].Result.Checks)
	require.Equal(t, "***", entries[0].Result.Captures[0].Shown)
	require.NotContains(t, historyFile(t), "s3cr3t")
}

// TestStreamEvaluatesEveryMessage has more messages than a window keeps,
// with the first and the last the ones that matter.
func TestStreamEvaluatesEveryMessage(t *testing.T) {
	e, ref := streamEngine(t, "Count", `{"n":10002}`)
	every, last := check(core.SubjectMessage, "$.number", core.CondGreaterThan, "1"), core.Capture{Name: "n", From: core.SubjectMessage, Where: "$.number", Which: core.WhichLast, Enabled: true}
	every.Which = core.WhichEvery
	withChecks(t, e.Store, ref, []core.Check{every, check(core.SubjectMessages, "", core.CondEquals, "10002")}, []core.Capture{last})
	ctx, cancel := context.WithTimeout(context.Background(), guard)
	defer cancel()
	_, sess, err := e.OpenStream(ctx, engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	_, done := drain(t, sess)
	require.Empty(t, done.Err)
	require.Equal(t, "message 1: got 1", done.Checks[0].Explain())
	require.Equal(t, core.CheckPassed, done.Checks[1].State)
	require.Equal(t, "10002", done.Captures[0].Value)
}

func TestFailedCallIsNotChecked(t *testing.T) {
	checks := []core.Check{check(core.SubjectStatus, "", core.CondNotExists, "")}
	captures := []core.Capture{{Name: "a", From: core.SubjectHeader, Where: "x", Enabled: true}}
	want := func(res core.Result) {
		t.Helper()
		require.NotEmpty(t, res.Err)
		require.Len(t, res.Checks, 1)
		require.Equal(t, core.CheckNotChecked, res.Checks[0].State)
		require.Equal(t, core.CheckNotChecked, res.Captures[0].State)
		require.False(t, res.Succeeded())
	}
	s := newStore(t)
	ref := secretRequest(t, s)
	withChecks(t, s, ref, checks, captures)
	_, res, err := newRecorder(s, &fakeSender{res: core.Result{Kind: core.KindREST, Err: "refused"}}, nil).Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	want(res)

	s = newStore(t)
	g := core.NewGRPC("rpc")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "localhost:1", "pkg.Svc", "Get"
	ref = create(t, s, seed(t, s, core.Collection{}), g)
	withChecks(t, s, ref, checks, captures)
	e := &engine.Engine{Store: s, RPC: &failingDiscovery{}}
	_, res, err = e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	want(res)

	e, ref = streamEngine(t, "Count", `{"n":100,"intervalMs":50}`)
	withChecks(t, e.Store, ref, checks, captures)
	_, sess, err := e.OpenStream(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	time.AfterFunc(20*time.Millisecond, sess.Cancel)
	_, res = drain(t, sess)
	want(res)
}

func TestSendWithoutChecksRecordsNoResults(t *testing.T) {
	s := newStore(t)
	_, res, err := newRecorder(s, &fakeSender{res: echoResult()}, nil).Send(context.Background(), engine.SendOptions{Ref: secretRequest(t, s)})
	require.NoError(t, err)
	require.Nil(t, res.Checks)
	for _, field := range []string{"checks", "captures", "expect", `"capture"`} {
		require.False(t, strings.Contains(historyFile(t), field), field)
	}
}
