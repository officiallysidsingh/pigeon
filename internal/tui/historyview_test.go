package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// restEntry is a history entry of a REST request named name, sent to url at
// at with status.
func restEntry(id, name, method, url string, at time.Time, status int) core.HistoryEntry {
	saved := restReq(name, method, url)
	return core.HistoryEntry{ID: id, At: at, Ref: "orders-api/" + fakeSlug(name), Saved: saved, Sent: saved,
		Result: core.Result{Kind: core.KindREST, Started: at, REST: &core.RESTResult{Status: status, StatusText: "x"}}}
}

// grpcEntry is a history entry of a gRPC call of service/method, with code.
func grpcEntry(id, service, method string, at time.Time, code string) core.HistoryEntry {
	r := grpcReq("Notify", "localhost:50051", service, method)
	return core.HistoryEntry{ID: id, At: at, Ref: "go-notify/notify", Saved: r, Sent: r,
		Result: core.Result{Kind: core.KindGRPC, Started: at, GRPC: &core.GRPCResult{Code: code}}}
}

// historyFake is the sample workspace with a history, newest first: a
// failed POST and a gRPC call on 30 November and a GET on 29 November, UTC.
func historyFake() *fakeBackend {
	f := sampleFake()
	day := func(d, h, m int) time.Time { return time.Date(2026, 11, d, h, m, 0, 0, time.UTC) }
	f.history = []core.HistoryEntry{
		restEntry("3", "Create order", "POST", "https://example.test/orders?dry=1", day(30, 14, 5), 500),
		grpcEntry("2", "notify.v1.Notifier", "Send", day(30, 9, 41), "OK"),
		restEntry("1", "List orders", "GET", "https://example.test/orders", day(29, 23, 59), 200),
	}
	return f
}

// wide starts a plain interface over b, 160×30: its sidebar is 40 wide.
func wide(t *testing.T, b Backend) Model {
	t.Helper()
	return start(t, Options{Backend: b, NoColor: true}, 160, 30)
}

func TestHistoryListNewestFirst(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H")
	assert.Contains(t, f.calls, "History 200")
	assert.Contains(t, lines(m)[1], "History")
	assert.Equal(t, []string{
		"── 2026-11-30 ──",
		"> 14:05  POST /orders?dry=1",
		"  09:41  notify.v1.Notifier/Send",
		"── 2026-11-29 ──",
		"  23:59  GET /orders",
	}, sidebar(m))
	assert.Equal(t, hintsFor(PaneHistory), m.footerHints())

	m = press(t, m, "down", "down")
	assert.Equal(t, "> 23:59  GET /orders", sidebar(m)[4], "the date line is skipped")
	m = press(t, m, "down", "k", "j", "up", "up", "up")
	assert.Equal(t, "> 14:05  POST /orders?dry=1", sidebar(m)[1])

	m = press(t, m, "H")
	assert.False(t, m.hist.on)
	assert.Contains(t, lines(m)[1], "Collections")
	m = press(t, m, "H", "esc")
	assert.False(t, m.hist.on, "esc goes back too")
	assert.Equal(t, 2, count(f.calls, "History 200"), "read again each time")
}

func TestHistoryTimesAreLocal(t *testing.T) {
	m := wide(t, historyFake())
	m.zone = time.FixedZone("IST", 5*3600+1800)
	m = press(t, m, "H")
	assert.Equal(t, []string{
		"── 2026-11-30 ──",
		"> 19:35  POST /orders?dry=1",
		"  15:11  notify.v1.Notifier/Send",
		"  05:29  GET /orders",
	}, sidebar(m))
}

func TestHistoryFailedOutcomeInErrorStyle(t *testing.T) {
	f := historyFake()
	f.history = append(f.history, restEntry("0", "x", "GET", "http://[::1", f.history[2].At, 0))
	f.history[3].Result = core.Result{Kind: core.KindREST, Err: "refused"}
	f.history = append(f.history, grpcEntry("9", "a.B", "C", f.history[2].At, "NOT_FOUND"))
	m := press(t, start(t, Options{Backend: f}, 160, 30), "H")
	v := view(m)
	assert.Contains(t, v, m.st.failed.Render("14:05  POST /orders?dry=1"), "a status of 500")
	assert.Contains(t, v, m.st.failed.Render("23:59  GET http://[::1"), "a transport failure, its address as it is")
	assert.Contains(t, v, m.st.failed.Render("23:59  a.B/C"), "a gRPC status other than OK")
	assert.Contains(t, v, m.st.stamp.Render("09:41"))
	assert.NotContains(t, v, m.st.failed.Render("09:41"))
}

