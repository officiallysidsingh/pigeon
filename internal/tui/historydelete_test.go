package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// selectedID is the ID of the entry the history has selected.
func selectedID(t *testing.T, m Model) string {
	t.Helper()
	e, ok := m.selectedEntry()
	require.True(t, ok)
	return e.ID
}

func TestHistoryDeleteAsks(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H", "d")
	require.IsType(t, histDeleteDialog{}, m.dlg)
	text := dialogText(m)
	assert.Contains(t, text, "Delete")
	assert.Contains(t, text, "Delete this entry? This cannot be undone.")
	assert.Equal(t, dialogHints("delete"), m.footerHints())
	assert.False(t, m.typing())
	assert.Nil(t, m.View().Cursor)
	assert.Zero(t, count(f.calls, "DeleteHistoryEntry"), "nothing is deleted before the answer")
}

func TestHistoryDeleteCancels(t *testing.T) {
	for _, k := range []string{"n", "esc", "x", "Y"} {
		f := historyFake()
		m := press(t, wide(t, f), "H", "d", k)
		assert.Nil(t, m.dlg, k)
		assert.Zero(t, count(f.calls, "DeleteHistoryEntry"), k)
		assert.Len(t, m.hist.entries, 3, k)
	}
}

func TestHistoryDeleteRemoves(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H", "down", "d", "y")
	assert.Contains(t, f.calls, "DeleteHistoryEntry 2")
	assert.Nil(t, m.dlg)
	assert.False(t, m.hist.removing)
	assert.Equal(t, []string{
		"── 2026-11-30 ──",
		"  14:05 500 POST /orders?d…  Create o…",
		"── 2026-11-29 ──",
		"> 23:59 200 GET /orders  List orders",
	}, sidebar(m), "the entry that was below is selected")
	assert.Empty(t, m.message)

	m = press(t, m, "d", "y")
	assert.Equal(t, "3", selectedID(t, m), "the last one deleted: the one above is selected")
	m = press(t, m, "d", "y")
	assert.Equal(t, []string{" No history yet. Send a request to see", " it here."}, sidebar(m))
	m = press(t, m, "d")
	assert.Nil(t, m.dlg, "nothing to delete")
}

func TestHistoryDeleteWithFilter(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H", "/", "o", "r", "d", "e", "r", "s", "enter")
	require.Equal(t, "3", selectedID(t, m))
	m = press(t, m, "d", "y")
	assert.Equal(t, "1", selectedID(t, m), "the next entry shown, not the one the filter hides")
	assert.Equal(t, "orders", m.hist.filter)
}

func TestHistoryDeleteFails(t *testing.T) {
	f := historyFake()
	f.fail["DeleteHistoryEntry"] = errors.New("read-only file system")
	m := press(t, wide(t, f), "H", "down", "d", "y")
	assert.Equal(t, "The entry could not be deleted: read-only file system", m.message)
	assert.True(t, m.failed)
	assert.Len(t, m.hist.entries, 3)
	assert.Equal(t, "2", selectedID(t, m), "the selection stays")
}

func TestHistoryDeleteListFails(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H", "d")
	f.fail["History"] = errors.New("gone")
	m = press(t, m, "y")
	assert.Contains(t, sidebarText(m), "gone")
	_, ok := m.selectedEntry()
	assert.False(t, ok)
}

// TestHistoryRemovalRunsOneAtATime: while an entry is being deleted d and D
// do nothing, and an answer for a history that was left is dropped.
func TestHistoryRemovalRunsOneAtATime(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H", "d")
	next, running := m.Update(keyMsg("y"))
	m = next.(Model)
	require.True(t, m.hist.removing)
	m = press(t, m, "d", "D")
	assert.Nil(t, m.dlg)
	assert.Zero(t, count(f.calls, "HistoryCount"))

	left := press(t, m, "H")
	left = settle(t, left, running).m
	assert.False(t, left.hist.on)
	assert.Empty(t, left.hist.entries, "a history that was left is not filled")

	back := press(t, press(t, m, "H"), "H")
	n := count(f.calls, "History 200")
	back = settle(t, back, running).m
	assert.False(t, back.hist.removing)
	assert.Greater(t, count(f.calls, "History 200"), n)
	assert.Len(t, back.hist.entries, 2, "as the latest visit read it")
}

func TestHistoryDeleteInASmallWindow(t *testing.T) {
	f := historyFake()
	m := send(t, press(t, wide(t, f), "H", "d"), windowSize(60, 10)).m
	assert.Contains(t, view(m), "Delete this entry? y/n")
	m = press(t, m, "x")
	require.NotNil(t, m.dlg, "only its answers answer it")
	m = press(t, m, "y")
	assert.Contains(t, f.calls, "DeleteHistoryEntry 3")
}

func TestGoldenHistoryDelete(t *testing.T) {
	m := send(t, press(t, plain(t, historyFake()), "H", "d"), windowSize(80, 24)).m
	teatest.RequireEqualOutput(t, []byte(view(m)))
}

func TestHistoryClearAsksWithTheTrueTotal(t *testing.T) {
	f := historyFake()
	f.total = 431
	m := press(t, wide(t, f), "H", "D")
	require.IsType(t, histClearDialog{}, m.dlg)
	text := dialogText(m)
	assert.Contains(t, text, "Clear history")
	assert.Contains(t, text, "Delete all 431 history entries?")
	assert.Contains(t, text, cannotUndo)
	assert.Equal(t, dialogHints("clear-history"), m.footerHints())
	assert.False(t, m.typing())
	assert.Nil(t, m.View().Cursor)
	assert.Zero(t, count(f.calls, "ClearHistory"))
}

