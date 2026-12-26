package engine_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
)

// TestSendUsesOneValue checks that a built-in variable is one value
// throughout a send, in the auth of the collection too, and another in the
// next.
func TestSendUsesOneValue(t *testing.T) {
	s := newStore(t)
	api := seed(t, s, core.Collection{Auth: core.Auth{Type: core.AuthAPIKey, HeaderName: "X-{{$uuid}}", HeaderValue: "key"}})
	r := restReq("make", "http://x/{{$uuid}}/{{$timestamp}}/{{$isoTimestamp}}")
	r.Auth = core.Auth{Type: core.AuthInherit}
	r.REST.Headers = []core.Pair{{Name: "X-Id", Value: "{{ $uuid }}", Enabled: true}}
	ref := create(t, s, api, r)
	withChecks(t, s, ref, []core.Check{{Subject: core.SubjectHeader, Where: "X-Id", Condition: core.CondEquals, Value: "{{$uuid}}", Enabled: true}}, nil)
	fake := &fakeSender{res: header("X-Id", "x")}
	e := newRecorder(s, fake, nil)
	e.Now = func() time.Time { return time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC) }

	prepare := func(vars map[string]string) (string, core.Request) {
		p, err := e.Prepare(engine.SendOptions{Ref: ref, Vars: vars})
		require.NoError(t, err)
		return p.Resolved.Request.REST.Headers[0].Value, p.Resolved.Request
	}
	id, got := prepare(nil)
	require.Len(t, id, 36)
	require.Equal(t, "http://x/"+id+"/1798365600/2026-12-27T10:00:00.000Z", got.REST.URL)
	require.Equal(t, core.Pair{Name: "X-" + id, Value: "key", Enabled: true}, got.REST.Headers[1])
	require.Equal(t, id, got.Expect[0].Value)

	next, _ := prepare(nil)
	require.NotEqual(t, id, next)
	fixed, _ := prepare(map[string]string{"$uuid": "mine"})
	require.Equal(t, "mine", fixed)

	_, res, err := e.Send(context.Background(), engine.SendOptions{Ref: ref})
	require.NoError(t, err)
	require.Equal(t, core.CheckFailed, res.Checks[0].State)
	require.Contains(t, historyFile(t), fake.got.REST.Headers[0].Value)

	known, err := e.Resolver(ref, "")
	require.NoError(t, err)
	require.Empty(t, known.Unresolved(r))
}
