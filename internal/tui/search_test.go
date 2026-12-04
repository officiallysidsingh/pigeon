package tui

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

func TestFindMatches(t *testing.T) {
	for name, tt := range map[string]struct {
		lines []string
		query string
		want  []match
	}{
		"none":                   {[]string{"abc"}, "x", nil},
		"empty query":            {[]string{"abc"}, "", nil},
		"no lines":               {nil, "a", nil},
		"lower case ignores":     {[]string{"Order ORD ord"}, "ord", []match{{0, 0, 3}, {0, 6, 9}, {0, 10, 13}}},
		"an upper case letter":   {[]string{"Order ORD ord"}, "Ord", []match{{0, 0, 3}}},
		"all upper case":         {[]string{"Order ORD ord"}, "ORD", []match{{0, 6, 9}}},
		"overlapping text":       {[]string{"aaaa"}, "aa", []match{{0, 0, 2}, {0, 2, 4}}},
		"overlapping, in a word": {[]string{"abababa"}, "aba", []match{{0, 0, 3}, {0, 4, 7}}},
		"several lines":          {[]string{"x", "yx", "", "xx"}, "x", []match{{0, 0, 1}, {1, 1, 2}, {3, 0, 1}, {3, 1, 2}}},
		"multi-byte":             {[]string{"héllo wörld"}, "ö", []match{{0, 8, 10}}},
		"multi-byte fold":        {[]string{"ÉCOLE école"}, "é", []match{{0, 0, 2}, {0, 7, 9}}},
		"wide characters":        {[]string{"日本語日本"}, "日本", []match{{0, 0, 6}, {0, 9, 15}}},
		"a regular expression":   {[]string{"a.c abc"}, "a.c", []match{{0, 0, 3}}},
		"the query is longer":    {[]string{"ab"}, "abc", nil},
		"a broken byte":          {[]string{"a\xffa"}, "a", []match{{0, 0, 1}, {0, 2, 3}}},
	} {
		assert.Equal(t, tt.want, findMatches(tt.lines, tt.query), name)
	}
	for _, m := range findMatches([]string{"héllo wörld"}, "ö") {
		assert.True(t, utf8.ValidString("héllo wörld"[m.start:m.end]))
	}
}

func TestFindMatchesInAHugeBody(t *testing.T) {
	lines := make([]string, 250000)
	for i := range lines {
		lines[i] = fmt.Sprintf("row %d needle", i)
	}
	got := findMatches(lines, "needle")
	require.Len(t, got, len(lines))
	for i, m := range got {
		if m.line != i || m.start != len(lines[i])-6 || m.end != len(lines[i]) {
			t.Fatalf("match %d is %+v", i, m)
		}
	}
	assert.Equal(t, 1, firstFrom(got, 1))
	assert.Equal(t, len(got), firstFrom(got, len(lines)))
}

func TestPlainLines(t *testing.T) {
	st := newStyles(false)
	assert.Equal(t, []string{"plain", "red", ""}, plainLines([]string{"plain", st.err.Render("red"), ""}))
}

// searchBody is a response of n numbered lines, every tenth with "order".
func searchBody(n int) core.Result {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if i%10 == 0 {
			fmt.Fprintf(&b, "line %d order\n", i)
		} else {
			fmt.Fprintf(&b, "line %d\n", i)
		}
	}
	return restBody(strings.TrimSuffix(b.String(), "\n"))
}

// searched is a plain interface showing searchBody(n), the response focused.
func searched(t *testing.T, n int) Model {
	t.Helper()
	f := sampleFake()
	f.result = searchBody(n)
	return sendPlain(t, f)
}

// typed puts text in the search prompt, a character at a time.
func typed(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m = press(t, m, string(r))
	}
	return m
}

// marked is the text the rows show under a mark, in order.
func marked(m Model, on string) []string {
	var out []string
	for _, r := range responsePane(m) {
		for _, part := range strings.Split(r, on)[1:] {
			text, _, _ := strings.Cut(part, "\x1b[")
			out = append(out, text)
		}
	}
	return out
}

