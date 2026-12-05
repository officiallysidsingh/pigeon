package engine_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

var recordedAt = time.Date(2026, 11, 29, 9, 30, 0, 0, time.UTC)

// secretRequest saves a request that sends the secret variable k and returns
// its ref.
func secretRequest(t *testing.T, s *store.Store) store.Ref {
	t.Helper()
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: "s3cr3t", Secret: true}}})
	r := restReq("get", "https://x/{{k}}")
	r.REST.Headers = []core.Pair{{Name: "X-Key", Value: "{{k}}", Enabled: true}}
	return create(t, s, col, r)
}

func echoResult() core.Result {
	return core.Result{Kind: core.KindREST, Duration: 5 * time.Millisecond,
		REST: &core.RESTResult{Status: 200, StatusText: "OK", Body: []byte("you sent s3cr3t"), Size: 15,
			Headers: []core.Pair{{Name: "X-Echo", Value: "s3cr3t", Enabled: true}}}}
}

func newRecorder(s *store.Store, fake *fakeSender, logs *bytes.Buffer) *engine.Engine {
	e := &engine.Engine{Store: s, REST: fake, Now: func() time.Time { return recordedAt },
		NewID: func() string { return "id-1" }}
	if logs != nil {
		e.Log = slog.New(slog.NewTextHandler(logs, nil))
	}
	return e
}

func TestEngineRecordsSend(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := newRecorder(s, &fakeSender{res: echoResult()}, nil)

	p, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref, Env: ""})
	require.NoError(t, err)
	require.Equal(t, ref, p.Ref)
	require.Equal(t, "you sent s3cr3t", string(res.REST.Body), "the live result is not redacted")

	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	h := got[0]
	require.Equal(t, "id-1", h.ID)
	require.True(t, recordedAt.Equal(h.At))
	require.Equal(t, "api/get", h.Ref)
	require.Equal(t, "https://x/{{k}}", h.Saved.REST.URL)
	require.Equal(t, "https://x/***", h.Sent.REST.URL)
	require.Equal(t, "***", h.Sent.REST.Headers[0].Value)
	require.Equal(t, "you sent ***", string(h.Result.REST.Body))
	require.Equal(t, "***", h.Result.REST.Headers[0].Value)
	require.Equal(t, 5*time.Millisecond, h.Result.Duration)
}

func TestEngineRecordsEnvironmentAndTransportFailure(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "dev"}))
	fake := &fakeSender{res: core.Result{Kind: core.KindREST, Err: "dial s3cr3t: refused"}}

	_, res, err := newRecorder(s, fake, nil).Send(context.Background(), engine.SendOptions{Ref: ref, Env: "dev"})
	require.NoError(t, err)
	require.Equal(t, "dial ***: refused", res.Err)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "dev", got[0].Environment)
	require.Equal(t, "dial ***: refused", got[0].Result.Err)
	require.Nil(t, got[0].Result.REST)
}

func TestEngineRecordsGRPCDiscoveryFailure(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "x:1"
	ref := create(t, s, col, g)
	e := &engine.Engine{Store: s, RPC: &failingDiscovery{}, Now: func() time.Time { return recordedAt }}

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "cannot discover", res.Err)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "cannot discover", got[0].Result.Err)
}

type failingDiscovery struct{ fakeCaller }

func (failingDiscovery) Discover(context.Context, core.GRPCSpec) (*rpc.Catalog, error) {
	return nil, errors.New("cannot discover")
}

// TestEngineDoesNotRecordARequestThatCouldNotBeBuilt: a request that was
// refused before it was sent (a method that is not a token, a URL for another
// scheme, a body that is not JSON) is not a call, so it is not in the history.
func TestEngineDoesNotRecordARequestThatCouldNotBeBuilt(t *testing.T) {
	for _, reason := range []core.Reason{core.ReasonInvalid, core.ReasonInvalidBody, core.ReasonScheme} {
		s := newStore(t)
		ref := secretRequest(t, s)
		fake := &fakeSender{res: core.Result{Kind: core.KindREST, Err: "refused before sending", Reason: reason}}
		e := newRecorder(s, fake, nil)
		_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
		require.NoError(t, err)
		require.Equal(t, reason, res.Reason)
		require.NoError(t, e.Record(engine.Prepared{Ref: ref}, res, nil))
		got, err := s.History(0)
		require.NoError(t, err)
		require.Empty(t, got, reason)
	}
}

