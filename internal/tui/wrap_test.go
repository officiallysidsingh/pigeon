package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

func TestWrapLine(t *testing.T) {
	const lead = "> "
	for name, tt := range map[string]struct {
		line   string
		w      int
		rows   []string
		starts []int
	}{
		"fits":             {"abcd", 5, []string{"abcd"}, []int{0}},
		"empty":            {"", 5, []string{""}, []int{0}},
		"exactly full":     {"abcde", 5, []string{"abcde"}, []int{0}},
		"one over":         {"abcdef", 5, []string{"abcde", "> f"}, []int{0, 5}},
		"three rows":       {"abcdefghijkl", 5, []string{"abcde", "> fgh", "> ijk", "> l"}, []int{0, 5, 8, 11}},
		"wide characters":  {"長長長長長", 5, []string{"長長", "> 長", "> 長", "> 長"}, []int{0, 6, 9, 12}},
		"a wide one stays": {"abcd長", 5, []string{"abcd", "> 長"}, []int{0, 4}},
		"a family":         {"a" + family + family, 4, []string{"a" + family, "> " + family}, []int{0, 1 + len(family)}},
		"a flag":           {"a" + flag + flag, 4, []string{"a" + flag, "> " + flag}, []int{0, 1 + len(flag)}},
		"an accent":        {"abc" + accent + "d", 5, []string{"abc" + accent + "d"}, []int{0}},
	} {
		rows, starts := wrapLine(tt.line, tt.w, lead)
		assert.Equal(t, tt.rows, rows, name)
		assert.Equal(t, tt.starts, starts, name)
		for _, r := range rows {
			assert.LessOrEqual(t, displayWidth(r), tt.w, "%s: %q", name, r)
		}
	}
	rows, _ := wrapLine("abc", 1, "> ")
	assert.Equal(t, []string{"a", "> b", "> c"}, rows, "a row always takes a character")
}

func TestWrapLineKeepsStylesAcrossRows(t *testing.T) {
	st := newStyles(false)
	line := st.synString.Render(strings.Repeat("a", 12)) + "plain" + st.synNumber.Render("42")
	rows, _ := wrapLine(line, 5, st.dim.Render(wrapLead))
	require.Greater(t, len(rows), 3)
	var text strings.Builder
	for i, r := range rows {
		assert.LessOrEqual(t, displayWidth(r), 5, "row %d", i)
		if sgr := sgrSeq.FindAllString(r, -1); len(sgr) > 0 {
			assert.Contains(t, []string{ansi.ResetStyle, "\x1b[0m"}, sgr[len(sgr)-1], "row %d closes its style: %q", i, r)
		}
		text.WriteString(strings.TrimPrefix(ansi.Strip(r), wrapLead))
	}
	assert.Equal(t, strings.Repeat("a", 12)+"plain42", text.String())
	assert.Contains(t, rows[1], "\x1b[38;2;166;227;161ma", "the colour is taken up again on the next row")
	assert.Equal(t, 1, strings.Count(rows[len(rows)-1], "42"))
	again, _ := wrapLine(st.dim.Render("ab")+"\x1b[0mcdefg", 3, "")
	assert.Equal(t, []string{st.dim.Render("ab") + "\x1b[0mc", "def", "g"}, again, "an explicit reset ends the style")
}

func TestWrapLinesSpans(t *testing.T) {
	st := newStyles(true)
	rows, spans := wrapLines(st, []string{"abcdefghij", "k", "", "lmnopqrstu"}, 5, 7)
	assert.Equal(t, []string{"abcde", "↪ fgh", "↪ ij", "k", "", "lmnop", "↪ qrs", "↪ tu"}, rows)
	assert.Equal(t, []span{{7, 0, 5}, {7, 5, 8}, {7, 8, -1}, {8, 0, -1}, {9, 0, -1}, {10, 0, 5}, {10, 5, 8}, {10, 8, -1}}, spans)
}