func TestSearchInResponse(t *testing.T) {
	m := searched(t, 250)
	assert.Contains(t, footer(m), "/ search")

	m = press(t, m, "/")
	assert.Equal(t, dialogHints("search"), m.footerHints())
	assert.Contains(t, bottomBorder(m), "/ ", "the prompt is in the bottom border")
	m = typed(t, m, "ord")
	assert.Contains(t, bottomBorder(m), "/ord")
	assert.Equal(t, []string{"ord"}, marked(m, "\x1b[7;4m"), "the match in view is marked as you type, the first is in hand")
	assert.Empty(t, marked(m, "\x1b[7m"))
	first := responsePane(m)[1]

	m = press(t, m, "enter")
	assert.Equal(t, first, responsePane(m)[1], "the view did not move: a match is in it already")
	assert.Equal(t, []string{"esc clear search", "n/N next/prev"}, hintsOf(m, "n/N next/prev", "esc clear search"))
	assert.Contains(t, bottomBorder(m), "match 1 of 25 · 1-")
	assert.Contains(t, bottomBorder(m), " of 250 ┘")

	m = press(t, m, "n")
	assert.Contains(t, bottomBorder(m), "match 2 of 25")
	assert.Contains(t, strings.Join(plainPane(m), "\n"), "line 20 order", "the match is in view")
	m = press(t, m, "N")
	assert.Contains(t, bottomBorder(m), "match 1 of 25")
	m = press(t, m, "N")
	assert.Contains(t, bottomBorder(m), "match 25 of 25")
	assert.Equal(t, wrappedBottom, footerNote(m))
	assert.Contains(t, strings.Join(plainPane(m), "\n"), "line 250 order")
	m = press(t, m, "n")
	assert.Contains(t, bottomBorder(m), "match 1 of 25")
	assert.Equal(t, wrappedTop, footerNote(m))
	assert.Equal(t, "Search wrapped to the top", wrappedTop)

	m = press(t, m, "esc")
	assert.NotContains(t, bottomBorder(m), "match")
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7m", "the marks are gone")
	assert.NotContains(t, footer(m), "clear search")
	assert.Equal(t, view(m), view(press(t, m, "n")), "n does nothing without a search")
	assert.Equal(t, view(m), view(press(t, m, "N")))
}

// plainPane is the response pane's rows without their escapes.
func plainPane(m Model) []string {
	rows := responsePane(m)
	for i, r := range rows {
		rows[i] = ansi.Strip(r)
	}
	return rows
}

// footerNote is what the footer says besides the hints.
func footerNote(m Model) string { return strings.TrimSpace(ansi.Strip(footer(m))) }

// hintsOf are the hints of the footer that are among want.
func hintsOf(m Model, want ...string) []string {
	var out []string
	for _, h := range m.hints() {
		for _, w := range want {
			if h == w {
				out = append(out, h)
			}
		}
	}
	return out
}

func TestSearchJumpsToTheFirstMatchFromTheTop(t *testing.T) {
	m := searched(t, 250)
	m = press(t, m, "pgdown", "pgdown", "pgdown") // the top is around line 34
	top := m.resp.view.pages[0].topLine()
	m = press(t, m, "/")
	m = typed(t, m, "order")
	m = press(t, m, "enter")
	ms, cur := m.found()
	assert.GreaterOrEqual(t, ms[cur].line, top, "the first match at or after the top line")
	assert.Less(t, ms[cur].line, top+10)
	assert.Contains(t, bottomBorder(m), fmt.Sprintf("match %d of 25", cur+1))

	// from past the last match it goes round to the first, and says so
	f := sampleFake()
	f.result = searchBody(250)
	f.result.REST.Body = append(f.result.REST.Body, []byte(strings.Repeat("\ntail", 30))...)
	m = press(t, sendPlain(t, f), "G", "/")
	m = typed(t, m, "order")
	m = press(t, m, "enter")
	assert.Equal(t, wrappedTop, footerNote(m))
	ms, cur = m.found()
	assert.Zero(t, cur)
	assert.Contains(t, strings.Join(plainPane(m), "\n"), "line 10 order", "the view went to it")
	assert.Equal(t, 5, ms[0].end-ms[0].start)
}

