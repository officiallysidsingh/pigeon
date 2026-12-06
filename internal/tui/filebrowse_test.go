package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// withBody opens list-orders with body as its body, the request pane
// focused.
func withBody(t *testing.T, body core.Body) Model {
	t.Helper()
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Body = body
	f.reqs["orders-api/list-orders"] = r
	return openREST(t, f, "orders-api/list-orders")
}

// onFileBody is a request whose body is a file, the focus on its path.
func onFileBody(t *testing.T, path string) Model {
	t.Helper()
	m := press(t, withBody(t, core.Body{Type: core.BodyFile, File: path}), "down", "down", "down")
	s, _ := focusedStop(m)
	require.Equal(t, stop{kind: stopField, what: wBodyFile}, s)
	return m
}

// onPartFile is a request with one multipart part, the focus on its File
// cell.
func onPartFile(t *testing.T, path string) Model {
	t.Helper()
	m := withBody(t, core.Body{Type: core.BodyMultipart, Parts: []core.Part{{Name: "f", File: path, Enabled: true}}})
	m = press(t, m, "down", "down", "down", "right", "right")
	s, _ := focusedStop(m)
	require.Equal(t, stop{kind: stopRow, what: wParts}, s)
	require.Equal(t, 2, shown(t, m).col)
	return m
}

func TestFilePathHintsAndKeys(t *testing.T) {
	for name, m := range map[string]Model{"file body": onFileBody(t, ""), "part": onPartFile(t, "")} {
		assert.True(t, onFilePath(m), name)
		assert.Contains(t, footer(m), "enter browse  i type", name)
		assert.True(t, press(t, m, "i").editing(), name)
		assert.False(t, press(t, m, "enter").editing(), "%s: enter no longer types", name)
	}
	value := press(t, onPartFile(t, ""), "left")
	assert.False(t, onFilePath(value), "the Value cell is not a path")
	assert.True(t, press(t, value, "i").editing(), "i types there as enter does")
	assert.True(t, press(t, value, "enter").editing())
	assert.Contains(t, footer(value), "enter edit")
	assert.NotContains(t, footer(value), "i type")
	assert.False(t, onFilePath(press(t, onFileBody(t, ""), "up")), "nor is the type")
	assert.False(t, onFilePath(plain(t, sampleFake())), "nor is nothing")
}

func TestPasteStillTypesIntoAFilePath(t *testing.T) {
	m := send(t, onFileBody(t, ""), tea.PasteMsg{Content: "/tmp/a.bin"}).m
	require.True(t, m.editing())
	assert.Equal(t, "/tmp/a.bin", shown(t, m).edit.line.Value())
}

func TestTypingAFilePath(t *testing.T) {
	m := press(t, typeText(t, press(t, onFileBody(t, ""), "i"), "{{dir}}/a.bin"), "enter")
	assert.Equal(t, "{{dir}}/a.bin", work(m).REST.Body.File)
}

func TestFilePathInAHistoryEntry(t *testing.T) {
	f := historyFake()
	e := f.history[0]
	e.Saved.REST.Body = core.Body{Type: core.BodyFile, File: "/tmp/a.bin"}
	e.Sent.REST.Body = e.Saved.REST.Body
	f.history[0] = e
	m := press(t, viewing(t, f), "tab", "down", "down", "down")
	s, _ := focusedStop(m)
	require.Equal(t, wBodyFile, s.what)
	assert.False(t, onFilePath(m))
	for _, key := range []string{"enter", "i"} {
		after := press(t, m, key)
		assert.Nil(t, after.dlg, key)
		assert.False(t, after.editing(), key)
	}
	assert.NotContains(t, footer(m), "browse")
}