func TestWrapToggle(t *testing.T) {
	long := strings.Repeat("0123456789", 20)
	f := sampleFake()
	f.result = restBody("short\n" + long + "\nlast")
	m := sendPlain(t, f)
	w := m.layout.Response.W - 3
	rows := responsePane(m)
	assert.Equal(t, " short", rows[1])
	assert.Equal(t, " "+long[:w], rows[2], "the first row is a whole row of the line")
	assert.True(t, strings.HasPrefix(rows[3], " ↪ "+long[w:w+5]), "the next ones continue it: %q", rows[3])
	assert.Equal(t, " last", rows[len(rows)-1])
	assert.Contains(t, footer(m), "w unwrap")
	var back strings.Builder
	for _, r := range rows[2 : len(rows)-1] {
		back.WriteString(strings.TrimPrefix(strings.TrimPrefix(r, " "), "↪ "))
	}
	assert.Equal(t, long, back.String(), "nothing is lost")

	assert.Equal(t, view(m), view(press(t, m, "left")), "sideways does nothing while wrapped")
	assert.Equal(t, view(m), view(press(t, m, "right")))

	cut := press(t, m, "w")
	rows = responsePane(cut)
	assert.True(t, strings.HasSuffix(rows[2], "…"), rows[2])
	assert.Equal(t, " last", rows[3])
	assert.Contains(t, footer(cut), "w wrap")
	assert.NotContains(t, footer(cut), "unwrap")
	assert.NotEqual(t, view(cut), view(press(t, cut, "right")), "sideways works on cut lines")

	again := press(t, cut, "w")
	assert.Equal(t, view(m), view(again), "wrapped again")

	// the choice lasts for the session, across responses
	next := press(t, cut, "shift+tab", "ctrl+s", "tab")
	assert.True(t, strings.HasSuffix(responsePane(next)[2], "…"), "the next response is cut too")
}

func TestWrapKeepsTheLineAtTheTop(t *testing.T) {
	f := sampleFake()
	f.result = restBody(strings.Repeat("0123456789", 30) + "\n" + numberedLines(60))
	m := press(t, sendPlain(t, f), "pgdown", "pgdown")
	top := responsePane(m)[1]
	require.True(t, strings.HasPrefix(strings.TrimSpace(top), "line "), top)
	assert.Equal(t, top, responsePane(press(t, m, "w"))[1], "unwrapping keeps the line in place")
	assert.Equal(t, top, responsePane(press(t, m, "w", "w"))[1], "and so does wrapping again")
}

func TestWrapPositionCountsSourceLines(t *testing.T) {
	f := sampleFake()
	f.result = restBody(strings.Repeat("0123456789", 90) + "\nsecond\nthird")
	m := sendPlain(t, f)
	assert.Contains(t, bottomBorder(m), " 1-1 of 3 ┘", "the first line takes the whole pane")
	m = press(t, m, "G")
	assert.Contains(t, bottomBorder(m), "-3 of 3 ┘")
	assert.NotContains(t, bottomBorder(press(t, m, "w")), "of", "cut, the three lines fit")
}

func TestWrapWideCharactersAndHeaders(t *testing.T) {
	f := sampleFake()
	f.result = restBody(strings.Repeat("長", 120))
	f.result.REST.Headers = nil
	m := sendPlain(t, f)
	var text string
	for _, r := range responsePane(m)[1:] {
		assert.LessOrEqual(t, displayWidth(r), m.layout.Response.W-2)
		text += strings.TrimPrefix(strings.TrimPrefix(r, " "), "↪ ")
	}
	assert.Equal(t, strings.Repeat("長", 120), strings.ReplaceAll(text, " ", ""), "no wide character is split")

	f.result = created()
	f.result.REST.Headers = append(f.result.REST.Headers, core.Pair{Name: "X-Long", Value: strings.Repeat("v", 200), Enabled: true})
	m = press(t, sendPlain(t, f), "]")
	assert.True(t, strings.HasPrefix(responsePane(m)[3], " ↪ "), "headers wrap too: %q", responsePane(m))
}

func TestWrapNeedsRoom(t *testing.T) {
	st := newStyles(true)
	b := newBody([]string{strings.Repeat("x", 30)}).reflow(st, minWrap-1, true).resize(minWrap-1, 3)
	assert.False(t, b.wrapped, "a pane that narrow cuts")
	b = b.reflow(st, minWrap, true).resize(minWrap, 3)
	assert.True(t, b.wrapped)
	again := b.reflow(st, minWrap, true)
	assert.Equal(t, b.rows, again.rows, "asking again changes nothing")
	assert.Same(t, &b.rows[0], &again.rows[0], "and does not lay them out again")
}

func TestWrapOnAHugeLine(t *testing.T) {
	st := newStyles(true)
	const w, h = 80, 10
	huge := strings.Repeat("0123456789", 1<<20) // 10 MiB
	b := newBody([]string{huge}).reflow(st, w, true).resize(w, h)
	require.True(t, b.wrapped)
	assert.Greater(t, len(b.rows), 100000)
	measured := 0
	b.measure = func(s string) int { measured += len(s); return displayWidth(s) }
	for _, how := range []string{"pgdown", "pgdown", "down", "bottom", "pgup", "top"} {
		b = b.scroll(how)
		rows := b.View(st)
		require.Len(t, rows, h)
		for _, r := range rows {
			assert.Equal(t, w, displayWidth(r))
		}
	}
	assert.LessOrEqual(t, measured, 6*h*(w+len(wrapLead)+4), "only the rows in view were measured, not the line of %d bytes", len(huge))

	first, last, total := b.scroll("bottom").position()
	assert.Equal(t, []int{1, 1, 1}, []int{first, last, total})
}

