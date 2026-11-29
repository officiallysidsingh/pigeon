package tui

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// hex writes c as #rrggbb.
func hex(c color.Color) string {
	if c == nil {
		return "<nil>"
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func TestMochaPalette(t *testing.T) {
	for name, tt := range map[string]struct {
		got  color.Color
		want string
	}{
		"rosewater": {Mocha.Rosewater, "#f5e0dc"}, "flamingo": {Mocha.Flamingo, "#f2cdcd"},
		"pink": {Mocha.Pink, "#f5c2e7"}, "mauve": {Mocha.Mauve, "#cba6f7"},
		"red": {Mocha.Red, "#f38ba8"}, "maroon": {Mocha.Maroon, "#eba0ac"},
		"peach": {Mocha.Peach, "#fab387"}, "yellow": {Mocha.Yellow, "#f9e2af"},
		"green": {Mocha.Green, "#a6e3a1"}, "teal": {Mocha.Teal, "#94e2d5"},
		"sky": {Mocha.Sky, "#89dceb"}, "sapphire": {Mocha.Sapphire, "#74c7ec"},
		"blue": {Mocha.Blue, "#89b4fa"}, "lavender": {Mocha.Lavender, "#b4befe"},
		"text": {Mocha.Text, "#cdd6f4"}, "subtext1": {Mocha.Subtext1, "#bac2de"},
		"subtext0": {Mocha.Subtext0, "#a6adc8"}, "overlay2": {Mocha.Overlay2, "#9399b2"},
		"overlay1": {Mocha.Overlay1, "#7f849c"}, "overlay0": {Mocha.Overlay0, "#6c7086"},
		"surface2": {Mocha.Surface2, "#585b70"}, "surface1": {Mocha.Surface1, "#45475a"},
		"surface0": {Mocha.Surface0, "#313244"}, "base": {Mocha.Base, "#1e1e2e"},
		"mantle": {Mocha.Mantle, "#181825"}, "crust": {Mocha.Crust, "#11111b"},
	} {
		assert.Equal(t, tt.want, hex(tt.got), name)
	}
}

func TestMethodColor(t *testing.T) {
	for label, want := range map[string]string{
		"GET": "#a6e3a1", "POST": "#f9e2af", "PUT": "#89b4fa", "PATCH": "#cba6f7",
		"DELETE": "#f38ba8", "HEAD": "#94e2d5", "OPTIONS": "#94e2d5", "gRPC": "#74c7ec",
		"PROPFIND": "#cdd6f4", "": "#cdd6f4",
	} {
		assert.Equal(t, want, hex(MethodColor(Mocha, label)), label)
	}
}

// colourLiteral matches a string that spells a colour.
var colourLiteral = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)

// TestNoColourLiteralsOutsideTheme checks that only theme.go names colours:
// no other file of the package calls a Color function with a literal, writes
// a hex colour string or builds a color.RGBA.
func TestNoColourLiteralsOutsideTheme(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	checked := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") || path == "theme.go" {
			continue
		}
		checked++
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		f, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		require.NoError(t, err)
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if s, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING {
					assert.False(t, colourLiteral.MatchString(s), "%s: colour literal %s", path, n.Value)
				}
			case *ast.CallExpr:
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Color" && len(n.Args) > 0 {
					_, lit := n.Args[0].(*ast.BasicLit)
					assert.False(t, lit, "%s: Color called with a literal", path)
				}
			case *ast.CompositeLit:
				if sel, ok := n.Type.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "RGBA") {
					t.Errorf("%s: color.%s literal", path, sel.Sel.Name)
				}
			}
			return true
		})
	}
	assert.Greater(t, checked, 5)
}

// cell is one screen cell's background, as #rrggbb, or "" for the
// terminal's own.
type cellRow []string