func TestSearchFindsNothing(t *testing.T) {
	m := searched(t, 50)
	m = typed(t, press(t, m, "/"), "xyz")
	m = press(t, m, "enter")
	assert.Contains(t, bottomBorder(m), `No match for "xyz"`)
	assert.Equal(t, `No match for "xyz"`, footerNote(m))
	m = press(t, m, "n")
	assert.Equal(t, `No match for "xyz"`, footerNote(m))
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7m")
	m = press(t, m, "esc")
	assert.NotContains(t, bottomBorder(m), "No match")
}

func TestSearchPromptTypesEveryKey(t *testing.T) {
	m := searched(t, 50)
	wrapped := m.noWrap
	m = typed(t, press(t, m, "/"), "qnwNG/")
	assert.Equal(t, "qnwNG/", m.resp.search.f.Value(), "q, n, w and the rest are text here")
	assert.Equal(t, wrapped, m.noWrap)
	assert.Contains(t, bottomBorder(m), "/qnwNG/")
	assert.True(t, m.typing())
	m = press(t, m, "backspace", "backspace")
	assert.Equal(t, "qnwN", m.resp.search.f.Value())

	m = press(t, m, "enter")
	assert.False(t, m.typing())
	assert.Contains(t, bottomBorder(m), `No match for "qnwN"`)
	m = press(t, m, "/")
	assert.Empty(t, m.resp.search.f.Value(), "a new search starts empty")
	assert.NotContains(t, bottomBorder(m), "No match", "and the old one is gone")

	// enter on nothing typed keeps no search
	m = press(t, m, "enter")
	assert.False(t, m.resp.search.kept)
	assert.Empty(t, m.resp.search.query)
	// esc closes the prompt and clears
	m = typed(t, press(t, m, "/"), "line")
	m = press(t, m, "esc")
	assert.False(t, m.resp.search.prompt)
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7m")
}

func TestSearchPromptKeepsTheTerminalCursor(t *testing.T) {
	m := typed(t, press(t, searched(t, 50), "/"), "ab")
	c := m.View().Cursor
	require.NotNil(t, c)
	l := m.layout.Response
	assert.Equal(t, l.Y+l.H-1, c.Y, "in the bottom border")
	row := lines(m)[c.Y]
	assert.Equal(t, "/ab", ansi.Strip(cut(row, c.X-3, c.X)), "right after the text")
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}).m
	c = m.View().Cursor
	assert.Equal(t, "/ab", ansi.Strip(cut(lines(m)[c.Y], c.X-3, c.X)), "after a resize")
}

func TestSearchPaste(t *testing.T) {
	m := press(t, searched(t, 50), "/")
	m = send(t, m, tea.PasteMsg{Content: "line 1\n"}).m
	assert.Equal(t, "line 1", m.resp.search.f.Value())
	assert.Contains(t, bottomBorder(m), "/line 1")
	m = press(t, m, "esc")
	assert.False(t, m.resp.search.prompt)
	m = send(t, m, tea.PasteMsg{Content: "ignored"}).m
	assert.False(t, m.resp.search.prompt, "a paste outside the prompt goes where it went")
}

func TestSearchWithNothingToSearch(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "tab", "tab", "/")
	assert.Equal(t, nothingToSearch, m.message)
	assert.False(t, m.resp.search.prompt)
	assert.NotContains(t, footer(m), "/ search")
}

