package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// helperEditor is an editor that runs this test binary as
// TestHelperEditor in the given mode, reporting the file it was given and
// its permissions to report.
func helperEditor(mode, report string) func(path string) *exec.Cmd {
	return func(path string) *exec.Cmd {
		cmd := exec.CommandContext(context.Background(), os.Args[0], "-test.run=^TestHelperEditor$", "--", path)
		cmd.Env = append(os.Environ(), "PIGEON_TEST_EDITOR="+mode, "PIGEON_TEST_REPORT="+report)
		return cmd
	}
}

// TestHelperEditor is the editor helperEditor runs: upper rewrites the
// file in capitals, ending it with a newline as editors do, fail exits
// with status 3, and remove deletes the file.
func TestHelperEditor(t *testing.T) {
	mode := os.Getenv("PIGEON_TEST_EDITOR")
	if mode == "" {
		return
	}
	path := os.Args[len(os.Args)-1]
	info, err := os.Stat(path)
	if err != nil {
		os.Exit(2)
	}
	_ = os.WriteFile(os.Getenv("PIGEON_TEST_REPORT"), fmt.Appendf(nil, "%s %o", path, info.Mode().Perm()), 0o600)
	switch mode {
	case "upper":
		data, _ := os.ReadFile(path)
		text := strings.ToUpper(string(data))
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		_ = os.WriteFile(path, []byte(text), 0o600)
	case "fail":
		os.Exit(3)
	case "remove":
		_ = os.Remove(path)
	}
	os.Exit(0)
}

// runNow runs an editor at once, in place of releasing the terminal.
func runNow(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
	return func() tea.Msg { return fn(c.Run()) }
}

// withEditor opens Create order, its body JSON holding body, in a plain
// interface whose editor runs in mode, with the focus on the body's text.
func withEditor(t *testing.T, mode, body string) (Model, string) {
	t.Helper()
	f := sampleFake()
	r := f.reqs["orders-api/create-order"]
	r.REST.Body = core.Body{Type: core.BodyJSON, Content: body}
	f.reqs["orders-api/create-order"] = r
	report := filepath.Join(t.TempDir(), "report")
	m := start(t, Options{Backend: f, NoColor: true, Editor: helperEditor(mode, report)}, 100, 30)
	m.exec = runNow
	m = press(t, selectRef(t, m, "orders-api/create-order"), "enter", "tab", "down", "down", "down")
	return m, report
}

// reported is the file the editor was given and its permissions.
func reported(t *testing.T, report string) (path, perm string) {
	t.Helper()
	data, err := os.ReadFile(report)
	require.NoError(t, err)
	path, perm, _ = strings.Cut(string(data), " ")
	return path, perm
}

func TestExternalEditorRoundTrip(t *testing.T) {
	m, report := withEditor(t, "upper", "{\"a\": 1}")
	assert.Contains(t, footer(m), "ctrl+o editor")
	m = press(t, m, "ctrl+o")
	assert.Equal(t, "{\"A\": 1}", work(m).REST.Body.Content, "the final newline the editor added is dropped")
	assert.True(t, m.modified())
	path, perm := reported(t, report)
	assert.Equal(t, "600", perm)
	assert.Equal(t, ".json", filepath.Ext(path))
	_, err := os.Stat(filepath.Dir(path))
	assert.True(t, os.IsNotExist(err), "the directory is removed")

	// from the text area, with what was typed
	m, _ = withEditor(t, "upper", "x\n")
	m = press(t, m, "enter", "end")
	m = typeText(t, m, "y")
	assert.Contains(t, footer(m), "ctrl+o editor")
	m = press(t, m, "ctrl+o")
	assert.False(t, m.typing())
	assert.Equal(t, "XY\n", work(m).REST.Body.Content, "a final newline that was there stays")

	// a text body gets a .txt file
	m, report = withEditor(t, "upper", "t")
	m = press(t, m, "up", "right", "down", "ctrl+o")
	assert.Equal(t, core.BodyText, work(m).REST.Body.Type)
	path, _ = reported(t, report)
	assert.Equal(t, ".txt", filepath.Ext(path))
}

