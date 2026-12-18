package tui

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// bottomBorder is the bottom row of the response pane, border included.
func bottomBorder(m Model) string {
	l := m.layout.Response
	return cut(lines(m)[l.Y+l.H-1], l.X, l.X+l.W)
}

// restBody is a result whose body is text.
func restBody(text string) core.Result {
	return core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, StatusText: "OK", Body: []byte(text)}}
}

// numberedLines is n lines, "line 1" and on.
func numberedLines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func TestBottomBorderShowsPosition(t *testing.T) {
	f := sampleFake()
	f.result = restBody(numberedLines(250001))
	m := sendPlain(t, f)
	h := pageHeight(m)
	assert.Contains(t, bottomBorder(m), fmt.Sprintf(" 1-%d of 250,001 ┘", h), "right-aligned in the border")
	m = press(t, m, "down")
	assert.Contains(t, bottomBorder(m), fmt.Sprintf(" 2-%d of 250,001 ┘", h+1))
	m = press(t, m, "G")
	assert.Contains(t, bottomBorder(m), fmt.Sprintf(" %s-250,001 of 250,001 ┘", thousands(250001-h+1)))
	m = press(t, m, "]")
	assert.NotContains(t, bottomBorder(m), " of ", "the headers fit")

	f.result = restBody(numberedLines(3))
	m = sendPlain(t, f)
	assert.NotContains(t, bottomBorder(m), " of ", "everything fits")
	assert.Equal(t, "└"+strings.Repeat("─", m.layout.Response.W-2)+"┘", bottomBorder(m))
}

func TestThousands(t *testing.T) {
	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 12345: "12,345", 250001: "250,001", 1234567: "1,234,567"} {
		assert.Equal(t, want, thousands(n))
	}
}

func TestBottomBorderCutsToTheBox(t *testing.T) {
	st := newStyles(true)
	out := boxBottom(st, 20, 3, "t", "", "1-12 of 250,001 and much more", lookPane, nil)
	assert.Equal(t, 20, displayWidth(out[2]))
	assert.Contains(t, out[2], "…")
}

func TestStreamBottomBorderShowsMessages(t *testing.T) {
	s := newFakeStream()
	m, read := openStream(t, streamFake("Count", s))
	for i := 1; i <= 13; i++ {
		s.emit(numbered(i))
	}
	m, read = pump(t, m, read, 13)
	assert.Regexp(t, `messages \d+-13 of 13 ┘`, bottomBorder(m), "following the newest")
	m = press(t, m, "g")
	assert.Regexp(t, `messages 1-3 of 13 ┘`, bottomBorder(m))
	s.Cancel()
	_ = settle(t, m, read)

	s2 := newFakeStream()
	m, read = openStream(t, streamFake("Count", s2))
	s2.emit(numbered(1))
	m, read = pump(t, m, read, 1)
	assert.NotContains(t, bottomBorder(m), "messages", "everything fits")
	s2.Cancel()
	_ = settle(t, m, read)
}

func TestCutLinesAreMarked(t *testing.T) {
	f := sampleFake()
	long := strings.Repeat("0123456789", 20)
	f.result = restBody("short\n" + long + "\n長" + strings.Repeat("長", 80))
	m := press(t, sendPlain(t, f), "w") // cut lines, not wrapped
	w := m.layout.Response.W - 3
	rows := responsePane(m)
	assert.Equal(t, "short", rows[1][1:])
	assert.True(t, strings.HasSuffix(rows[2], "…"), rows[2])
	assert.Equal(t, w, displayWidth(strings.TrimPrefix(rows[2], " ")), "the marker takes the last cell")
	assert.True(t, strings.HasSuffix(rows[2], "890…"), "the line as far as it goes")
	assert.True(t, strings.HasSuffix(rows[3], "…"), rows[3])
	assert.Equal(t, w, displayWidth(strings.TrimPrefix(rows[3], " ")), "a wide character that does not fit leaves a space, not half of it")
	for i, r := range lines(m) {
		assert.Equal(t, 100, displayWidth(r), "row %d", i)
	}

	m = press(t, m, "right")
	rows = responsePane(m)
	assert.True(t, strings.HasPrefix(rows[2], " …"), "after scrolling right it starts with a marker too: %q", rows[2])
	assert.Equal(t, "", strings.TrimSpace(rows[1]), "a line that ends before the scroll is blank, with no marker")
	m = press(t, m, "left")
	assert.False(t, strings.HasPrefix(responsePane(m)[2], " …"))
}

