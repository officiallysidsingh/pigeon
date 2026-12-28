package tui

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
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

// colourPackages are the packages that name colours, by import path, with
// the name each is imported as by default.
var colourPackages = map[string]string{
	"charm.land/lipgloss/v2":             "lipgloss",
	"github.com/charmbracelet/lipgloss":  "lipgloss",
	"github.com/charmbracelet/x/ansi":    "ansi",
	"image/color":                        "color",
	"github.com/lucasb-eyer/go-colorful": "colorful",
}

// colourFree are the identifiers of those packages that do not name a
// colour, and may be used anywhere. Add to it, with care, when the package
// needs another.
var colourFree = map[string]bool{
	"lipgloss.NewStyle": true, "lipgloss.Width": true, "lipgloss.Height": true, "lipgloss.Style": true,
	"ansi.Truncate": true, "ansi.TruncateLeft": true, "ansi.Cut": true, "ansi.ResetStyle": true,
	"ansi.NewStyle": true, "ansi.Style": true, "ansi.Strip": true, "ansi.DecodeSequence": true,
	"ansi.NewParser": true, "ansi.ESC": true, "ansi.Parser": true, "ansi.StringWidth": true,
	"color.Color": true,
}

// colourFuncs are the names of the functions that make colours.
var colourFuncs = map[string]bool{
	"Color": true, "ANSIColor": true, "IndexedColor": true, "BasicColor": true, "TrueColor": true,
	"RGBColor": true, "HexColor": true,
}

// importedColourPackages maps the names f imports the colour packages as to
// their default names.
func importedColourPackages(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, im := range f.Imports {
		path, _ := strconv.Unquote(im.Path.Value)
		pkg, ok := colourPackages[path]
		if !ok {
			continue
		}
		local := pkg
		if im.Name != nil {
			local = im.Name.Name
		}
		out[local] = pkg
	}
	return out
}

// colourViolations lists every place the Go source src names a colour: a
// hex colour string, a call to a colour-making function, an identifier of a
// colour package other than those colourFree lists, or a colour literal.
func colourViolations(t *testing.T, name, src string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	require.NoError(t, err)
	pkgs := importedColourPackages(f)
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if s, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING && colourLiteral.MatchString(s) {
				out = append(out, "colour literal "+n.Value)
			}
		case *ast.CallExpr:
			switch fn := n.Fun.(type) {
			case *ast.Ident:
				if colourFuncs[fn.Name] {
					out = append(out, "call to "+fn.Name)
				}
			case *ast.SelectorExpr:
				if colourFuncs[fn.Sel.Name] {
					out = append(out, "call to "+fn.Sel.Name)
				}
			}
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok && pkgs[id.Name] != "" {
				if full := pkgs[id.Name] + "." + n.Sel.Name; !colourFree[full] {
					out = append(out, full)
				}
			}
		}
		return true
	})
	return out
}

func TestColourCheckerCatchesEveryForm(t *testing.T) {
	head := "package p\n\nimport (\n\t\"image/color\"\n\t\"charm.land/lipgloss/v2\"\n\t\"github.com/charmbracelet/x/ansi\"\n" +
		"\t\"github.com/lucasb-eyer/go-colorful\"\n\tlg \"charm.land/lipgloss/v2\"\n)\n\n"
	for _, tt := range []struct {
		code string
		bad  bool
	}{
		{`var a = lipgloss.Color("#ffffff")`, true},
		{`var a = lipgloss.Color(c)`, true},
		{`const k = "x"; var a = lipgloss.Color(k)`, true},
		{`var a = lipgloss.Red`, true},
		{`var a = lipgloss.ANSIColor(5)`, true},
		{`var a = ansi.IndexedColor(1)`, true},
		{`var a = ansi.BasicColor(1)`, true},
		{`var a = ansi.Black`, true},
		{`var a = color.White`, true},
		{`var a = color.RGBA{1, 2, 3, 255}`, true},
		{`var a = color.NRGBA{}`, true},
		{`var a = &color.Gray{Y: 3}`, true},
		{`var a = colorful.Color{}`, true},
		{`var a, _ = colorful.Hex("#ffffff")`, true},
		{`var a = lg.Blue`, true},
		{`var a = lg.Color(x)`, true},
		{`var a = Color(1)`, true},
		{`var a = TrueColor(1)`, true},
		{`var a = x.RGBColor(1, 2, 3)`, true},
		{`var a = HexColor(s)`, true},
		{`var a = "#abc"`, true},
		{`var a = lipgloss.NewStyle().Foreground(t.Text)`, false},
		{`var a = lipgloss.Width("x")`, false},
		{`var a lipgloss.Style`, false},
		{`var a color.Color = t.Base`, false},
		{`func f(c color.Color) ansi.Style { return ansi.NewStyle().BackgroundColor(c) }`, false},
		{`var a = ansi.Truncate("x", 1, "") + ansi.TruncateLeft("x", 1, "") + ansi.ResetStyle`, false},
		{`var a = ansi.Cut("x", 0, 1)`, false},
		{`var a = MethodColor(Mocha, "GET")`, false},
		{`var a = "# not a colour"`, false},
	} {
		got := colourViolations(t, "snippet.go", head+tt.code+"\n")
		if tt.bad {
			assert.NotEmpty(t, got, tt.code)
		} else {
			assert.Empty(t, got, tt.code)
		}
	}
}

