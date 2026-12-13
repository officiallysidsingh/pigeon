package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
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
		"> 14:05 500 POST /orders?d…  Create o…",
		"  09:41 OK Notifier/Send  Notify",
		"── 2026-11-29 ──",
		"  23:59 200 GET /orders  List orders",
	}, sidebar(m))
	assert.Equal(t, m.hints(), m.footerHints())

	m = press(t, m, "down", "down")
	assert.Equal(t, "> 23:59 200 GET /orders  List orders", sidebar(m)[4], "the date line is skipped")
	m = press(t, m, "down", "k", "j", "up", "up", "up")
	assert.Equal(t, "> 14:05 500 POST /orders?d…  Create o…", sidebar(m)[1])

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
		"> 19:35 500 POST /orders?d…  Create o…",
		"  15:11 OK Notifier/Send  Notify",
		"  05:29 200 GET /orders  List orders",
	}, sidebar(m))
}

// unnamed is e as a request with no name left it.
func unnamed(e core.HistoryEntry) core.HistoryEntry {
	e.Saved.Name = ""
	return e
}

// outcomes is a history of calls that ended in each way, newest first.
func outcomes() *fakeBackend {
	f := sampleFake()
	at := func(m int) time.Time { return time.Date(2026, 11, 30, 21, m, 0, 0, time.UTC) }
	refused := restEntry("6", "", "GET", "https://example.test/x", at(4), 0)
	refused.Result = core.Result{Kind: core.KindREST, Err: "refused"}
	cut := restEntry("5", "", "GET", "https://example.test/cut", at(3), 200)
	cut.Result.Err = "the connection closed"
	stream := unnamed(grpcEntry("3", "pigeon.test.v1.Echo", "Chat", at(1), "OK"))
	stream.Result.GRPC.Messages = []core.StreamMessage{received(1, "{}"), received(2, "{}"), received(3, "{}")}
	dropped := unnamed(grpcEntry("2", "pigeon.test.v1.Echo", "Watch", at(0), ""))
	dropped.Result = core.Result{Kind: core.KindGRPC, Err: "cancelled", GRPC: &core.GRPCResult{}}
	f.history = []core.HistoryEntry{
		restEntry("8", "", "GET", "https://example.test/boom", at(5), 500),
		refused, cut,
		unnamed(grpcEntry("4", "pigeon.test.v1.Echo", "Fail", at(2), "NOT_FOUND")),
		stream, dropped,
		restEntry("1", "", "GET", "https://example.test/moved", at(0), 302),
		restEntry("0", "", "DELETE", "https://example.test/gone", at(0), 404),
		{ID: "x", At: at(0)},
	}
	return f
}

func TestHistoryRowShowsStatus(t *testing.T) {
	// without colour every row says how its call ended
	m := press(t, wide(t, outcomes()), "H")
	assert.Equal(t, []string{
		"── 2026-11-30 ──",
		"> 21:05 500 GET /boom",
		"  21:04 ERR GET /x",
		"  21:03 ERR GET /cut",
		"  21:02 NOT_FOUND Echo/Fail",
		"  21:01 OK Echo/Chat",
		"  21:00 ERR Echo/Watch",
		"  21:00 302 GET /moved",
		"  21:00 404 DELETE /gone",
		"  21:00 ERR",
	}, sidebar(m))
	assert.NotContains(t, view(m), "\x1b")

	// with colour the status has the colour of its class, the time is
	// dimmed and the method keeps its own colour: nothing else says failure
	c := press(t, start(t, Options{Backend: outcomes()}, 160, 30), "H", "down")
	v := view(c)
	for _, want := range []string{
		c.st.serverErr.Render("500"), c.st.failed.Render("ERR"), c.st.codeErr.Render("NOT_FOUND"), c.st.codeOK.Render("OK"),
		c.st.redirect.Render("302"), c.st.clientErr.Render("404"), c.st.stamp.Render("21:05"),
		c.st.method("GET").Render("GET"), c.st.method("DELETE").Render("DELETE"),
	} {
		assert.Contains(t, v, want)
	}
	assert.NotContains(t, v, c.st.failed.Render("21:05"))
}

