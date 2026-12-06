package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// tree makes a home directory to browse and points HOME and the working
// directory at it:
//
//	a.txt (3 bytes)  b.json  .secret  docs/c.txt  locked/ (mode 0)
//	link-docs -> docs  link-a -> a.txt  broken -> gone
func tree(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(filepath.Join(home, "docs"), 0o755))
	for name, content := range map[string]string{"a.txt": "abc", "b.json": "{}", ".secret": "s", "docs/c.txt": "c"} {
		require.NoError(t, os.WriteFile(filepath.Join(home, name), []byte(content), 0o600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(home, "locked"), 0o000))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(home, "locked"), 0o700) }) //nolint:gosec // a test directory
	for link, to := range map[string]string{"link-docs": "docs", "link-a": "a.txt", "broken": "gone"} {
		require.NoError(t, os.Symlink(to, filepath.Join(home, link)))
	}
	t.Setenv("HOME", home)
	t.Chdir(home)
	return home
}

// browsing opens the browser from m's file path and waits for its list.
func browsing(t *testing.T, m Model) (Model, fileBrowser) {
	t.Helper()
	m = press(t, m, "enter")
	return m, browserOf(t, m)
}

func browserOf(t *testing.T, m Model) fileBrowser {
	t.Helper()
	d, ok := m.dlg.(fileBrowser)
	require.True(t, ok, "the browser is open")
	require.False(t, d.loading)
	return d
}

func names(d fileBrowser) []string {
	out := make([]string, len(d.entries))
	for i, e := range d.entries {
		out[i] = e.name
	}
	return out
}

// markOn moves the browser's mark to name.
func markOn(t *testing.T, m Model, name string) Model {
	t.Helper()
	m = press(t, m, "g")
	for range browserOf(t, m).entries {
		if d := browserOf(t, m); d.entries[d.cursor].name == name {
			return m
		}
		m = press(t, m, "down")
	}
	require.Equal(t, name, browserOf(t, m).entries[browserOf(t, m).cursor].name)
	return m
}

func TestStartDir(t *testing.T) {
	exists := func(p string) bool { return p == "/data" || p == "/home/u" }
	for _, tt := range []struct{ cell, home, wd, want string }{
		{"/data/x.bin", "/home/u", "/w", "/data"},
		{"/gone/x.bin", "/home/u", "/w", "/home/u"},
		{"/data/{{name}}", "/home/u", "/w", "/home/u"},
		{"rel/x.bin", "/home/u", "/w", "/home/u"},
		{"", "/home/u", "/w", "/home/u"},
		{"", "", "/w", "/w"},
		{"", "/nohome", "/w", "/w"},
	} {
		assert.Equal(t, tt.want, startDir(tt.cell, tt.home, tt.wd, exists), tt.cell)
	}
}

func TestBrowserListsTheHomeDirectory(t *testing.T) {
	home := tree(t)
	m, d := browsing(t, onFileBody(t, ""))
	assert.Equal(t, home, d.dir)
	assert.Equal(t, []string{"docs", "link-docs", "locked", "a.txt", "b.json", "broken", "link-a"}, names(d),
		"directories first, no dotfiles")
	assert.Equal(t, 0, d.cursor)
	v := view(m)
	assert.Contains(t, v, " > docs/")
	assert.Contains(t, v, "   link-docs/")
	assert.Contains(t, v, "3 B")
	assert.Contains(t, v, "broken link")
	assert.Contains(t, v, filepath.Base(home)+" ─")
	assert.Equal(t, "↑/↓ move  enter open  ← parent  H hidden  esc close", footerNote(m))
	assert.False(t, m.typing())
}

func TestBrowserMoves(t *testing.T) {
	tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	at := func(m Model) int { return browserOf(t, m).cursor }
	assert.Equal(t, 0, at(press(t, m, "up", "k")), "it stops at the first")
	assert.Equal(t, 2, at(press(t, m, "down", "j")))
	assert.Equal(t, 6, at(press(t, m, "G")))
	assert.Equal(t, 6, at(press(t, m, "G", "down", "pgdown")), "and at the last")
	assert.Equal(t, 0, at(press(t, m, "G", "g")))
	assert.Equal(t, 6, at(press(t, m, "pgdown")))
	assert.Equal(t, 0, at(press(t, m, "down", "pgup")))
	assert.Equal(t, 0, at(press(t, m, "x", "tab", "a")), "other keys do nothing")
}