func TestWrapAHugeResponseThroughTheModel(t *testing.T) {
	f := sampleFake()
	f.result = restBody(strings.Repeat("a", 10<<20))
	m := sendPlain(t, f)
	assert.Contains(t, bottomBorder(m), " 1-1 of 1 ┘")
	m = press(t, m, "G")
	rows := responsePane(m)
	assert.Equal(t, 1+m.layout.Response.H-3, len(rows))
	assert.True(t, strings.HasPrefix(rows[1], " ↪ a"))
}

func TestStreamWraps(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(received(1, `{"text":"`+strings.Repeat("x", 200)+`"}`))
	m, read = pump(t, m, read, 1)
	w := m.layout.Response.W - 3
	rows := responsePane(m)
	assert.Equal(t, " "+strings.Repeat("x", 0)+`    "text": "`+strings.Repeat("x", w-13), rows[3], "a long line is wrapped")
	assert.True(t, strings.HasPrefix(rows[4], " ↪ x"), rows[4])
	assert.Equal(t, view(m), view(press(t, m, "right")), "no sideways while wrapped")

	s.emit(received(2, `{"text":"`+strings.Repeat("y", 100)+`"}`))
	m, read = pump(t, m, read, 1)
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "↪ y", "a message that comes later is wrapped too")

	m = press(t, m, "w")
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "…", "cut")
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "↪")
	m = press(t, m, "w", "g")
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "↪ x")
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}).m
	assert.Contains(t, strings.Join(responsePane(m), "\n"), "↪ x", "wrapped again for the new width")
	s.Cancel()
	_ = settle(t, m, read)
}

func TestStreamWrapsEverythingThatIsKept(t *testing.T) {
	s := newFakeStream()
	m, _ := openStream(t, streamFake("Count", s))
	long := strings.Repeat("z", 150)
	for i := 1; i <= engine.MaxStreamMessages+3; i++ {
		msg := received(i, `{"t":"`+long+`"}`)
		next, _ := m.Update(streamEventMsg{gen: m.resp.gen, ev: rpc.Event{Message: &msg}, ok: true})
		m = next.(Model)
	}
	v := m.resp.stream.view
	perMessage := len(entryLines(m.st, time.UTC, 1, received(1, `{"t":"`+long+`"}`)))
	assert.Equal(t, 3*perMessage, v.lineBase, "the lines of the 3 dropped messages")
	assert.Len(t, v.rowCounts, engine.MaxStreamMessages)
	total := 0
	for _, c := range v.rowCounts {
		total += c
	}
	assert.Equal(t, total, len(v.rows), "no row of a dropped message is kept")
	assert.Equal(t, len(v.rows), len(v.spans))
	assert.Equal(t, v.lineBase, v.spans[0].line, "the spans count from the first line ever kept")
	m = press(t, m, "g")
	assert.Equal(t, " 3 earlier messages dropped", responsePane(m)[1])
	assert.Regexp(t, `messages 4-\d+ of 10,003 ┘`, bottomBorder(m))

	// unwrapped and wrapped again, the note on dropped messages stays on top
	for range 2 {
		m = press(t, m, "w")
		assert.Equal(t, " 3 earlier messages dropped", responsePane(m)[1])
		assert.Regexp(t, `messages 4-\d+ of 10,003 ┘`, bottomBorder(m))
	}
	m = press(t, m, "down", "w")
	assert.Contains(t, responsePane(m)[2], "#4 ", "the line at the top stays")
}

// frameWork is how much work drawing one frame of b does, in units of bytes
// of the line looked at and matches looked at, and the rows it draws.
func frameWork(t *testing.T, st styles, b bodyView) (int, []string) {
	t.Helper()
	work := 0
	b.probe = func(n int) { work += n }
	rows := b.View(st)
	require.NotEmpty(t, rows)
	require.Positive(t, work, "the work is counted")
	return work, rows
}

