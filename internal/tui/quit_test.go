package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuitFromHelpSaves(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/list-orders")
	m = setURL(t, m, "https://example.test/help")
	res := send(t, press(t, m, "?"), keyMsg("q"))
	assert.True(t, res.quit)
	assert.Equal(t, "https://example.test/help", f.reqs["orders-api/list-orders"].REST.URL)

	// an invalid draft asks first
	m = setURL(t, m, "")
	res = send(t, press(t, m, "?"), keyMsg("q"))
	assert.False(t, res.quit)
	assert.Contains(t, view(res.m), `Discard unsaved changes to "List orders"? y/n`)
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
