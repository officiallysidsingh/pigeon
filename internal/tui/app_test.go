package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestViewUsesAltScreen(t *testing.T) {
	m := plain(t, newFake())
	assert.True(t, m.View().AltScreen)
}

func TestTooSmallMessage(t *testing.T) {
	m := start(t, Options{Backend: newFake()}, 79, 24)
	assert.Equal(t, "pigeon needs a window of at least 80×24 (now 79×24)", strings.TrimRight(ansi.Strip(lines(m)[0]), " "))
	assert.Len(t, lines(m), 24, "every row is painted")

	m = press(t, m, "tab", "?")
	assert.Equal(t, PaneSidebar, m.focus)
	assert.False(t, m.help)

	assert.True(t, send(t, m, keyMsg("q")).quit)
	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit)

	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Contains(t, view(m), "Collections")
}

func TestTinyWindowsDoNotPanic(t *testing.T) {
	m := New(Options{Backend: newFake()})
	assert.Equal(t, "pigeon needs a window of at least 80×24 (now 0×0)", view(m))
	for _, size := range [][2]int{{0, 0}, {1, 1}, {80, 1}, {1, 24}, {80, 24}, {300, 100}} {
		m = send(t, m, tea.WindowSizeMsg{Width: size[0], Height: size[1]}).m
		m = press(t, m, "?")
		_ = view(m)
		m = press(t, m, "?")
	}
}

func TestFrameFillsTheWindow(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {137, 41}} {
		m := start(t, Options{Backend: newFake(), NoColor: true}, size[0], size[1])
		for _, mode := range []string{"frame", "help"} {
			rows := lines(m)
			require.Len(t, rows, size[1], mode)
			for i, r := range rows {
				assert.Equal(t, size[0], displayWidth(r), "%s row %d: %q", mode, i, r)
			}
			m = press(t, m, "?")
		}
	}
}

func TestTabCyclesPanes(t *testing.T) {
	m := plain(t, newFake())
	assert.Equal(t, PaneSidebar, m.focus)
	assert.Contains(t, view(m), "▶ Collections")

	m = press(t, m, "tab")
	assert.Equal(t, PaneRequest, m.focus)
	assert.Contains(t, view(m), "▶ Request")
	assert.NotContains(t, view(m), "▶ Collections")

	m = press(t, m, "tab")
	assert.Equal(t, PaneResponse, m.focus)
	assert.Contains(t, view(m), "▶ Response")

	m = press(t, m, "tab")
	assert.Equal(t, PaneSidebar, m.focus)

	m = press(t, m, "shift+tab")
	assert.Equal(t, PaneResponse, m.focus)
	m = press(t, m, "shift+tab", "shift+tab")
	assert.Equal(t, PaneSidebar, m.focus)
}

func TestHeader(t *testing.T) {
	f := newFake()
	m := plain(t, f)
	head := lines(m)[0]
	assert.True(t, strings.HasPrefix(head, " pigeon "), head)
	assert.True(t, strings.HasSuffix(head, "env: none  ? help "), head)

	f.cfg.Environment = "local\x1b[31m"
	withEnvs(f, f.cfg.Environment)
	m = plain(t, f)
	assert.Contains(t, lines(m)[0], `env: local\x1b[31m ▾  ? help`)

	f.cfg.Environment = strings.Repeat("e", 120)
	withEnvs(f, f.cfg.Environment)
	m = plain(t, f)
	assert.Equal(t, 100, displayWidth(lines(m)[0]))
	assert.True(t, strings.HasSuffix(lines(m)[0], "…"), lines(m)[0])

	f.fail["Config"] = errors.New("config.yaml: bad")
	m = plain(t, f)
	assert.Contains(t, lines(m)[0], "env: none")
	assert.Contains(t, footer(m), "config.yaml: bad")
}

func TestHelpListsKeysForPane(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, p := range []Pane{PaneSidebar, PaneRequest, PaneResponse} {
			m := start(t, Options{Backend: newFake(), NoColor: true}, size[0], size[1])
			for m.focus != p {
				m = press(t, m, "tab")
			}
			m = press(t, m, "?")
			require.True(t, m.help)
			v := view(m)
			assert.Contains(t, v, "Help")
			for _, b := range Keys {
				line := helpLine(newStyles(true), b, keyColumn(p))
				switch {
				case b.Pane == paneAnywhere, b.Pane == paneName(p):
					// a short window packs them
					assert.True(t, strings.Contains(v, line) || strings.Contains(v, anywhereItem(b)),
						"%v pane %d: %q", size, p, line)
				default:
					assert.NotContains(t, v, line, "%v pane %d", size, p)
				}
			}
			assert.Contains(t, v, "In text fields:", "%v pane %d", size, p)
			for _, k := range FieldKeys {
				assert.Contains(t, v, fieldHint(k), "%v pane %d", size, p)
			}
			rows := lines(m)
			box := strings.Join(rows[:len(rows)-1], "\n") // not the footer, which shows it too
			assert.Contains(t, box, strings.Join(dialogHints("help"), " · "), "%v pane %d", size, p)
			m = press(t, m, "?")
			assert.False(t, m.help)
			m = press(t, m, "?", "esc")
			assert.False(t, m.help)
		}
	}
}

func TestHelpSwallowsOtherKeys(t *testing.T) {
	m := press(t, plain(t, newFake()), "?", "tab")
	assert.True(t, m.help)
	assert.Equal(t, PaneSidebar, m.focus)
	assert.True(t, send(t, m, keyMsg("q")).quit)
}