// TestNoColourLiteralsOutsideTheme checks that only theme.go names colours.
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
		assert.Empty(t, colourViolations(t, path, string(src)), path)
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
	answered := func() *fakeBackend {
		f := sampleFake()
		f.result = created()
		f.result.REST.Body = []byte(`{"a": [1, true, null, "x"], "long": "` + strings.Repeat("y", 120) + `"}`)
		return f
	}
	failing := func() *fakeBackend {
		f := sampleFake()
		f.result = core.Result{Kind: core.KindREST, Err: "connection refused"}
		return f
	}
	special := func() *fakeBackend {
		f := sampleFake()
		r := f.reqs["orders-api/create-order"]
		r.REST.Body = core.Body{Type: core.BodyText, Content: "a\tb\r\n\x1b[31mc"}
		f.reqs["orders-api/create-order"] = r
		return f
	}
	authBroken := func() *fakeBackend {
		f := sampleFake()
		f.fail["AuthSource"] = errors.New("folder.yaml: \x1b[31mbad")
		return f
	}
	envs := func() *fakeBackend { return withEnvs(stagingFake(), "local") }
	settings := func() *fakeBackend {
		f := sampleFake()
		f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "# Orders\n\n- `a` and *b*",
			Auth: core.Auth{Type: core.AuthBearer, Token: "t"}, Variables: []core.Variable{{Name: "s", Value: "v", Secret: true}}}
		return f
	}
	open := []string{"down", "down", "e"}
	secret := func() *fakeBackend {
		return withAuth(sampleFake(), "orders-api/v1/get-order", core.Auth{Type: core.AuthBearer, Token: "t0k"})
	}
	editKeys := []string{"ctrl+e", "down", "ctrl+t"}
	sendKeys := []string{"down", "down", "down", "down", "down", "down", "enter", "ctrl+s", "tab", "tab"}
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
			{"editor", populated, []string{"down", "down", "down", "down", "enter", "tab"}},
			{"editing", populated, []string{"down", "down", "down", "down", "enter", "tab", "down", "enter"}},
			{"params tab", populated, []string{"down", "down", "down", "down", "enter", "tab", "]"}},
			{"headers tab", populated, []string{"down", "down", "down", "down", "enter", "tab", "]", "]"}},
			{"auth tab", populated, []string{"down", "down", "down", "down", "enter", "tab", "[", "[", "["}},
			{"settings tab", populated, []string{"down", "down", "down", "down", "enter", "tab", "[", "[", "down", "down"}},
			{"body text", populated, []string{"down", "down", "down", "down", "down", "down", "enter", "tab", "down",
				"down", "right", "down", "enter", "{", "enter", "x", "esc"}},
			{"body editing", populated, []string{"down", "down", "down", "down", "down", "down", "enter", "tab", "down",
				"down", "right", "down", "enter", "{", "enter", "x"}},
			{"modified", populated, []string{"down", "down", "down", "down", "enter", "tab", "right"}},
			{"discard", populated, []string{"down", "down", "down", "down", "enter", "tab", "enter", "down", "down", "down",
				"down", "down", "down", "down", "enter", "ctrl+u", "enter", "q"}},
			{"method list", populated, []string{"down", "down", "down", "down", "enter", "tab", "enter", "down"}},
			{"response", answered, sendKeys},
			{"response scrolled", answered, append(slices.Clone(sendKeys), "right", "down")},
			{"response headers", answered, append(slices.Clone(sendKeys), "]")},
			{"expanded", answered, append(slices.Clone(sendKeys), "z")},
			{"expanded headers", answered, append(slices.Clone(sendKeys), "z", "]")},
			{"failed", failing, sendKeys},
			{"auth error", authBroken, []string{"down", "down", "down", "down", "down", "enter", "tab", "[", "[", "["}},
			{"special body", special, []string{"down", "down", "down", "down", "down", "down", "enter", "tab", "down",
				"down", "down", "enter"}},
			{"form", populated, []string{"down", "down", "down", "down", "down", "down", "enter", "tab", "down",
				"down", "right", "right", "right", "down", "a", "right"}},
			{"grpc editor", populated, []string{"down", "enter", "tab"}},
			{"grpc message", populated, []string{"down", "enter", "tab", "down", "down", "enter", "{", "esc"}},
			{"grpc message editing", populated, []string{"down", "enter", "tab", "down", "down", "enter", "{"}},
			{"grpc metadata", populated, []string{"down", "enter", "tab", "]", "down", "down", "a"}},
			{"grpc auth", populated, []string{"down", "enter", "tab", "[", "[", "["}},
			{"grpc settings", populated, []string{"down", "enter", "tab", "[", "[", "down", "down", "down", "space", "down",
				"a"}},
			{"masked token", secret, []string{"down", "down", "down", "down", "enter", "tab", "[", "[", "["}},
			{"revealed token", secret, []string{"down", "down", "down", "down", "enter", "tab", "[", "[", "[", "down", "down",
				"down", "v"}},
			{"editing token", secret, []string{"down", "down", "down", "down", "enter", "tab", "[", "[", "[", "down", "down",
				"down", "enter"}},
			{"unresolved", varsFake, []string{"down", "down", "down", "down", "down", "enter"}},
			{"unresolved body", varsFake, []string{"down", "down", "down", "down", "down", "enter", "tab", "down", "down"}},
			{"history", historyFake, []string{"H"}},
			{"history filter", historyFake, []string{"H", "/", "o"}},
			{"history empty", populated, []string{"H"}},
			{"history entry", func() *fakeBackend { f := sampleFake(); f.history = []core.HistoryEntry{tokenEntry()}; return f },
				[]string{"H", "enter", "tab", "[", "[", "["}},
			{"settings", settings, open},
			{"settings loading", settings, []string{"down", "down", "e"}},
			{"settings description", settings, append(slices.Clone(open), "enter", "x")},
			{"settings token", settings, append(slices.Clone(open), "down", "down", "v")},
			{"settings token editing", settings, append(slices.Clone(open), "down", "down", "enter")},
			{"settings variable", settings, append(slices.Clone(open), "down", "down", "down", "right", "enter")},
			{"settings discard", settings, append(slices.Clone(open), "down", "right", "esc")},
			{"folder settings", settings, []string{"down", "down", "down", "e"}},
			{"env picker", envs, []string{"ctrl+e", "down"}},
			{"env picker empty", populated, []string{"ctrl+e"}},
			{"env name", envs, []string{"ctrl+e", "ctrl+n", "x"}},
			{"env delete", envs, []string{"ctrl+e", "down", "ctrl+d"}},
			{"env editor", envs, editKeys},
			{"env editor name", envs, append(slices.Clone(editKeys), "enter")},
			{"env editor secret", envs, append(slices.Clone(editKeys), "down", "down", "right", "enter")},
			{"env editor revealed", envs, append(slices.Clone(editKeys), "down", "down", "right", "v")},
			{"env editor problem", envs, append(slices.Clone(editKeys), "a", "esc", "ctrl+s")},
			{"env discard", envs, append(slices.Clone(editKeys), "down", "x", "esc")},
			{"run choices", envs, []string{"R", "right"}},
			{"run choices typing", envs, []string{"R", "down", "enter", "ctrl+u", "enter"}},
			{"run results", populated, []string{"R", "ctrl+s"}},
			{"run question", populated, []string{"R", "ctrl+s", "esc"}},
			{"grpc timeout", populated, []string{"down", "enter", "tab", "[", "[", "down", "down", "down", "down", "enter"}},
		} {
			m := start(t, Options{Backend: tt.b()}, size[0], size[1])
			m = press(t, m, tt.keys...)
			for _, msg := range []string{"", "error", "note", "sending", "saving"} {
				m := m
				switch msg {
				case "error":
					m = send(t, m, errMsg{err: store.ErrExists}).m
				case "note":
					m.busy = true
				case "sending":
					m.resp.sending = true
				case "saving":
					m.quitting = true
				}
				assertPainted(t, fmt.Sprintf("%s %v %s", tt.name, size, msg), m, size[0], size[1])
			}
		}
	}
}