func TestHistoryClearWording(t *testing.T) {
	for _, c := range []struct {
		n, days int
		want    string
	}{
		{2, 0, "Delete all 2 history entries?"},
		{1, 0, "Delete the only history entry?"},
		{12, 1, "Delete all 12 history entries and the 1 day that could not be read?"},
		{0, 2, "Delete the 2 days that could not be read?"},
	} {
		assert.Equal(t, c.want, histClearDialog{n: c.n, days: c.days}.ask())
	}
}

func TestHistoryClearNeedsCapitalY(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H", "D", "y")
	require.NotNil(t, m.dlg, "y does not delete everything")
	assert.Contains(t, dialogText(m), needCapital)
	assert.Zero(t, count(f.calls, "ClearHistory"))

	m = press(t, m, "Y")
	assert.Nil(t, m.dlg)
	assert.Equal(t, 1, count(f.calls, "ClearHistory"))
	assert.Equal(t, []string{" No history yet. Send a request to see", " it here."}, sidebar(m))
	assert.Empty(t, m.message)
}

func TestHistoryClearCancels(t *testing.T) {
	for _, k := range []string{"n", "esc", "x"} {
		f := historyFake()
		m := press(t, wide(t, f), "H", "D", k)
		assert.Nil(t, m.dlg, k)
		assert.Zero(t, count(f.calls, "ClearHistory"), k)
	}
}

func TestHistoryClearNothing(t *testing.T) {
	f := sampleFake()
	m := press(t, wide(t, f), "H", "D")
	assert.Nil(t, m.dlg)
	assert.Equal(t, "There is no history to clear.", m.message)
	assert.False(t, m.hist.removing)
}

func TestHistoryClearCountFails(t *testing.T) {
	f := historyFake()
	f.fail["HistoryCount"] = errors.New("history is a file")
	m := press(t, wide(t, f), "H", "D")
	assert.Nil(t, m.dlg)
	assert.Equal(t, "The history could not be counted: history is a file", m.message)
	assert.True(t, m.failed)
}

// TestHistoryClearSaysTheDaysItCannotRead: clearing removes the days that
// cannot be read too, so the question says so.
func TestHistoryClearSaysTheDaysItCannotRead(t *testing.T) {
	f := historyFake()
	day := &store.FileError{Path: "history/2026-11-28.jsonl", Err: errors.New("permission denied")}
	f.fail["HistoryCount"] = &store.HistorySkipped{Files: []*store.FileError{day}}
	m := press(t, wide(t, f), "H", "D")
	require.IsType(t, histClearDialog{}, m.dlg)
	assert.Equal(t, "Delete all 3 history entries and the 1 day that could not be read?", m.dlg.(histClearDialog).ask())
	text := dialogText(m)
	assert.Contains(t, text, "│ Delete all 3 history entries and the 1 day that")
	assert.Contains(t, text, "│ could not be read?")
	assert.Contains(t, text, "│ "+cannotUndo)
}

func TestHistoryClearFails(t *testing.T) {
	f := historyFake()
	f.fail["ClearHistory"] = errors.New("read-only file system")
	m := press(t, wide(t, f), "H", "D", "Y")
	assert.Equal(t, "The history could not be cleared: read-only file system", m.message)
	assert.Len(t, m.hist.entries, 3)
}

// TestHistoryClearCountArrivesLate: the count of a history that was left,
// or that comes while another dialog is open, asks nothing.
func TestHistoryClearCountArrivesLate(t *testing.T) {
	f := historyFake()
	m := press(t, wide(t, f), "H")
	next, counting := m.Update(keyMsg("D"))
	m = next.(Model)
	require.True(t, m.hist.removing)

	left := settle(t, press(t, m, "H"), counting).m
	assert.Nil(t, left.dlg)

	asked := press(t, m, "?")
	asked.help = false
	asked = asked.ask(quitDialog{})
	asked = settle(t, asked, counting).m
	assert.IsType(t, quitDialog{}, asked.dlg)
	assert.False(t, asked.hist.removing)
}

func TestHistoryClearInASmallWindow(t *testing.T) {
	f := historyFake()
	m := send(t, press(t, wide(t, f), "H", "D"), windowSize(60, 10)).m
	assert.Contains(t, view(m), "Delete all 3 history entries? Y/n")
	m = press(t, m, "y")
	assert.Contains(t, view(m), "Delete all 3 history entries? Press Y (shift+y).")
	m = press(t, m, "Y")
	assert.Equal(t, 1, count(f.calls, "ClearHistory"))
}

func TestGoldenHistoryClear(t *testing.T) {
	m := send(t, press(t, plain(t, historyFake()), "H", "D", "y"), windowSize(80, 24)).m
	teatest.RequireEqualOutput(t, []byte(view(m)))
}

// TestHistoryRemovalKeys: d and D are in the key table, hinted in the
// footer and listed in the help.
func TestHistoryRemovalKeys(t *testing.T) {
	m := press(t, wide(t, historyFake()), "H")
	hints := strings.Join(m.hints(), "  ")
	assert.Contains(t, hints, "d delete")
	assert.Contains(t, hints, "D clear")
	help := strings.Join(press(t, m, "?").helpText(), "\n")
	assert.Contains(t, help, actHistDelete)
	assert.Contains(t, help, actHistClear)

	empty := press(t, wide(t, sampleFake()), "H")
	assert.NotContains(t, strings.Join(empty.hints(), "  "), "d delete", "no entry to delete")
}