func TestCutMarkersAreDim(t *testing.T) {
	m := press(t, openAndSend(t, restBody(strings.Repeat("x", 300))), "w")
	row := lines(m)[respRow(m, 1)]
	assert.Contains(t, row, m.st.dim.Render("…"))
}

// cutAt is the row a view w cells wide shows of line when it is scrolled
// left cells.
func cutAt(st styles, line string, left, w int) string {
	b := newBody([]string{line}).reflow(st, w, false).resize(w, 1)
	b.left = left
	return b.View(st)[0]
}

func TestCutRowAHugeLine(t *testing.T) {
	st := newStyles(true)
	huge := "a" + strings.Repeat("é", 10<<20/2) // the cut falls inside a character
	row := cutAt(st, huge, 40, 30)
	assert.Equal(t, 30, displayWidth(row))
	assert.True(t, strings.HasPrefix(row, "…") && strings.HasSuffix(row, "…"), row)
	assert.Equal(t, "…"+strings.Repeat("é", 28)+"…", row)
}

func TestCutRowKeepsColours(t *testing.T) {
	st := newStyles(false)
	line := st.synString.Render(strings.Repeat("a", 50)) + st.synNumber.Render(strings.Repeat("b", 50))
	row := cutRow(st, line, 0, displayWidth(line), 45, 20, nil)
	assert.Equal(t, 20, displayWidth(row))
	assert.Equal(t, "…aaaa"+strings.Repeat("b", 14)+"…", ansi.Strip(row))
	assert.Contains(t, row, "\x1b[", "the colours stay")
	end := cutRow(st, line, 0, displayWidth(line), 90, 20, nil)
	assert.Equal(t, 20, displayWidth(end), "the end of the line has no marker at the right")
	assert.NotContains(t, ansi.Strip(end), "…"+strings.Repeat("b", 9)+"…")
}

// TestCutMarkerOnTheLastHiddenCell: a line one cell wider than the view, or
// two, has its marker, and one that just fits has none.
func TestCutMarkerOnTheLastHiddenCell(t *testing.T) {
	st := newStyles(true)
	const w = 30
	for _, tt := range []struct {
		width  int
		marked bool
	}{{w - 1, false}, {w, false}, {w + 1, true}, {w + 2, true}} {
		row := cutAt(st, strings.Repeat("x", tt.width), 0, w)
		assert.Equal(t, w, displayWidth(row), "width %d", tt.width)
		assert.Equal(t, tt.marked, strings.HasSuffix(row, "…"), "a line %d cells wide in a view of %d: %q", tt.width, w, row)
	}
}

// TestCutRowOfWideGraphemes: a line of clusters that take many bytes for
// each cell is cut at cluster boundaries wherever it is scrolled to.
func TestCutRowOfWideGraphemes(t *testing.T) {
	st := newStyles(true)
	family := "\U0001F468\u200D\U0001F469\u200D\U0001F467" // two cells, eighteen bytes
	line := strings.Repeat(family, 200)
	row := cutAt(st, line, 0, 40)
	assert.Equal(t, "", strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(row, family, ""), "…", "")), "whole clusters only: %q", row)
	assert.Equal(t, 19, strings.Count(row, family), row)
	far := cutAt(st, line, 100, 40)
	assert.Equal(t, 40, displayWidth(far))
	assert.True(t, strings.HasPrefix(far, "…") && strings.HasSuffix(far, "…"), far)
	assert.Equal(t, 18, strings.Count(far, family), far)
	assert.Equal(t, strings.Repeat(" ", 0), strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(far, family, ""), "…", "")), far)
}

