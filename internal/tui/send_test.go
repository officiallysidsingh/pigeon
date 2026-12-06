package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// created is the response of the design's mock-up.
func created() core.Result {
	return core.Result{Kind: core.KindREST, Duration: 48 * time.Millisecond, REST: &core.RESTResult{
		Status: 201, StatusText: "Created", Proto: "HTTP/1.1",
		Headers: []core.Pair{{Name: "Content-Type", Value: "application/json", Enabled: true}},
		Body:    []byte(`{"id":"ord_81f2","status":"pending"}`), Size: 212,
	}}
}

// openAndSend opens Create order in a coloured 100×30 interface whose
// backend answers res, sends it and gives the response pane focus.
func openAndSend(t *testing.T, res core.Result) Model {
	t.Helper()
	f := sampleFake()
	f.result = res
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab")
	require.Equal(t, PaneResponse, m.focus)
	return m
}

// render is the view with each tab of the response shown.
func render(m Model) string {
	next, _ := m.Update(keyMsg("]"))
	return view(m) + "\n" + view(next.(Model))
}

// responsePane is what the response pane says: the text inside its border
// without the blank line a roomy pane puts under its tabs, so the row after
// the tabs is the first of the body whatever the window's height; or
// nothing in a window too small to have panes. TestRoomyResponseHasALineUnderItsTabs
// checks where the rows are drawn.
func responsePane(m Model) []string {
	rows := rawResponsePane(m)
	if m.layout.Roomy && len(rows) > 1 && (m.resp.answered() || m.resp.stream.phase != streamNone) && !m.resp.sending {
		rows = slices.Delete(rows, 1, 2)
	}
	return rows
}

// respRow is the row of the screen that row i of responsePane is drawn on.
func respRow(m Model, i int) int {
	if m.layout.Roomy && i > 0 {
		i++
	}
	return m.layout.Response.Y + 1 + i
}

// pageHeight is how many rows of a response's page the pane shows.
func pageHeight(m Model) int {
	if m.layout.Roomy {
		return m.layout.Response.H - 4
	}
	return m.layout.Response.H - 3
}

