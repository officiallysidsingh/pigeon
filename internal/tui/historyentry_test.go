package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// tokenEntry is the history entry of Create order sent with the bearer
// token {{token}}: saved with the reference, sent with the token redacted.
func tokenEntry() core.HistoryEntry {
	at := time.Date(2026, 11, 30, 14, 5, 0, 0, time.UTC)
	saved := restReq("Create order", "POST", "{{base_url}}/orders")
	saved.Auth = core.Auth{Type: core.AuthBearer, Token: "{{token}}"}
	sent := restReq("Create order", "POST", "https://api.test/orders")
	sent.Auth = core.Auth{Type: core.AuthBearer, Token: "***"}
	sent.REST.Headers = []core.Pair{{Name: "Authorization", Value: "Bearer ***", Enabled: true}}
	return core.HistoryEntry{ID: "1", At: at, Ref: "orders-api/create-order", Environment: "local", Saved: saved, Sent: sent,
		Result: core.Result{Kind: core.KindREST, Started: at, Duration: 12 * time.Millisecond, REST: &core.RESTResult{
			Status: 201, StatusText: "Created", Headers: []core.Pair{{Name: "Content-Type", Value: "application/json"}},
			Body: []byte(`{"token":"***"}`), Size: 15}}}
}

// viewing opens the history over f, then views its first entry.
func viewing(t *testing.T, f *fakeBackend) Model {
	t.Helper()
	m := press(t, wide(t, f), "H", "enter")
	require.NotNil(t, m.open)
	require.NotNil(t, m.open.hist)
	return m
}

func TestHistoryShowsRedactedValues(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	m := viewing(t, f)
	assert.Contains(t, requestTop(m), "History · Create order · 2026-11-30 14:05:00")
	pane := requestPane(m)
	assert.Contains(t, pane, "https://api.test/orders", "the request as it was sent")
	assert.NotContains(t, pane, "{{base_url}}")
	m = press(t, m, "tab", "]", "]")
	assert.Contains(t, requestPane(m), "Bearer ***")
	m = press(t, m, "]")
	assert.Contains(t, requestPane(m), "Token            ***", "stored values are shown as they are")
	assert.NotContains(t, requestPane(m), "••••")
	assert.Contains(t, responseTop(m), "201 Created")
	assert.Contains(t, strings.Join(responsePane(m), "\n"), `"token": "***"`)
	assert.NotContains(t, strings.Join(f.calls, " "), "Resolver", "a sent request has no variables to look up")
}

func TestHistoryEntryIsReadOnly(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	m := press(t, viewing(t, f), "tab")
	before := m.open.ed.work
	for _, keys := range [][]string{{"enter"}, {"down", "enter"}, {"down", "down", "space"}, {"down", "down", "right"},
		{"]", "down", "down", "a"}, {"]", "]", "down", "down", "x"}, {"]", "]", "down", "down", "enter"},
		{"down", "down", "right", "down", "enter"}, {"ctrl+o"}, {"ctrl+g"}, {"ctrl+p"}} {
		got := press(t, m, keys...)
		assert.Equal(t, before, got.open.ed.work, "%v", keys)
		assert.False(t, got.editing(), "%v", keys)
	}
	assert.Equal(t, " A history entry cannot be edited; o reopens it", trimRight(footer(press(t, m, "enter"))))
	next, cmd := m.Update(keyMsg("ctrl+s"))
	assert.Nil(t, cmd, "nothing is sent")
	assert.Contains(t, footer(next.(Model)), "A history entry cannot be edited")
	assert.False(t, m.modified())
	assert.True(t, confirmQuit(t, m, "q").quit, "nothing to save")

	// the tree reloading leaves the entry shown
	m = send(t, m, reload(f, "", false, m.gen+1)).m
	require.NotNil(t, m.open)
	assert.NotNil(t, m.open.hist)

	// opening a request replaces it
	m = press(t, m, "shift+tab", "H")
	m = press(t, selectRef(t, m, listOrders), "enter")
	assert.Nil(t, m.open.hist)
	assert.Equal(t, listOrders, m.open.ref)
}

