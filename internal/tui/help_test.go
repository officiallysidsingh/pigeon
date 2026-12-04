package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// helpRows is the help overlay's text, one row each, without its border.
func helpRows(m Model) []string {
	var out []string
	for _, l := range m.helpBox()[1 : len(m.helpBox())-1] {
		r := []rune(l)
		out = append(out, strings.TrimSpace(string(r[1:len(r)-1])))
	}
	return out
}

// keyRow is a help row listing keys, then action after its key column.
func keyRow(keys, action string) shownRow { return shownRow{keys: keys, action: action} }

type shownRow struct{ keys, action string }

// in reports whether lines hold the row: its keys, then its action,
// which may go on over the next lines.
func (r shownRow) in(lines []string) bool {
	words := func(s string) string { return " " + strings.Join(strings.Fields(s), " ") + " " }
	return strings.Contains(words(strings.Join(lines, " ")), words(r.keys+" "+r.action))
}

func TestHelpContentsPerPane(t *testing.T) {
	for _, p := range []Pane{PaneSidebar, PaneRequest, PaneResponse} {
		m := plain(t, sampleFake())
		for m.focus != p {
			m = press(t, m, "tab")
		}
		text := m.helpText()
		heading := func(h string) int { return slices.Index(text, h) }
		anywhere, own, fields, cells, area := heading("Anywhere"), heading(paneTitle(p)), heading("In text fields"),
			heading("In a table cell, also"), heading("In the body editor, also")
		require.True(t, anywhere >= 0 && own > anywhere && fields > own && cells > fields && area > cells, "%d: %v", p, text)
		for _, b := range Keys {
			row := keyRow(strings.Join(b.Keys, " / "), b.Action)
			switch b.Pane {
			case paneAnywhere:
				assert.True(t, row.in(text[anywhere:own]), "%d %v", p, b)
			case paneName(p):
				assert.Equal(t, b.InHelp == nil, row.in(text[own:fields]), "%d %v", p, b)
			default:
				assert.False(t, row.in(text), "%d %v", p, b)
			}
		}
		for _, k := range FieldKeys {
			assert.True(t, keyRow(strings.Join(k.Keys, " / "), k.Action).in(text[fields:cells]), "%d %v", p, k)
		}
		for _, k := range CellKeys {
			assert.True(t, keyRow(strings.Join(k.Keys, " / "), k.Action).in(text[cells:area]), "%d %v", p, k)
		}
		for _, k := range AreaKeys {
			assert.True(t, keyRow(strings.Join(k.Keys, " / "), k.Action).in(text[area:]), "%d %v", p, k)
		}
	}
}

func TestHelpScrollAndClose(t *testing.T) {
	m := start(t, Options{Backend: sampleFake(), NoColor: true}, 80, 24)
	m = press(t, m, "tab", "?")
	require.True(t, m.help)
	rows := helpRows(m)
	assert.Equal(t, "Anywhere", rows[0])
	last := rows[len(rows)-1]
	assert.Contains(t, last, "↓ more")
	assert.Contains(t, last, strings.Join(dialogHints("help"), " · "))
	assert.Equal(t, dialogHints("help"), m.footerHints())

	m = press(t, m, "down")
	assert.NotEqual(t, "Anywhere", helpRows(m)[0], "down scrolls a line")
	m = press(t, m, "up")
	assert.Equal(t, "Anywhere", helpRows(m)[0])
	m = press(t, m, "end")
	rows = helpRows(m)
	assert.NotContains(t, rows[len(rows)-1], "↓ more", "at the end nothing continues below")
	text := m.helpText()
	assert.Equal(t, strings.TrimSpace(text[len(text)-1]), strings.TrimSpace(rows[len(rows)-2]))
	m = press(t, m, "home")
	assert.Equal(t, "Anywhere", helpRows(m)[0])
	m = press(t, m, "pgdown")
	assert.NotEqual(t, "Anywhere", helpRows(m)[0])
	m = press(t, m, "pgup")
	assert.Equal(t, "Anywhere", helpRows(m)[0])
	assert.Equal(t, PaneRequest, press(t, m, "tab").focus, "other keys do nothing")

	m = press(t, m, "?")
	assert.False(t, m.help)
	m = press(t, m, "?", "end", "esc")
	assert.False(t, m.help)
	m = press(t, m, "?")
	assert.Equal(t, "Anywhere", helpRows(m)[0], "it opens at the top again")

	big := press(t, start(t, Options{Backend: sampleFake(), NoColor: true}, 200, 80), "?")
	rows = helpRows(big)
	assert.NotContains(t, rows[len(rows)-1], "↓ more", "everything fits")
}