// rawResponsePane is the text inside the response pane's border, as drawn.
func rawResponsePane(m Model) []string {
	var out []string
	l := m.layout.Response
	if m.layout.TooSmall {
		return nil
	}
	for _, r := range lines(m)[l.Y+1 : l.Y+l.H-1] {
		out = append(out, strings.TrimRight(cut(r, l.X+1, l.X+l.W-1), " "))
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// responseTop is the response pane's top border.
func responseTop(m Model) string {
	l := m.layout.Response
	return cut(lines(m)[l.Y], l.X, l.X+l.W)
}

// sendPlain opens Create order in a plain interface over f, sends it and
// gives the response pane focus.
func sendPlain(t *testing.T, f *fakeBackend) Model {
	t.Helper()
	m := openREST(t, f, "orders-api/create-order")
	return press(t, m, "ctrl+s", "tab")
}

func TestSendShowsResponse(t *testing.T) {
	f := sampleFake()
	f.cfg.Environment = "local"
	withEnvs(f, "local")
	f.result = created()
	m := sendPlain(t, f)
	assert.Contains(t, f.calls, "Send orders-api/create-order local")
	assert.Equal(t, "┌─ ▶ Response "+strings.Repeat("─", 32)+" 201 Created · 48ms · 212 B ┐", responseTop(m))
	assert.Equal(t, []string{
		" [Body]  Headers (1)",
		" {",
		`   "id": "ord_81f2",`,
		`   "status": "pending"`,
		" }",
	}, responsePane(m))

	m = press(t, m, "]")
	assert.Equal(t, []string{"  Body  [Headers (1)]", " Content-Type: application/json"}, responsePane(m))

	m = press(t, m, "[")
	assert.Equal(t, " [Body]  Headers (1)", responsePane(m)[0])
	assert.Contains(t, footer(m), "] tab")
}

func TestSendSavesFirst(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := openREST(t, f, "orders-api/create-order")
	m = setURL(t, m, "https://example.test/saved")
	f.calls = nil
	m = press(t, m, "ctrl+s")
	require.Len(t, f.calls, 3)
	assert.Equal(t, []string{"SaveRequest orders-api/create-order", "Tree", "Send orders-api/create-order "}, f.calls)
	assert.False(t, m.modified())

	// a request with no URL is saved too; the engine then refuses to send it
	m = setURL(t, m, "")
	f.calls = nil
	m = press(t, m, "ctrl+s")
	assert.Equal(t, []string{"SaveRequest orders-api/create-order", "Tree", "Send orders-api/create-order "}, f.calls)
	assert.Empty(t, f.reqs["orders-api/create-order"].REST.URL)
	assert.False(t, m.modified())

	// a request that cannot be saved is neither saved nor sent
	m = clearMethod(t, m)
	f.calls = nil
	m = press(t, m, "ctrl+s")
	assert.Empty(t, f.calls)
	assert.Contains(t, footer(m), " The method cannot be empty")
}

func TestSendWhileEditing(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := openREST(t, f, "orders-api/create-order")
	m = press(t, m, "right", "enter", "end")
	m = typeText(t, m, "/2")
	m = press(t, m, "ctrl+s")
	assert.True(t, m.typing(), "still editing")
	assert.Equal(t, "https://example.test/orders/2", f.reqs["orders-api/create-order"].REST.URL)
	assert.Contains(t, responseTop(m), "201 Created")
}

func TestSendWhileSendingIgnored(t *testing.T) {
	f := sampleFake()
	release := make(chan struct{})
	f.sendHook = func(context.Context) (core.Result, error) { <-release; return created(), nil }
	m := openREST(t, f, "orders-api/create-order")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	require.NotNil(t, cmd)
	m = next.(Model)
	next, again := m.Update(keyMsg("ctrl+s"))
	assert.Nil(t, again)
	m = next.(Model)
	close(release)
	m = settle(t, m, cmd).m
	assert.Equal(t, 1, count(f.calls, "Send"))
	assert.Contains(t, responseTop(m), "201 Created")
}

func TestSendingShowsElapsed(t *testing.T) {
	f := sampleFake()
	f.sendHook = func(ctx context.Context) (core.Result, error) { <-ctx.Done(); return core.Result{}, nil }
	m := openREST(t, f, "orders-api/create-order")
	next, _ := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	assert.Equal(t, []string{"Sending… 0ms"}, trimAll(responsePane(m)))
	for range 12 {
		next, _ := m.Update(tickMsg{gen: m.resp.gen})
		m = next.(Model)
	}
	assert.Equal(t, []string{"Sending… 1.2s"}, trimAll(responsePane(m)))
	// a tick of an earlier send changes nothing
	next, cmd := m.Update(tickMsg{gen: m.resp.gen - 1})
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))

	// with colour a spinner turns
	c := start(t, Options{Backend: f}, 100, 30)
	c = press(t, selectRef(t, c, "orders-api/create-order"), "enter")
	next, _ = c.Update(keyMsg("ctrl+s"))
	c = next.(Model)
	first := responsePane(c)[0]
	next, _ = c.Update(tickMsg{gen: c.resp.gen})
	assert.NotEqual(t, first, responsePane(next.(Model))[0])
	assert.Contains(t, first, "Sending…")
	m.resp.cancel()
	c.resp.cancel()
}

func TestTicks(t *testing.T) {
	m := New(Options{Backend: sampleFake()})
	var every time.Duration
	m.every = func(d time.Duration, fn func(time.Time) tea.Msg) tea.Cmd {
		every = d
		return func() tea.Msg { return fn(time.Time{}) }
	}
	assert.Equal(t, tickMsg{gen: 3}, m.tick(3)())
	assert.Equal(t, 100*time.Millisecond, every)
}

func TestCancelSend(t *testing.T) {
	f := sampleFake()
	f.sendHook = func(ctx context.Context) (core.Result, error) {
		<-ctx.Done()
		return core.Result{Kind: core.KindREST, Err: `Post "https://example.test/orders": context canceled`}, nil
	}
	m := openREST(t, f, "orders-api/create-order")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	next, none := m.Update(keyMsg("ctrl+x"))
	assert.Nil(t, none)
	m = settle(t, next.(Model), cmd).m
	assert.Equal(t, []string{"Cancelled after 0ms."}, trimAll(responsePane(m)))

	// ctrl+x with nothing being sent does nothing
	next, none = m.Update(keyMsg("ctrl+x"))
	assert.Nil(t, none)
	assert.Equal(t, view(m), view(next.(Model)))
}