func TestHistoryEntryFollowsTheSaveAndLeaveRules(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	m := openREST(t, f, listOrders)
	m = press(t, m, "right", "enter", "end")
	m = typeText(t, m, "/x")
	m = press(t, m, "enter", "shift+tab", "H", "enter")
	assert.Contains(t, f.calls, "SaveRequest orders-api/list-orders", "the edits are saved first")
	require.NotNil(t, m.open.hist)

	s := newFakeStream()
	g := streamFake("Chat", s)
	g.history = []core.HistoryEntry{tokenEntry()}
	m, read := openStream(t, g)
	m = press(t, m, "shift+tab", "shift+tab", "H", "enter")
	require.IsType(t, leaveDialog{}, m.dlg, "an open stream asks first")
	m = press(t, m, "n")
	assert.Nil(t, m.open.hist)
	m = press(t, m, "enter", "y")
	m = settle(t, m, read).m
	require.NotNil(t, m.open)
	assert.NotNil(t, m.open.hist, "shown once the stream has finished")
}

func TestHistoryEntryOfAStream(t *testing.T) {
	f := sampleFake()
	e := grpcEntry("1", "chat.v1.Chat", "Talk", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), "OK")
	e.Result.GRPC.Messages = []core.StreamMessage{
		{Direction: core.DirectionSent, At: at(1), JSON: `{"text":"hi"}`},
		received(2, `{"text":"hello"}`), received(3, `{"text":"again"}`)}
	e.Result.GRPC.Trailers = []core.Pair{{Name: "t", Value: "1"}}
	ended := e
	ended.Result.GRPC = &core.GRPCResult{Code: "CANCELLED", Message: "stopped", Messages: e.Result.GRPC.Messages}
	fail := restEntry("2", "x", "GET", "https://e.test", e.At, 0)
	fail.Result = core.Result{Kind: core.KindREST, Err: "connection refused"}
	f.history = []core.HistoryEntry{e, fail}
	m := press(t, viewing(t, f), "tab", "tab")
	resp := strings.Join(responsePane(m), "\n")
	for _, want := range []string{"#1", "↑", `"text": "hi"`, "#2"} {
		assert.Contains(t, resp, want)
	}
	assert.Contains(t, strings.Join(responsePane(press(t, m, "G")), "\n"), "#3", "the last message is a scroll away")
	assert.Contains(t, strings.Join(responsePane(press(t, m, "G")), "\n"), `"text": "again"`)
	assert.Contains(t, responseTop(m), "OK")
	m = press(t, m, "]", "]")
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "t: 1")

	m = press(t, m, "tab", "down", "enter")
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "connection refused")

	view := presentEntry(newStyles(true), time.UTC, failure{res: ended.Result})
	assert.Contains(t, view.pages[0].content(), "stopped", "how a stream ended")
}

func TestHistoryEntryShownLate(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	m := press(t, wide(t, f), "H")
	next, show := m.Update(keyMsg("enter"))
	m = press(t, next.(Model), "esc")
	m = press(t, selectRef(t, m, listOrders), "enter")
	m = settle(t, m, show).m
	assert.NotContains(t, responseTop(m), "201", "the entry is no longer shown")
}

func TestReopenFromHistoryKeepsVariables(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	m := press(t, wide(t, f), "H", "o")
	assert.False(t, m.hist.on, "back to the collections")
	ref := store.Ref("orders-api/create-order-(from-history)")
	require.Contains(t, f.reqs, ref)
	r := f.reqs[ref]
	assert.Equal(t, "Create order (from history)", r.Name)
	assert.Equal(t, "{{token}}", r.Auth.Token)
	assert.Equal(t, "{{base_url}}/orders", r.REST.URL)
	require.NotNil(t, m.open)
	assert.Equal(t, ref, m.open.ref)
	assert.Equal(t, ref, m.sel)
	assert.Contains(t, f.calls, "CreateRequest orders-api Create order (from history) rest")

	m = press(t, m, "H", "o")
	assert.Contains(t, f.reqs, store.Ref("orders-api/create-order-(from-history-2)"), "a clash takes the next number")
}