func TestHistoryRowShowsTheRequestNameWhenThereIsRoom(t *testing.T) {
	f := historyFake()
	// 40 cells: the name follows, and a long address is cut to leave it room
	m := press(t, wide(t, f), "H")
	assert.Equal(t, "> 14:05 500 POST /orders?d…  Create o…", sidebar(m)[1])
	assert.Equal(t, "  23:59 200 GET /orders  List orders", sidebar(m)[4])

	// 30 cells: the address is cut for a short name, and a name that would
	// be cut to a stub is left out
	f.history[2].Saved.Name = "List"
	m = press(t, start(t, Options{Backend: f, NoColor: true}, 120, 30), "H")
	assert.Equal(t, "> 14:05 500 POST /orders?dr…", sidebar(m)[1])
	assert.Equal(t, "  23:59 200 GET /orde…  List", sidebar(m)[4])

	// 24 cells: no room for a name at all
	m = press(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), "H")
	assert.Equal(t, []string{"── 2026-11-30 ──", "> 14:05 500 POST /ord…", "  09:41 OK Notifier/S…", "── 2026-11-29 ──",
		"  23:59 200 GET /orde…"}, sidebar(m))

	// the name is dimmed, and made safe to draw
	f.history[2].Saved.Name = "List \x1b[31morders"
	c := press(t, start(t, Options{Backend: f}, 160, 30), "H")
	assert.Contains(t, view(c), c.st.dim.Render(`List \x1b[31…`))
}

