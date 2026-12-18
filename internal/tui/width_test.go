package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Text whose cells and characters differ: a family joined with zero-width
// joiners, a flag of two regional indicators, a letter with a combining
// accent, and wide letters.
const (
	family = "👩‍👩‍👧"
	flag   = "🇮🇳"
	accent = "é"
	cjk    = "日本語"
)

func TestWidthOfGraphemeClusters(t *testing.T) {
	for s, want := range map[string]int{
		family: 2, flag: 2, accent: 1, cjk: 6, "日": 2, "👍🏽": 2, "a" + family + "b": 4, "": 0,
		"\x1b[31m" + family + "\x1b[0m": 2,
	} {
		assert.Equal(t, want, displayWidth(s), "%q", s)
	}
}

func TestFitNeverSplitsACluster(t *testing.T) {
	clusters := []string{"a", family, accent, flag, "日", "本", "👍🏽", "z"}
	whole := strings.Join(clusters, "")
	for w := range displayWidth(whole) + 3 {
		got := fit(whole, w)
		require.Equal(t, w, displayWidth(got), "width %d: %q", w, got)
		kept := strings.TrimSuffix(strings.TrimRight(got, " "), "…")
		rest := kept
		for _, c := range clusters {
			if rest == "" {
				break
			}
			require.True(t, strings.HasPrefix(rest, c), "width %d: %q ends inside a cluster", w, kept)
			rest = strings.TrimPrefix(rest, c)
		}
		assert.Empty(t, rest, "width %d", w)
	}

	// the other cuts keep clusters whole too
	for w := 1; w < displayWidth(whole); w++ {
		left := truncateLeft(whole, w)
		assert.Equal(t, w, displayWidth(left), "width %d", w)
		kept := strings.TrimLeft(strings.TrimPrefix(left, "…"), " ")
		for i := len(clusters) - 1; i >= 0 && kept != ""; i-- {
			require.True(t, strings.HasSuffix(kept, clusters[i]), "width %d: %q starts inside a cluster", w, kept)
			kept = strings.TrimSuffix(kept, clusters[i])
		}
	}
	assert.Equal(t, 4, displayWidth(methodLabel(family+family+family)))
}

// TestWideNamesKeepThePanesAligned draws names of wide and joined
// characters in the tree, the request title and a dialog: every row of the
// screen stays exactly as wide as the window.
func TestWideNamesKeepThePanesAligned(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 40}} {
		f := sampleFake()
		must(f.CreateCollection(family + " " + flag + " " + cjk))
		must(f.CreateRequest("orders-api", restReq(strings.Repeat(family+accent+cjk, 6), "GET", "https://example.test/"+cjk)))
		m := start(t, Options{Backend: f, NoColor: true}, size[0], size[1])
		for range 8 {
			m = press(t, m, "down")
		}
		screens := []Model{m, press(t, m, "G"), press(t, m, "G", "enter"), press(t, m, "G", "enter", "r"),
			press(t, m, "G", "m"), press(t, m, "G", "d"), press(t, m, "?")}
		for i, s := range screens {
			rows := lines(s)
			require.Len(t, rows, size[1])
			for j, r := range rows {
				assert.Equal(t, size[0], displayWidth(r), "%v, screen %d, row %d: %q", size, i, j, r)
			}
		}
		assert.Contains(t, sidebarText(m), family+" "+flag, "the name is drawn as it is")

		// a response of wide characters, scrolled sideways by a column that
		// falls inside one
		f.result = created()
		f.result.REST.Headers = nil
		f.result.REST.Body = []byte("a" + strings.Repeat(cjk+family, 40))
		m = press(t, m, "G", "enter", "ctrl+s", "tab", "tab", "right")
		for j, r := range lines(m) {
			assert.Equal(t, size[0], displayWidth(r), "%v, response, row %d: %q", size, j, r)
		}
	}
}

