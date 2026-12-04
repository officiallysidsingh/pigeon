package tui

import (
	"strings"
	"testing"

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