func TestOpeningAnotherRequestCancelsTheSend(t *testing.T) {
	f := sampleFake()
	var cancelled bool
	f.sendHook = func(ctx context.Context) (core.Result, error) {
		<-ctx.Done()
		cancelled = true
		return created(), nil
	}
	m := openREST(t, f, "orders-api/create-order")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = press(t, selectRef(t, press(t, next.(Model), "shift+tab"), "orders-api/list-orders"), "enter")
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)))
	m = settle(t, m, cmd).m
	assert.True(t, cancelled)
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)), "the old answer is dropped")
	assert.Equal(t, store.Ref("orders-api/list-orders"), m.open.ref)
}

func TestPrepareErrorShown(t *testing.T) {
	f := sampleFake()
	f.sendErr = &core.MissingVariablesError{Names: []string{"base\x1b[2J", "token"}}
	m := sendPlain(t, f)
	rows := trimAll(responsePane(m))
	assert.Equal(t, "Not sent:", rows[0])
	assert.Contains(t, strings.Join(rows[1:], " "), `base\x1b[2J`)
	assert.NotContains(t, responseTop(m), "·")

	f.sendErr = errors.New("environment \"x\" not found")
	c := start(t, Options{Backend: f}, 100, 30)
	c = press(t, selectRef(t, c, "orders-api/create-order"), "enter", "ctrl+s")
	assert.Contains(t, view(c), rgb(Mocha.Red)+"m")
}

func TestTransportErrorShown(t *testing.T) {
	f := sampleFake()
	f.result = core.Result{Kind: core.KindREST, Err: "dial tcp 127.0.0.1:1: connect: connection refused\x07"}
	m := sendPlain(t, f)
	assert.Equal(t, []string{"Failed:", `dial tcp 127.0.0.1:1: connect: connection refused\x07`},
		trimAll(responsePane(m)))
	assert.Equal(t, view(m), view(press(t, m, "]", "down", "pgdown", "end", "right")), "nothing to scroll")
}

func TestFailureAfterTheResponseBeganShowsWhatArrived(t *testing.T) {
	f := sampleFake()
	f.result = core.Result{Kind: core.KindREST, Duration: 2 * time.Second, Err: "timed out after 2s\x07",
		REST: &core.RESTResult{Status: 200, StatusText: "OK", Size: 9,
			Headers: []core.Pair{{Name: "X-A", Value: "1", Enabled: true}}, Body: []byte("one\ntwo\n")}}
	m := sendPlain(t, f)
	assert.Equal(t, []string{"[Body]  Headers (1)", `Failed: timed out after 2s\x07`, "Received before the failure:", "one", "two"},
		trimAll(responsePane(m)))
	assert.Equal(t, []string{"Body  [Headers (1)]", "X-A: 1"}, trimAll(responsePane(press(t, m, "]"))))

	c := openAndSend(t, f.result)
	assert.Contains(t, view(c), rgb(Mocha.Red)+"mFailed: timed out after 2s", "the failure is in the error colour")
}

func TestBinaryBodyDescription(t *testing.T) {
	f := sampleFake()
	f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, StatusText: "OK",
		Headers: []core.Pair{{Name: "Content-Type", Value: "image/png\x1b", Enabled: true}},
		Body:    []byte{0x89, 'P', 'N', 'G'}, Size: 4}}
	m := sendPlain(t, f)
	assert.Equal(t, `binary body, image/png\x1b, 4 B`, trimAll(responsePane(m))[1])

	f.result.REST.Headers = nil
	f.result.REST.Body = []byte{0xff}
	m = sendPlain(t, f)
	assert.Equal(t, `binary body, no content type, 4 B`, trimAll(responsePane(m))[1])
}