func TestBrowserEntersAndLeaves(t *testing.T) {
	home := tree(t)
	for _, in := range []string{"enter", "right"} {
		for _, out := range []string{"left", "backspace"} {
			m, _ := browsing(t, onFileBody(t, ""))
			m = press(t, markOn(t, m, "link-docs"), "up", in)
			d := browserOf(t, m)
			assert.Equal(t, filepath.Join(home, "docs"), d.dir)
			assert.Equal(t, []string{"c.txt"}, names(d))
			d = browserOf(t, press(t, m, out))
			assert.Equal(t, home, d.dir)
			assert.Equal(t, "docs", d.entries[d.cursor].name, "the mark is on the directory left")
		}
	}
}

func TestBrowserStopsAtTheRoot(t *testing.T) {
	tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	for range 40 {
		m = press(t, m, "left")
	}
	d := browserOf(t, m)
	assert.Equal(t, string(filepath.Separator), d.dir)
	assert.NoError(t, d.err)
}

func TestBrowserChoosesAFile(t *testing.T) {
	home := tree(t)
	for name, m := range map[string]Model{"file body": onFileBody(t, ""), "part": onPartFile(t, "")} {
		before := shown(t, m)
		m, _ = browsing(t, m)
		m = press(t, markOn(t, m, "a.txt"), "enter")
		assert.Nil(t, m.dlg, name)
		body := work(m).REST.Body
		assert.Equal(t, filepath.Join(home, "a.txt"), body.File+partFile(body), name)
		assert.True(t, m.modified(), name)
		assert.False(t, m.editing(), name)
		assert.Equal(t, before.focus, shown(t, m).focus, name)
		assert.Equal(t, before.col, shown(t, m).col, name)
	}
}

func partFile(b core.Body) string {
	if len(b.Parts) == 0 {
		return ""
	}
	return b.Parts[0].File
}

func TestBrowserFollowsSymlinks(t *testing.T) {
	home := tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	in := browserOf(t, press(t, markOn(t, m, "link-docs"), "enter"))
	assert.Equal(t, filepath.Join(home, "link-docs"), in.dir)
	assert.Equal(t, []string{"c.txt"}, names(in))

	chosen := press(t, markOn(t, m, "link-a"), "enter")
	assert.Equal(t, filepath.Join(home, "link-a"), work(chosen).REST.Body.File)

	broken := press(t, markOn(t, m, "broken"), "enter", "right")
	d := browserOf(t, broken)
	assert.Equal(t, home, d.dir, "it stays")
	assert.Len(t, d.entries, 7)
	assert.Empty(t, work(broken).REST.Body.File)
	assert.Contains(t, footerNote(broken), "broken")
}

func TestBrowserTogglesDotfiles(t *testing.T) {
	tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	m = press(t, markOn(t, m, "b.json"), "H")
	d := browserOf(t, m)
	assert.Contains(t, names(d), ".secret")
	assert.Equal(t, "b.json", d.entries[d.cursor].name, "the mark stays on the name")
	m = press(t, markOn(t, m, ".secret"), "H")
	d = browserOf(t, m)
	assert.NotContains(t, names(d), ".secret")
	assert.Equal(t, 0, d.cursor, "a name no longer shown leaves the mark on the first")
	m = press(t, press(t, m, "H"), "enter") // docs, with dotfiles still shown
	assert.True(t, browserOf(t, m).hidden, "it is kept from one directory to the next")
}

func TestBrowserUnreadableDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory")
	}
	home := tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	m = press(t, markOn(t, m, "locked"), "enter")
	d := browserOf(t, m)
	assert.Equal(t, filepath.Join(home, "locked"), d.dir)
	require.Error(t, d.err)
	assert.Empty(t, d.entries, "no stale list")
	assert.Contains(t, view(m), "permission denied")
	assert.Equal(t, "browser-failed", d.context())
	assert.Equal(t, "← parent  esc close", footerNote(m))
	assert.Equal(t, view(m), view(press(t, m, "enter", "down", "G", "H")), "nothing else to do there")
	back := browserOf(t, press(t, m, "left"))
	assert.Equal(t, home, back.dir)
	assert.Equal(t, "locked", back.entries[back.cursor].name)
	assert.Nil(t, press(t, m, "esc").dlg)
}

func TestBrowserStartsWhereTheCellPoints(t *testing.T) {
	home := tree(t)
	_, d := browsing(t, onFileBody(t, filepath.Join(home, "docs", "c.txt")))
	assert.Equal(t, filepath.Join(home, "docs"), d.dir)
	assert.Equal(t, "c.txt", d.entries[d.cursor].name, "on the file the cell names")
	_, d = browsing(t, onFileBody(t, filepath.Join(home, "{{x}}", "c.txt")))
	assert.Equal(t, home, d.dir)
	_, d = browsing(t, onPartFile(t, filepath.Join(home, "gone", "c.txt")))
	assert.Equal(t, home, d.dir)

	t.Setenv("HOME", filepath.Join(home, "nowhere"))
	t.Chdir(filepath.Join(home, "docs"))
	_, d = browsing(t, onFileBody(t, ""))
	assert.Equal(t, filepath.Join(home, "docs"), d.dir, "the working directory when there is no home")
}

