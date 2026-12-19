package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// customMethod opens the method's list from the method and picks Custom…,
// which opens the method's field.
func customMethod(t *testing.T, m Model) Model {
	t.Helper()
	m = press(t, m, "enter")
	d, ok := m.dlg.(methodList)
	require.True(t, ok, "the method's list")
	for range d.items {
		m = press(t, m, "down")
	}
	m = press(t, m, "enter")
	require.True(t, m.editing(), "the method's field")
	return m
}

// typeMethod sets the method of the request shown by typing it, the focus
// being on the method.
func typeMethod(t *testing.T, m Model, method string) Model {
	t.Helper()
	return press(t, typeText(t, press(t, customMethod(t, m), "ctrl+u"), method), "enter")
}

func onMethod(t *testing.T) Model {
	t.Helper()
	m := openREST(t, sampleFake(), "orders-api/create-order")
	require.Equal(t, "POST", work(m).REST.Method)
	return m
}

func TestMethodListOpensOnTheCurrentMethod(t *testing.T) {
	for _, key := range []string{"enter", "i", "space"} {
		m := press(t, onMethod(t), key)
		d, ok := m.dlg.(methodList)
		require.True(t, ok, key)
		assert.Equal(t, []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", customLabel}, d.items)
		assert.Equal(t, 1, d.cursor)
		assert.Contains(t, view(m), "─ Method ─")
		assert.Contains(t, view(m), " > POST")
		assert.Contains(t, view(m), "   Custom…")
		assert.Equal(t, "↑/↓ choose  enter pick  esc close", footerNote(m))
		assert.False(t, m.typing())
	}
}

func TestMethodListMovesPicksAndCloses(t *testing.T) {
	m := press(t, onMethod(t), "enter", "up", "up", "k")
	assert.Equal(t, 0, m.dlg.(methodList).cursor, "it stops at the first")
	m = press(t, m, "down", "j")
	picked := press(t, m, "enter")
	assert.Nil(t, picked.dlg)
	assert.Equal(t, "PUT", work(picked).REST.Method)
	assert.True(t, picked.modified())
	assert.Equal(t, 0, shown(t, picked).focus)

	other := press(t, onMethod(t), "enter", "G", "x", "tab")
	assert.Equal(t, 1, other.dlg.(methodList).cursor, "not keys of the list: it stays as it is")
	last := press(t, onMethod(t), "enter")
	for range 20 {
		last = press(t, last, "down")
	}
	assert.Equal(t, 7, last.dlg.(methodList).cursor, "it stops at the last")

	for _, keys := range [][]string{{"enter", "down", "esc"}, {"enter", "enter"}} {
		same := press(t, onMethod(t), keys...)
		assert.Nil(t, same.dlg)
		assert.Equal(t, "POST", work(same).REST.Method)
		assert.False(t, same.modified(), "%v", keys)
	}
}

func TestMethodListKeepsAnUnusualMethod(t *testing.T) {
	for _, method := range []string{"PURGE", strings.Repeat("X", 60)} {
		m := typeMethod(t, onMethod(t), method)
		require.Equal(t, method, work(m).REST.Method)
		before := work(m)
		m = press(t, m, "enter")
		d := m.dlg.(methodList)
		assert.Equal(t, method, d.items[7])
		assert.Equal(t, customLabel, d.items[8])
		assert.Equal(t, 7, d.cursor)
		for _, l := range strings.Split(view(m), "\n") {
			assert.LessOrEqual(t, displayWidth(l), m.width)
		}
		assert.Equal(t, before, work(press(t, m, "enter")), "picking it changes nothing")
	}
}

func TestCustomOpensTheMethodField(t *testing.T) {
	m := customMethod(t, onMethod(t))
	assert.Nil(t, m.dlg)
	assert.Equal(t, "POST", shown(t, m).edit.line.Value())

	kept := press(t, typeText(t, press(t, m, "ctrl+u"), "PURGE"), "enter")
	assert.Equal(t, "PURGE", work(kept).REST.Method)
	assert.True(t, kept.modified())
	assert.True(t, strings.HasPrefix(paneLines(kept)[0], ">PURGE ▾     https://"), paneLines(kept)[0])

	back := press(t, typeText(t, m, "x"), "esc")
	assert.Equal(t, "POST", work(back).REST.Method)
	assert.False(t, back.modified())
}

func TestMethodListDoesNotOpenInAHistoryEntry(t *testing.T) {
	m := press(t, viewing(t, historyFake()), "tab", "left")
	s, _ := focusedStop(m)
	require.Equal(t, stopMethod, s.kind)
	for _, key := range []string{"enter", "i", "space"} {
		assert.Nil(t, press(t, m, key).dlg, key)
	}
	assert.NotContains(t, footer(m), "change")
	_, cmd := m.openMethodList()
	assert.Nil(t, cmd)
}

func TestMethodListOnlyFromTheMethod(t *testing.T) {
	m, _ := press(t, onMethod(t), "right").openMethodList()
	assert.Nil(t, m.dlg, "the URL has no list")
	grpc, _, _ := chatStream(t, "{}")
	grpc, _ = grpc.openMethodList()
	assert.Nil(t, grpc.dlg)
}

func TestMethodListWithoutColour(t *testing.T) {
	m := press(t, onMethod(t), "enter", "down")
	assert.Contains(t, view(m), " > PUT")
	assert.Contains(t, view(m), "   POST")
	assert.NotContains(t, view(m), "\x1b[")
}

func TestMethodListOfARequestWithNoMethod(t *testing.T) {
	m := press(t, typeMethod(t, onMethod(t), ""), "enter")
	d := m.dlg.(methodList)
	assert.Len(t, d.items, 8, "no empty entry")
	assert.Equal(t, 0, d.cursor)
	assert.Equal(t, "GET", work(press(t, m, "enter")).REST.Method)
}

func TestGoldenMethodList(t *testing.T) {
	m := send(t, press(t, onMethod(t), "enter", "down"), windowSize(80, 24)).m
	teatest.RequireEqualOutput(t, []byte(view(m)))
}

func TestTypingAMethodKeepsTheFirstLineInPlace(t *testing.T) {
	m := onMethod(t)
	col := func(m Model) int { return displayWidth(strings.SplitN(paneLines(m)[0], "https://", 2)[0]) }
	typing := customMethod(t, m)
	assert.Equal(t, col(m), col(typing), "the URL does not move")
	assert.Equal(t, displayWidth(paneLines(m)[0]), displayWidth(paneLines(typing)[0]))
	assert.NotContains(t, paneLines(typing)[0], "▾")
}

func TestMethodListIsANarrowBox(t *testing.T) {
	m := press(t, onMethod(t), "enter")
	assert.Equal(t, methodListWidth, m.dialogBoxWidth())
	var top string
	for _, line := range strings.Split(view(m), "\n") {
		if i := strings.Index(line, "┌─ Method "); i >= 0 {
			top = line[i : strings.Index(line, "┐")+len("┐")]
		}
	}
	assert.Equal(t, 40, displayWidth(top), "the box is as wide as its hints need, not a full dialog")
	assert.Contains(t, view(m), "↑/↓ choose · enter pick · esc close", "and the hints are still on one line")
}