func TestExternalEditorFailureKeepsText(t *testing.T) {
	m, report := withEditor(t, "fail", "keep")
	m = press(t, m, "ctrl+o")
	assert.Equal(t, "keep", work(m).REST.Body.Content)
	assert.Contains(t, footer(m), "exit status 3")
	assert.False(t, m.modified())
	path, _ := reported(t, report)
	_, err := os.Stat(filepath.Dir(path))
	assert.True(t, os.IsNotExist(err), "the directory is removed")

	m, _ = withEditor(t, "remove", "keep")
	m = press(t, m, "ctrl+o")
	assert.Equal(t, "keep", work(m).REST.Body.Content)
	assert.Contains(t, footer(m), "no such file")

	// no temporary directory, no editor
	m, report = withEditor(t, "upper", "keep")
	m.tempDir = "/nonexistent-pigeon-\x1b"
	m = press(t, m, "ctrl+o")
	assert.Equal(t, "keep", work(m).REST.Body.Content)
	assert.Contains(t, footer(m), `\x1b`)
	_, err = os.Stat(report)
	assert.True(t, os.IsNotExist(err), "the editor did not run")
}

func TestExternalEditorOnlyForTheBody(t *testing.T) {
	m, report := withEditor(t, "upper", "keep")
	for _, keys := range [][]string{{"up", "ctrl+o"}, {"up", "up", "enter", "ctrl+o"}} {
		next, cmd := press(t, m, keys[:len(keys)-1]...).Update(keyMsg("ctrl+o"))
		assert.Nil(t, cmd, "%v", keys)
		assert.Equal(t, "keep", next.(Model).open.ed.work.REST.Body.Content)
	}
	_, err := os.Stat(report)
	assert.True(t, os.IsNotExist(err))

	// an answer for a request no longer open is dropped
	m = send(t, m, editedMsg{ref: "orders-api/list-orders", text: "other"}).m
	assert.Equal(t, "keep", work(m).REST.Body.Content)
}

func TestEditorCommand(t *testing.T) {
	env := func(v string) func(string) string {
		return func(k string) string {
			if k == "EDITOR" {
				return v
			}
			return ""
		}
	}
	for _, tt := range []struct {
		getenv func(string) string
		want   []string
	}{
		{env("code  --wait"), []string{"code", "--wait", "/tmp/b.json"}},
		{env(""), []string{"vi", "/tmp/b.json"}},
		{env("   "), []string{"vi", "/tmp/b.json"}},
		{nil, []string{"vi", "/tmp/b.json"}},
	} {
		cmd := editorOf(Options{Getenv: tt.getenv})("/tmp/b.json")
		assert.Equal(t, tt.want, cmd.Args)
	}
	custom := editorOf(Options{Editor: func(p string) *exec.Cmd { return exec.CommandContext(t.Context(), "ed", p) }})("x")
	assert.Equal(t, []string{"ed", "x"}, custom.Args)

	// the interface releases the terminal to run it
	assert.NotNil(t, New(Options{Backend: sampleFake()}).exec)
}

func TestTempFilesRemovedWhenTheWriteFails(t *testing.T) {
	root := t.TempDir()
	// a name in a directory that does not exist makes the write fail after
	// the private directory was made
	dir, path, err := writeTemp(root, filepath.Join("missing", "body.json"), "secret")
	require.Error(t, err)
	assert.Empty(t, dir)
	assert.Empty(t, path)
	left, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Empty(t, left, "nothing is left behind")

	dir, path, err = writeTemp(root, "body.json", "x")
	require.NoError(t, err)
	assert.Equal(t, dir, filepath.Dir(path))
	require.NoError(t, os.RemoveAll(dir))
}

func TestVisualIsPreferred(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	for _, tt := range []struct {
		vars map[string]string
		want []string
	}{
		{map[string]string{"VISUAL": "code --wait", "EDITOR": "nano"}, []string{"code", "--wait", "f"}},
		{map[string]string{"VISUAL": "hx"}, []string{"hx", "f"}},
		{map[string]string{"VISUAL": "  ", "EDITOR": "nano"}, []string{"nano", "f"}},
		{map[string]string{"EDITOR": "nano"}, []string{"nano", "f"}},
		{nil, []string{"vi", "f"}},
	} {
		assert.Equal(t, tt.want, editorOf(Options{Getenv: env(tt.vars)})("f").Args, "%v", tt.vars)
	}
}