func TestSearchInHeadersAndTabs(t *testing.T) {
	f := sampleFake()
	f.result = created()
	f.result.REST.Headers = append(f.result.REST.Headers, core.Pair{Name: "X-Trace", Value: "abc-123", Enabled: true})
	m := sendPlain(t, f)
	m = press(t, m, "/")
	m = typed(t, m, "id")
	m = press(t, m, "enter")
	assert.Contains(t, bottomBorder(m), "match 1 of 1")
	m = press(t, m, "]")
	assert.Contains(t, bottomBorder(m), `No match for "id"`, "the search is made again in the other tab")
	m = press(t, m, "esc", "/")
	m = typed(t, m, "TRACE")
	m = press(t, m, "enter")
	assert.Contains(t, bottomBorder(m), `No match for "TRACE"`, "an upper case letter matches the case")
	m = press(t, m, "esc", "/")
	m = typed(t, m, "trace")
	m = press(t, m, "enter")
	assert.Contains(t, bottomBorder(m), "match 1 of 1")
	assert.Equal(t, []string{"Trace"}, marked(m, "\x1b[7;4m")[:1], "the match is marked in the header")
	m = press(t, m, "[")
	assert.Contains(t, bottomBorder(m), `No match for "trace"`)
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7m")
	m = press(t, m, "esc", "]")
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7", "clearing clears every tab")
}

func TestSearchWithWrappingOnAndOff(t *testing.T) {
	long := strings.Repeat("0123456789", 20) + "NEEDLE" + strings.Repeat("0123456789", 5)
	f := sampleFake()
	f.result = restBody("short\n" + long + "\nlast")
	m := sendPlain(t, f)
	m = press(t, m, "/")
	m = typed(t, m, "needle")
	m = press(t, m, "enter")
	assert.Equal(t, []string{"NEEDLE"}, marked(m, "\x1b[7;4m")[:1], "wrapped, the row it is on is in view")

	cut := press(t, m, "w")
	assert.Empty(t, marked(cut, "\x1b[7;4m"), "unwrapped, it is out of the cells shown")
	cut = press(t, cut, "n")
	assert.Equal(t, []string{"NEEDLE"}, marked(cut, "\x1b[7;4m")[:1], "n scrolls it into view")
	assert.NotZero(t, cut.resp.view.pages[0].left)
	assert.Contains(t, ansi.Strip(responsePane(cut)[2]), "…")
}

func TestSearchHighlightSurvivesSyntaxColour(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab")
	st := m.st
	m = typed(t, press(t, m, "/"), "ord_81")
	var row string
	for _, r := range responsePane(m) {
		if strings.Contains(ansi.Strip(r), "ord_81") {
			row = r
		}
	}
	require.NotEmpty(t, row)
	assert.Equal(t, `"id": "ord_81f2",`, strings.TrimSpace(ansi.Strip(row)))
	assert.Contains(t, row, st.hitCurrent+"ord_81"+"\x1b[m", "the match is drawn on its own ground")
	assert.NotContains(t, row, st.synString.Render("ord_81"), "not in the colour of the string")
	assert.Contains(t, row, st.synString.Render(`f2"`), "the rest of the string keeps its colour")
	m = press(t, m, "enter")
	assert.Contains(t, strings.Join(responsePane(m), "\n"), st.hitCurrent+"ord_81", "still marked once kept")
	for i, r := range lines(m) {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}
}

func TestSearchPlainMarksReverseVideo(t *testing.T) {
	st := newStyles(true)
	assert.Equal(t, "\x1b[7mab\x1b[27m", st.mark("ab", false))
	assert.Equal(t, "\x1b[7;4mab\x1b[24;27m", st.mark("ab", true), "the one in hand is underlined too")
	coloured := newStyles(false)
	assert.Contains(t, coloured.mark("ab", false), coloured.hit)
	assert.Contains(t, coloured.mark("ab", true), coloured.hitCurrent)
	assert.NotEqual(t, coloured.hit, coloured.hitCurrent)
}