func TestHistoryRowShowsTheHostWhenPathsRepeat(t *testing.T) {
	f := sampleFake()
	at := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	f.history = []core.HistoryEntry{
		restEntry("5", "", "GET", "https://a.test/orders", at, 200),
		restEntry("4", "", "GET", "https://b.test:8443/orders", at, 200),
		restEntry("3", "", "POST", "https://c.test/orders", at, 200),
		restEntry("2", "", "GET", "https://a.test/other", at, 200),
		restEntry("1", "", "GET", "https://a.test/orders", at, 500),
	}
	m := press(t, wide(t, f), "H")
	assert.Equal(t, []string{
		"> 08:00 200 GET a.test/orders",
		"  08:00 200 GET b.test:8443/orders",
		"  08:00 200 POST /orders",
		"  08:00 200 GET /other",
		"  08:00 500 GET a.test/orders",
	}, sidebar(m)[1:], "only the rows that would read the same say where they went")

	// once the filter leaves one host, the rows are told apart without it
	m = press(t, typeText(t, press(t, m, "/"), "a.test"), "enter")
	assert.Equal(t, []string{"> 08:00 200 GET /orders", "  08:00 200 GET /other", "  08:00 500 GET /orders"}, sidebar(m)[2:])

	// the same gRPC method on two servers: the target
	g := sampleFake()
	one, other := grpcEntry("3", "notify.v1.Notifier", "Send", at, "OK"), grpcEntry("2", "notify.v1.Notifier", "Send", at, "OK")
	one.Sent.GRPC.Target, other.Sent.GRPC.Target = "a.test:1", "b.test:2"
	g.history = []core.HistoryEntry{unnamed(one), unnamed(other), unnamed(grpcEntry("1", "notify.v1.Notifier", "Close", at, "OK"))}
	m = press(t, wide(t, g), "H")
	assert.Equal(t, []string{
		"> 08:00 OK a.test:1 Notifier/Send",
		"  08:00 OK b.test:2 Notifier/Send",
		"  08:00 OK Notifier/Close",
	}, sidebar(m)[1:])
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

// TestHistoryShowsTheRestWhenADayIsSkipped: a day that cannot be read is
// said in the bottom line, and the other days are listed.
func TestHistoryShowsTheRestWhenADayIsSkipped(t *testing.T) {
	f := historyFake()
	day := &store.FileError{Path: "history/2026-11-28.jsonl", Err: errors.New("permission \x1b[31mdenied")}
	f.skipped = &store.HistorySkipped{Files: []*store.FileError{day}}
	m := press(t, wide(t, f), "H")
	assert.Len(t, sidebar(m), 5, "the days that could be read")
	assert.Equal(t, `1 day of history could not be read: history/2026-11-28.jsonl: permission \x1b[31mdenied`, m.message)
	assert.Contains(t, footerNote(m), "1 day of history could not be read")

	f.skipped = &store.HistorySkipped{Files: []*store.FileError{day, day}}
	m = press(t, m, "H", "H")
	assert.Len(t, sidebar(m), 5)
	assert.True(t, strings.HasPrefix(m.message, "2 days of history could not be read; the first: history/2026-11-28.jsonl: "), m.message)
}

func TestHistoryFilter(t *testing.T) {
	m := press(t, wide(t, historyFake()), "H", "/")
	assert.Equal(t, dialogHints("filter"), m.footerHints())
	m = typeText(t, m, "ORDERS")
	assert.NotNil(t, m.View().Cursor)
	assert.Equal(t, []string{
		" /ORDERS",
		"── 2026-11-30 ──",
		"> 14:05 500 POST /orders?d…  Create o…",
		"── 2026-11-29 ──",
		"  23:59 200 GET /orders  List orders",
	}, sidebar(m))
	m = send(t, m, tea.PasteMsg{Content: "?"}).m
	m = press(t, m, "enter", "down")
	assert.Equal(t, []string{" /ORDERS?  (esc clears)", "── 2026-11-30 ──", "> 14:05 500 POST /orders?d…  Create o…"}, sidebar(m),
		"enter keeps the filter")
	m = press(t, m, "/", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "zzz")
	m = press(t, m, "enter")
	assert.Equal(t, []string{" /zzz  (esc clears)", " No matches."}, sidebar(m))
	m = press(t, m, "/", "esc")
	assert.Len(t, sidebar(m), 5, "esc clears it")
	m = press(t, m, "/")
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Equal(t, m.filterWidth(), m.hist.field.width)
	assert.True(t, m.typing())
}

// TestEscClearsAKeptHistoryFilter: the first esc clears a filter kept with
// enter and the next leaves the history, as in the tree.
func TestEscClearsAKeptHistoryFilter(t *testing.T) {
	m := press(t, wide(t, historyFake()), "H", "/")
	m = typeText(t, m, "ORDERS")
	m = press(t, m, "enter")
	assert.Equal(t, " /ORDERS  (esc clears)", sidebar(m)[0])
	assert.Contains(t, footer(m), "esc clear filter")
	m = press(t, m, "esc")
	assert.True(t, m.hist.on, "the history stays")
	assert.Empty(t, m.hist.filter)
	assert.Len(t, sidebar(m), 5, "every entry is back")
	assert.NotContains(t, footer(m), "clear filter")
	m = press(t, m, "esc")
	assert.False(t, m.hist.on, "the next esc leaves the history")
}

func TestHistoryRowsFitThePane(t *testing.T) {
	f := historyFake()
	f.history[1] = grpcEntry("2", "very.long.package.name.v1.NotificationService", "SendEverything", f.history[1].At, "OK")
	m := press(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), "H")
	assert.Equal(t, "  09:41 OK Notificati…", sidebar(m)[2], "the service's last name, cut to the pane")
	// a status as wide as the pane leaves no room for anything after it
	f.history[1].Result.GRPC.Code = "UNAUTHENTICATED"
	m = press(t, m, "H", "H")
	assert.Equal(t, "  09:41 UNAUTHENTICAT…", sidebar(m)[2])
	f.history[1].Result.GRPC.Code = "FAILED_PRECONDITION\x1b[2J"
	m = press(t, m, "H", "H")
	assert.Equal(t, "  09:41 FAILED_PRECON…", sidebar(m)[2])
	for _, row := range lines(m) {
		assert.Equal(t, 80, displayWidth(row))
	}
	for i := range 40 {
		f.history = append(f.history, restEntry(fmt.Sprint(i), "x", "GET", "https://e.test/n", f.history[2].At, 200))
	}
	m = press(t, m, "H", "H")
	for range 30 {
		m = press(t, m, "down")
	}
	rows := sidebar(m)
	assert.Contains(t, rows, "> 23:59 200 GET /n  x", "the selection stays in view")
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
		{restEntry("1", "", "GET", "https://e.test", at, 200), "08:00 200 GET /"},
		{restEntry("2", "", "GET", "/relative?x", at, 200), "08:00 200 GET /relative?x"},
		{restEntry("3", "", "GET", "https://e.test/a%2Fb?q=1", at, 200), "08:00 200 GET /a%2Fb?q=1"},
		{restEntry("4", "", "D\x1b[2J", "h://e/\x1b[m", at, 200), `08:00 200 D\x1b[2J h://e/\x1b[m`},
		{restEntry("5", "", "GET", "https://e.test/a", at, 0), "08:00 ERR GET /a"},
		{grpcEntry("6", "a.b.C", "D", at, "OK\x1b[2J"), `08:00 OK\x1b[2J C/D  Notify`},
		{grpcEntry("7", "C", "D", at, "OK"), "08:00 OK C/D  Notify"},
		{core.HistoryEntry{At: at}, "08:00 ERR"},
	} {
		f := sampleFake()
		f.history = []core.HistoryEntry{tt.e}
		got := press(t, wide(t, f), "H")
		assert.Equal(t, "> "+tt.want, sidebar(got)[1])
		assert.NotContains(t, view(got), "\x1b")
	}
}