func TestEmptyBody(t *testing.T) {
	f := sampleFake()
	f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204, StatusText: "No Content"}}
	m := sendPlain(t, f)
	assert.Equal(t, []string{"[Body]  Headers", "Empty body."}, trimAll(responsePane(m)))
	assert.Contains(t, responseTop(m), " 204 No Content · 0ms · 0 B ")
}

func TestTruncatedNotice(t *testing.T) {
	f := sampleFake()
	f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, StatusText: "OK",
		Body: []byte("abc"), Size: 15 << 20, Truncated: true}}
	m := sendPlain(t, f)
	assert.Equal(t, []string{"[Body]  Headers", "showing the first 10 MiB of 15.0 MiB", "abc"}, trimAll(responsePane(m)))
}

func TestResponseEscapesAreNeutralised(t *testing.T) {
	m := openAndSend(t, core.Result{Kind: core.KindREST, REST: &core.RESTResult{
		Status: 200, Headers: []core.Pair{{Name: "X-Evil", Value: "\x1b]0;pwned\x07", Enabled: true}},
		Body: []byte("\x1b[2Jcleared"),
	}})
	out := render(m)
	require.NotContains(t, out, "\x1b[2J")
	require.NotContains(t, out, "\x1b]0;")
	require.Contains(t, out, `\x1b[2Jcleared`)
	require.Contains(t, out, `X-Evil: \x1b]0;pwned\x07`)
}

func TestStatusColours(t *testing.T) {
	for status, c := range map[int]string{200: rgb(Mocha.Green), 302: rgb(Mocha.Sky), 404: rgb(Mocha.Peach),
		503: rgb(Mocha.Red), 101: rgb(Mocha.Text)} {
		m := openAndSend(t, core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: status, StatusText: "S"}})
		assert.Contains(t, responseTop(m), c, status)
	}
}

func TestResponseScroll(t *testing.T) {
	f := sampleFake()
	var b []string
	for i := range 40 {
		b = append(b, "line "+strings.Repeat("x", i*3))
	}
	f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, StatusText: "OK",
		Body: []byte(strings.Join(b, "\r\n") + "\tend")}}
	m := press(t, sendPlain(t, f), "w") // the lines are cut, so that they scroll sideways
	first := func(m Model) string { return trimAll(responsePane(m))[1] }
	assert.Equal(t, "line", first(m))
	m = press(t, m, "down", "j")
	assert.Equal(t, "line xxxxxx", first(m))
	m = press(t, m, "up")
	assert.Equal(t, "line xxx", first(m))
	m = press(t, m, "k", "pgdown")
	assert.Equal(t, "line "+strings.Repeat("x", 3*pageHeight(m)), first(m))
	m = press(t, m, "pgup")
	assert.Equal(t, "line", first(m))
	m = press(t, m, "end")
	rows := trimAll(responsePane(m))
	assert.Equal(t, "line "+strings.Repeat("x", 66)+"…", rows[len(rows)-1], "cut at the pane's edge")
	m = press(t, m, "home")
	assert.Equal(t, "line", first(m))
	m = press(t, m, "G", "g")
	assert.Equal(t, "line", first(m))

	// long lines scroll sideways, no further than their end
	m = press(t, m, "G", "right")
	assert.True(t, strings.HasPrefix(trimAll(responsePane(m))[len(rows)-1], "…xxx"), "scrolled")
	for range 40 {
		m = press(t, m, "right")
	}
	last := trimAll(responsePane(m))
	assert.True(t, strings.HasSuffix(last[len(last)-1], "x    end"), last[len(last)-1])
	m = press(t, m, "left")
	for range 40 {
		m = press(t, m, "left")
	}
	assert.True(t, strings.HasPrefix(trimAll(responsePane(m))[len(rows)-1], "line"))
	for i, row := range lines(m) {
		assert.Equal(t, 100, displayWidth(row), "row %d", i)
	}
}

func TestResponseKeysWithoutAResponse(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "tab", "tab")
	for _, k := range []string{"up", "down", "pgup", "pgdown", "home", "end", "g", "G", "left", "right", "[", "]"} {
		next, cmd := m.Update(keyMsg(k))
		assert.Nil(t, cmd, k)
		assert.Equal(t, view(m), view(next.(Model)), k)
	}
}