func TestBrowserClosesWithoutAChange(t *testing.T) {
	tree(t)
	m := onFileBody(t, "")
	before := work(m)
	m, _ = browsing(t, m)
	m = press(t, m, "down", "esc")
	assert.Nil(t, m.dlg)
	assert.Equal(t, before, work(m))
	assert.False(t, m.modified())
}

func TestBrowserDropsALateAnswer(t *testing.T) {
	tree(t)
	closed := onFileBody(t, "")
	assert.Equal(t, view(closed), view(send(t, closed, dirMsg{gen: 1, dir: "/x"}).m), "no browser open")

	m, d := browsing(t, onFileBody(t, ""))
	late := send(t, m, dirMsg{gen: d.gen - 1, dir: "/elsewhere", err: errors.New("late")}).m
	assert.Equal(t, d, browserOf(t, late))
}

func TestBrowserWhileItReads(t *testing.T) {
	tree(t)
	next, cmd := onFileBody(t, "").Update(keyMsg("enter"))
	m := next.(Model)
	d, ok := m.dlg.(fileBrowser)
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.True(t, d.loading)
	assert.Contains(t, view(m), "Reading…")
	assert.Equal(t, "esc close", footerNote(m))
	assert.Equal(t, view(m), view(press(t, m, "enter", "left", "down", "H")), "it waits")
	assert.Nil(t, press(t, m, "esc").dlg)
}

func TestBrowserEmptyDirectory(t *testing.T) {
	home := tree(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, "empty"), 0o755))
	m, _ := browsing(t, onFileBody(t, ""))
	m = press(t, markOn(t, m, "empty"), "enter")
	assert.Contains(t, view(m), "Nothing here.")
	assert.Equal(t, view(m), view(press(t, m, "enter", "down", "G", "pgdown")))
	assert.Equal(t, home, browserOf(t, press(t, m, "left")).dir)
}

func TestBrowserDrawsNamesSafely(t *testing.T) {
	home := tree(t)
	evil, long := "a\x1b[2Jb", strings.Repeat("w", 120)+".bin"
	for _, name := range []string{evil, long} {
		require.NoError(t, os.WriteFile(filepath.Join(home, "docs", name), nil, 0o600))
	}
	m, _ := browsing(t, onFileBody(t, filepath.Join(home, "docs", "c.txt")))
	assert.NotContains(t, view(m), "\x1b")
	assert.Contains(t, view(m), `a\x1b[2Jb`)
	for _, l := range strings.Split(view(m), "\n") {
		assert.LessOrEqual(t, displayWidth(l), m.width)
	}
	chosen := press(t, markOn(t, m, evil), "enter")
	assert.Equal(t, filepath.Join(home, "docs", evil), work(chosen).REST.Body.File, "the path is the real name")
}

func TestBrowserScrollsALongDirectory(t *testing.T) {
	home := tree(t)
	for i := range 30 {
		require.NoError(t, os.WriteFile(filepath.Join(home, "docs", "f"+string(rune('A'+i))), nil, 0o600))
	}
	m, d := browsing(t, onFileBody(t, filepath.Join(home, "docs", "c.txt")))
	require.Len(t, d.entries, 31)
	assert.NotContains(t, view(m), " fZ")
	m = press(t, m, "G")
	assert.Contains(t, view(m), " > f^")
	assert.NotContains(t, view(m), " c.txt")
	assert.Equal(t, browserRows, browserOf(t, press(t, m, "g", "pgdown")).cursor)
}

func TestBrowserResizes(t *testing.T) {
	tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		r := send(t, m, windowSize(size[0], size[1])).m
		lines := strings.Split(view(r), "\n")
		assert.LessOrEqual(t, len(lines), size[1], "%v", size)
		for _, l := range lines {
			assert.LessOrEqual(t, displayWidth(l), size[0], "%v", size)
		}
		assert.Contains(t, view(r), "esc close", "%v", size)
	}
	small := send(t, m, windowSize(20, 5)).m
	back := send(t, small, windowSize(100, 30)).m
	assert.Equal(t, view(m), view(back))
}