func TestHistoryFilterMatchesWhatARowCanShow(t *testing.T) {
	// the status, the host, the package and the name match even where the
	// pane is too narrow to show them
	m := press(t, start(t, Options{Backend: historyFake(), NoColor: true}, 80, 24), "H")
	for filter, want := range map[string]string{
		" 500 ": "POST", "example.test/orders?": "POST", "create ord": "POST", "notify.v1": "Notifier", "localhost": "Notifier",
		"14:05 500 post /orders": "POST", " ok ": "Notifier",
	} {
		got := press(t, typeText(t, press(t, m, "/"), filter), "enter")
		require.Len(t, sidebar(got), 3, filter)
		assert.Contains(t, sidebar(got)[2], want, filter)
	}
	got := press(t, typeText(t, press(t, m, "/"), "list orders"), "enter")
	assert.Equal(t, []string{" /list orders  (esc)", "── 2026-11-29 ──", "> 23:59 200 GET /orde…"}, sidebar(got))
}

func TestHistoryHelpAndKeys(t *testing.T) {
	m := press(t, plain(t, historyFake()), "H", "?")
	assert.Equal(t, "History", helpRows(m)[0])
	text := m.helpText()
	own := text[:slices.Index(text, "Collections")]
	assert.True(t, keyRow("/", actHistFilter).in(own))
	assert.False(t, keyRow("n", actNew).in(own), "the tree's keys are not the history's")
	assert.Contains(t, m.helpBox()[0], "Help · History")
}

func TestHistoryWithoutColour(t *testing.T) {
	m := plain(t, historyFake())
	for _, keys := range [][]string{{"H"}, {"H", "/", "x"}, {"H", "down"}, {"H", "?"}} {
		assert.NotContains(t, view(press(t, m, keys...)), "\x1b", "after %v", keys)
	}
}

// TestHistoryRowSaysCancelled: a call the user cancelled is not a failure,
// on either protocol; what says so is the result's reason, never its text.
func TestHistoryRowSaysCancelled(t *testing.T) {
	f := sampleFake()
	at := func(m int) time.Time { return time.Date(2026, 11, 30, 21, m, 0, 0, time.UTC) }
	rest := restEntry("4", "", "GET", "https://example.test/slow", at(4), 0)
	rest.Result = core.Result{Kind: core.KindREST, Err: "context canceled", Reason: core.ReasonCanceled}
	cut := restEntry("3", "", "GET", "https://example.test/cut", at(3), 200)
	cut.Result.Err, cut.Result.Reason = "context canceled", core.ReasonCanceled
	stream := unnamed(grpcEntry("2", "pigeon.test.v1.Echo", "Watch", at(2), ""))
	stream.Result = core.Result{Kind: core.KindGRPC, Err: "cancelled", Reason: core.ReasonCanceled, GRPC: &core.GRPCResult{}}
	timeout := restEntry("1", "", "GET", "https://example.test/late", at(1), 0)
	timeout.Result = core.Result{Kind: core.KindREST, Err: "timed out after 1s", Reason: core.ReasonTimeout}
	said := restEntry("0", "", "GET", "https://example.test/said", at(0), 0)
	said.Result = core.Result{Kind: core.KindREST, Err: "cancelled"}
	server := unnamed(grpcEntry("5", "pigeon.test.v1.Echo", "Fail", at(0), "CANCELLED"))
	f.history = []core.HistoryEntry{rest, cut, stream, timeout, said, server}

	m := press(t, wide(t, f), "H")
	assert.Equal(t, []string{
		"── 2026-11-30 ──",
		"> 21:04 STOPPED GET /slow",
		"  21:03 STOPPED GET /cut",
		"  21:02 STOPPED Echo/Watch",
		"  21:01 ERR GET /late",
		"  21:00 ERR GET /said",
		"  21:00 CANCELLED Echo/Fail",
	}, sidebar(m), "a server's own CANCELLED reads differently without colour too")
	assert.Len(t, sidebar(press(t, typeText(t, press(t, m, "/"), "stopped"), "enter")), 5, "the filter finds them")

	c := press(t, start(t, Options{Backend: f}, 160, 30), "H", "down", "down", "down", "down")
	assert.Contains(t, view(c), c.st.text.Render("STOPPED"))
	assert.NotContains(t, view(c), c.st.failed.Render("STOPPED"))
	assert.Contains(t, view(c), c.st.failed.Render("ERR"))
	assert.Contains(t, view(c), c.st.codeErr.Render("CANCELLED"))
}
