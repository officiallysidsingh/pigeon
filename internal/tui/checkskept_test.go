package tui

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// TestEditingKeepsChecks edits and saves a request with checks, which the
// interface does not show yet, and copies it: neither loses them.
func TestEditingKeepsChecks(t *testing.T) {
	m, st := draftIn(t)
	r, err := st.LoadRequest("c/other")
	require.NoError(t, err)
	r.Expect = []core.Check{{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "201", Enabled: true}}
	r.Capture = []core.Capture{{Name: "id", From: core.SubjectBody, Where: "$.id"}}
	require.NoError(t, st.SaveRequest("c/other", r))

	m = press(t, selectRef(t, press(t, m, "shift+tab"), "c/other"), "enter")
	require.False(t, m.modified())
	e, _ := m.ed()
	m.setEd(e.change(func(r *core.Request) { r.REST.URL = "http://changed" }))
	require.True(t, m.modified())
	m = press(t, selectRef(t, m, "c/draft"), "enter")
	saved, err := st.LoadRequest("c/other")
	require.NoError(t, err)
	require.Equal(t, "http://changed", saved.REST.URL)
	require.Equal(t, r.Expect, saved.Expect)
	require.Equal(t, r.Capture, saved.Capture)

	m = press(t, selectRef(t, m, "c/other"), "c")
	copied, err := st.LoadRequest(m.sel)
	require.NoError(t, err)
	require.NotEqual(t, "c/other", string(m.sel))
	require.Equal(t, r.Expect, copied.Expect)
}

func TestCloneRequestCopiesChecks(t *testing.T) {
	r := core.NewREST("r")
	r.Expect, r.Capture = []core.Check{{Value: "1"}}, []core.Capture{{Name: "a"}}
	c := cloneRequest(r)
	c.Expect[0].Value, c.Capture[0].Name = "2", "b"
	require.Equal(t, "1", r.Expect[0].Value)
	require.Equal(t, "a", r.Capture[0].Name)
}

// TestEditingKeepsMessages: the interface does not show the messages of a
// client stream, and saving another change keeps them.
func TestEditingKeepsMessages(t *testing.T) {
	m, st := draftIn(t)
	r := core.NewGRPC("chat")
	r.GRPC.Target, r.GRPC.Messages = "h:1", []string{"{}", "{{a}}"}
	ref := store.Ref("c/other")
	require.NoError(t, st.SaveRequest(ref, r))
	m = press(t, selectRef(t, press(t, m, "shift+tab"), ref), "enter")
	require.False(t, m.modified())
	e, _ := m.ed()
	m.setEd(e.change(func(r *core.Request) { r.GRPC.Target = "h:2" }))
	m = press(t, selectRef(t, m, "c/draft"), "enter")
	saved, err := st.LoadRequest(ref)
	require.NoError(t, err)
	require.Equal(t, "h:2", saved.GRPC.Target)
	require.Equal(t, r.GRPC.Messages, saved.GRPC.Messages)

	c := cloneRequest(saved)
	c.GRPC.Messages[0] = "changed"
	require.Equal(t, "{}", saved.GRPC.Messages[0])
}