// TestHugeLineFramesDoNotGrowWithThePlace: drawing a frame of a line of
// 10 MiB looks at no more than the view and a mark's reach of it, at the
// start, far along, and with a search that has a million matches; nothing is
// timed, the work is counted.
func TestHugeLineFramesDoNotGrowWithThePlace(t *testing.T) {
	st := newStyles(true)
	const w, h = 80, 10
	huge := strings.Repeat("0123456789", 1<<20) // 10 MiB
	matches := findMatches([]string{huge}, "789")
	require.Len(t, matches, 1<<20)
	last := matches[len(matches)-1]
	// a frame looks at a few marks' worth of the line for each row it
	// draws, and at the matches it takes to find those in view
	bound := 4*(w+2*indexStep) + 64

	cut := newBody([]string{huge}).reflow(st, w, false).resize(w, h)
	require.False(t, cut.wrapped)
	for name, left := range map[string]int{"start": 0, "far": 9_000_000, "end": cut.maxW} {
		cut.left = left
		cut = cut.clamp()
		work, rows := frameWork(t, st, cut.withMatches(matches, 0))
		assert.LessOrEqual(t, work, bound, "cut, scrolled to the %s", name)
		assert.Equal(t, w, displayWidth(rows[0]), name)
	}

	revealed := cut.withMatches(matches, len(matches)-1).reveal(last)
	assert.Greater(t, revealed.left, 9_000_000, "a match far along is scrolled to")
	work, rows := frameWork(t, st, revealed)
	assert.LessOrEqual(t, work, bound, "cut, a match revealed")
	assert.Contains(t, rows[0], "\x1b[7;4m789", "and the one in hand is marked there")

	wrapped := newBody([]string{huge}).reflow(st, w, true).resize(w, h).withMatches(matches, len(matches)-1).reveal(last)
	require.True(t, wrapped.wrapped)
	work, rows = frameWork(t, st, wrapped)
	assert.LessOrEqual(t, work, bound, "wrapped, a match revealed")
	assert.Contains(t, strings.Join(rows, "\n"), "\x1b[7;4m789")
	work, _ = frameWork(t, st, wrapped.scroll("top"))
	assert.LessOrEqual(t, work, bound, "wrapped, at the top")
}

// TestManyLongLinesFramesAreBounded: fifty lines of 250 KiB each, in a view
// that shows them all, cost a few marks' worth of each to draw, at the start
// and far along; no line is measured or cut whole in a frame.
func TestManyLongLinesFramesAreBounded(t *testing.T) {
	st := newStyles(true)
	const w, h = 160, 50
	lines := make([]string, h)
	for i := range lines {
		lines[i] = strings.Repeat("0123456789abcdef", 250<<10/16)
	}
	b := newBody(lines).reflow(st, w, false).resize(w, h)
	for _, left := range []int{0, 100_000, b.maxW} {
		b.left = left
		b = b.clamp()
		work, rows := frameWork(t, st, b)
		assert.LessOrEqual(t, work, h*(4*(w+2*indexStep)+64), "left %d", left)
		assert.Len(t, rows, h)
	}
}

// TestColouredHugeLineFramesAreBounded: a line of about 1 MiB with colours in
// it, as a minified page has, is drawn from its marks too, at the start, far
// along, at the end and with a dense search, and what is drawn is no more
// than the view, with no colour left on.
func TestColouredHugeLineFramesAreBounded(t *testing.T) {
	st := newStyles(false)
	const w, h = 80, 5
	var sb strings.Builder
	for i := 0; sb.Len() < 1<<20; i++ {
		sb.WriteString(st.synString.Render("abcdefghi") + " " + st.synNumber.Render(fmt.Sprint(i%10)) + " ")
	}
	line := sb.String()
	b := newBody([]string{line}).reflow(st, w, false).resize(w, h)
	require.NotNil(t, b.meta[0].ix, "a coloured line is indexed")
	matches := findMatches([]string{ansi.Strip(line)}, "cde")
	require.Greater(t, len(matches), 10000)
	bound := 8*(w+2*indexStep) + 64
	for name, left := range map[string]int{"start": 0, "far": 200_000, "end": b.maxW} {
		b.left = left
		b = b.clamp()
		for _, found := range [][]match{nil, matches} {
			work, rows := frameWork(t, st, b.withMatches(found, 0))
			assert.LessOrEqual(t, work, bound, "%s, %d matches", name, len(found))
			assert.LessOrEqual(t, len(rows[0]), 40*w, "%s: the row is as long as the view, not the line: %d bytes", name, len(rows[0]))
			assert.Equal(t, w, displayWidth(rows[0]), name)
		}
	}

	revealed := b.withMatches(matches, len(matches)-1).reveal(matches[len(matches)-1])
	work, rows := frameWork(t, st, revealed)
	assert.LessOrEqual(t, work, bound, "a match revealed")
	assert.Contains(t, rows[0], st.hitCurrent+"cde", "and marked where it is")

	wrapped := newBody([]string{line}).reflow(st, w, true).resize(w, h).withMatches(matches, len(matches)-1)
	wrapped = wrapped.reveal(matches[len(matches)-1])
	work, rows = frameWork(t, st, wrapped)
	assert.LessOrEqual(t, work, h*(40*w), "wrapped: rows are stored, and cut by the spans")
	assert.Contains(t, strings.Join(rows, "\n"), st.hitCurrent+"cde")
	for _, r := range rows {
		assert.LessOrEqual(t, len(r), 40*w)
	}
}