func TestReopenWhenOriginalDeletedUsesScratch(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	must("", f.Delete("orders-api"))
	m := press(t, wide(t, f), "H", "o")
	assert.Contains(t, f.calls, "CreateCollection Scratch")
	require.Contains(t, f.reqs, store.Ref("scratch/create-order-(from-history)"))
	assert.Equal(t, store.Ref("scratch/create-order-(from-history)"), m.open.ref)

	f.calls = nil
	m = press(t, m, "H", "o")
	assert.NotContains(t, f.calls, "CreateCollection Scratch", "the one there is is used")
	assert.Contains(t, f.reqs, store.Ref("scratch/create-order-(from-history-2)"))
}

func TestReopenFailures(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	f.dupName = nil
	for i := 1; i <= 20; i++ {
		name := "Create order (from history)"
		if i > 1 {
			name = fmt.Sprintf("Create order (from history %d)", i)
		}
		must(f.CreateRequest("orders-api", restReq(name, "GET", "x")))
	}
	m := press(t, wide(t, f), "H", "o")
	assert.Contains(t, footer(m), "something with that name already exists here")

	f.fail["Tree"] = errors.New("collections: unreadable")
	m = press(t, m, "H", "o")
	assert.Contains(t, footer(m), "collections: unreadable")
	delete(f.fail, "Tree")

	must("", f.Delete("orders-api"))
	f.fail["CreateCollection"] = errors.New("read-only")
	m = press(t, m, "H", "o")
	assert.Contains(t, footer(m), "read-only")

	m = press(t, plain(t, sampleFake()), "H", "o", "enter")
	assert.Nil(t, m.open, "nothing to reopen or view in an empty history")
}

func TestHistoryEntryWithoutColour(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	m := viewing(t, f)
	for _, keys := range [][]string{nil, {"tab"}, {"tab", "[", "[", "["}, {"tab", "tab", "]"}, {"tab", "enter"}} {
		assert.NotContains(t, view(press(t, m, keys...)), "\x1b", "after %v", keys)
	}
}

func TestHistoryLineWithoutARequestIsNotShown(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "history", "2026-12-02.jsonl"),
		[]byte(`{"v":1,"id":"x","at":"2026-12-02T10:00:00Z"}`+"\n"), 0o600))
	m := plain(t, NewBackend(&engine.Engine{Store: st}))
	next, load := m.Update(keyMsg("H"))
	m = settle(t, next.(Model), load).m
	require.NotPanics(t, func() { m = press(t, m, "enter", "down", "enter") })
	assert.Equal(t, []string{" No history yet. Send a", " request to see it", " here."}, sidebar(m))
	assert.Nil(t, m.open)
}

// TestHistoryEntryOfAStreamThatFailedIsWrappedToThePaneAsItIsNow shows the
// entry of a stream that failed with no status: the pane shows why, and
// wraps it to its width whenever it draws it.
func TestHistoryEntryOfAStreamThatFailedIsWrappedToThePaneAsItIsNow(t *testing.T) {
	const said = "Timed out: No complete response after 30s. The timeout is in the Settings tab."
	f := sampleFake()
	e := grpcEntry("1", "chat.v1.Chat", "Talk", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), "OK")
	e.Result = core.Result{Kind: core.KindGRPC, Reason: core.ReasonTimeout, Err: "timed out", GRPC: &core.GRPCResult{
		Messages: []core.StreamMessage{received(1, `{"text":"hello"}`), received(2, `{"text":"again"}`)}}}
	f.history = []core.HistoryEntry{e}
	m := press(t, viewing(t, f), "tab", "tab")
	whole := func(m Model) string {
		return strings.Join(strings.Fields(strings.Join(responsePane(m), " ")), " ")
	}
	var rows []int
	for _, width := range []int{200, 80, 200} {
		m = send(t, m, tea.WindowSizeMsg{Width: width, Height: 30}).m
		assert.Contains(t, whole(m), said, "the whole sentence at width %d", width)
		for _, row := range responsePane(m) {
			assert.LessOrEqual(t, displayWidth(row), m.layout.Response.W-2)
		}
		rows = append(rows, len(responsePane(m)))
	}
	assert.Greater(t, rows[1], rows[0], "narrow, it takes more rows")
	assert.Equal(t, rows[0], rows[2], "and wide again, as few as before")
}