// TestEngineRecordsTheMethodAsSent: the request sent and the history say
// PURGE for a method saved as " purge "; the saved request keeps its text.
func TestEngineRecordsTheMethodAsSent(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{})
	r := restReq("m", "https://x/")
	r.REST.Method = " purge "
	ref := create(t, s, col, r)
	fake := &fakeSender{res: echoResult()}
	_, _, err := newRecorder(s, fake, nil).Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "PURGE", fake.got.REST.Method)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "PURGE", got[0].Sent.REST.Method)
	require.Equal(t, " purge ", got[0].Saved.REST.Method)
}

func TestEngineNoHistory(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := newRecorder(s, &fakeSender{res: echoResult()}, nil)

	_, _, err := e.Send(context.Background(), engine.SendOptions{Ref: ref, NoHistory: true})
	require.NoError(t, err)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestEngineDoesNotRecordWhatWasNotSent(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := newRecorder(s, &fakeSender{res: echoResult()}, nil)
	_, _, err := e.Send(context.Background(), engine.SendOptions{Ref: ref, Env: "missing"})
	require.Error(t, err)
	_, _, err = e.Send(context.Background(), engine.SendOptions{Ref: "api/nope"})
	require.Error(t, err)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestEngineRecordFailureDoesNotFailSend(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	var logs bytes.Buffer
	e := newRecorder(s, &fakeSender{res: echoResult()}, &logs)

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, 200, res.REST.Status)
	require.Contains(t, logs.String(), "level=WARN")
	require.Contains(t, logs.String(), "ref=api/get")
	require.Contains(t, logs.String(), "err=")
	require.NotContains(t, logs.String(), "s3cr3t")
}

func TestRecordPutsStreamMessagesInTheEntry(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := newRecorder(s, &fakeSender{}, nil)
	p, err := e.Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)

	live := core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{Code: "OK",
		Messages: []core.StreamMessage{{JSON: "own"}}}}
	msgs := []core.StreamMessage{{Direction: core.DirectionReceived, At: recordedAt, JSON: `{"k":"s3cr3t"}`}}
	require.NoError(t, e.Record(p, live, msgs))
	require.Equal(t, "own", live.GRPC.Messages[0].JSON, "the result is not changed")
	require.Equal(t, `{"k":"s3cr3t"}`, msgs[0].JSON)

	// A stream that ended without a status keeps its messages too.
	require.NoError(t, e.Record(p, core.Result{Kind: core.KindGRPC, Err: "cancelled"}, msgs))
	// A unary result keeps its own messages.
	require.NoError(t, e.Record(p, live, nil))

	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, "own", got[0].Result.GRPC.Messages[0].JSON)
	require.Equal(t, `{"k":"***"}`, got[1].Result.GRPC.Messages[0].JSON)
	require.Equal(t, "cancelled", got[1].Result.Err)
	require.Equal(t, `{"k":"***"}`, got[2].Result.GRPC.Messages[0].JSON)
	require.Equal(t, "OK", got[2].Result.GRPC.Code)
	require.Equal(t, "api/get", got[2].Ref)
}

func TestRecordReturnsTheError(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := newRecorder(s, &fakeSender{}, nil)
	p, err := e.Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	require.Error(t, e.Record(p, echoResult(), nil))
}

func TestRecordUsesTheClockAndRandomIDByDefault(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := &engine.Engine{Store: s, REST: &fakeSender{res: echoResult()}}
	before := time.Now()
	_, _, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	_, _, err = e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.False(t, got[0].At.Before(before.Add(-time.Second)))
	require.Regexp(t, regexp.MustCompile(`^[0-9a-f]{32}$`), got[0].ID)
	require.NotEqual(t, got[0].ID, got[1].ID)
}