func TestStatusTitleFitsNarrowPanes(t *testing.T) {
	f := sampleFake()
	f.result = created()
	f.result.REST.StatusText = strings.Repeat("Very Long Reason ", 6)
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		m := start(t, Options{Backend: f, NoColor: true}, size[0], size[1])
		m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s")
		for i, row := range lines(m) {
			assert.Equal(t, size[0], displayWidth(row), "%v row %d", size, i)
		}
	}
}

func TestGoldenRESTRequestAndResponse(t *testing.T) {
	f := sampleFake()
	f.cfg.Environment = "local"
	f.envs = []core.Environment{{Name: "local", Variables: []core.Variable{{Name: "base_url", Value: "http://localhost:8080"},
		{Name: "token", Value: "t", Secret: true}}}}
	r := f.reqs["orders-api/create-order"]
	r.REST.URL = "{{base_url}}/v1/orders"
	r.REST.Headers = []core.Pair{{Name: "Content-Type", Value: "application/json", Enabled: true},
		{Name: "Authorization", Value: "Bearer {{token}}", Enabled: true}}
	r.REST.Body = core.Body{Type: core.BodyJSON, Content: "{\n  \"item\": \"book\",\n  \"qty\": 2\n}"}
	f.reqs["orders-api/create-order"] = r
	f.result = created()
	for _, h := range []string{"Date", "Content-Length", "Location", "Server", "Vary"} {
		f.result.REST.Headers = append(f.result.REST.Headers, core.Pair{Name: h, Value: "x", Enabled: true})
	}
	tm := teatest.NewTestModel(t, New(Options{Backend: f, NoColor: true}), teatest.WithInitialTermSize(100, 30))
	waitFor(t, tm, "orders-api")
	tm.Type("jjjjjj")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	waitFor(t, tm, "base_url")
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	waitFor(t, tm, "201 Created")
	teatest.RequireEqualOutput(t, finalView(t, tm))
}

func TestHeadersScroll(t *testing.T) {
	f := sampleFake()
	f.result = created()
	for i := range 30 {
		f.result.REST.Headers = append(f.result.REST.Headers, core.Pair{Name: fmt.Sprintf("X-%02d", i), Value: "v"})
	}
	m := press(t, sendPlain(t, f), "]", "down")
	assert.Equal(t, " X-00: v", responsePane(m)[1])
	m = press(t, m, "[")
	assert.Equal(t, " {", responsePane(m)[1], "the body keeps its place")
}

func TestDeletingTheOpenRequestDropsItsResponse(t *testing.T) {
	f := sampleFake()
	var cancelled bool
	f.sendHook = func(ctx context.Context) (core.Result, error) {
		cancelled = ctx.Err() != nil
		return created(), nil
	}
	m := openREST(t, f, "orders-api/create-order")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = press(t, next.(Model), "shift+tab", "d", "y")
	require.Nil(t, m.open)
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)))
	m = settle(t, m, cmd).m
	assert.True(t, cancelled, "the send was cancelled")
	assert.Equal(t, []string{"No response yet."}, trimAll(responsePane(m)), "its answer is dropped")
}

func TestReloadKeepsARunningSend(t *testing.T) {
	f := sampleFake()
	var cancelled bool
	f.sendHook = func(ctx context.Context) (core.Result, error) {
		cancelled = ctx.Err() != nil
		return created(), nil
	}
	m := openREST(t, f, "orders-api/create-order")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	must(f.CreateCollection("zeta"))
	m = send(t, m, reload(f, "", false, m.gen+1)).m
	require.NotNil(t, m.open)
	assert.True(t, m.resp.sending)
	assert.Equal(t, []string{"Sending… 0ms"}, trimAll(responsePane(m)))
	m = settle(t, m, cmd).m
	assert.False(t, cancelled, "the send was not cancelled")
	assert.Contains(t, responseTop(m), "201 Created")
}

