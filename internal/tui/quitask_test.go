package tui

import (
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// asksToQuit fails the test unless m shows the quit question.
func asksToQuit(t *testing.T, m Model) {
	t.Helper()
	require.IsType(t, quitDialog{}, m.dlg)
}

// confirmQuit presses key, which must ask whether to quit, and answers
// yes.
func confirmQuit(t *testing.T, m Model, key string) result {
	t.Helper()
	asked := press(t, m, key)
	asksToQuit(t, asked)
	return send(t, asked, keyMsg("y"))
}

func TestQuitAsksFirst(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "q")
	asksToQuit(t, m)
	v := view(m)
	assert.Contains(t, v, "─ Quit ─")
	assert.Contains(t, v, "Quit pigeon?")
	assert.Contains(t, v, "y quit   n stay")
	assert.Equal(t, " y quit  n stay", trimRight(footer(m)))
	assert.False(t, m.typing(), "its keys are answers, not text")
	assert.Nil(t, m.View().Cursor)
}

func TestQuitQuestionAnswers(t *testing.T) {
	asked := press(t, plain(t, sampleFake()), "q")
	for _, key := range []string{"y", "enter"} {
		assert.True(t, send(t, asked, keyMsg(key)).quit, key)
	}
	for _, key := range []string{"n", "esc"} {
		res := send(t, asked, keyMsg(key))
		assert.False(t, res.quit, key)
		assert.Nil(t, res.m.dlg, key)
	}
	asksToQuit(t, press(t, asked, "x", "q", "down"))
}

func TestCtrlCTwiceQuits(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "ctrl+c")
	asksToQuit(t, m)
	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit)
}

func TestQuitSavesAfterYes(t *testing.T) {
	f := sampleFake()
	before := f.reqs["orders-api/list-orders"].REST.URL
	m := setURL(t, openREST(t, f, "orders-api/list-orders"), "https://example.test/quit")
	asked := press(t, m, "q")
	asksToQuit(t, asked)
	assert.Equal(t, before, f.reqs["orders-api/list-orders"].REST.URL, "nothing is saved until the answer")

	stay := press(t, asked, "n")
	assert.True(t, stay.modified())
	assert.Equal(t, before, f.reqs["orders-api/list-orders"].REST.URL)

	res := send(t, asked, keyMsg("y"))
	assert.True(t, res.quit)
	assert.Equal(t, "https://example.test/quit", f.reqs["orders-api/list-orders"].REST.URL)
}

func TestQuitAsksOneQuestion(t *testing.T) {
	m := press(t, invalidDraft(t, Options{NoColor: true}), "q")
	require.IsType(t, discardDialog{}, m.dlg, "a request that cannot be saved has its own question")
	assert.NotContains(t, view(m), "Quit pigeon?")
	assert.True(t, send(t, m, keyMsg("y")).quit, "and its answer quits")
}

func TestQTypesInAField(t *testing.T) {
	m := press(t, openREST(t, sampleFake(), "orders-api/list-orders"), "right", "enter")
	m = press(t, m, "q")
	assert.Nil(t, m.dlg)
	assert.True(t, m.editing())
}

func TestCtrlCClosesAPlainDialogAndAsks(t *testing.T) {
	m := press(t, onMethod(t), "enter")
	require.IsType(t, methodList{}, m.dlg)
	asksToQuit(t, press(t, m, "ctrl+c"))
}

func TestGoldenQuitQuestion(t *testing.T) {
	m := send(t, press(t, plain(t, sampleFake()), "q"), windowSize(80, 24)).m
	teatest.RequireEqualOutput(t, []byte(view(m)))
}