func TestSearchInAStream(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	for i := 1; i <= 3; i++ {
		s.emit(received(i, fmt.Sprintf(`{"text":"needle %d"}`, i)))
	}
	m, read = pump(t, m, read, 3)
	m = typed(t, press(t, m, "g", "/"), "needle")
	m = press(t, m, "enter")
	assert.Contains(t, bottomBorder(m), "match 1 of 3 · messages 1-3 of 3")
	assert.Equal(t, []string{"needle"}, marked(m, "\x1b[7;4m"))
	assert.Equal(t, []string{"needle"}, marked(m, "\x1b[7m"), "so is the next, which is in view too")

	s.emit(received(4, `{"text":"another needle"}`))
	m, read = pump(t, m, read, 1)
	assert.Contains(t, bottomBorder(m), "match 1 of 4", "a message that arrives is searched")
	m = press(t, m, "N")
	assert.Contains(t, bottomBorder(m), "match 4 of 4")
	assert.Equal(t, wrappedBottom, footerNote(m))
	assert.Contains(t, strings.Join(plainPane(m), "\n"), "another needle")
	m = press(t, m, "n", "n")
	assert.Contains(t, bottomBorder(m), "match 2 of 4")
	assert.Contains(t, strings.Join(plainPane(m), "\n"), "needle 2")

	m = press(t, m, "w", "n") // cut lines: the same, found in the cells shown
	assert.Contains(t, bottomBorder(m), "match 3 of 4")
	m = press(t, m, "esc")
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7")
	s.emit(received(5, `{"text":"needle 5"}`))
	m, read = pump(t, m, read, 1)
	assert.NotContains(t, strings.Join(responsePane(m), "\n"), "\x1b[7", "no search, no marks")
	s.Cancel()
	_ = settle(t, m, read)
}

func TestSearchAStreamThatEnded(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(received(1, `{"text":"alpha"}`))
	s.end(core.Result{Kind: core.KindGRPC, GRPC: grpcOK().GRPC})
	m = settle(t, m, read).m
	m = typed(t, press(t, m, "/"), "alpha")
	m = press(t, m, "enter")
	assert.Contains(t, bottomBorder(m), "match 1 of 1")
	m = press(t, m, "]")
	assert.Contains(t, bottomBorder(m), `No match for "alpha"`, "the headers have none")
	m = press(t, m, "[")
	assert.Contains(t, bottomBorder(m), "match 1 of 1", "the messages are searched again")
}

func TestStreamViewKeepsItsMatchesWhileMessagesDrop(t *testing.T) {
	st := newStyles(true)
	v := newStreamView()
	v.query = "x"
	for i := range 3 {
		v = v.push(st, []string{"", fmt.Sprintf("#%d", i), "  x" + strings.Repeat("y", i), "  x"}, 0, 0)
	}
	require.Equal(t, []match{{2, 2, 3}, {3, 2, 3}, {6, 2, 3}, {7, 2, 3}, {10, 2, 3}, {11, 2, 3}}, v.matches)
	v.cur = 3
	v = v.push(st, []string{"", "#3", "  none"}, 1, 1) // the oldest message goes: 4 lines
	assert.Equal(t, 4, v.lineBase)
	assert.Equal(t, []match{{6, 2, 3}, {7, 2, 3}, {10, 2, 3}, {11, 2, 3}}, v.matches, "no match of a line forgotten is kept")
	assert.Equal(t, 1, v.cur, "the one in hand is the same match")
	v = v.push(st, []string{"", "#4"}, 3, 4)
	assert.Empty(t, v.matches)
	assert.Zero(t, v.cur)
}