// TestNewResponseOpensOnTheFirstTab checks that a response never opens on
// the tab the last one was left on, where it could hide an error.
func TestNewResponseOpensOnTheFirstTab(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := press(t, sendPlain(t, f), "]")
	require.Equal(t, "  Body  [Headers (1)]", responsePane(m)[0])
	f.result = core.Result{Kind: core.KindREST, Duration: time.Millisecond, REST: &core.RESTResult{Status: 500,
		StatusText: "Internal Server Error", Body: []byte("boom"), Size: 4}}
	m = press(t, m, "ctrl+s")
	assert.Equal(t, []string{" [Body]  Headers", " boom"}, responsePane(m))

	// a send that is still running already forgot the tab
	m = press(t, m, "]")
	next, _ := m.Update(keyMsg("ctrl+s"))
	assert.Zero(t, next.(Model).resp.tab)

	// gRPC: from the trailers back to the message
	g := grpcFake()
	g.result = grpcNotFound()
	c := press(t, callPlain(t, g), "[")
	require.Equal(t, "  Message   Headers  [Trailers (2)]", responsePane(c)[0])
	g.result = grpcOK()
	c = press(t, c, "ctrl+s")
	assert.Equal(t, " [Message]  Headers (1)   Trailers", responsePane(c)[0])

	// a gRPC request with no method says so on the first tab too
	c = press(t, c, "]")
	c.open.ed.work.GRPC.Method = ""
	assert.Zero(t, press(t, c, "ctrl+s").resp.tab)

	// and so does a history entry opened after a response left on its headers
	h := historyFake()
	h.result = created()
	e := press(t, press(t, openREST(t, h, "orders-api/create-order"), "ctrl+s", "tab", "]"), "shift+tab", "shift+tab", "H", "enter")
	require.True(t, e.viewingHistory())
	assert.Zero(t, e.resp.tab)
}

func TestPartialResponseTitleSaysFailed(t *testing.T) {
	partial := core.Result{Kind: core.KindREST, Duration: 2 * time.Second, Reason: core.ReasonTimeout,
		Err: "timed out after 2s", REST: &core.RESTResult{Status: 200, StatusText: "OK", Size: 9, Body: []byte("one\n")}}
	f := sampleFake()
	f.result = partial
	sent := restReq("Create order", "POST", "https://example.test/orders")
	sent.REST.Timeout = 2 * time.Second
	f.sent = &sent
	m := sendPlain(t, f)
	assert.Contains(t, responseTop(m), " failed after 200 OK · 2.0s · 9 B ┐")
	assert.Equal(t, []string{"[Body]  Headers", "Timed out: No complete response after 2s. The timeout is in the Settings",
		"tab.", "Received before the failure:", "one"}, trimAll(responsePane(m)), "the failure is wrapped to the pane")

	c := openAndSend(t, partial)
	assert.Contains(t, view(c), rgb(Mocha.Red)+"mfailed after 200 OK", "the title is in the error colour")
	assert.NotContains(t, view(c), rgb(Mocha.Green)+"m200 OK")

	// a response that completed keeps its status
	f.result = created()
	assert.NotContains(t, responseTop(sendPlain(t, f)), "failed")
}

func TestCancelIsNotDrawnAsAnError(t *testing.T) {
	f := sampleFake()
	f.sendHook = func(ctx context.Context) (core.Result, error) {
		<-ctx.Done()
		return core.Result{Kind: core.KindREST, Duration: 1040 * time.Millisecond, Reason: core.ReasonCanceled,
			Err: `Post "https://example.test/orders": context canceled`}, nil
	}
	m := press(t, selectRef(t, start(t, Options{Backend: f}, 100, 30), "orders-api/create-order"), "enter")
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m = settle(t, press(t, next.(Model), "ctrl+x"), cmd).m
	assert.Contains(t, view(m), rgb(Mocha.Peach)+"mCancelled after 1.0s.", "a note, in the colour of one")
	assert.NotContains(t, view(m), rgb(Mocha.Red)+"m", "nothing is in the error colour")
	assert.NotContains(t, view(m), "Failed")
	assert.NotContains(t, view(m), "context canceled")

	// nor is a response that had begun when it was cancelled
	f.sendHook = func(ctx context.Context) (core.Result, error) {
		<-ctx.Done()
		return core.Result{Kind: core.KindREST, Duration: 2 * time.Second, Reason: core.ReasonCanceled, Err: "context canceled",
			REST: &core.RESTResult{Status: 200, StatusText: "OK", Size: 4, Body: []byte("one\n")}}, nil
	}
	next, cmd = m.Update(keyMsg("ctrl+s"))
	m = settle(t, press(t, next.(Model), "ctrl+x"), cmd).m
	assert.Contains(t, view(m), rgb(Mocha.Peach)+"mcancelled after 200 OK", "the title is a note too")
	assert.Contains(t, view(m), rgb(Mocha.Peach)+"mCancelled after 2.0s.")
	assert.NotContains(t, view(m), "failed after")
	assert.NotContains(t, view(m), rgb(Mocha.Red)+"m")
	assert.Contains(t, responseTop(sendPlainWith(t, f, "ctrl+x")), " cancelled after 200 OK · 2.0s · 4 B ┐")
}