func TestHistoryStates(t *testing.T) {
	f := sampleFake()
	m := plain(t, f)
	next, load := m.Update(keyMsg("H"))
	m = next.(Model)
	assert.Equal(t, []string{" Loading…"}, sidebar(m))
	m = settle(t, m, load).m
	assert.Equal(t, []string{" No history yet. Send a", " request to see it", " here."}, sidebar(m))
	m = press(t, m, "enter", "down", "/", "esc")
	assert.True(t, m.hist.on)

	f.fail["History"] = errors.New("history: \x1b[31mbroken")
	m = press(t, m, "esc", "H")
	assert.Contains(t, strings.Join(sidebar(m), ""), `history: \x1b[31mbroken`)

	// a late answer for an earlier visit is dropped
	delete(f.fail, "History")
	f.history = historyFake().history
	next, stale := press(t, m, "H").Update(keyMsg("H"))
	m = press(t, next.(Model), "H", "H")
	f.history = nil
	m = settle(t, m, stale).m
	assert.Len(t, sidebar(m), 5, "the entries of the latest visit stay")
}

func TestHistoryFilter(t *testing.T) {
	m := press(t, wide(t, historyFake()), "H", "/")
	assert.Equal(t, dialogHints("filter"), m.footerHints())
	m = typeText(t, m, "ORDERS")
	assert.NotNil(t, m.View().Cursor)
	assert.Equal(t, []string{
		" /ORDERS",
		"── 2026-11-30 ──",
		"> 14:05  POST /orders?dry=1",
		"── 2026-11-29 ──",
		"  23:59  GET /orders",
	}, sidebar(m))
	m = send(t, m, tea.PasteMsg{Content: "?"}).m
	m = press(t, m, "enter", "down")
	assert.Equal(t, []string{" /ORDERS?", "── 2026-11-30 ──", "> 14:05  POST /orders?dry=1"}, sidebar(m),
		"enter keeps the filter")
	m = press(t, m, "/", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "zzz")
	m = press(t, m, "enter")
	assert.Equal(t, []string{" /zzz", " No matches."}, sidebar(m))
	m = press(t, m, "/", "esc")
	assert.Len(t, sidebar(m), 5, "esc clears it")
	m = press(t, m, "/")
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Equal(t, m.filterWidth(), m.hist.field.width)
	assert.True(t, m.typing())
}

func TestHistoryRowsFitThePane(t *testing.T) {
	f := historyFake()
	f.history[1] = grpcEntry("2", "very.long.package.name.v1.NotificationService", "SendEverything", f.history[1].At, "OK")
	m := press(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), "H")
	assert.Equal(t, "  09:41  Notification…", sidebar(m)[2], "a narrow pane shows the service's last name")
	for i := range 40 {
		f.history = append(f.history, restEntry(fmt.Sprint(i), "x", "GET", "https://e.test/n", f.history[2].At, 200))
	}
	m = press(t, m, "H", "H")
	for range 30 {
		m = press(t, m, "down")
	}
	rows := sidebar(m)
	assert.Contains(t, rows, "> 23:59  GET /n", "the selection stays in view")
	assert.LessOrEqual(t, len(rows), m.layout.Sidebar.H-2)
	for range 30 {
		m = press(t, m, "up")
	}
	assert.Equal(t, "── 2026-11-30 ──", sidebar(m)[0], "the first entry of a day comes with its date")
}

func TestHistoryEntryLabels(t *testing.T) {
	at := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		e    core.HistoryEntry
		want string
	}{
		{restEntry("1", "a", "GET", "https://e.test", at, 200), "08:00  GET /"},
		{restEntry("2", "a", "GET", "/relative?x", at, 200), "08:00  GET /relative?x"},
		{restEntry("3", "a", "GET", "https://e.test/a%2Fb?q=1", at, 200), "08:00  GET /a%2Fb?q=1"},
		{restEntry("4", "a", "DEL\x1b[2J", "https://e.test/\x1b[31m", at, 200), `08:00  DEL\x1b[2J https://e.test/\x1b[31m`},
		{core.HistoryEntry{At: at}, "08:00  "},
	} {
		assert.Equal(t, tt.want, entryText(time.UTC, tt.e))
	}
}

func TestHistoryHelpAndKeys(t *testing.T) {
	m := press(t, plain(t, historyFake()), "H", "?")
	assert.Contains(t, helpRows(m)[0], "Anywhere")
	text := m.helpText()
	assert.Contains(t, text, "History")
	assert.True(t, keyRow("/", actHistFilter).in(text))
	assert.False(t, keyRow("n", actNew).in(text), "the tree's keys are not the history's")
	assert.Contains(t, m.helpBox()[0], "Help · History")
}

func TestHistoryWithoutColour(t *testing.T) {
	m := plain(t, historyFake())
	for _, keys := range [][]string{{"H"}, {"H", "/", "x"}, {"H", "down"}, {"H", "?"}} {
		assert.NotContains(t, view(press(t, m, keys...)), "\x1b", "after %v", keys)
	}
}