// sameEntry is the history entry of ref sent as f holds it now, with the
// status 200.
func sameEntry(f *fakeBackend, ref store.Ref) core.HistoryEntry {
	r := cloneRequest(f.reqs[ref])
	at := time.Date(2026, 11, 30, 14, 5, 0, 0, time.UTC)
	return core.HistoryEntry{ID: "1", At: at, Ref: string(ref), Saved: r, Sent: r,
		Result: core.Result{Kind: core.KindREST, Started: at, REST: &core.RESTResult{Status: 200, StatusText: "OK"}}}
}

func TestReopenOpensTheOriginalWhenUnchanged(t *testing.T) {
	const createOrder = store.Ref("orders-api/create-order")
	f := sampleFake()
	f.history = []core.HistoryEntry{sameEntry(f, createOrder)}
	m := press(t, wide(t, f), "H", "o")
	assert.False(t, m.hist.on, "back to the collections")
	require.NotNil(t, m.open)
	assert.Equal(t, createOrder, m.open.ref, "the request itself, not a copy")
	assert.Nil(t, m.open.hist)
	assert.Equal(t, createOrder, m.sel)
	assert.NotContains(t, strings.Join(f.calls, "\n"), "CreateRequest")
	assert.Equal(t, ` Opened "Create order": it has not changed since this call`, trimRight(footer(m)))
	assert.False(t, m.failed)
	assert.Contains(t, footer(press(t, m, "down")), "n new", "the note passes with the next key")

	// from the entry shown, in the request pane and in the response pane
	for _, keys := range [][]string{{"H", "enter", "tab", "o"}, {"H", "enter", "tab", "tab", "o"}} {
		got := press(t, m, keys...)
		require.NotNil(t, got.open, "%v", keys)
		assert.Nil(t, got.open.hist, "%v", keys)
		assert.Equal(t, createOrder, got.open.ref, "%v", keys)
		assert.False(t, got.hist.on, "%v", keys)
	}

	// changed since, a copy is made as before, and nothing is said
	r := f.reqs[createOrder]
	r.REST.URL += "/v2"
	f.reqs[createOrder] = r
	m = press(t, m, "H", "o")
	assert.Equal(t, store.Ref("orders-api/create-order-(from-history)"), m.open.ref)
	assert.Equal(t, "https://example.test/orders", work(m).REST.URL, "as it was when it was sent")
	assert.Equal(t, m.hints(), m.footerHints())
	assert.NotContains(t, footer(m), "Opened")

	// renamed since, the same
	g := sampleFake()
	g.history = []core.HistoryEntry{sameEntry(g, createOrder)}
	must(g.Rename(createOrder, "Make order"))
	assert.Equal(t, store.Ref("orders-api/create-order-(from-history)"), press(t, wide(t, g), "H", "o").open.ref)

	// a secret typed into it was stored as ***: it is not the same request
	h := sampleFake()
	e := sameEntry(h, createOrder)
	e.Saved.Auth = core.Auth{Type: core.AuthBearer, Token: "***"}
	h.history = []core.HistoryEntry{e}
	assert.Equal(t, store.Ref("orders-api/create-order-(from-history)"), press(t, wide(t, h), "H", "o").open.ref)
}