// sendPlainWith opens Create order in a plain interface over f, sends it
// and presses key while it runs.
func sendPlainWith(t *testing.T, f *fakeBackend, key string) Model {
	t.Helper()
	next, cmd := openREST(t, f, "orders-api/create-order").Update(keyMsg("ctrl+s"))
	return settle(t, press(t, next.(Model), key), cmd).m
}

func TestFailuresSayWhatToDoNext(t *testing.T) {
	sent := restReq("Create order", "POST", "http://127.0.0.1:1/orders")
	sent.REST.Timeout = 2 * time.Second
	for _, c := range []struct {
		res  core.Result
		err  error
		want []string
	}{
		{err: &core.MissingVariablesError{Names: []string{"base_url", "trace"}}, want: []string{"Not sent:",
			"No value for {{base_url}}, {{trace}}. Pick an environment (ctrl+e) or", "add them to one."}},
		{res: core.Result{Kind: core.KindREST, Reason: core.ReasonTimeout, Err: "timed out after 2s"}, want: []string{
			"Timed out:", "No complete response after 2s. The timeout is in the Settings tab."}},
		{res: core.Result{Kind: core.KindREST, Reason: core.ReasonRefused, Err: "dial tcp 10.0.0.9:1: connect: connection refused"},
			want: []string{"Failed:", "Could not connect to 127.0.0.1:1: connection refused. Is the server", "running?"}},
	} {
		f := sampleFake()
		f.result, f.sendErr, f.sent = c.res, c.err, &sent
		assert.Equal(t, c.want, trimAll(responsePane(sendPlain(t, f))))
	}
}

func TestFailureIsWrappedToThePaneAsItIsNow(t *testing.T) {
	whole := func(m Model) string { return strings.Join(trimAll(responsePane(m)), " ") }
	const said = "Could not connect to 127.0.0.1:1: connection refused. Is the server running?"
	sent := restReq("Create order", "POST", "http://127.0.0.1:1/orders")
	body := strings.Repeat("line\n", 40)
	for name, res := range map[string]core.Result{
		"nothing came back": {Kind: core.KindREST, Reason: core.ReasonRefused, Err: "x"},
		"a response had begun": {Kind: core.KindREST, Reason: core.ReasonRefused, Err: "x",
			REST: &core.RESTResult{Status: 200, StatusText: "OK", Size: 200, Body: []byte(body + "last")}},
	} {
		f := sampleFake()
		f.result, f.sent = res, &sent
		m := start(t, Options{Backend: f, NoColor: true}, 200, 30)
		m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab")
		assert.Contains(t, whole(m), said, "%s: on one line in a wide window", name)
		assert.Contains(t, strings.Join(responsePane(m), "\n"), said, name)

		m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 30}).m
		assert.Contains(t, whole(m), said, "%s: the whole sentence, wrapped, in a narrow one", name)
		assert.NotContains(t, strings.Join(responsePane(m), "\n"), said, name)
		for _, row := range responsePane(m) {
			assert.LessOrEqual(t, displayWidth(row), m.layout.Response.W-2, name)
		}
		if res.REST != nil {
			assert.Contains(t, whole(m), "Received before the failure: line", name)
			assert.Contains(t, whole(press(t, m, "G")), "last", "%s: the end of the body can be reached", name)
			assert.Contains(t, whole(press(t, m, "G")), said, "%s: under the failure, which stays", name)
		}
	}
}
