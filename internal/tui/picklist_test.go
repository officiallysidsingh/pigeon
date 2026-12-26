package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// pickFrom opens the list of the focused cell and picks the item in words.
func pickFrom(t *testing.T, m Model, title, item string) Model {
	t.Helper()
	m = press(t, m, "enter")
	d, ok := m.dlg.(pickList)
	require.True(t, ok, "a list")
	require.Equal(t, title, d.title)
	m = press(t, m, repeat("up", len(d.items))...)
	for m.dlg.(pickList).items[m.dlg.(pickList).cursor] != item {
		before := m.dlg.(pickList).cursor
		m = press(t, m, "down")
		require.NotEqual(t, before, m.dlg.(pickList).cursor, "%s is not in the list", item)
	}
	return press(t, m, "enter")
}

// TestPickSubject changes every subject to every other: a path stays a
// path and a name a name, and the condition stays when it works there.
func TestPickSubject(t *testing.T) {
	where := map[core.Place]string{core.PlaceName: "X-Id", core.PlacePath: "$.id"}
	for _, kind := range []core.Kind{core.KindREST, core.KindGRPC} {
		for _, from := range core.Subjects(kind) {
			c := core.Check{Subject: from.Subject, Which: whichOf(from), Where: where[from.Subject.Place()], Condition: core.CondEquals, Value: "5", Enabled: true}
			for _, to := range core.Subjects(kind) {
				m := press(t, testsTabOf(t, kind, 80, 24, []core.Check{c}, nil), "down")
				want := c
				want.Subject, want.Which = to.Subject, whichOf(to)
				if to.Subject.Place() != from.Subject.Place() {
					want.Where = ""
				}
				m = pickFrom(t, m, "Subject", to.String())
				require.Equal(t, []core.Check{want}, checksOf(m), "%s to %s", from, to)
				require.Equal(t, from != to, m.open.ed.work.Expect[0] != m.open.ed.saved.Expect[0])
			}
		}
	}
	m := testsTabOf(t, core.KindREST, 80, 24, []core.Check{{Subject: core.SubjectHeader, Where: "A", Condition: core.CondMatches, Value: "^a"}}, nil)
	m = pickFrom(t, press(t, m, "down"), "Subject", "time")
	assert.Equal(t, core.Check{Subject: core.SubjectDuration, Condition: core.CondEquals, Value: "^a"}, checksOf(m)[0], "a time matches nothing")
}

func TestPickCondition(t *testing.T) {
	checks, _ := sampleTests()
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, nil), "down", "right")
	m = pickFrom(t, m, "Condition", "does not equal")
	assert.Equal(t, core.CondNotEquals, checksOf(m)[0].Condition)
	assert.Equal(t, "201", checksOf(m)[0].Value)
	m = pickFrom(t, m, "Condition", "exists")
	assert.Empty(t, checksOf(m)[0].Value, "nothing to compare with")
	assert.Equal(t, checkCondition, press(t, m, "right").open.ed.col)

	m = press(t, m, "down", "down", "enter")
	assert.NotContains(t, m.dlg.(pickList).items, "matches", "only what works on a time")
	assert.Equal(t, "less than", m.dlg.(pickList).items[m.dlg.(pickList).cursor])
	m = press(t, m, "up", "k", "z", "esc")
	assert.Nil(t, m.dlg)
	assert.Equal(t, checks[2], checksOf(m)[2], "esc changes nothing")
}

func TestPickSource(t *testing.T) {
	_, captures := sampleTests()
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, nil, captures), "down", "down", "right")
	assert.Equal(t, core.Capture{Name: "order_id", From: core.SubjectHeader, Enabled: true}, capturesOf(pickFrom(t, m, "From", "header"))[0])
	assert.Equal(t, captures, capturesOf(pickFrom(t, m, "From", "body")))

	g := []core.Capture{{Name: "a", From: core.SubjectMessage, Where: "$.id"}}
	m = press(t, testsTabOf(t, core.KindGRPC, 80, 24, nil, g), "down", "down", "right")
	assert.Equal(t, core.Capture{Name: "a", From: core.SubjectMessage, Which: core.WhichLast, Where: "$.id"},
		capturesOf(pickFrom(t, m, "From", "last message"))[0])
}

func TestPickListOfAnUnknownSubject(t *testing.T) {
	c := []core.Check{{Subject: core.SubjectTrailer, Where: "a", Condition: core.CondEquals, Value: "1"}}
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, c, nil), "down")
	assert.Equal(t, c, checksOf(pickFrom(t, m, "Subject", "trailer")), "it is in the list")
	assert.Equal(t, core.SubjectStatus, checksOf(pickFrom(t, m, "Subject", "status"))[0].Subject)
}

func TestPickListsAreDrawn(t *testing.T) {
	checks, _ := sampleTests()
	m := press(t, testsTabOf(t, core.KindREST, 80, 24, checks, nil), "down", "down", "right", "right", "enter")
	v := view(m)
	assert.Contains(t, v, "─ Condition ─")
	assert.Contains(t, v, " > exists")
	for _, item := range m.dlg.(pickList).items {
		assert.Contains(t, v, "   "+item[:1], item)
		assert.Contains(t, v, item)
	}
	assert.Equal(t, "↑/↓ choose  enter pick  esc close", footerNote(m))
	assert.False(t, m.typing())
	for _, l := range lines(m) {
		assert.Equal(t, 80, displayWidth(l))
	}
}

func TestCellsHintWhatEnterDoes(t *testing.T) {
	checks, captures := sampleTests()
	for keys, want := range map[int]string{1: "enter change", 0: "enter edit"} {
		m := press(t, testsTabOf(t, core.KindREST, 120, 24, checks, captures), "down", "down", "down", "down")
		m = press(t, m, repeat("right", keys)...)
		assert.Contains(t, footerNote(m), want)
	}
	m := press(t, testsTabOf(t, core.KindREST, 120, 24, checks, captures), "down", "down", "down", "down", "right", "right", "right")
	assert.Contains(t, footerNote(m), "enter change")
}

// TestTestsTabIsReadOnly opens the tab where a request cannot be changed.
func TestTestsTabIsReadOnly(t *testing.T) {
	chat, _, _ := chatStream(t, "{}")
	for name, m := range map[string]Model{"history": press(t, viewing(t, historyFake()), "tab"), "stream": chat} {
		e, _ := m.ed()
		e.work.Expect, e.work.Capture = sampleTests()
		e.saved = cloneRequest(e.work)
		m.setEd(e)
		m = press(t, m, "[", "down", "down")
		require.Equal(t, "Tests", m.open.ed.tabs()[m.open.ed.tab].name)
		for range len(e.work.Expect) + len(e.work.Capture) {
			require.Equal(t, stopRow, m.open.ed.at().kind, name)
			for _, across := range [][]string{nil, {"right"}, {"right", "right"}, {"right", "right", "right"}} {
				for _, k := range []string{"enter", "i", "space", "a", "x", "u"} {
					after := press(t, press(t, m, across...), k)
					assert.Nil(t, after.dlg)
					assert.False(t, after.editing())
					assert.Equal(t, e.work, after.open.ed.work, "%s: %s", name, k)
				}
			}
			m = press(t, m, "down")
		}
	}
}
