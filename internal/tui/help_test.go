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

// helpPart is the lines of text under heading, up to the next heading of
// headings.
func helpPart(t *testing.T, text []string, heading string, headings []string) []string {
	t.Helper()
	from := slices.Index(text, heading)
	require.GreaterOrEqual(t, from, 0, "no heading %q in %v", heading, text)
	to := len(text)
	for i := from + 1; i < len(text); i++ {
		if slices.Contains(headings, text[i]) {
			to = i
			break
		}
	}
	return text[from:to]
}

// helpHeadings are the headings of help, in the order it shows them while
// p has the keys.
func helpHeadings(p Pane) []string {
	out := []string{paneTitle(p)}
	for _, o := range []Pane{PaneSidebar, PaneHistory, PaneRequest, PaneResponse, PaneRunner} {
		if o != p {
			out = append(out, paneTitle(o))
		}
	}
	return append(out, "While editing", "In a table cell, also", "In the body editor, also", "Anywhere")
}

// helpContexts is a model with each pane's keys in turn.
func helpContexts(t *testing.T) map[Pane]Model {
	t.Helper()
	m := plain(t, sampleFake())
	return map[Pane]Model{PaneSidebar: m, PaneRequest: press(t, m, "tab"), PaneResponse: press(t, m, "tab", "tab"),
		PaneHistory: press(t, plain(t, historyFake()), "H"), PaneRunner: running(t, runFake())}
}

// TestHelpListsEveryPane: whichever pane has the keys, help lists the keys
// of every pane, each under its pane's heading, and those that work
// anywhere.
func TestHelpListsEveryPane(t *testing.T) {
	for p, m := range helpContexts(t) {
		require.Equal(t, p, m.keyPane())
		text := m.helpText()
		headings := helpHeadings(p)
		for _, b := range Keys {
			heading := "Anywhere"
			for _, o := range []Pane{PaneSidebar, PaneHistory, PaneRequest, PaneResponse, PaneRunner} {
				if b.Pane == paneName(o) {
					heading = paneTitle(o)
				}
			}
			row := keyRow(strings.Join(b.Keys, " / "), b.Action)
			assert.Equal(t, b.InHelp == nil, row.in(helpPart(t, text, heading, headings)), "%d %v under %s", p, b, heading)
		}
	}
}

// TestHelpStartsWithTheFocusedPane: the pane with the keys comes first,
// then the other panes, then editing, then the keys that work anywhere.
func TestHelpStartsWithTheFocusedPane(t *testing.T) {
	for p, m := range helpContexts(t) {
		text := m.helpText()
		var got []string
		all := helpHeadings(p)
		for _, l := range text {
			if slices.Contains(all, l) {
				got = append(got, l)
			}
		}
		assert.Equal(t, all, got, "%d", p)
		assert.Equal(t, paneTitle(p), text[0])
		assert.Contains(t, press(t, m, "?").helpBox()[0], "Help · "+paneTitle(p))
	}
}

// TestHelpSplitsEsc: esc has a row for each thing it does, under the pane
// it does it in.
func TestHelpSplitsEsc(t *testing.T) {
	text := plain(t, sampleFake()).helpText()
	headings := helpHeadings(PaneSidebar)
	assert.True(t, keyRow("esc", "stop looking up the method").in(helpPart(t, text, "Anywhere", headings)))
	assert.True(t, keyRow("esc", actHistEsc).in(helpPart(t, text, "History", headings)))
	assert.True(t, keyRow("esc", actClearFilter).in(helpPart(t, text, "Collections", headings)))
	assert.NotContains(t, strings.Join(text, " "), "in the history, go back")
}

// TestHelpHeadingsAreBold: the headings are in the heading style, which
// is bold.
func TestHelpHeadingsAreBold(t *testing.T) {
	m := start(t, Options{Backend: sampleFake()}, 100, 30)
	assert.True(t, m.st.heading.GetBold())
	assert.Equal(t, m.st.title.GetForeground(), m.st.heading.GetForeground())
	for _, h := range helpHeadings(PaneSidebar) {
		assert.Contains(t, m.helpText(), m.st.heading.Render(h))
	}
}

