package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// bigTree is a workspace with one collection of 40 requests.
func bigTree() *fakeBackend {
	f := newFake()
	must(f.CreateCollection("big"))
	for i := range 40 {
		must(f.CreateRequest("big", restReq(fmt.Sprintf("req %02d", i), "GET", "")))
	}
	return f
}

func TestSidebarShowsMoreBelow(t *testing.T) {
	m := plain(t, bigTree())
	rows := sidebar(m)
	assert.Equal(t, "> ▾ big", rows[0], "nothing is hidden above")
	assert.Equal(t, "  ↓ 16 more", rows[len(rows)-1], "the row hidden and the 15 below it")
}

func TestSidebarShowsMoreAboveAndBelow(t *testing.T) {
	m := plain(t, bigTree())
	for range 30 {
		m = press(t, m, "j")
	}
	rows := sidebar(m)
	assert.Equal(t, "  ↑ 7 more", rows[0])
	assert.Equal(t, "  ↓ 10 more", rows[len(rows)-1])
	assert.Equal(t, ">   GET  req 29", rows[len(rows)-3+1])
	m = press(t, m, "G")
	rows = sidebar(m)
	assert.Equal(t, "  ↑ 16 more", rows[0])
	assert.Equal(t, ">   GET  req 39", rows[len(rows)-1], "nothing is hidden below")
}

func TestTheSelectionNeverLandsOnACue(t *testing.T) {
	m := plain(t, bigTree())
	for i := range 40 {
		m = press(t, m, "j")
		rows := sidebar(m)
		selected := -1
		for r, row := range rows {
			if strings.HasPrefix(row, ">") {
				selected = r
			}
		}
		assert.GreaterOrEqual(t, selected, 0, "step %d: the selection is in view", i)
		for _, cue := range []string{"↑", "↓"} {
			assert.NotContains(t, rows[selected], cue, "step %d", i)
		}
	}
	for i := range 40 {
		m = press(t, m, "k")
		for _, row := range sidebar(m) {
			if strings.HasPrefix(row, ">") {
				assert.NotContains(t, row, "more", "step %d", i)
			}
		}
	}
}

func TestCueScroll(t *testing.T) {
	for _, tt := range []struct{ offset, cursor, n, h, want int }{
		{0, 0, 10, 5, 0},
		{0, 3, 10, 5, 0}, // the last row is a cue, so row 3 is the last the cursor may be on
		{0, 4, 10, 5, 1}, // so row 4 scrolls: rows 2 to 6, a cue at each end
		{2, 3, 10, 5, 2}, // in the middle
		{2, 2, 10, 5, 1}, // the row under the top cue is row 3; row 2 needs one back
		{1, 1, 10, 5, 0}, // row 1 would be the cue
		{5, 9, 10, 5, 5}, // the end: no cue below
		{0, 9, 10, 5, 5}, // to the end from the top
		{9, 3, 10, 5, 2}, // an offset past the end is first brought back
		{3, 0, 2, 5, 0},  // everything fits
		{3, 3, 10, 0, 0}, // no room
		{0, 4, 10, 2, 3}, // too little for cues: plain scrolling
		{0, 1, 10, 3, 0}, // three rows: a cue, the selection, a cue
		{0, 2, 10, 3, 1},
	} {
		assert.Equal(t, tt.want, cueScroll(tt.offset, tt.cursor, tt.n, tt.h), "%+v", tt)
	}
}

func TestCueRows(t *testing.T) {
	st := newStyles(true)
	rows := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprint("row", i)
		}
		return out
	}
	assert.Equal(t, []string{"row0", "row1", "row2"}, cueRows(st, rows(3), 0, 3, 12), "all shown")
	assert.Equal(t, []string{"↑ 6 more", "row1", "row2"}, trimAll(cueRows(st, rows(3), 5, 8, 12)))
	assert.Equal(t, []string{"row0", "row1", "↓ 4 more"}, trimAll(cueRows(st, rows(3), 0, 6, 12)))
	assert.Equal(t, []string{"row0", "row1"}, cueRows(st, rows(2), 3, 9, 12), "too short for cues")
	assert.Equal(t, 12, displayWidth(cueRows(newStyles(false), rows(3), 5, 8, 12)[0]))
	coloured := newStyles(false)
	assert.Equal(t, coloured.cue("↑", 6, 12), cueRows(coloured, rows(3), 5, 8, 12)[0])
	assert.Contains(t, coloured.cue("↑", 6, 12), "\x1b[", "dim")
}