func TestRandomID(t *testing.T) {
	at := time.Date(2026, 11, 29, 9, 30, 0, 5, time.UTC)
	require.Equal(t, strings.Repeat("61", 16), engine.RandomID(strings.NewReader(strings.Repeat("a", 16)), at))
	id := engine.RandomID(iotest.ErrReader(errors.New("no entropy")), at)
	require.Equal(t, fmt.Sprintf("t%x", at.UnixNano()), id, "timestamp based")
}

func TestRecordDatesAResultWithoutStart(t *testing.T) {
	s := newStore(t)
	ref := secretRequest(t, s)
	e := newRecorder(s, &fakeSender{}, nil)
	p, err := e.Prepare(engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	started := recordedAt.Add(-time.Hour)

	live := core.Result{Kind: core.KindGRPC, Err: "no route"}
	require.NoError(t, e.Record(p, live, nil))
	require.NoError(t, e.Record(p, core.Result{Kind: core.KindGRPC, Started: started}, nil))
	require.True(t, live.Started.IsZero(), "the result is not changed")

	got, err := s.History(0)
	require.NoError(t, err)
	require.True(t, started.Equal(got[0].Result.Started))
	require.True(t, recordedAt.Equal(got[1].Result.Started))
}

func TestPruneHistory(t *testing.T) {
	s := newStore(t)
	put(t, "history/2026-10-01.jsonl", "{}\n")
	put(t, "history/2026-11-20.jsonl", "{}\n")
	e := newRecorder(s, nil, nil)

	e.PruneHistory()
	require.NoFileExists(t, filepath.Join(root, "history", "2026-10-01.jsonl"), "older than the default 30 days")
	require.FileExists(t, filepath.Join(root, "history", "2026-11-20.jsonl"))

	require.NoError(t, s.SaveConfig(store.Config{HistoryDays: 5}))
	e.PruneHistory()
	require.NoFileExists(t, filepath.Join(root, "history", "2026-11-20.jsonl"))
}

func TestPruneHistoryFailuresAreLogged(t *testing.T) {
	s := newStore(t)
	var logs bytes.Buffer
	e := newRecorder(s, nil, &logs)

	put(t, "config.yaml", "not: [valid")
	e.PruneHistory()
	require.Contains(t, logs.String(), "level=WARN")
	require.Contains(t, logs.String(), "config.yaml")

	logs.Reset()
	require.NoError(t, os.Remove(filepath.Join(root, "config.yaml")))
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	put(t, "history", "x")
	e.PruneHistory()
	require.Contains(t, logs.String(), "level=WARN")
}

// trickySecret has characters that JSON escapes and a non-ASCII one.
const trickySecret = `p"a\s<s&wörd`

func TestHistoryFileNeverContainsUsedSecret(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: trickySecret, Secret: true}}})
	r := restReq("get", "https://x/{{k}}")
	r.REST.Headers = []core.Pair{{Name: "X-Key", Value: "{{k}}", Enabled: true}}
	r.Auth = core.Auth{Type: core.AuthBearer, Token: trickySecret}
	rest := create(t, s, col, r)
	g := core.NewGRPC("rpc")
	g.GRPC.Target, g.GRPC.Service, g.GRPC.Method = "x:1", "pkg.Svc", "Get"
	g.GRPC.Message = `{"id":"{{k}}"}`
	g.GRPC.Metadata = []core.Pair{{Name: "x-key", Value: "{{k}}", Enabled: true}}
	rpcRef := create(t, s, col, g)

	sec := []byte(trickySecret)
	binary := append(append([]byte{0xff, 0xfe}, sec...), 0x80)
	resp := echoResult()
	resp.REST.Headers = []core.Pair{{Name: "X-Echo", Value: trickySecret, Enabled: true}}
	resp.REST.Body = []byte(`{"echo":` + jsonString(t, trickySecret) + `}`)
	fake := &fakeSender{res: resp}
	caller := &fakeCaller{res: core.Result{Kind: core.KindGRPC, GRPC: &core.GRPCResult{
		Code: "NOT_FOUND", Message: "no " + trickySecret, Details: []string{`{"d":` + jsonString(t, trickySecret) + `}`},
		Headers:  []core.Pair{{Name: "h", Value: trickySecret}},
		Trailers: []core.Pair{{Name: "t-bin", Value: base64.StdEncoding.EncodeToString(append([]byte{0xff}, sec...))}},
		Messages: []core.StreamMessage{{Direction: core.DirectionReceived, JSON: `{"m":` + jsonString(t, trickySecret) + `}`}},
	}}}
	e := newRecorder(s, fake, nil)
	e.RPC = caller

	_, _, err := e.Send(context.Background(), engine.SendOptions{Ref: rest})
	require.NoError(t, err)
	fake.res.REST = &core.RESTResult{Status: 200, Body: binary, Headers: resp.REST.Headers}
	_, _, err = e.Send(context.Background(), engine.SendOptions{Ref: rest})
	require.NoError(t, err)
	_, _, err = e.Send(context.Background(), engine.SendOptions{Ref: rpcRef})
	require.NoError(t, err)
	p, err := e.Prepare(engine.SendOptions{Ref: rpcRef})
	require.NoError(t, err)
	require.NoError(t, e.Record(p, caller.res, []core.StreamMessage{{JSON: `{"s":` + jsonString(t, trickySecret) + `}`}}))

	files, err := filepath.Glob(filepath.Join(root, "history", "*.jsonl"))
	require.NoError(t, err)
	var all []byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		all = append(all, b...)
	}
	require.Equal(t, 4, bytes.Count(all, []byte("\n")))
	quoted, err := json.Marshal(trickySecret)
	require.NoError(t, err)
	forms := map[string]string{
		"raw":     trickySecret,
		"escaped": string(quoted[1 : len(quoted)-1]),
		"base64":  base64.StdEncoding.EncodeToString(sec),
		"quoted":  strconv.Quote(trickySecret),
	}
	for name, form := range forms {
		require.NotContains(t, string(all), form, name)
	}
	require.Contains(t, string(all), "***")

	got, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, `{"echo":"***"}`, string(got[3].Result.REST.Body))
	require.Equal(t, `{"d":"***"}`, got[1].Result.GRPC.Details[0])
	require.Equal(t, `{"m":"***"}`, got[1].Result.GRPC.Messages[0].JSON)
	require.Equal(t, `{"s":"***"}`, got[0].Result.GRPC.Messages[0].JSON)
}