func TestSearchRunsInACommandForALongBody(t *testing.T) {
	m := searched(t, asyncSearchLines+10)
	assert.Contains(t, bottomBorder(m), " of 50,010 ┘")
	next, cmd := m.Update(keyMsg("/"))
	m = next.(Model)
	assert.Nil(t, cmd)
	next, cmd = m.Update(keyMsg("o"))
	m = next.(Model)
	require.NotNil(t, cmd, "the search of so many lines is a command")
	assert.True(t, m.resp.search.busy)
	ms, _ := m.found()
	assert.Empty(t, ms, "nothing yet")
	first := cmd

	// a newer search replaces it, and the first's late answer is dropped
	next, cmd = m.Update(keyMsg("r"))
	m = next.(Model)
	second := cmd
	stale := first().(searchedMsg)
	late := m.gotSearched(stale)
	assert.True(t, late.resp.search.busy, "an old answer changes nothing")
	for _, c := range []tea.Cmd{second} {
		msg := c().(searchedMsg)
		require.Equal(t, m.resp.search.gen, msg.gen)
		m = m.gotSearched(msg)
	}
	assert.False(t, m.resp.search.busy)
	ms, _ = m.found()
	assert.Len(t, ms, (asyncSearchLines+10)/10)

	// answers of another tab, another response, or a cleared search are dropped too
	msg := searchedMsg{send: m.resp.gen, gen: m.resp.search.gen, tab: m.resp.tab, matches: nil}
	for name, bad := range map[string]searchedMsg{
		"send": {send: msg.send + 1, gen: msg.gen, tab: msg.tab}, "gen": {send: msg.send, gen: msg.gen + 1, tab: msg.tab},
		"tab": {send: msg.send, gen: msg.gen, tab: msg.tab + 1},
	} {
		after := m.gotSearched(bad)
		got, _ := after.found()
		assert.Len(t, got, len(ms), name)
	}
}

func TestSearchEnterBeforeTheMatchesComeJumpsWhenTheyDo(t *testing.T) {
	m := searched(t, asyncSearchLines+10)
	m = press(t, m, "/")
	next, cmd := m.Update(keyMsg("o"))
	m = next.(Model)
	next, _ = m.Update(keyMsg("enter"))
	m = next.(Model)
	assert.True(t, m.resp.search.kept)
	assert.True(t, m.resp.search.busy)
	assert.Contains(t, bottomBorder(m), "searching…")
	assert.Zero(t, m.resp.view.pages[0].top, "nothing to go to yet")
	m = send(t, m, cmd().(searchedMsg)).m
	assert.NotContains(t, bottomBorder(m), "searching")
	assert.Contains(t, bottomBorder(m), "match 1 of")
	assert.Len(t, marked(m, "\x1b[7;4m"), 1, "the first match is in view")
}

func TestSearchGoesWithTheTab(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := press(t, sendPlain(t, f), "/")
	m = typed(t, m, "content")
	m = press(t, m, "enter", "]")
	assert.Contains(t, bottomBorder(m), "match 1 of 1")
	m = press(t, m, "tab", "shift+tab")
	assert.Contains(t, bottomBorder(m), "match 1 of 1", "the search outlasts moving the focus")
	// a new response is no longer searched
	m = press(t, m, "shift+tab", "ctrl+s", "tab")
	assert.False(t, m.resp.search.kept)
	assert.NotContains(t, bottomBorder(m), "match")
}

func TestBodyViewReveal(t *testing.T) {
	st := newStyles(true)
	long := strings.Repeat("0123456789", 12) // 120 cells
	lines := []string{"a", long + "NEEDLE" + long, "b", "c", "d", "e", "f", "g", "NEEDLE"}
	cutView := newBody(lines).reflow(st, 20, false).resize(20, 3)
	mt := match{1, 120, 126}
	cutView = cutView.reveal(mt)
	assert.Zero(t, cutView.top, "its row is in view already")
	assert.Equal(t, 120-5, cutView.left, "a quarter of the width in from the left edge")
	assert.Equal(t, cutView.left, cutView.reveal(mt).left, "in view already: left alone")
	assert.Equal(t, 6, cutView.reveal(match{8, 0, 6}).top, "the middle of the view")

	wrapped := newBody(lines).reflow(st, 20, true).resize(20, 3)
	row := wrapped.rowOfMatch(mt)
	assert.Equal(t, 120/18+wrapped.rowOf(1), row, "the row that holds the match, past the first, by the cells before it")
	wrapped = wrapped.reveal(mt)
	assert.LessOrEqual(t, wrapped.top, row)
	assert.Greater(t, wrapped.top+3, row)
	assert.Zero(t, wrapped.left)
	assert.Equal(t, wrapped.top, wrapped.reveal(mt).top)

	assert.Equal(t, 7, leftFor(10, 6, 7, 20), "in view")
	assert.Equal(t, 8, leftFor(10, 6, 20, 10), "scrolled too far")
	assert.Equal(t, 0, leftFor(0, 6, 3, 10), "back to the start")
}