// manyEntries is a history of n entries, one every hour, newest first.
func manyEntries(n int) []core.HistoryEntry {
	var out []core.HistoryEntry
	start := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC)
	for i := range n {
		out = append(out, restEntry(fmt.Sprint(i), fmt.Sprintf("Req %02d", i), "GET", "https://example.test/orders", start.Add(-time.Duration(i)*time.Hour), 200))
	}
	return out
}

func TestHistoryShowsMoreBelow(t *testing.T) {
	f := sampleFake()
	f.history = manyEntries(60)
	m := press(t, wide(t, f), "H")
	rows := sidebar(m)
	assert.True(t, strings.HasPrefix(rows[0], "── "), rows[0])
	assert.True(t, strings.HasPrefix(rows[len(rows)-1], "  ↓ "), rows[len(rows)-1])
	assert.True(t, strings.HasSuffix(rows[len(rows)-1], " more"))
	m = press(t, m, "G")
	rows = sidebar(m)
	assert.True(t, strings.HasPrefix(rows[0], "  ↑ "), rows[0])
	assert.NotContains(t, rows[len(rows)-1], "more", "the oldest entry is the last row")
	assert.True(t, strings.HasPrefix(rows[len(rows)-1], ">"))
	for range 59 {
		m = press(t, m, "k")
		for _, r := range sidebar(m) {
			if strings.HasPrefix(r, ">") {
				assert.NotContains(t, r, "more")
			}
		}
	}
}

func TestHistoryDateStaysAboveTheSelection(t *testing.T) {
	f := sampleFake()
	f.history = manyEntries(60)
	m := press(t, wide(t, f), "H")
	for range 59 {
		m = press(t, m, "j")
		rows := sidebar(m)
		if strings.HasPrefix(rows[0], "  ↑") {
			// the newest entry of each older day is the one at 23:00
			assert.False(t, strings.HasPrefix(rows[1], "> 23:00"), "the cue must not hide the date: %q", rows[:3])
		}
	}
}

// TestHistoryDateNeverPutsTheSelectionOnACue: with a list three rows tall the
// date above the selection cannot be had without the selection under the cue
// at the bottom, so the date gives way.
func TestHistoryDateNeverPutsTheSelectionOnACue(t *testing.T) {
	f := sampleFake()
	f.history = manyEntries(30)
	m := press(t, wide(t, f), "H")
	for _, rows := range []int{3, 4, 5} {
		m.layout.Sidebar.H = rows + 2
		require.Equal(t, rows, m.historyHeight())
		lines := m.historyLines()
		for at, l := range lines {
			if l.entry < 0 {
				continue
			}
			m.hist.cursor = l.entry
			m.syncHistory()
			row := at - m.hist.offset
			assert.GreaterOrEqual(t, row, 0, "h=%d line %d: in view", rows, at)
			assert.Less(t, row, rows, "h=%d line %d: in view", rows, at)
			if len(lines) > rows && rows >= minCued {
				below := min(len(lines)-m.hist.offset-rows, 1)
				assert.LessOrEqual(t, row, rows-1-below, "h=%d line %d: not on the cue below", rows, at)
				above := min(m.hist.offset, 1)
				assert.GreaterOrEqual(t, row, above, "h=%d line %d: not on the cue above", rows, at)
			}
		}
	}
}

func TestRevealDate(t *testing.T) {
	assert.Equal(t, 8, revealDate(3, 10, 30, 5), "room for the date, the selection and a cue")
	assert.Equal(t, 3, revealDate(3, 10, 30, 3), "no room for all three: unchanged")
	assert.Equal(t, 3, revealDate(3, 10, 30, 2), "too short for cues")
	assert.Equal(t, 8, revealDate(3, 10, 12, 5), "the end of the list has no cue below")
	assert.Equal(t, 0, revealDate(3, 1, 30, 3), "the very top")
}