func TestBodyViewScrolls(t *testing.T) {
	b := newBody([]string{"one", strings.Repeat("x", 30), "three", "four"}).resize(10, 2)
	first, last, total := b.position()
	assert.Equal(t, []int{1, 2, 4}, []int{first, last, total})
	assert.True(t, b.tall())
	b = b.scroll("pgdown")
	first, last, _ = b.position()
	assert.Equal(t, []int{3, 4}, []int{first, last})
	b = b.scroll("down").scroll("bottom")
	assert.Equal(t, 2, b.top, "no further than the last page")
	b = b.scroll("up").scroll("pgup").scroll("up")
	assert.Zero(t, b.top)
	assert.Equal(t, 8, b.scroll("right").left)
	assert.Equal(t, 20, b.scroll("right").scroll("right").scroll("right").scroll("right").left, "no further than the widest line shows")
	assert.Zero(t, b.scroll("right").scroll("left").scroll("left").left)
	assert.Zero(t, b.scroll("bottom").scroll("top").top)
	assert.Equal(t, "one\n"+strings.Repeat("x", 30)+"\nthree\nfour", b.content())
	assert.False(t, newBody(nil).resize(10, 5).tall())
}

func TestStreamViewTallNeedsMessages(t *testing.T) {
	st := newStyles(true)
	v := newStreamView().ending(failure{res: core.Result{Kind: core.KindGRPC, Err: strings.Repeat("it failed ", 60)}}, false).fit(st, 30, 3, true)
	assert.Greater(t, v.size(), 3, "the ending alone is longer than the view")
	assert.False(t, v.tall(), "with no messages there is none to count")
}

// indexCases are long lines of every kind of text the index must keep whole:
// clusters that start with an ASCII character, wide characters, and text
// with colours in it, each shifted to put a mark at every place in a unit.
func indexCases() map[string]string {
	st := newStyles(false)
	family := "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	cases := map[string]string{"mixed": strings.Repeat("ab日本"+family+"é", 3000)}
	for name, unit := range map[string]string{"keycap": "#️⃣", "vs16": "a️", "combining": "é", "plain": "abc"} {
		for pad := range 5 {
			cases[fmt.Sprintf("%s+%d", name, pad)] = strings.Repeat("x", 4093+pad) + strings.Repeat(unit, 20000)
		}
	}
	var coloured strings.Builder
	for i := range 6000 {
		coloured.WriteString(st.synString.Render("tok") + " " + st.synNumber.Render(fmt.Sprint(i)) + " ")
	}
	cases["coloured"] = coloured.String()
	return cases
}

func TestCellIndex(t *testing.T) {
	for name, line := range indexCases() {
		require.Greater(t, len(line), indexMin, name)
		plain := ansi.Strip(line)
		ix := buildIndex(line)
		assert.Equal(t, displayWidth(line), ix.total, name)
		assert.Greater(t, len(ix.cells), 5, name)
		for k := range ix.cells {
			before := ansi.Strip(line[:ix.bytes[k]])
			require.Equal(t, len(before), ix.plain[k], "%s: mark %d", name, k)
			require.Equal(t, displayWidth(before), ix.cells[k], "%s: mark %d is on a character boundary", name, k)
		}
		for _, from := range []int{0, 1, 4095, 4096, 4097, 20000, ix.total - 5} {
			text, off, cell := ix.slice(line, from, from+81)
			assert.LessOrEqual(t, cell, from, name)
			assert.GreaterOrEqual(t, cell+displayWidth(text), min(from+81, ix.total), "%s from %d", name, from)
			assert.Equal(t, cell, displayWidth(plain[:off]), name)
			assert.Equal(t, plain[off:off+len(ansi.Strip(text))], ansi.Strip(text), name)
		}
		for _, off := range []int{0, 5, 9000, len(plain) - 1} {
			if off < len(plain) && !utf8.RuneStart(plain[off]) {
				continue
			}
			assert.Equal(t, displayWidth(plain[:off]), ix.cellAt(line, off), "%s: byte %d", name, off)
		}
	}
}

// styledCells is each cell of s with the colours in force there, so that
// two strings that look alike can be compared whatever escapes they use.
func styledCells(s string) []string {
	var out []string
	var state string
	parser := ansi.NewParser()
	for rest := s; rest != ""; {
		seq, width := nextCell(rest, parser)
		rest = rest[len(seq):]
		switch {
		case seq[0] == ansi.ESC:
			state = trackSGR(state, seq)
		case width == 0:
		default:
			out = append(out, state+"|"+seq)
			for range width - 1 {
				out = append(out, "")
			}
		}
	}
	return out
}