func TestQClosesHelp(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "?")
	require.True(t, m.help)
	res := send(t, m, keyMsg("q"))
	assert.False(t, res.quit, "q closes help; it does not quit")
	assert.False(t, res.m.help)
	assert.Equal(t, view(plain(t, sampleFake())), view(res.m))

	rows := helpRows(m)
	assert.Contains(t, rows[len(rows)-1], "esc, q or ? close")
	assert.Equal(t, " ↑/↓ scroll  esc, q or ? close", trimRight(footer(m)))

	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit, "ctrl+c still quits")
	assert.True(t, send(t, res.m, keyMsg("q")).quit, "and so does q once help is closed")
}

func TestHelpFitsAResize(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "?", "end")
	m = send(t, m, windowSize(80, 24)).m
	rows := helpRows(m)
	assert.LessOrEqual(t, len(m.helpBox()), 22)
	assert.NotContains(t, rows[len(rows)-1], "↓ more", "still at the end")
}

func TestGoldenHelp(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "?")
	teatest.RequireEqualOutput(t, []byte(view(m)))
}

// windowSize is the message of a window w by h cells.
func windowSize(w, h int) tea.WindowSizeMsg { return tea.WindowSizeMsg{Width: w, Height: h} }

func TestHelpListsFieldKeys(t *testing.T) {
	text := press(t, plain(t, sampleFake()), "?").helpText()
	fields := text[slices.Index(text, "In text fields"):slices.Index(text, "In a table cell, also")]
	for _, row := range []shownRow{
		keyRow("home / ctrl+a", "go to the start"),
		keyRow("end", "go to the end"),
		keyRow("ctrl+e", "go to the end of a one-line field; in the body's text it picks the environment"),
		keyRow("alt+left / alt+b", "move the cursor back a word"),
		keyRow("alt+right / alt+f", "move the cursor forward a word"),
		keyRow("ctrl+left / ctrl+right", "move the cursor back or forward a word"),
		keyRow("ctrl+w / alt+backspace", "delete the word before the cursor"),
	} {
		assert.True(t, row.in(fields), "%v in %v", row, fields)
	}
}

// TestHelpListsEntryKeysOnlyOfAnEntry: the keys that re-open a history
// entry and go back to the history are in the help of the request and the
// response only while an entry is shown there.
func TestHelpListsEntryKeysOnlyOfAnEntry(t *testing.T) {
	f := sampleFake()
	f.history = []core.HistoryEntry{tokenEntry()}
	entry := viewing(t, f)
	open := openREST(t, sampleFake(), "orders-api/create-order")
	n := 0
	for _, b := range Keys {
		if b.InHelp == nil {
			continue
		}
		n++
		require.Contains(t, []string{paneRequest, paneResponse}, b.Pane)
		keys := []string{"tab"}
		if b.Pane == paneResponse {
			keys = []string{"tab", "tab"}
		}
		row := keyRow(strings.Join(b.Keys, " / "), b.Action)
		shown := press(t, entry, keys...)
		require.Equal(t, b.Pane, paneName(shown.focus))
		assert.True(t, row.in(shown.helpText()), "%v", b)
		assert.False(t, row.in(press(t, open, keys[1:]...).helpText()), "%v", b)
		assert.True(t, b.When(shown) && !b.When(open), "%v: listed where it works", b)
	}
	assert.Equal(t, 4, n, "o and H, of the request and of the response")
}