// jsonString is s as a JSON string literal.
func jsonString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	require.NoError(t, err)
	return string(b)
}

func TestEngineRecordsTheURLItUsed(t *testing.T) {
	s := newStore(t)
	ref := create(t, s, seed(t, s, core.Collection{}), restReq("get", "localhost:8080/health"))
	fake := &fakeSender{res: core.Result{Kind: core.KindREST, Err: "refused", Reason: core.ReasonRefused}}

	p, res, err := newRecorder(s, fake, nil).Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "http://localhost:8080/health", p.Resolved.Request.REST.URL)
	require.Equal(t, core.ReasonRefused, res.Reason)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, "localhost:8080/health", got[0].Saved.REST.URL)
	require.Equal(t, "http://localhost:8080/health", got[0].Sent.REST.URL)
	require.Equal(t, core.ReasonRefused, got[0].Result.Reason)
}

type unreachableDiscovery struct{ fakeCaller }

func (unreachableDiscovery) Discover(context.Context, core.GRPCSpec) (*rpc.Catalog, error) {
	return nil, core.WithReason(core.ReasonRefused, errors.New("connect to s3cr3t: connection refused"))
}

func TestEngineKeepsTheReasonOfADiscoveryFailure(t *testing.T) {
	s := newStore(t)
	col := seed(t, s, core.Collection{Variables: []core.Variable{{Name: "k", Value: "s3cr3t", Secret: true}}})
	g := core.NewGRPC("rpc")
	g.GRPC.Target = "{{k}}"
	ref := create(t, s, col, g)
	e := &engine.Engine{Store: s, RPC: &unreachableDiscovery{}, Now: func() time.Time { return recordedAt }}

	p, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, "connect to ***: connection refused", res.Err)
	require.Equal(t, core.ReasonRefused, res.Reason)
	_, err = e.Catalog(context.Background(), p)
	require.EqualError(t, err, "connect to ***: connection refused")
	require.Equal(t, core.ReasonRefused, core.ReasonOf(err))
}