// TestCellsAgreeWithCuttingTheWholeLine: the cells drawn from a mark are the
// same, colours included, as the cells of the whole line, walked once, at
// the same place (but the first and the last, which a wide character may
// straddle), and only as many bytes are written as the view takes.
func TestCellsAgreeWithCuttingTheWholeLine(t *testing.T) {
	st := newStyles(false)
	const w = 40
	for name, line := range indexCases() {
		b := newBody([]string{line}).reflow(st, w, false).resize(w, 1)
		all := styledCells(line)
		require.Equal(t, displayWidth(line), len(all), name)
		for _, left := range []int{0, 1, 4095, 4096, 4097, 9001, b.maxW - w, b.maxW} {
			b.left = left
			text, cell, _, _ := b.window(0)
			got := cells(text, left-cell, w)
			if left+w <= len(all) {
				assert.Equal(t, all[left+1:left+w-1], styledCells(got)[1:w-1], "%s at %d", name, left)
			}
			assert.Equal(t, w, displayWidth(got), "%s at %d", name, left)
			assert.LessOrEqual(t, len(got), 12*w, "%s at %d: no more than the view is written", name, left)
		}
	}
}

func TestCellsOfShortText(t *testing.T) {
	assert.Equal(t, "bc  ", cells("abc", 1, 4), "padded")
	assert.Equal(t, "   ", cells("abc", 5, 3), "scrolled past the end")
	assert.Equal(t, " 日", cells("日日日", 1, 3), "half a wide character is a space")
	assert.Equal(t, "日 ", cells("日日", 0, 3), "one that does not fit is left out")
	assert.Equal(t, "日 ", cells("日日", 0, 3))
	assert.Equal(t, "ab", cells("abc", 0, 2))
	red := "\x1b[31m"
	assert.Equal(t, red+"bc\x1b[m", cells(red+"abc\x1b[m def", 1, 2), "the colour in force at the start, and none left on")
	assert.Equal(t, red+"b\x1b[0mc ", cells(red+"a"+"b\x1b[0m"+"c", 1, 3), "a reset in the view is kept")
}
func TestMatchCellsOfALongLine(t *testing.T) {
	st := newStyles(false)
	plain := strings.Repeat("é", indexMin) // two bytes, one cell
	b := newBody([]string{plain}).reflow(st, 20, false).resize(20, 1)
	require.NotNil(t, b.meta[0].ix)
	at, width := b.matchCells(match{0, 2 * 5000, 2 * 5003})
	assert.Equal(t, []int{5000, 3}, []int{at, width})

	coloured := st.synString.Render(strings.Repeat("a", 3000)) + st.synNumber.Render(strings.Repeat("b", 9000))
	b = newBody([]string{coloured}).reflow(st, 20, false).resize(20, 1)
	require.NotNil(t, b.meta[0].ix, "a coloured line is indexed too")
	at, width = b.matchCells(match{0, 2998, 3004})
	assert.Equal(t, []int{2998, 6}, []int{at, width}, "matches count the bytes of the text without colours")
	assert.Equal(t, 12000, b.maxW)
}

func TestTrackSGR(t *testing.T) {
	red := "\x1b[31m"
	assert.Equal(t, red, trackSGR("", red))
	assert.Equal(t, red+"\x1b[1m", trackSGR(red, "\x1b[1m"), "set colours add up")
	assert.Empty(t, trackSGR(red, "\x1b[m"))
	assert.Empty(t, trackSGR(red, "\x1b[0m"))
	assert.Equal(t, red, trackSGR(red, "\x1b[2J"), "an escape that is not a colour changes none")
	assert.Equal(t, red, trackSGR(red, "\x1b]0;title\x07"))
	assert.Equal(t, red, trackSGR(red, "\x1b"))
}

func TestStreamPositionOfOneMessage(t *testing.T) {
	assert.Equal(t, "message 2 of 2", messagesLabel(2, 2, 2))
	assert.Equal(t, "message 1,000 of 10,003", messagesLabel(1000, 1000, 10003))
	assert.Equal(t, "messages 1-2 of 5", messagesLabel(1, 2, 5))

}
