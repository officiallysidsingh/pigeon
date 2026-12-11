package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuitFromHelpSaves(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = setURL(t, m, "https://example.test/help")
	res := confirmQuit(t, press(t, m, "?"), "ctrl+c")
	assert.True(t, res.quit)
	assert.Equal(t, "https://example.test/help", f.reqs["orders-api/list-orders"].REST.URL)

	// a request that cannot be saved asks first
	m = clearMethod(t, m)
	res = send(t, press(t, m, "?"), keyMsg("ctrl+c"))
	assert.False(t, res.quit)
	assert.Contains(t, view(res.m), `"List orders" could not be saved: the method cannot be empty. Discard it?`)
}

// TestOnlyQuitFileQuits checks that the program is told to quit only from
// quit.go, where every quit saves or asks first.
func TestOnlyQuitFileQuits(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") || path == "quit.go" {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err)
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "Quit" {
				if id, ok := s.X.(*ast.Ident); ok && id.Name == "tea" {
					t.Errorf("%s: tea.Quit outside quit.go", path)
				}
			}
			return true
		})
	}
}

// invalidDraft opens List orders and empties its method, so it cannot be
// saved.
func invalidDraft(t *testing.T, o Options) Model {
	t.Helper()
	if o.Backend == nil {
		o.Backend = sampleFake()
	}
	m := start(t, o, 100, 30)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab")
	return clearMethod(t, m)
}

func TestDiscardQuestionInASmallWindow(t *testing.T) {
	m := invalidDraft(t, Options{NoColor: true})
	m = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 10}).m
	m = press(t, m, "q")
	rows := lines(m)
	require.Len(t, rows, 10)
	assert.Equal(t, "pigeon needs a window of at least 80×24 (now 60×10)", strings.TrimRight(rows[0], " "))
	assert.Equal(t, `"List orders" could not be saved: the method cannot be empt…`, strings.TrimRight(rows[1], " "))
	assert.Equal(t, "y discard   n cancel", strings.TrimRight(rows[2], " "))
	for i, r := range rows {
		assert.Equal(t, 60, displayWidth(r), "row %d", i)
	}
	assert.NotContains(t, view(m), "\x1b")

	// a second q or ctrl+c leaves the question there
	for _, k := range []string{"q", "ctrl+c", "x", "enter"} {
		res := send(t, m, keyMsg(k))
		assert.False(t, res.quit, k)
		assert.Equal(t, view(m), view(res.m), k)
	}
	// n keeps the edits, y drops them
	kept := press(t, m, "n")
	assert.Nil(t, kept.dlg)
	assert.True(t, kept.modified())
	assert.Equal(t, "pigeon needs a window of at least 80×24 (now 60×10)", strings.TrimRight(lines(kept)[0], " "))
	assert.Equal(t, "Press q to quit.", strings.TrimRight(lines(kept)[1], " "))
	assert.True(t, send(t, m, keyMsg("y")).quit)

	// ctrl+c asks too, and growing the window shows the dialog
	asked := send(t, kept, keyMsg("ctrl+c")).m
	assert.Equal(t, view(m), view(asked))
	grown := send(t, asked, tea.WindowSizeMsg{Width: 100, Height: 30}).m
	assert.Contains(t, view(grown), `"List orders" could not be saved: the method cannot be empty. Discard it?`)
}

func TestQuitQuestionInASmallWindow(t *testing.T) {
	m := send(t, plain(t, sampleFake()), tea.WindowSizeMsg{Width: 60, Height: 10}).m
	asked := press(t, m, "q")
	rows := lines(asked)
	require.Len(t, rows, 10)
	assert.Equal(t, "pigeon needs a window of at least 80×24 (now 60×10)", strings.TrimRight(rows[0], " "))
	assert.Equal(t, "Quit pigeon?", strings.TrimRight(rows[1], " "))
	assert.Equal(t, "y quit   n stay", strings.TrimRight(rows[2], " "))
	assert.NotContains(t, view(asked), "Press q to quit.")

	assert.True(t, send(t, asked, keyMsg("y")).quit)
	stay := press(t, asked, "n")
	assert.Nil(t, stay.dlg)
	assert.Equal(t, "Press q to quit.", strings.TrimRight(lines(stay)[1], " "))
	// only the answers shown are keys there, as for every question
	for _, k := range []string{"enter", "esc", "x"} {
		assert.Equal(t, view(asked), view(press(t, asked, k)), k)
	}
	// growing the window shows the dialog
	assert.Contains(t, view(send(t, asked, tea.WindowSizeMsg{Width: 100, Height: 30}).m), "─ Quit ─")
}

func TestCtrlCTwiceQuitsInASmallWindow(t *testing.T) {
	m := send(t, plain(t, sampleFake()), tea.WindowSizeMsg{Width: 60, Height: 10}).m
	asked := press(t, m, "ctrl+c")
	asksToQuit(t, asked)
	assert.True(t, send(t, asked, keyMsg("ctrl+c")).quit, "nothing is lost, so the second quits")
}

func TestDiscardQuestionInATinyWindow(t *testing.T) {
	m := invalidDraft(t, Options{NoColor: true})
	m = send(t, m, tea.WindowSizeMsg{Width: 20, Height: 3}).m
	m = press(t, m, "q")
	assert.Equal(t, []string{"pigeon needs a wind…", `"List orders" could…`, "y discard   n cancel"}, lines(m))
	assert.True(t, send(t, m, keyMsg("y")).quit)

	// a window of one row keeps the size message
	one := send(t, m, tea.WindowSizeMsg{Width: 20, Height: 1}).m
	assert.Equal(t, []string{"pigeon needs a wind…"}, lines(one))
}

func TestSmallWindowIsPainted(t *testing.T) {
	m := invalidDraft(t, Options{})
	m = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 10}).m
	env := press(t, editEnv(t, start(t, Options{Backend: stagingFake()}, 100, 30), 1), "down", "x")
	env = send(t, env, tea.WindowSizeMsg{Width: 60, Height: 10}).m
	clean := send(t, start(t, Options{Backend: sampleFake()}, 100, 30), tea.WindowSizeMsg{Width: 60, Height: 10}).m
	for _, state := range []Model{m, press(t, m, "q"), press(t, env, "q"), press(t, clean, "q")} {
		rows := backgrounds(t, view(state))
		require.Len(t, rows, 10)
		for y, row := range rows {
			require.Len(t, row, 60, "row %d", y)
			for x, bg := range row {
				require.Equal(t, hex(Mocha.Base), bg, "cell %d,%d", x, y)
			}
		}
	}
}