func TestReopenSavesTheOpenRequestBeforeComparing(t *testing.T) {
	// edits not saved yet count: the request is saved first, and then it
	// is no longer what was sent
	const createOrder = store.Ref("orders-api/create-order")
	f := sampleFake()
	f.history = []core.HistoryEntry{sameEntry(f, createOrder)}
	m := press(t, openREST(t, f, createOrder), "right", "enter")
	m = press(t, typeText(t, m, "/v2"), "enter", "shift+tab", "H", "o")
	assert.Equal(t, "https://example.test/orders/v2", f.reqs[createOrder].REST.URL)
	assert.Equal(t, store.Ref("orders-api/create-order-(from-history)"), m.open.ref)

	// an open stream of the request is left alone when it is unchanged
	s := newFakeStream()
	g := streamFake("Chat", s)
	g.history = []core.HistoryEntry{sameEntry(g, notifyRef)}
	st, _ := openStream(t, g)
	st = press(t, st, "shift+tab", "shift+tab", "H", "o")
	assert.Nil(t, st.dlg, "nothing asks to leave the stream")
	assert.True(t, st.streaming())
	assert.Equal(t, notifyRef, st.open.ref)
}

func TestReopenOnTheRealStore(t *testing.T) {
	// what the history keeps of a request equals the request read again,
	// through the files of both
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	sent := core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204}}
	b := NewBackend(&engine.Engine{Store: st, REST: fakeSender{sent}})
	col, err := b.CreateCollection("Orders API")
	require.NoError(t, err)
	r := core.NewREST("Ping")
	r.REST.URL = "http://127.0.0.1:1/ping?n={{n}}"
	r.REST.Headers = []core.Pair{{Name: "X-Trace", Value: "on", Enabled: true}, {Name: "X-Off"}}
	r.REST.Params = []core.Pair{{Name: "page", Value: "2", Enabled: true}}
	ref, err := b.CreateRequest(col, r)
	require.NoError(t, err)
	require.NoError(t, st.SaveCollection(col, core.Collection{Name: "Orders API", Variables: []core.Variable{{Name: "n", Value: "1"}}}))
	_, err = b.Send(context.Background(), ref, "")
	require.NoError(t, err)
	entries, err := b.History(10)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	got, original, err := reopenEntry(b, entries[0], true)
	require.NoError(t, err)
	assert.True(t, original)
	assert.Equal(t, ref, got)

	saved, err := b.LoadRequest(ref)
	require.NoError(t, err)
	saved.REST.Method = "POST"
	require.NoError(t, b.SaveRequest(ref, saved))
	got, original, err = reopenEntry(b, entries[0], true)
	require.NoError(t, err)
	assert.False(t, original)
	assert.NotEqual(t, ref, got)
}

// TestReopenMakesACopyWhenANamedValueWasMasked: a key typed under a name a
// secret is sent under is *** in the history, so the entry is not the
// request as saved, and reopening it makes a copy that needs the key again.
func TestReopenMakesACopyWhenANamedValueWasMasked(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	sent := core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204}}
	b := NewBackend(&engine.Engine{Store: st, REST: fakeSender{sent}})
	col, err := b.CreateCollection("Orders API")
	require.NoError(t, err)
	r := core.NewREST("Ping")
	r.REST.URL = "http://127.0.0.1:1/ping"
	r.REST.Headers = []core.Pair{{Name: "X-API-Key", Value: "k-12345", Enabled: true}}
	ref, err := b.CreateRequest(col, r)
	require.NoError(t, err)
	_, err = b.Send(context.Background(), ref, "")
	require.NoError(t, err)
	entries, err := b.History(10)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	got, original, err := reopenEntry(b, entries[0], true)
	require.NoError(t, err)
	assert.False(t, original)
	assert.NotEqual(t, ref, got)
	copied, err := b.LoadRequest(got)
	require.NoError(t, err)
	assert.Equal(t, "Ping (from history)", copied.Name)
	assert.Equal(t, "***", copied.REST.Headers[0].Value)
}

