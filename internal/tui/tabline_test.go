package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTabLine(t *testing.T) {
	labels := []string{"Body", "Params", "Headers (2)"}
	coloured := Model{st: newStyles(false)}
	line := coloured.tabLine(labels, 0, false, 60)
	assert.Equal(t, " Body   Params   Headers (2)"+strings.Repeat(" ", 32), ansi.Strip(line), "no brackets, three cells between names, the first under the gutter's neighbour as a row's label is")
	assert.Equal(t, 60, displayWidth(line))
	const underline = "\x1b[1;4;"
	rest := strings.Index(line, "Params")
	require.Positive(t, rest)
	assert.Contains(t, line[:rest], underline, "the active tab is bold and underlined")
	assert.NotContains(t, line[rest:], underline, "and only it")

	second := coloured.tabLine(labels, 1, true, 60)
	assert.True(t, strings.HasPrefix(ansi.Strip(second), ">"), "the gutter marks a tab bar with the focus")
	assert.Contains(t, second, coloured.st.selection, "and the active tab is on the selection's ground")
	assert.NotContains(t, line, coloured.st.selection)

	plain := Model{st: newStyles(true)}
	assert.Equal(t, " [Body]  Params   Headers (2)", strings.TrimRight(plain.tabLine(labels, 0, false, 60), " "))
	assert.Equal(t, "> Body  [Params]  Headers (2)", strings.TrimRight(plain.tabLine(labels, 1, true, 60), " "))
}

func TestTabLineTightensBeforeItCuts(t *testing.T) {
	labels := []string{"Body", "Params (12)", "Headers (12)", "Auth", "Settings"}
	for _, noColor := range []bool{true, false} {
		m := Model{st: newStyles(noColor)}
		wide := ansi.Strip(m.tabLine(labels, 1, false, 60))
		require.Contains(t, wide, "Body  ", "three cells apart where there is room")
		line := ansi.Strip(m.tabLine(labels, 1, false, 52))
		assert.Equal(t, 52, displayWidth(line))
		assert.NotContains(t, line, "…")
		for _, l := range labels {
			assert.Contains(t, line, l)
		}
		want := " Body  Params (12)  Headers (12)  Auth  Settings"
		if noColor {
			want = "  Body [Params (12)] Headers (12)  Auth  Settings"
		}
		assert.Equal(t, want, strings.TrimRight(line, " "), "two cells apart, the brackets in them")
	}
	// narrower still, it is cut and never passes the width
	m := Model{st: newStyles(false)}
	assert.Equal(t, 30, displayWidth(m.tabLine(labels, 0, false, 30)))
}

func TestRoomyResponseHasALineUnderItsTabs(t *testing.T) {
	m := openAndSend(t, created())
	require.True(t, m.layout.Roomy)
	rows := strippedResponse(m)
	assert.Contains(t, rows[0], "Body")
	assert.Contains(t, rows[0], "Headers (1)")
	assert.Empty(t, rows[1])
	assert.Equal(t, " {", rows[2])
	assert.Equal(t, m.layout.Response.H-4, m.resp.view.pages[1].h, "the pages are a line shorter")
}

func TestCompactResponseIsUnchanged(t *testing.T) {
	f := sampleFake()
	f.result = created()
	m := start(t, Options{Backend: f}, 80, 24)
	m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "ctrl+s", "tab", "tab")
	rows := strippedResponse(m)
	assert.Contains(t, rows[0], "Headers (1)")
	assert.Equal(t, " {", rows[1])
	assert.Equal(t, m.layout.Response.H-3, m.resp.view.pages[1].h)
}

// strippedResponse is the response pane's text without its colours.
func strippedResponse(m Model) []string {
	rows := rawResponsePane(m)
	for i, r := range rows {
		rows[i] = strings.TrimRight(ansi.Strip(r), " ")
	}
	return rows
}