// backgrounds reads s, one screen row per line, as the background of every
// cell, following the SGR sequences in it.
func backgrounds(t *testing.T, s string) []cellRow {
	t.Helper()
	var rows []cellRow
	for _, line := range strings.Split(s, "\n") {
		var row cellRow
		bg := ""
		var state byte
		for len(line) > 0 {
			seq, width, n, next := ansi.DecodeSequence(line, state, nil)
			state = next
			line = line[n:]
			if strings.HasPrefix(seq, "\x1b[") && strings.HasSuffix(seq, "m") {
				bg = applySGR(t, bg, seq[2:len(seq)-1])
				continue
			}
			for range width {
				row = append(row, bg)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// applySGR is the background after the SGR parameters p, from bg.
func applySGR(t *testing.T, bg, p string) string {
	t.Helper()
	params := strings.Split(p, ";")
	for i := 0; i < len(params); i++ {
		switch params[i] {
		case "", "0", "49":
			bg = ""
		case "38", "48", "58":
			require.Less(t, i+1, len(params), p)
			skip := 2
			if params[i+1] == "2" {
				skip = 4
			}
			require.LessOrEqual(t, i+skip, len(params)-1, p)
			if params[i] == "48" {
				require.Equal(t, "2", params[i+1], "colours are 24-bit: %q", p)
				r, _ := strconv.Atoi(params[i+2])
				g, _ := strconv.Atoi(params[i+3])
				b, _ := strconv.Atoi(params[i+4])
				bg = fmt.Sprintf("#%02x%02x%02x", r, g, b)
			}
			i += skip
		}
	}
	return bg
}

func TestEveryCellHasABackground(t *testing.T) {
	populated, empty := sampleFake, newFake
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, tt := range []struct {
			name string
			b    func() *fakeBackend
			keys []string
		}{
			{"populated", populated, nil},
			{"selection", populated, []string{"down", "down", "down", "down", "enter"}},
			{"empty", empty, nil},
			{"prompt", populated, []string{"N"}},
			{"kind", populated, []string{"down", "n"}},
			{"move", populated, []string{"down", "m"}},
			{"delete", populated, []string{"d"}},
			{"filter", populated, []string{"/", "o"}},
			{"help", populated, []string{"?"}},
			{"help empty", empty, []string{"?"}},
			{"other pane", populated, []string{"tab"}},
		} {
			m := start(t, Options{Backend: tt.b()}, size[0], size[1])
			m = press(t, m, tt.keys...)
			for _, msg := range []string{"", "error", "note"} {
				m := m
				switch msg {
				case "error":
					m = send(t, m, errMsg{err: store.ErrExists}).m
				case "note":
					m.busy = true
				}
				rows := backgrounds(t, view(m))
				require.Len(t, rows, size[1], "%s %v", tt.name, size)
				for y, row := range rows {
					require.Len(t, row, size[0], "%s %v %s row %d", tt.name, size, msg, y)
					for x, bg := range row {
						require.NotEmpty(t, bg, "%s %v %s: cell %d,%d has no background", tt.name, size, msg, x, y)
					}
				}
				bar := hex(Mocha.Mantle)
				for x := range size[0] {
					assert.Equal(t, bar, rows[0][x], "%s header cell %d", tt.name, x)
					assert.Equal(t, bar, rows[size[1]-1][x], "%s footer cell %d", tt.name, x)
				}
				assert.Equal(t, hex(Mocha.Base), rows[size[1]-2][size[0]-1], tt.name)
			}
		}
	}
}

func TestDialogsHaveTheirOwnBackground(t *testing.T) {
	m := start(t, Options{Backend: sampleFake()}, 100, 30)
	for _, keys := range [][]string{{"N"}, {"d"}, {"?"}} {
		rows := backgrounds(t, view(press(t, m, keys...)))
		mid := rows[len(rows)/2]
		assert.Equal(t, hex(Mocha.Surface0), mid[50], "%v", keys)
		assert.Equal(t, hex(Mocha.Base), mid[1], "%v", keys)
	}
	rows := backgrounds(t, view(m))
	assert.Equal(t, hex(Mocha.Surface0), rows[2][3], "the selected row")
	assert.Equal(t, hex(Mocha.Base), rows[3][3], "a row not selected")
}

func TestThemeColoursUsed(t *testing.T) {
	m := start(t, Options{Backend: sampleFake()}, 100, 30)
	m = press(t, m, "down", "down", "down", "down", "enter")
	v := view(m)
	for name, c := range map[string]color.Color{
		"base": Mocha.Base, "mantle": Mocha.Mantle, "mauve": Mocha.Mauve, "text": Mocha.Text,
		"overlay1": Mocha.Overlay1, "surface2": Mocha.Surface2, "surface0": Mocha.Surface0,
		"lavender": Mocha.Lavender, "green": Mocha.Green, "yellow": Mocha.Yellow, "sapphire": Mocha.Sapphire,
	} {
		assert.Contains(t, v, rgb(c), name)
	}
	assert.Contains(t, view(send(t, m, errMsg{err: store.ErrExists}).m), "38;2;243;139;168", "red error")
	m.busy = true
	assert.Contains(t, view(m), rgb(Mocha.Peach), "peach while working")
	assert.Contains(t, view(press(t, m, "N")), rgb(Mocha.Lavender), "lavender dialog border")
}

// rgb is how an SGR sequence spells c.
func rgb(c color.Color) string {
	if c == nil {
		return "<nil>"
	}
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("2;%d;%d;%d", r>>8, g>>8, b>>8)
}

// TestViewDoesNotRecolourTheTerminal checks that the view never sets the
// terminal's own colours: the cells carry the background themselves.
func TestViewDoesNotRecolourTheTerminal(t *testing.T) {
	for _, noColor := range []bool{false, true} {
		base := start(t, Options{Backend: sampleFake(), NoColor: noColor}, 100, 30)
		for _, keys := range [][]string{nil, {"tab"}, {"?"}, {"N"}, {"r"}, {"n"}, {"n", "enter"}, {"m"}, {"d"},
			{"/", "o"}, {"down", "enter"}} {
			v := press(t, base, keys...).View()
			assert.Nil(t, v.BackgroundColor, "%v %v", noColor, keys)
			assert.Nil(t, v.ForegroundColor, "%v %v", noColor, keys)
		}
		small := send(t, base, tea.WindowSizeMsg{Width: 60, Height: 20}).m
		assert.Nil(t, small.View().BackgroundColor)
	}
}

func TestBackgroundColourMessageIgnored(t *testing.T) {
	for _, noColor := range []bool{false, true} {
		m := start(t, Options{Backend: sampleFake(), NoColor: noColor}, 100, 30)
		for _, c := range []color.Color{color.White, color.Black} {
			next, cmd := m.Update(tea.BackgroundColorMsg{Color: c})
			assert.Nil(t, cmd)
			assert.Equal(t, view(m), view(next.(Model)))
		}
	}
}

func TestInitDoesNotAskForBackground(t *testing.T) {
	batch, ok := New(Options{Backend: newFake()}).Init()().(tea.BatchMsg)
	require.True(t, ok)
	for _, c := range batch {
		assert.False(t, isBackgroundRequest(c))
	}
}