func TestHistoryEntryHasNoSendHint(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	list := viewing(t, f)
	req := press(t, list, "tab")
	resp := press(t, req, "tab")
	assert.Equal(t, " enter view  o reopen  / filter  H back  tab pane  ? help  q quit  d delete  D clear", trimRight(footer(list)))
	assert.Equal(t, " o reopen  H back  [ ] tabs  ←/→ move  tab pane  ctrl+e env  ? help  q quit", trimRight(footer(req)))
	assert.Equal(t, " o reopen  H back  [ ] tabs  z expand  w unwrap  / search  y copy  tab pane  ? help  q quit", trimRight(footer(resp)))
	for name, m := range map[string]Model{"list": list, "request": req, "response": resp} {
		v := strings.ToLower(view(m))
		assert.NotContains(t, v, "send", name)
		assert.NotContains(t, v, "ctrl+s", name)
	}
	assert.Equal(t, " POST      > https://api.test/orders", paneLines(req)[0], "nothing after the address")

	// narrower, what goes last is not o or H
	narrow := press(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), "H", "enter", "tab")
	assert.Contains(t, footer(narrow), " o reopen  H back  ")

	// H goes back to the history, from either pane, and shows it again
	// when it was put away
	read := count(f.calls, "History 200")
	for _, m := range []Model{req, resp, press(t, resp, "z")} {
		back := press(t, m, "H")
		assert.Equal(t, PaneSidebar, back.focus)
		assert.True(t, back.hist.on)
		assert.False(t, back.expanded)
		assert.NotNil(t, back.open.hist, "the entry stays shown")
		assert.Equal(t, read, count(f.calls, "History 200"), "the list is not read again")
	}
	away := press(t, list, "H", "tab")
	require.False(t, away.hist.on)
	back := press(t, away, "H")
	assert.True(t, back.hist.on)
	assert.Equal(t, PaneSidebar, back.focus)
	assert.Equal(t, read+1, count(f.calls, "History 200"))

	// with a request open instead, o and H do nothing in these panes
	open := openREST(t, sampleFake(), "orders-api/create-order")
	for _, m := range []Model{open, press(t, open, "tab")} {
		for _, k := range []string{"o", "H"} {
			next, cmd := m.Update(keyMsg(k))
			assert.Nil(t, cmd, k)
			assert.Equal(t, view(m), view(next.(Model)), k)
		}
	}
}

func TestReopenDuringAStreamWithEdits(t *testing.T) {
	// the request is open, streaming and edited: the edits cannot be saved
	// while the stream is open, so it is not known to be what was sent,
	// and a copy is made; nothing says it has not changed
	s := newFakeStream()
	g := withMessage(streamFake("Chat", s), "{}")
	g.history = []core.HistoryEntry{sameEntry(g, notifyRef)}
	m, _ := openStream(t, g)
	m = press(t, m, "shift+tab", "down", "down", "enter")
	m = press(t, typeText(t, m, " "), "esc")
	require.True(t, m.modified())
	require.True(t, m.streaming())
	m = press(t, m, "shift+tab", "H", "o")
	assert.NotContains(t, view(m), "it has not changed")
	assert.Contains(t, strings.Join(g.calls, "\n"), "CreateRequest go-notify Notify (from history)")
	assert.Equal(t, store.Ref("go-notify/notify-(from-history)"), m.sel, "the copy is selected")
	assert.Contains(t, dialogText(m), "A stream is open. Cancel it? y/n", "and opening it asks, as opening any request does")
	assert.False(t, m.hist.on)
	assert.Equal(t, "{}", g.reqs[notifyRef].GRPC.Message, "the edits were not saved")
	assert.Equal(t, " {}", work(m).GRPC.Message, "nor lost")
	assert.True(t, press(t, m, "n").streaming())
}