func TestHitsInWrappedRows(t *testing.T) {
	st := newStyles(true)
	line := "abcdefghijklmnopqrstuvwxyz"
	b := newBody([]string{line, "next"}).reflow(st, 10, true).resize(10, 10)
	require.Equal(t, []string{"abcdefghij", "↪ klmnopqr", "↪ stuvwxyz", "next"}, plainLines(b.rows))
	// a match across two rows, and one on a row of its own
	b = b.withMatches([]match{{0, 8, 13}, {0, 20, 22}, {1, 0, 4}}, 1)
	assert.Equal(t, []cellRange{{8, 10, false}}, b.hits(0))
	assert.Equal(t, []cellRange{{2, 5, false}}, b.hits(1), "after the lead")
	assert.Equal(t, []cellRange{{4, 6, true}}, b.hits(2), "the one in hand")
	assert.Equal(t, []cellRange{{0, 4, false}}, b.hits(3))
	assert.Nil(t, newBody([]string{"x"}).hits(0))
	out := b.View(st)
	assert.Equal(t, "abcdefgh\x1b[7mij\x1b[27m", out[0])
	assert.Equal(t, "↪ \x1b[7mklm\x1b[27mnopqr", out[1])
	assert.Equal(t, "↪ st\x1b[7;4muv\x1b[24;27mwxyz", out[2])

	wide := newBody([]string{"日本語を読む"}).reflow(st, 20, true).resize(20, 2).withMatches([]match{{0, 3, 9}}, 0)
	assert.Equal(t, []cellRange{{2, 6, true}}, wide.hits(0))
	assert.Equal(t, "日\x1b[7;4m本語\x1b[24;27mを読む"+strings.Repeat(" ", 8), wide.View(st)[0])
}

func TestHitsInCutLines(t *testing.T) {
	st := newStyles(true)
	long := strings.Repeat("0123456789", 5)
	b := newBody([]string{long}).reflow(st, 20, false).resize(20, 2).withMatches([]match{{0, 2, 4}, {0, 25, 28}, {0, 48, 50}}, 1)
	assert.Equal(t, []cellRange{{2, 4, false}}, b.hits(0), "the matches beyond the cells shown are not looked at")
	assert.Equal(t, "01\x1b[7m23\x1b[27m456789012345678…", b.View(st)[0])
	b = b.scroll("right").scroll("right").scroll("right") // 24 cells away
	assert.Equal(t, []cellRange{{2, 4, false}, {25, 28, true}}, b.hits(0), "the matches before the cells shown come too; the one after does not")
	assert.Equal(t, "…\x1b[7;4m567\x1b[24;27m890123456789012…", b.View(st)[0])
}

func TestNothingToSearchHasNoLinesOrMatches(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "tab", "tab")
	assert.Empty(t, m.searchLines())
	ms, cur := m.found()
	assert.Empty(t, ms)
	assert.Zero(t, cur)
}

func TestEscInTheResponseWithoutASearchDoesWhatEscDoesElsewhere(t *testing.T) {
	m := searched(t, 30)
	assert.False(t, m.resp.search.kept)
	m = press(t, m, "esc")
	assert.False(t, m.resp.search.kept)
}

func TestHitsInWrappedRowsOfWideGraphemes(t *testing.T) {
	st := newStyles(true)
	family := "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	line := strings.Repeat(family, 200)
	b := newBody([]string{line}).reflow(st, 41, true).resize(41, 20)
	b = b.withMatches(findMatches([]string{line}, family), 0)
	marked := 0
	for _, r := range b.View(st) {
		marked += strings.Count(r, "\x1b[7;4m"+family) + strings.Count(r, "\x1b[7m"+family)
	}
	assert.Equal(t, 200, marked, "every cluster is marked, whole")
}