func TestFromCellPastTheEnd(t *testing.T) {
	for _, n := range []int{2, 3, 9} {
		assert.Empty(t, fromCell("ab", n), "%d", n)
		assert.Empty(t, fromCell("日", n), "%d", n)
	}
	assert.Equal(t, " b", fromCell("日b", 1), "half a wide character is a space")
	assert.Equal(t, "b", fromCell("ab", 1))
}

// cutSamples are texts whose characters take one or two cells, some of
// them clusters that start with an ASCII character, which a cut must
// count as the terminal draws them.
func cutSamples() map[string]string {
	family := "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	return map[string]string{
		"keycap":       "1️⃣",
		"keycap first": "#️⃣ api",
		"keycap mid":   "a1️⃣b 2️⃣ c",
		"heart":        "❤️ x",
		"family":       family + " 家族 api",
		"cjk":          "家族 api",
		"plain":        "plain text",
		"empty":        "",
	}
}

func TestCutsCountAKeycapAsTwoCells(t *testing.T) {
	st := newStyles(false)
	for name, s := range cutSamples() {
		w := displayWidth(s)
		for n := 0; n <= w+2; n++ {
			first := firstCells(s+strings.Repeat(" ", n), n)
			assert.Equal(t, n, displayWidth(first), "%s: first %d cells: %q", name, n, first)
			if n <= w {
				assert.Equal(t, w, displayWidth(firstCells(s, n))+displayWidth(fromCell(s, n)), "%s: both sides of %d", name, n)
			}
			cut := truncate(s, n)
			assert.LessOrEqual(t, displayWidth(cut), n, "%s: cut to %d: %q", name, n, cut)
			if n >= w {
				assert.Equal(t, s, cut, "%s fits %d", name, n)
			} else if n > 0 {
				assert.True(t, strings.HasSuffix(cut, "…"), "%s: cut to %d: %q", name, n, cut)
			}
			assert.Equal(t, n, displayWidth(fit(s, n)), "%s: fit %d", name, n)

			// colour changes neither where the cut falls nor what is kept
			coloured := st.synString.Render(s) + st.synNumber.Render("12")
			plain := s + "12"
			assert.Equal(t, firstCells(plain, n), ansi.Strip(firstCells(coloured, n)), "%s: coloured first %d", name, n)
			assert.Equal(t, fromCell(plain, n), ansi.Strip(fromCell(coloured, n)), "%s: coloured from %d", name, n)
			assert.Equal(t, truncate(plain, n), ansi.Strip(truncate(coloured, n)), "%s: coloured cut to %d", name, n)
			if n > 0 && n < w {
				assert.True(t, strings.HasSuffix(strings.TrimRight(firstCells(coloured, n), " "), ansi.ResetStyle), "%s: the colour ends", name)
			}
		}
	}
	assert.Equal(t, "a…", truncate("a1️⃣b", 3), "a keycap that does not fit is left out whole")
	assert.Equal(t, "a  ", firstCells("a1️⃣b", 2)+" ", "and a space stands in its half")
	assert.Equal(t, " b", fromCell("a1️⃣b", 2))
}

func TestMarksAndWrapsCountAKeycapAsTwoCells(t *testing.T) {
	st := newStyles(false)
	row := "#️⃣ " + st.synString.Render("api") + " 1️⃣ x"
	out := markCells(st, row, []cellRange{{from: 3, to: 6}, {from: 10, to: 11, current: true}})
	assert.Equal(t, ansi.Strip(row), ansi.Strip(out))
	assert.Contains(t, out, st.mark("api", false))
	assert.Contains(t, out, st.mark("x", true))

	lines, left := splitLong("1️⃣2️⃣3️⃣", 4)
	assert.Equal(t, []string{"1️⃣2️⃣"}, lines)
	assert.Equal(t, "3️⃣", left)
	_, left = splitLong("家", 1)
	assert.Equal(t, "家", left, "a character wider than the line is left as it is")

	assert.Equal(t, 4, displayWidth(methodLabel("A1️⃣BC")))
}