// TestHelpHasAnEditingSection: the keys of text fields, of table cells and
// of the body's text area come after the panes and before the keys that
// work anywhere, with the keys that are still commands while editing.
func TestHelpHasAnEditingSection(t *testing.T) {
	text := plain(t, sampleFake()).helpText()
	headings := helpHeadings(PaneSidebar)
	editing := helpPart(t, text, "While editing", headings)
	for _, k := range FieldKeys {
		assert.True(t, keyRow(strings.Join(k.Keys, " / "), k.Action).in(editing), "%v", k)
	}
	for _, k := range CellKeys {
		assert.True(t, keyRow(strings.Join(k.Keys, " / "), k.Action).in(helpPart(t, text, "In a table cell, also", headings)), "%v", k)
	}
	for _, k := range AreaKeys {
		assert.True(t, keyRow(strings.Join(k.Keys, " / "), k.Action).in(helpPart(t, text, "In the body editor, also", headings)), "%v", k)
	}
	note := strings.Join(strings.Fields(strings.Join(editing[1:4], " ")), " ")
	assert.True(t, strings.HasPrefix(note, "These still act as commands: "+strings.Join(EditCommands(), ", ")+
		" (ctrl+e only in the body editor), esc and ctrl+c."), note)
	narrow := send(t, plain(t, sampleFake()), windowSize(80, 24)).m
	for _, l := range narrow.helpText() {
		assert.LessOrEqual(t, displayWidth(l), 72, l)
	}
}

func TestHelpScrollAndClose(t *testing.T) {
	m := start(t, Options{Backend: sampleFake(), NoColor: true}, 80, 24)
	m = press(t, m, "tab", "?")
	require.True(t, m.help)
	rows := helpRows(m)
	assert.Equal(t, "Request", rows[0])
	last := rows[len(rows)-1]
	assert.Contains(t, last, "↓ more")
	assert.Contains(t, last, strings.Join(dialogHints("help"), " · "))
	assert.Equal(t, dialogHints("help"), m.footerHints())

	m = press(t, m, "down")
	assert.NotEqual(t, "Request", helpRows(m)[0], "down scrolls a line")
	m = press(t, m, "up")
	assert.Equal(t, "Request", helpRows(m)[0])
	m = press(t, m, "end")
	rows = helpRows(m)
	assert.NotContains(t, rows[len(rows)-1], "↓ more", "at the end nothing continues below")
	text := m.helpText()
	assert.Equal(t, strings.TrimSpace(text[len(text)-1]), strings.TrimSpace(rows[len(rows)-2]))
	m = press(t, m, "home")
	assert.Equal(t, "Request", helpRows(m)[0])
	m = press(t, m, "pgdown")
	assert.NotEqual(t, "Request", helpRows(m)[0])
	m = press(t, m, "pgup")
	assert.Equal(t, "Request", helpRows(m)[0])
	assert.Equal(t, PaneRequest, press(t, m, "tab").focus, "other keys do nothing")

	m = press(t, m, "?")
	assert.False(t, m.help)
	m = press(t, m, "?", "end", "esc")
	assert.False(t, m.help)
	m = press(t, m, "?")
	assert.Equal(t, "Request", helpRows(m)[0], "it opens at the top again")

	big := press(t, start(t, Options{Backend: sampleFake(), NoColor: true}, 200, 200), "?")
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

	assert.True(t, confirmQuit(t, m, "ctrl+c").quit, "ctrl+c still quits")
	assert.True(t, confirmQuit(t, res.m, "q").quit, "and so does q once help is closed")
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
	fields := text[slices.Index(text, "While editing"):slices.Index(text, "In a table cell, also")]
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

// TestHelpListsEntryKeysOnlyOfAnEntry: the keys that reopen a history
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