func TestFooterShowsHintsForPane(t *testing.T) {
	m := plain(t, newFake())
	for range paneCount {
		hints := hintsFor(m.focus)
		f := footer(m)
		// the hints in order, cut at the window's edge
		assert.Equal(t, footerLine(newStyles(true), 100, "", false, hints), f)
		assert.True(t, strings.HasPrefix(f, " "+hints[0]+"  "), f)
		for _, b := range Keys {
			hint := b.Keys[0] + " " + b.Hint
			if b.Hint != "" && !slices.Contains(hints, hint) {
				assert.NotContains(t, f, hint)
			}
		}
		m = press(t, m, "tab")
	}
}

func TestFooterTruncates(t *testing.T) {
	st := newStyles(true)
	got := footerLine(st, 20, "", false, []string{"enter open", "n new", "q quit"})
	assert.Equal(t, " enter open  n new  ", got, "only whole hints")
	assert.Equal(t, " a very long hint t…", footerLine(st, 20, "", false, []string{"a very long hint that is cut"}))
	assert.Equal(t, 20, displayWidth(got))
	assert.Equal(t, " short              ", footerLine(st, 20, "short", true, nil))
	assert.Equal(t, " a note that is wil…", footerLine(st, 20, "a note that is wildly long", false, nil))
}

func TestNoColorEmitsNoEscapes(t *testing.T) {
	m := selectRef(t, plain(t, sampleFake()), "orders-api/list-orders")
	for _, keys := range [][]string{nil, {"tab"}, {"?"}, {"N"}, {"r"}, {"n"}, {"n", "enter"}, {"m"}, {"d"}, {"/", "x"},
		{"enter", "tab"}, {"enter", "tab", "down", "enter"}, {"enter", "tab", "]"}, {"enter", "tab", "]", "]"},
		{"enter", "tab", "[", "["}, {"enter", "tab", "[", "down", "down"},
		{"enter", "tab", "down", "down", "right", "down", "enter", "{", "enter"},
		{"enter", "tab", "down", "down", "right", "right", "right", "down", "a", "enter"},
		{"enter", "tab", "right"}, {"enter", "tab", "down", "enter", "ctrl+u", "enter", "q"}, {"ctrl+e"}} {
		m := press(t, m, keys...)
		assert.NotContains(t, view(m), "\x1b", "after %v", keys)
	}
	m = press(t, m, "?", "esc")
	m = send(t, m, errMsg{err: errors.New("boom")}).m
	assert.NotContains(t, view(m), "\x1b")

	f := sampleFake()
	f.result = created()
	r := openREST(t, f, "orders-api/list-orders")
	for _, keys := range [][]string{{"ctrl+s"}, {"ctrl+s", "tab", "]"}, {"ctrl+s", "tab", "z"}} {
		assert.NotContains(t, view(press(t, r, keys...)), "\x1b", "after %v", keys)
	}
	f.result = core.Result{Kind: core.KindREST, Err: "refused"}
	assert.NotContains(t, view(press(t, r, "ctrl+s")), "\x1b")
	f.sendErr = errors.New("not sent")
	assert.NotContains(t, view(press(t, r, "ctrl+s")), "\x1b")
	sp := sampleFake()
	spr := sp.reqs["orders-api/list-orders"]
	spr.REST.Body = core.Body{Type: core.BodyText, Content: "a\tb\r\n\x1b[31mc"}
	sp.reqs["orders-api/list-orders"] = spr
	assert.NotContains(t, view(press(t, openREST(t, sp, "orders-api/list-orders"), "down", "down", "down", "enter")), "\x1b")
	g := selectRef(t, plain(t, sampleFake()), "go-notify/notify")
	for _, keys := range [][]string{{"enter", "tab"}, {"enter", "tab", "down", "down", "enter", "{"},
		{"enter", "tab", "]", "down", "down", "a"}, {"enter", "tab", "[", "["}, {"enter", "tab", "[", "down", "down", "down",
			"space", "down", "a"}, {"enter", "tab", "[", "down", "down", "down", "down", "enter"}} {
		assert.NotContains(t, view(press(t, g, keys...)), "\x1b", "after %v", keys)
	}
	sending := r
	sending.resp.sending = true
	assert.NotContains(t, view(sending), "\x1b")

	colour := start(t, Options{Backend: sampleFake()}, 100, 30)
	assert.Contains(t, view(colour), "\x1b[")
	assert.NotContains(t, view(colour), "▶")
}

func TestQuit(t *testing.T) {
	m := plain(t, newFake())
	assert.True(t, send(t, m, keyMsg("q")).quit)
	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit)
	assert.True(t, send(t, press(t, m, "tab"), keyMsg("q")).quit)
}

func TestBackendErrorShownInFooter(t *testing.T) {
	m := plain(t, newFake())
	for _, tt := range []struct {
		err  error
		want string
	}{
		{store.ErrExists, "something with that name already exists here"},
		{store.ErrReservedName, "that name is reserved"},
		{store.ErrInvalidRef, "that name cannot be used"},
		{&store.FileError{Path: "a.yaml", Err: store.ErrExists}, "something with that name already exists here"},
		{errors.New("disk\x1b[2J full\nnow"), `disk\x1b[2J full\nnow`},
	} {
		got := send(t, m, errMsg{err: tt.err}).m
		assert.Contains(t, footer(got), tt.want)
		assert.Equal(t, m.focus, got.focus)
		// the next key clears it
		got = press(t, got, "f1")
		assert.NotContains(t, footer(got), tt.want)
	}
}

func TestIgnoresUnknownMessages(t *testing.T) {
	m := plain(t, newFake())
	next, cmd := m.Update(struct{}{})
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))
}