// assertPainted checks that every cell of m's view, w by h, has a
// background, that the header and footer are on the bar's, and that the
// last cell above the footer is on the window's, or on the dialog's under
// a dialog that has the whole window, or a question about one.
func assertPainted(t *testing.T, name string, m Model, w, h int) {
	t.Helper()
	rows := backgrounds(t, view(m))
	require.Len(t, rows, h, name)
	for y, row := range rows {
		require.Len(t, row, w, "%s row %d", name, y)
		for x, bg := range row {
			require.NotEmpty(t, bg, "%s: cell %d,%d has no background", name, x, y)
		}
	}
	bar := hex(Mocha.Mantle)
	for x := range w {
		assert.Equal(t, bar, rows[0][x], "%s header cell %d", name, x)
		assert.Equal(t, bar, rows[h-1][x], "%s footer cell %d", name, x)
	}
	corner := hex(Mocha.Base)
	over := m.dlg
	if q, ok := over.(editsQuestion); ok {
		over = q.back // the question is drawn over the dialog it asks about
	}
	if d, ok := over.(wideDialog); ok && d.boxWidth() >= fullWidth {
		corner = hex(Mocha.Surface0)
	}
	assert.Equal(t, corner, rows[h-2][w-1], name)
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
		"overlay2": Mocha.Overlay2, "subtext0": Mocha.Subtext0, "surface2": Mocha.Surface2, "surface0": Mocha.Surface0,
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
			{"/", "o"}, {"down", "enter"}, {"down", "down", "down", "down", "enter", "tab", "down", "enter"}} {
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

// TestHintsSplitIntoKeysAndAction pins the rule that colours hints: every
// hint is its keys, a space and what they do, and the keys are the words
// keyWord takes for keys. The only hints that name no key are the filter's
// "type to filter" and the search's "type to search". Every hint of every
// table is split here, and those the footer shows in each context.
func TestHintsSplitIntoKeysAndAction(t *testing.T) {
	keyless := []string{"type to filter", "type to search"}
	var all []string
	for _, h := range DialogHints {
		all = append(all, h.Hints...)
	}
	for _, c := range hintContexts() {
		all = append(all, c.build(t).hints()...)
	}
	for _, k := range slices.Concat(FieldKeys, CellKeys) {
		all = append(all, fieldHint(k))
	}
	for _, k := range keyless {
		require.Contains(t, all, k)
	}
	for _, h := range all {
		keys, action := SplitHint(h)
		if slices.Contains(keyless, h) {
			assert.Empty(t, keys, h)
			assert.Equal(t, h, action)
			continue
		}
		assert.NotEmpty(t, keys, "%q names no key", h)
		assert.NotEmpty(t, action, "%q says nothing", h)
		assert.Equal(t, h, keys+" "+action)
		for _, w := range strings.Fields(keys) {
			assert.True(t, keyWord(w), "%q: %q is not a key", h, w)
		}
		if words := strings.Fields(action); len(words) > 1 {
			assert.False(t, keyAfter(strings.Fields(keys), words[0]), "%q: an action of several words starts with a key", h)
		}
	}
	for hint, want := range map[string][2]string{
		"ctrl+s send message": {"ctrl+s", "send message"},
		"[ ] tabs":            {"[ ]", "tabs"},
		"g/G top/end":         {"g/G", "top/end"},
		"space on/off":        {"space", "on/off"},
		"/ filter":            {"/", "filter"},
		"←/→ or r/g choose":   {"←/→ or r/g", "choose"},
		"esc, q or ? close":   {"esc, q or ?", "close"},
		"N new collection":    {"N", "new collection"},
		"Y delete everything": {"Y", "delete everything"},
		"backspace, delete x": {"backspace, delete", "x"},
		"home or end jump":    {"home or end", "jump"},
		"y delete":            {"y", "delete"},
	} {
		keys, action := SplitHint(hint)
		assert.Equal(t, want, [2]string{keys, action}, hint)
	}
}

// luminance is the WCAG 2 relative luminance of c.
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		s := float64(v>>8) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrast is the WCAG 2 contrast ratio of two colours.
func contrast(a, b color.Color) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

func TestContrastFormula(t *testing.T) {
	assert.InDelta(t, 21, contrast(color.White, color.Black), 0.001)
	assert.InDelta(t, 4.44, contrast(Mocha.Overlay1, Mocha.Base), 0.005, "the pair the review measured")
	assert.InDelta(t, 5.81, contrast(Mocha.Overlay2, Mocha.Base), 0.005)
}

var sgrSeq = regexp.MustCompile(`\x1b\[([0-9;]*)m`)

// foreground is the text colour in force at the first x of s, which the
// SGR sequences before it set.
func foreground(t *testing.T, s string) color.Color {
	t.Helper()
	var fg color.Color
	before, _, found := strings.Cut(s, "x")
	require.True(t, found, "%q draws no x", s)
	for _, m := range sgrSeq.FindAllStringSubmatch(before, -1) {
		p := strings.Split(m[1], ";")
		if m[1] == "" || m[1] == "0" {
			fg = nil
		}
		for i := 0; i+4 < len(p); i++ {
			if p[i] == "38" && p[i+1] == "2" {
				var rgb [3]uint8
				for j, v := range p[i+2 : i+5] {
					n, err := strconv.Atoi(v)
					require.NoError(t, err)
					rgb[j] = uint8(n)
				}
				fg = color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
			}
		}
	}
	require.NotNil(t, fg, "%q sets no text colour", s)
	return fg
}

// minContrast is the WCAG 2 AA ratio for text.
const minContrast = 4.5

// TestTextStylesMeetContrast draws a character in every text style on every
// ground it can be drawn on and requires the colour it gets there to stand
// out from the ground. Styles that only draw border lines are exempt, by
// name; a style added to the struct must be put in one list or the other.
func TestTextStylesMeetContrast(t *testing.T) {
	st := newStyles(false)
	text := map[string]lipgloss.Style{
		"text": st.text, "dim": st.dim, "key": st.key, "app": st.app, "env": st.env, "err": st.err, "busy": st.busy,
		"tabOn": st.tabOn, "tabOff": st.tabOff, "tabOnFailed": st.tabOnFailed, "tabOffFailed": st.tabOffFailed, "variable": st.variable, "modified": st.modified, "kind": st.kind,
		"secret": st.secret, "unresolved": st.unresolved, "failed": st.failed, "sent": st.sent, "received": st.received,
		"stamp": st.stamp, "ok": st.ok, "redirect": st.redirect, "clientErr": st.clientErr, "serverErr": st.serverErr,
		"codeOK": st.codeOK, "codeErr": st.codeErr, "synString": st.synString, "synNumber": st.synNumber,
		"synConst": st.synConst, "synName": st.synName, "synKeyword": st.synKeyword, "synPunct": st.synPunct,
		"synComment": st.synComment, "title": st.title, "heading": st.heading, "focusTitle": st.focusTitle, "dialogTitle": st.dialogTitle,
	}
	lines := []string{"border", "focusBorder", "dialogBorder"}
	style := reflect.TypeOf(lipgloss.Style{})
	for i := range reflect.TypeOf(st).NumField() {
		f := reflect.TypeOf(st).Field(i)
		if f.Type != style {
			continue
		}
		_, isText := text[f.Name]
		assert.NotEqual(t, isText, slices.Contains(lines, f.Name), "style %q must be tested as text or exempted as a border", f.Name)
	}
	for _, label := range append(slices.Clone(methods), "gRPC", "other") {
		text["method "+label] = st.method(label)
	}
	for _, tt := range []chroma.TokenType{chroma.KeywordConstant, chroma.Keyword, chroma.LiteralString, chroma.LiteralNumber,
		chroma.NameTag, chroma.NameAttribute, chroma.Punctuation, chroma.Comment, chroma.CommentSingle, chroma.Text,
		chroma.Name, chroma.Operator, chroma.Error} {
		text[fmt.Sprintf("token %v", tt)] = st.token(tt)
	}
	grounds := map[string]struct {
		sgr string
		bg  color.Color
	}{"window": {st.window, Mocha.Base}, "bar": {st.bar, Mocha.Mantle}, "dialog": {st.dialog, Mocha.Surface0},
		"selection": {st.selection, Mocha.Surface0}}
	for name, s := range text {
		for where, g := range grounds {
			fg := foreground(t, st.paint(g.sgr, s.Render("x")))
			assert.GreaterOrEqual(t, contrast(fg, g.bg), minContrast, "%s on the %s: %s on %s", name, where, hex(fg), hex(g.bg))
		}
	}
	// the highlighted row of a list in a dialog: its text, a gRPC method's
	// kind, the active environment and anything dimmed
	for _, name := range []string{"text", "kind", "env", "dim"} {
		fg := foreground(t, st.paint(st.dialog, st.paint(st.choice, text[name].Render("x"))))
		assert.GreaterOrEqual(t, contrast(fg, Mocha.Surface1), minContrast, "%s on the choice: %s", name, hex(fg))
	}
	for where, g := range grounds {
		fg := foreground(t, st.paint(g.sgr, st.missing("x")))
		assert.GreaterOrEqual(t, contrast(fg, g.bg), minContrast, "a variable with no value on the %s", where)
	}
	// plain text takes the ground's own colour
	for where, g := range grounds {
		assert.GreaterOrEqual(t, contrast(foreground(t, st.paint(g.sgr, "x")), g.bg), minContrast, where)
	}
	assert.GreaterOrEqual(t, contrast(foreground(t, st.paint(st.choice, "x")), Mocha.Surface1), minContrast)
	// a search hit is dark text on its own bright ground
	for current, ground := range map[bool]color.Color{false: Mocha.Peach, true: Mocha.Yellow} {
		marked := st.mark("x", current)
		assert.Equal(t, hex(ground), hex(background(t, marked)), "the ground of a hit, current %v", current)
		assert.GreaterOrEqual(t, contrast(foreground(t, marked), ground), minContrast, "a hit, current %v", current)
	}
}

// background is the ground colour an escape sequence in s sets before its
// first x.
func background(t *testing.T, s string) color.Color {
	t.Helper()
	before, _, found := strings.Cut(s, "x")
	require.True(t, found, "%q draws no x", s)
	var bg color.Color
	for _, m := range sgrSeq.FindAllStringSubmatch(before, -1) {
		p := strings.Split(m[1], ";")
		for i := 0; i+4 < len(p); i++ {
			if p[i] == "48" && p[i+1] == "2" {
				var rgb [3]uint8
				for j, v := range p[i+2 : i+5] {
					n, err := strconv.Atoi(v)
					require.NoError(t, err)
					rgb[j] = uint8(n)
				}
				bg = color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 255}
			}
		}
	}
	require.NotNil(t, bg, "%q sets no ground colour", s)
	return bg
}