func TestBrowserTitleIsCutFromTheLeft(t *testing.T) {
	home := tree(t)
	deep := filepath.Join(home, strings.Repeat("deep/", 30))
	require.NoError(t, os.MkdirAll(deep, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(deep, "x"), nil, 0o600))
	m, d := browsing(t, onFileBody(t, filepath.Join(deep, "x")))
	title, _ := d.view(m.st, 72)
	assert.True(t, strings.HasPrefix(title, "…"), title)
	assert.True(t, strings.HasSuffix(title, "deep/deep"), title)
	assert.LessOrEqual(t, displayWidth(title), 72-4)
}

// colourBrowser is the browser open in colour, in a w by h window, on the
// path of a file body.
func colourBrowser(t *testing.T, w, h int) Model {
	t.Helper()
	f := sampleFake()
	r := f.reqs["orders-api/list-orders"]
	r.REST.Body = core.Body{Type: core.BodyFile}
	f.reqs["orders-api/list-orders"] = r
	m := start(t, Options{Backend: f}, w, h)
	m = press(t, selectRef(t, m, "orders-api/list-orders"), "enter", "tab")
	for s, _ := focusedStop(m); s.what != wBodyFile; s, _ = focusedStop(m) {
		m = press(t, m, "down")
	}
	m = press(t, m, "enter")
	browserOf(t, m)
	return m
}

func TestBrowserInColour(t *testing.T) {
	tree(t)
	m := press(t, colourBrowser(t, 100, 30), "down")
	assert.Contains(t, view(m), m.st.key.Render("docs/"), "a directory is in the key colour")
}

func TestBrowserCellsHaveABackground(t *testing.T) {
	home := tree(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, "empty"), 0o755))
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		m := colourBrowser(t, size[0], size[1])
		reading := m
		d := browserOf(t, m)
		d.loading = true
		reading = reading.keepDialog(d)
		for name, m := range map[string]Model{
			"list":       m,
			"dotfiles":   press(t, m, "H"),
			"unreadable": press(t, markOn(t, m, "locked"), "enter"),
			"empty":      press(t, markOn(t, m, "empty"), "enter"),
			"broken":     press(t, markOn(t, m, "broken"), "enter"),
			"reading":    reading,
		} {
			assertPainted(t, fmt.Sprintf("browser, %s %v", name, size), m, size[0], size[1])
		}
	}
}

func TestGoldenFileBrowser(t *testing.T) {
	here, err := os.Getwd()
	require.NoError(t, err)
	tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	m = send(t, press(t, m, "down"), windowSize(80, 24)).m
	d := browserOf(t, m)
	d.dir = "/home/u" // the directory of the test changes from run to run
	t.Chdir(here)     // where the golden file is
	teatest.RequireEqualOutput(t, []byte(view(m.keepDialog(d))))
}

func TestBrowserShowsDotfilesOfADirectoryWithNothingElse(t *testing.T) {
	home := tree(t)
	require.NoError(t, os.Mkdir(filepath.Join(home, "conf"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(home, "conf", ".env"), nil, 0o600))
	m, _ := browsing(t, onFileBody(t, ""))
	m = press(t, markOn(t, m, "conf"), "enter")
	assert.Contains(t, view(m), "Nothing here.")
	assert.Equal(t, "browser-empty", browserOf(t, m).context())
	assert.Equal(t, "H hidden  ← parent  esc close", footerNote(m))
	m = press(t, m, "H")
	assert.Equal(t, []string{".env"}, names(browserOf(t, m)))
	assert.Empty(t, names(browserOf(t, press(t, m, "H"))))
}

func TestBrowserPathsAreAbsolute(t *testing.T) {
	home := tree(t)
	assert.Equal(t, home, readDir(1, "", false).dir, "even with nowhere to start")
	assert.Equal(t, filepath.Join(home, "docs"), readDir(1, "docs", false).dir)
}

func TestBrowserSaysWhenDotfilesAreShown(t *testing.T) {
	tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	assert.NotContains(t, view(m), dotfilesText)
	m = press(t, m, "H")
	assert.Contains(t, view(m), dotfilesText)
	assert.Contains(t, view(press(t, markOn(t, m, "docs"), "enter")), dotfilesText, "in the next directory too")
	assert.NotContains(t, view(press(t, m, "H")), dotfilesText)
}

func TestBrowserReadErrorLeavesThePathToTheTitle(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every directory")
	}
	home := tree(t)
	m, _ := browsing(t, onFileBody(t, ""))
	m = press(t, markOn(t, m, "locked"), "enter")
	d := browserOf(t, m)
	_, body := d.view(m.st, 72)
	assert.Equal(t, " Cannot read this directory: permission denied", body[1])
	assert.NotContains(t, strings.Join(body, "\n"), home, "the path is in the title only")
	assert.Equal(t, "it broke", readError(errors.New("it broke")), "any other error is said as it is")
}