func TestSearchKeysThatLeaveTheQueryAloneDoNotSearchAgain(t *testing.T) {
	m := typed(t, press(t, searched(t, 30), "/"), "or")
	gen := m.resp.search.gen
	for _, key := range []string{"left", "right", "home", "end", "ctrl+a", "ctrl+e"} {
		next, cmd := m.Update(keyMsg(key))
		m = next.(Model)
		assert.Equal(t, gen, m.resp.search.gen, key)
		assert.Equal(t, "or", m.resp.search.query, key)
		_ = cmd
	}
	m = typed(t, m, "d")
	assert.Equal(t, gen+1, m.resp.search.gen, "a key that changes it does")
	m = send(t, m, tea.PasteMsg{Content: ""}).m
	assert.Equal(t, gen+1, m.resp.search.gen, "and an empty paste does not")
}

func TestStepBeforeTheMatchesComeSaysItIsStillSearching(t *testing.T) {
	m := searched(t, asyncSearchLines+10)
	m = press(t, m, "/")
	next, _ := m.Update(keyMsg("o"))
	m = press(t, next.(Model), "enter")
	require.True(t, m.resp.search.busy)
	for _, key := range []string{"n", "N"} {
		m = press(t, m, key)
		assert.Equal(t, searchingNote, m.passing, key)
	}
}

func TestSearchOfOneLongLineRunsInACommand(t *testing.T) {
	assert.False(t, long([]string{"short", "lines"}))
	assert.True(t, long([]string{strings.Repeat("a", asyncSearchBytes+1)}))
	assert.True(t, long(make([]string, asyncSearchLines+1)))

	f := sampleFake()
	f.result = restBody(strings.Repeat("a", 2<<20))
	m := press(t, sendPlain(t, f), "/")
	next, cmd := m.Update(keyMsg("a"))
	require.NotNil(t, cmd, "two MiB on one line is searched in a command")
	assert.True(t, next.(Model).resp.search.busy)
}

// longStream is a stream, followed, that has more lines than a search looks
// through in Update.
func longStream(t *testing.T, s *fakeStream) (Model, tea.Cmd) {
	t.Helper()
	m, read := openStream(t, streamFake("Count", s))
	s.emit(received(1, `{"text":"needle early"}`))
	m, read = pump(t, m, read, 1)
	entry := make([]string, asyncSearchLines)
	for i := range entry {
		entry[i] = "  filler"
	}
	m.resp.stream.view = m.resp.stream.view.push(m.st, entry, 0, 0)
	return m, read
}

func TestSearchInAStreamOfManyLinesRunsInACommand(t *testing.T) {
	s := newFakeStream()
	m, read := longStream(t, s)
	m = press(t, m, "/")
	next, cmd := m.Update(keyMsg("n"))
	m = next.(Model)
	require.NotNil(t, cmd, "so many lines are searched in a command, a stream's too")
	require.True(t, m.resp.search.busy)
	answer := cmd().(searchedMsg)
	assert.Equal(t, m.resp.search.gen, answer.gen)

	// a message comes while the command runs; one of the lines it searched
	// is forgotten
	s.emit(received(2, `{"text":"needle late"}`))
	m, read = pump(t, m, read, 1)
	ms, _ := m.found()
	require.Len(t, ms, 1, "the lines that came were searched as they came")
	v := m.resp.stream.view
	v.lineBase += 4 // the message with the early match
	v.lines, v.meta = v.lines[4:], v.meta[4:]
	v.counts[0] -= 4
	m.resp.stream.view = v
	m = m.gotSearched(answer)
	ms, _ = m.found()
	assert.False(t, m.resp.search.busy)
	assert.Len(t, ms, 1, "what the command found, less the forgotten lines, and what came since")
	for _, mt := range ms {
		assert.GreaterOrEqual(t, mt.line, m.resp.stream.view.lineBase)
	}
	s.Cancel()
	_ = settle(t, m, read)
}