func TestReopenStaysInHistoryWhenTheSaveFails(t *testing.T) {
	// the open request cannot be saved: the history stays, with why
	const createOrder = store.Ref("orders-api/create-order")
	f := sampleFake()
	f.history = []core.HistoryEntry{sameEntry(f, createOrder)}
	m := press(t, clearMethod(t, openREST(t, f, createOrder)), "shift+tab", "H", "o")
	assert.True(t, m.hist.on, "the history is still shown")
	assert.Contains(t, footer(m), " The method cannot be empty")
	assert.True(t, m.failed)
	assert.Equal(t, createOrder, m.open.ref)

	// so does one whose file cannot be written, until the save has ended
	f.fail["SaveRequest"] = errors.New("disk full")
	w := press(t, openREST(t, f, createOrder), "down", "enter")
	next, cmd := press(t, typeText(t, w, "/v2"), "enter", "shift+tab", "H").Update(keyMsg("o"))
	assert.True(t, next.(Model).hist.on, "while it is saved")
	w, _ = drive(t, next.(Model), cmd)
	assert.True(t, w.hist.on)
	assert.True(t, w.failed)
	assert.Contains(t, footer(w), "disk full")
}

func TestDuplicateDuringAStreamWithEdits(t *testing.T) {
	// a copy leaves the stream open, and so cannot wait for the edits to
	// be saved: it is of the request as it was last saved
	g := withMessage(streamFake("Chat", newFakeStream()), "{}")
	m, _ := openStream(t, g)
	m = press(t, m, "shift+tab", "down", "down", "enter")
	m = press(t, typeText(t, m, " "), "esc", "shift+tab", "c")
	assert.Contains(t, g.calls, "Duplicate go-notify/notify")
	assert.NotContains(t, strings.Join(g.calls, "\n"), "SaveRequest")
	assert.Equal(t, store.Ref("go-notify/notify-copy"), m.sel)
	assert.True(t, m.streaming())
	assert.Equal(t, " {}", work(m).GRPC.Message)
	assert.Equal(t, " Copied as last saved; the edits here are not saved while the stream is open.", trimRight(footer(m)))
	assert.False(t, m.failed)

	// with nothing edited, or no stream, the copy is the request and nothing is said
	plain, _ := openStream(t, withMessage(streamFake("Chat", newFakeStream()), "{}"))
	assert.NotContains(t, footer(press(t, plain, "shift+tab", "shift+tab", "c")), "Copied")
	assert.NotContains(t, footer(press(t, openREST(t, sampleFake(), "orders-api/create-order"), "shift+tab", "c")), "Copied")
}

// TestURLPasswordInHistory: the password in a URL's user information is
// never drawn from the history, in the list, the entry or its failure, and
// reopening such an entry makes a copy, as it does for any credential
// typed into a request: what the history kept is not the request.
func TestURLPasswordInHistory(t *testing.T) {
	const address = "http://ann:p%40ss-w0rd@127.0.0.1:1/ping"
	st, err := store.Open(filepath.Join(t.TempDir(), "ws"))
	require.NoError(t, err)
	failed := core.Result{Kind: core.KindREST, Err: `Get "` + address + `": refused p@ss-w0rd`}
	b := NewBackend(&engine.Engine{Store: st, REST: fakeSender{failed}})
	col, err := b.CreateCollection("Orders API")
	require.NoError(t, err)
	r := core.NewREST("Ping")
	r.REST.URL = address
	ref, err := b.CreateRequest(col, r)
	require.NoError(t, err)
	_, err = b.Send(context.Background(), ref, "")
	require.NoError(t, err)

	m := press(t, start(t, Options{Backend: b, NoColor: true}, 160, 30), "H", "enter")
	require.NotNil(t, m.open.hist)
	for name, v := range map[string]string{"entry": view(m), "response": view(press(t, m, "tab", "tab")),
		"headers": view(press(t, m, "tab", "]", "]"))} {
		assert.NotContains(t, v, "ss-w0rd", name)
		assert.NotContains(t, v, "p%40ss", name)
	}
	assert.Contains(t, view(m), "http://ann:***@127.0.0.1:1/ping")
	assert.Contains(t, view(m), "refused ***")

	m = press(t, m, "o")
	assert.Equal(t, store.Ref("orders-api/ping-from-history"), m.open.ref, "a copy, never the original")
	assert.Equal(t, "http://ann:***@127.0.0.1:1/ping", work(m).REST.URL)
	kept, err := b.LoadRequest(ref)
	require.NoError(t, err)
	assert.Equal(t, address, kept.REST.URL, "the request itself keeps its password")
}