// markdownColours lists the text colours of a Glamour style, each with the
// background it sets for itself, if any, by the path of its field.
func markdownColours(v reflect.Value, path string, out map[string][2]string) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			markdownColours(v.Field(i), path+"."+v.Type().Field(i).Name, out)
		}
		c, bg := v.FieldByName("Color"), v.FieldByName("BackgroundColor")
		if c.IsValid() && c.Kind() == reflect.Pointer && !c.IsNil() {
			pair := [2]string{c.Elem().String(), ""}
			if bg.IsValid() && !bg.IsNil() {
				pair[1] = bg.Elem().String()
			}
			out[path] = pair
		}
	case reflect.Pointer:
		if !v.IsNil() {
			markdownColours(v.Elem(), path, out)
		}
	}
}

// fromHex reads #rrggbb.
func fromHex(t *testing.T, s string) color.Color {
	t.Helper()
	n, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	require.NoError(t, err)
	return color.RGBA{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n), A: 255}
}

// TestMarkdownColoursMeetContrast checks every text colour of the Markdown
// style against the dialog's ground, where descriptions are drawn, or the
// background the style sets for itself. The rule's colour draws a line.
func TestMarkdownColoursMeetContrast(t *testing.T) {
	found := map[string][2]string{}
	markdownColours(reflect.ValueOf(newStyles(false).markdown()), "", found)
	require.Greater(t, len(found), 8, "the style's colours were not found: %v", found)
	require.Contains(t, found, ".BlockQuote.StylePrimitive")
	for path, pair := range found {
		if strings.HasPrefix(path, ".HorizontalRule") {
			continue
		}
		bg := Mocha.Surface0
		if pair[1] != "" {
			bg = fromHex(t, pair[1])
		}
		assert.GreaterOrEqual(t, contrast(fromHex(t, pair[0]), bg), minContrast, "%s: %s on %s", path, pair[0], hex(bg))
	}
}

// TestSignalsDoNotRestOnColourAlone checks the marks that go with a colour
// signal in colour mode too: bold and an underline on the active tab, ▶ on
// the focused pane and an underline under a variable with no value.
// TestResultsHaveABackground is TestEveryCellHasABackground for the results
// of a run, with one of each kind, a heading and the cues of a long list.
func TestResultsHaveABackground(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		f := runFake()
		m := press(t, start(t, Options{Backend: f}, size[0], size[1]), "R", "down", "enter", "0", "enter", "ctrl+s")
		var all []runLine
		for i, s := range []engine.RunStatus{engine.RunPassed, engine.RunFailed, engine.RunError, engine.RunUnsent, engine.RunSkipped, engine.RunStopped} {
			all = append(all, runLine{iteration: i + 1, ref: "go-notify/notify", status: s, code: "OK", note: strings.Repeat("long ", 30)})
		}
		m = deliver(t, m, f, nil, all...).m
		for _, keys := range [][]string{nil, {"up"}, {"g"}, {"f"}, {"ctrl+c"}} {
			assertPainted(t, fmt.Sprintf("results %v %v", size, keys), press(t, m, keys...), size[0], size[1])
		}
	}
}

func TestSignalsDoNotRestOnColourAlone(t *testing.T) {
	f := varsFake()
	f.result = created()
	m := start(t, Options{Backend: f}, 100, 30)
	m = press(t, m, "down", "down", "down", "down", "down", "enter", "ctrl+s")
	v := ansi.Strip(view(m))
	assert.Contains(t, v, " Body   Params", "the request's tabs, with no brackets in colour")
	assert.Contains(t, v, "│ Body   Headers (1)", "the response's tabs")
	assert.Equal(t, 2, strings.Count(view(m), "\x1b[1;4;38;2;203;166;247;4mB"), "the active tab of each pane is bold and underlined")
	assert.Contains(t, v, "┌─ ▶ Collections ")
	assert.NotContains(t, v, "▶ Request")
	m = press(t, m, "tab")
	assert.Contains(t, ansi.Strip(view(m)), "┌─ ▶ Request · ")
	assert.NotContains(t, ansi.Strip(view(m)), "▶ Collections")

	assert.Contains(t, view(m), m.st.missing("{{path}}"))
	assert.Equal(t, "\x1b["+rgb(Mocha.Red)[2:]+";4m{{path}}\x1b[m", strings.ReplaceAll(m.st.missing("{{path}}"), "38;2;", ""),
		"red and underlined, in one run")
	assert.NotContains(t, m.st.variable.Render("{{path}}"), ";4m", "a variable with a value is not")
	assert.Equal(t, "{{path}}", newStyles(true).missing("{{path}}"))
}
