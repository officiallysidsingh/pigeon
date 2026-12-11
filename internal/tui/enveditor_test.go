package tui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// stagingFake is the sample workspace with an environment, staging, that
// has a plain and a secret variable, and is the active one.
func stagingFake() *fakeBackend {
	f := sampleFake()
	f.envs = []core.Environment{{Name: "staging", Variables: []core.Variable{
		{Name: "base_url", Value: "https://staging.test"}, {Name: "token", Value: "s3cr3t-token", Secret: true}}}}
	f.cfg.Environment = "staging"
	return f
}

// editEnv opens the editor on the n-th environment of the picker.
func editEnv(t *testing.T, m Model, n int) Model {
	t.Helper()
	m = press(t, m, "ctrl+e", "up", "up", "up", "up") // from none: the picker opens on the active one
	for range n {
		m = press(t, m, "down")
	}
	m = press(t, m, "ctrl+t")
	require.IsType(t, envEditor{}, m.dlg, dialogText(m))
	return m
}

func TestEnvironmentCreateEditDelete(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	m := press(t, plain(t, f), "ctrl+e", "ctrl+n")
	require.IsType(t, envNamePrompt{}, m.dlg)
	assert.Contains(t, dialogText(m), "New environment")
	m = press(t, m, "enter")
	assert.IsType(t, envNamePrompt{}, m.dlg, "a name is needed")
	m = typeText(t, m, "dev")
	m = press(t, m, "enter")
	require.IsType(t, envEditor{}, m.dlg)
	assert.Contains(t, dialogText(m), "dev")
	assert.Contains(t, dialogText(m), "No variables. Press a to add one.")

	m = press(t, m, "down", "a")
	m = typeText(t, m, "base_url")
	m = press(t, m, "enter", "right", "enter")
	m = typeText(t, m, "http://x")
	m = press(t, m, "enter", "a")
	m = typeText(t, m, "token")
	m = press(t, m, "enter", "right", "enter")
	m = typeText(t, m, "abc")
	m = press(t, m, "enter", "s")
	next, save := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	assert.Contains(t, dialogText(m), "Saving…")
	m = settle(t, m, save).m
	assert.Nil(t, m.dlg)
	assert.Contains(t, footer(m), `Saved and switched to environment "dev"`)
	assert.Equal(t, "dev", m.env, "a new environment becomes the active one")
	assert.Contains(t, f.calls, "SaveEnvironment  dev")
	require.Len(t, f.envs, 2)
	assert.Equal(t, core.Environment{Name: "dev", Variables: []core.Variable{
		{Name: "base_url", Value: "http://x"}, {Name: "token", Value: "abc", Secret: true}}}, f.envs[1])

	// pick another and then it again, then rename it: the header follows
	m = press(t, m, "ctrl+e", "up", "enter")
	require.Equal(t, "local", m.env)
	m = press(t, m, "ctrl+e", "down", "down", "enter")
	require.Equal(t, "dev", m.env)
	m = editEnv(t, m, 2)
	m = press(t, m, "enter", "end")
	m = typeText(t, m, "2")
	m = press(t, m, "enter", "ctrl+s")
	assert.Nil(t, m.dlg)
	assert.Contains(t, f.calls, "SaveEnvironment dev dev2")
	assert.Equal(t, "dev2", m.env)
	assert.Contains(t, header(m), "env: dev2 (ctrl+e)")

	// delete it after a question: the active one goes back to none
	m = press(t, m, "ctrl+e", "down", "down", "ctrl+d")
	require.IsType(t, envDeleteDialog{}, m.dlg)
	assert.Contains(t, dialogText(m), `Delete environment "dev2"? y/n`)
	assert.Equal(t, dialogHints("delete"), m.footerHints())
	m = press(t, m, "n")
	assert.Nil(t, m.dlg)
	require.Len(t, f.envs, 2)
	m = press(t, m, "ctrl+e", "down", "down", "ctrl+d", "y")
	assert.Nil(t, m.dlg)
	assert.Len(t, f.envs, 1)
	assert.Empty(t, m.env)
	assert.Contains(t, header(m), "env: none")
	assert.Contains(t, footer(m), `Deleted environment "dev2"`)

	// none can be neither edited nor deleted
	m = press(t, m, "ctrl+e", "ctrl+t", "ctrl+d")
	assert.IsType(t, envPicker{}, m.dlg)
}

func TestEnvironmentEditorFailures(t *testing.T) {
	f := stagingFake()
	m := plain(t, f)
	f.fail["LoadEnvironment"] = errors.New("staging.yaml: \x1b[31mbroken")
	m = press(t, m, "ctrl+e", "down", "ctrl+t")
	require.IsType(t, envPicker{}, m.dlg)
	assert.Contains(t, dialogText(m), `staging.yaml: \x1b[31mbroken`)
	delete(f.fail, "LoadEnvironment")

	f.fail["DeleteEnvironment"] = errors.New("environments: read-only")
	m = press(t, m, "esc", "ctrl+e", "down", "ctrl+d", "y")
	assert.Contains(t, footer(m), "environments: read-only")
	assert.Equal(t, "staging", m.env)
	delete(f.fail, "DeleteEnvironment")

	withEnvs(f, "local")
	m = editEnv(t, m, 1)
	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "local")
	m = press(t, m, "enter", "ctrl+s")
	require.IsType(t, envEditor{}, m.dlg)
	assert.Contains(t, dialogText(m), "something with that name already exists here")
	assert.Equal(t, "staging", m.env)

	f.fail["SaveEnvironment"] = errors.New("disk full")
	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "other")
	m = press(t, m, "enter", "ctrl+s")
	assert.Contains(t, dialogText(m), "disk full")
	assert.NotContains(t, dialogText(m), "already exists", "only the latest problem")
}

func TestEnvironmentEditorDiscardsOnlyWhenAsked(t *testing.T) {
	f := stagingFake()
	m := editEnv(t, plain(t, f), 1)
	m = press(t, m, "esc")
	assert.Nil(t, m.dlg, "nothing changed: it closes")

	m = editEnv(t, m, 1)
	m = press(t, m, "down", "x", "esc")
	require.IsType(t, editsQuestion{}, m.dlg)
	assert.Contains(t, dialogText(m), `Save changes to "staging"?`)
	assert.Equal(t, `Save changes to "staging"?`, m.dlg.(editsQuestion).question())
	for _, k := range []string{"y", "n", "x", "enter"} {
		require.IsType(t, editsQuestion{}, press(t, m, k).dlg, "%s is no answer", k)
	}
	m = press(t, m, "esc")
	require.IsType(t, envEditor{}, m.dlg, "back to the editor, changes kept")
	assert.NotContains(t, dialogText(m), "base_url")
	m = press(t, m, "esc", "d")
	assert.Nil(t, m.dlg)
	assert.Len(t, f.envs[0].Variables, 2, "nothing was saved")

	m = press(t, m, "ctrl+e", "ctrl+n")
	m = typeText(t, m, "fresh")
	m = press(t, m, "enter", "esc")
	assert.IsType(t, editsQuestion{}, m.dlg, "a new environment is a change")
	m = press(t, m, "d", "ctrl+e", "ctrl+n", "esc")
	assert.Nil(t, m.dlg)
}

func TestDuplicateVariableRejected(t *testing.T) {
	f := stagingFake()
	m := editEnv(t, plain(t, f), 1)
	m = press(t, m, "down", "down", "a")
	m = typeText(t, m, "base_url")
	m = press(t, m, "enter", "ctrl+s")
	require.IsType(t, envEditor{}, m.dlg)
	assert.Contains(t, dialogText(m), `two variables are called "base_url"`)
	assert.Equal(t, 2, m.dlg.(envEditor).table.row, "the second of them is highlighted")
	assert.NotContains(t, f.calls, "SaveEnvironment staging staging")

	for _, tt := range []struct{ name, want string }{
		{"", "every variable needs a name"},
		{"1st", `"1st" cannot be referred to: start with a letter or _, then letters, digits, _, . or -`},
	} {
		m = press(t, m, "left", "enter", "ctrl+u")
		m = typeText(t, m, tt.name)
		m = press(t, m, "enter", "up", "ctrl+s")
		assert.Contains(t, dialogText(m), tt.want)
		assert.Equal(t, 2, m.dlg.(envEditor).table.row)
		assert.Equal(t, 1, m.dlg.(envEditor).focus)
	}

	m = press(t, m, "x", "up", "up", "up", "enter", "ctrl+u", "enter", "down", "ctrl+s")
	assert.Contains(t, dialogText(m), "the environment needs a name")
	assert.Equal(t, 0, m.dlg.(envEditor).focus, "the name is highlighted")
	m = typeText(t, m, "x")
	assert.Empty(t, m.dlg.(envEditor).name, "keys do not type outside a field")
}

func TestSecretMaskedAndRevealed(t *testing.T) {
	f := stagingFake()
	f.envs[0].Variables = append(f.envs[0].Variables, core.Variable{Name: "ref", Value: "{{other}}", Secret: true},
		core.Variable{Name: "empty", Secret: true})
	m := editEnv(t, plain(t, f), 1)
	box := dialogText(m)
	assert.Contains(t, box, "https://staging.test")
	assert.Contains(t, box, "••••••••")
	assert.NotContains(t, box, "s3cr3t")
	assert.Contains(t, box, "{{other}}", "a single reference reveals nothing")
	assert.Equal(t, 1, strings.Count(box, "••••••••"), "an empty secret shows nothing")

	m = press(t, m, "down", "down", "v")
	assert.NotContains(t, dialogText(m), "s3cr3t", "the name cell does not reveal")
	m = press(t, m, "right", "v")
	assert.Contains(t, dialogText(m), "s3cr3t-token")
	m = press(t, m, "left", "right")
	assert.Contains(t, dialogText(m), "s3cr3t-token", "moving inside the row keeps it shown")
	m = press(t, m, "down", "up")
	assert.NotContains(t, dialogText(m), "s3cr3t", "leaving the row hides it")
	m = press(t, m, "v", "v")
	assert.NotContains(t, dialogText(m), "s3cr3t", "v hides it again")

	// editing a hidden secret echoes bullets; a revealed one shows the text
	m = press(t, m, "enter")
	assert.NotContains(t, dialogText(m), "s3cr3t")
	assert.Contains(t, dialogText(m), "••••••••••••", "one bullet a character while editing")
	m = press(t, m, "esc", "v", "enter")
	assert.Contains(t, dialogText(m), "s3cr3t-token")
	m = press(t, m, "esc", "s")
	assert.Contains(t, dialogText(m), "s3cr3t-token", "no longer secret")
	m = press(t, m, "down", "up")
	assert.Contains(t, dialogText(m), "s3cr3t-token")
	assert.NotContains(t, footer(m), "s3cr3t")
}

func TestEnvironmentEditorWidgets(t *testing.T) {
	f := stagingFake()
	m := editEnv(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), 1)
	box := m.dialogBox()
	assert.Len(t, box, 22, "as tall as the window allows")
	assert.Equal(t, 80, displayWidth(box[0]), "and as wide as the window")
	assert.Nil(t, m.View().Cursor, "no field is being edited")
	m = press(t, m, "enter")
	assert.NotNil(t, m.View().Cursor)
	m = send(t, m, tea.PasteMsg{Content: "-eu"}).m
	m = press(t, m, "enter")
	assert.Equal(t, "staging-eu", m.dlg.(envEditor).name)
	m = press(t, m, "down", "right", "enter")
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}).m
	assert.Len(t, m.dialogBox(), 28)
	c := m.View().Cursor
	require.NotNil(t, c)
	m = send(t, m, tea.PasteMsg{Content: "/v2"}).m
	m = press(t, m, "ctrl+s")
	assert.Nil(t, m.dlg, "ctrl+s saves while a cell is being edited")
	assert.Equal(t, "https://staging.test/v2", f.envs[0].Variables[0].Value)

	// many rows scroll, keeping the focused one in view
	for i := range 30 {
		f.envs[0].Variables = append(f.envs[0].Variables, core.Variable{Name: "v" + strings.Repeat("x", i%3) + string(rune('a'+i%26))})
	}
	m = editEnv(t, m, 1)
	for range 31 {
		m = press(t, m, "down")
	}
	assert.Contains(t, dialogText(m), f.envs[0].Variables[30].Name)
	assert.NotContains(t, dialogText(m), "base_url")
	m = press(t, m, "x", "x", "up", "a", "esc", "esc")
	assert.IsType(t, editsQuestion{}, m.dlg)
}

func TestEnvironmentEditorWaitsForItsSave(t *testing.T) {
	f := stagingFake()
	m := editEnv(t, plain(t, f), 1)
	m = press(t, m, "down", "x")
	next, save := m.Update(keyMsg("ctrl+s"))
	m = press(t, next.(Model), "esc", "x", "ctrl+s")
	require.IsType(t, envEditor{}, m.dlg, "keys wait for the save")
	m = settle(t, m, save).m
	assert.Nil(t, m.dlg)
	assert.Equal(t, 1, strings.Count(strings.Join(f.calls, "\n"), "SaveEnvironment"))
	assert.Len(t, f.envs[0].Variables, 1)

	// a save whose editor has gone says how it went in the footer
	m = editEnv(t, m, 1)
	m = press(t, m, "down", "x")
	next, save = m.Update(keyMsg("ctrl+s"))
	m = next.(Model).closeDialog()
	f.fail["SaveEnvironment"] = store.ErrExists
	m = settle(t, m, save).m
	assert.Contains(t, footer(m), "something with that name already exists here")
	delete(f.fail, "SaveEnvironment")
	m = editEnv(t, m, 1)
	next, save = press(t, m, "down", "x").Update(keyMsg("ctrl+s"))
	m = settle(t, next.(Model).closeDialog(), save).m
	assert.Contains(t, footer(m), `Saved environment "staging"`)
}

func TestEnvironmentDialogsWithoutColour(t *testing.T) {
	base := plain(t, withEnvs(stagingFake(), "local"))
	edit := []string{"ctrl+e", "down", "ctrl+t"}
	for _, keys := range [][]string{{"ctrl+e"}, {"ctrl+e", "ctrl+n"}, {"ctrl+e", "down", "ctrl+d"}, edit,
		append(slices.Clone(edit), "enter"), append(slices.Clone(edit), "down", "down", "right", "enter"),
		append(slices.Clone(edit), "down", "down", "right", "v"), append(slices.Clone(edit), "a", "esc", "ctrl+s"),
		append(slices.Clone(edit), "down", "x", "esc")} {
		assert.NotContains(t, view(press(t, base, keys...)), "\x1b", "after %v", keys)
	}
}

func TestGoldenEnvironmentPicker(t *testing.T) {
	m := press(t, plain(t, withEnvs(stagingFake(), "local")), "ctrl+e")
	teatest.RequireEqualOutput(t, []byte(view(m)))
}

func TestEnvironmentDialogDetails(t *testing.T) {
	f := withEnvs(stagingFake(), "local")
	m := press(t, plain(t, f), "ctrl+e")
	m = typeText(t, m, "loca")
	m = press(t, m, "ctrl+w")
	assert.Empty(t, m.dlg.(envPicker).filter.Value(), "the filter's own keys still edit it")
	assert.IsType(t, envPicker{}, m.keepDialog(confirmDialog{}).dlg, "the picker leads only to its own steps")

	// keys wait while an environment loads to be edited; a stale load is dropped
	m = press(t, m, "down")
	next, load := m.Update(keyMsg("ctrl+t"))
	m = next.(Model)
	assert.Contains(t, dialogText(m), "Loading…")
	waited := press(t, m, "down", "enter", "ctrl+d").dlg.(envPicker)
	assert.Equal(t, m.dlg.(envPicker).cursor, waited.cursor, "keys wait")
	assert.True(t, waited.opening)
	m = press(t, m, "esc", "ctrl+e")
	m = settle(t, m, load).m
	assert.IsType(t, envPicker{}, m.dlg, "the load was for a picker that has gone")

	// the name prompt takes pastes and fits the window
	m = press(t, m, "ctrl+n")
	m = send(t, m, tea.PasteMsg{Content: "pasted"}).m
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Equal(t, m.promptWidth(), m.dlg.(envNamePrompt).field.width)
	assert.NotNil(t, m.View().Cursor)
	m = press(t, m, "enter", "down", "x", "s", "v", "left")
	assert.Empty(t, m.dlg.(envEditor).table.vars, "an empty table has nothing to change")
	assert.Contains(t, dialogText(m), "New environment")
	assert.Contains(t, dialogText(m), "pasted")
	m = send(t, m, tea.PasteMsg{Content: "ignored"}).m
	assert.NotContains(t, dialogText(m), "ignored", "nothing is being edited")

	// in a window too small to draw them, the questions are still asked
	m = press(t, m, "esc")
	small := send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.Contains(t, view(small), `Save changes to "pasted"?`)
	assert.Nil(t, press(t, small, "d").dlg)
	for _, d := range []dialog{editsQuestion{}, envDeleteDialog{}, envEditor{}} {
		assert.False(t, d.typing(), "%T", d)
	}
	assert.True(t, envNamePrompt{}.typing())
	assert.True(t, envEditor{edit: lineEdit{on: true}}.typing())
	assert.Nil(t, envDeleteDialog{}.caret())
	assert.Nil(t, editsQuestion{}.caret())
}

func TestRevealEndsWhenSecretChanges(t *testing.T) {
	m := editEnv(t, plain(t, stagingFake()), 1)
	m = press(t, m, "down", "right", "v")
	assert.False(t, m.dlg.(envEditor).table.reveal, "v on a value that is not secret does nothing")
	m = press(t, m, "s")
	assert.NotContains(t, dialogText(m), "https://staging.test", "made secret, it is hidden at once")

	m = press(t, m, "down", "v")
	assert.Contains(t, dialogText(m), "s3cr3t-token")
	m = press(t, m, "s", "s")
	assert.NotContains(t, dialogText(m), "s3cr3t-token", "toggling the secret mark hides it again")
}

// newEnv creates the environment called name, with the variable base_url,
// through the picker, and saves it.
func newEnv(t *testing.T, m Model, name string) Model {
	t.Helper()
	m = press(t, m, "ctrl+e", "ctrl+n")
	m = press(t, typeText(t, m, name), "enter")
	require.IsType(t, envEditor{}, m.dlg)
	m = press(t, m, "down", "a")
	m = press(t, typeText(t, m, "base_url"), "enter", "right", "enter")
	m = press(t, typeText(t, m, "http://x"), "enter")
	return press(t, m, "ctrl+s")
}

func TestNewEnvironmentIsSelected(t *testing.T) {
	root := filepath.Join(t.TempDir(), "ws")
	st, err := store.Open(root)
	require.NoError(t, err)
	m := plain(t, NewBackend(&engine.Engine{Store: st}))
	require.Contains(t, header(m), "env: none")

	m = newEnv(t, m, "local")
	assert.Nil(t, m.dlg)
	assert.Equal(t, "local", m.env)
	assert.Contains(t, header(m), "env: local")
	assert.Equal(t, ` Saved and switched to environment "local"`, trimRight(footer(m)))
	assert.False(t, m.failed)
	assert.False(t, m.busy)
	cfg, err := st.LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "local", cfg.Environment, "config.yaml records it")
	b, err := os.ReadFile(filepath.Join(root, "config.yaml"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "environment: local\n")

	// the picker marks it, and a start-up later it is still the one
	assert.Contains(t, dialogText(press(t, m, "ctrl+e")), " > local ✓")
	again := plain(t, NewBackend(&engine.Engine{Store: st}))
	assert.Contains(t, header(again), "env: local")
}

func TestNewEnvironmentWhileAnotherIsActive(t *testing.T) {
	f := stagingFake()
	m := plain(t, f)
	require.Equal(t, "staging", m.env)
	f.calls = nil
	m = newEnv(t, m, "local")
	assert.Equal(t, "local", m.env, "a new environment always becomes the active one")
	assert.Contains(t, header(m), "env: local")
	assert.Contains(t, footer(m), `Saved and switched to environment "local"`)
	assert.Equal(t, "local", f.cfg.Environment)
	assert.Equal(t, []string{"Environments", "SaveEnvironment  local", "Config", "SaveConfig"}, f.calls,
		"written in the one command, after the environment")
}

func TestEditingAnEnvironmentDoesNotSwitch(t *testing.T) {
	f := stagingFake()
	f.cfg.Environment = ""
	m := plain(t, f)
	require.Empty(t, m.env)
	f.calls = nil
	m = press(t, editEnv(t, m, 1), "down", "x", "ctrl+s")
	assert.Nil(t, m.dlg)
	assert.Empty(t, m.env)
	assert.Contains(t, header(m), "env: none")
	assert.Contains(t, footer(m), `Saved environment "staging"`)
	assert.NotContains(t, footer(m), "switched")
	assert.Zero(t, count(f.calls, "SaveConfig"))
	assert.Empty(t, f.cfg.Environment)

	// nor does renaming one that is not the active one
	m = press(t, editEnv(t, m, 1), "enter", "end")
	m = press(t, typeText(t, m, "2"), "enter", "ctrl+s")
	assert.Empty(t, m.env)
	assert.Contains(t, footer(m), `Saved environment "staging2"`)
}

func TestNewEnvironmentThatCannotBeSelected(t *testing.T) {
	f := stagingFake()
	m := plain(t, f)
	f.fail["SaveConfig"] = errors.New("disk \x1b[2Jfull")
	m = newEnv(t, m, "local")
	assert.Nil(t, m.dlg, "the environment is saved, so the editor closes")
	require.Len(t, f.envs, 2)
	assert.Equal(t, "staging", m.env, "the active one stays")
	assert.Contains(t, header(m), "env: staging")
	assert.Equal(t, ` Saved environment "local", but could not switch to it: disk \x1b[2Jfull`, trimRight(footer(m)))
	assert.True(t, m.failed)
	assert.False(t, m.busy)

	// a new environment that could not be saved changes nothing
	delete(f.fail, "SaveConfig")
	f.fail["SaveEnvironment"] = errors.New("no room")
	f.calls = nil
	m = newEnv(t, m, "other")
	require.IsType(t, envEditor{}, m.dlg)
	assert.Contains(t, dialogText(m), "no room")
	assert.Equal(t, "staging", m.env)
	assert.Zero(t, count(f.calls, "Config"))
}

func TestQuitWaitsForANewEnvironmentAndItsSelection(t *testing.T) {
	f := sampleFake()
	m := plain(t, f)
	m = press(t, m, "ctrl+e", "ctrl+n")
	m = press(t, typeText(t, m, "local"), "enter")
	next, save := m.Update(keyMsg("ctrl+s"))
	m = press(t, next.(Model), "ctrl+c")
	require.IsType(t, envEditor{}, m.dlg, "quitting waits for the save")
	res := settle(t, m, save)
	asksToQuit(t, res.m)
	assert.Equal(t, "local", f.cfg.Environment)
	assert.True(t, send(t, res.m, keyMsg("y")).quit)
}

// TestEnvironmentEditorLetterKeys moves about the editor with k and j, as
// with the arrows, and marks a row secret with space, as with s.
func TestEnvironmentEditorLetterKeys(t *testing.T) {
	m := editEnv(t, plain(t, stagingFake()), 1)
	ed := func(m Model) envEditor { return m.dlg.(envEditor) }
	require.Equal(t, 0, ed(m).focus, "on the name")
	require.GreaterOrEqual(t, len(ed(m).table.vars), 2)

	down := press(t, m, "j")
	assert.Equal(t, 1, ed(down).focus, "j goes down to the table")
	assert.Equal(t, view(press(t, m, "down")), view(down))
	second := press(t, down, "j")
	assert.Equal(t, 1, ed(second).table.row, "and down its rows")
	assert.Equal(t, view(press(t, down, "down")), view(second))
	assert.Equal(t, view(down), view(press(t, second, "k")), "k goes back up")
	assert.Equal(t, view(m), view(press(t, second, "k", "k")), "to the name")

	was := ed(second).table.vars[1].Secret
	marked := press(t, second, "space")
	assert.Equal(t, !was, ed(marked).table.vars[1].Secret, "space marks the row secret, or not")
	assert.Equal(t, view(press(t, second, "s")), view(marked))
	assert.NotEqual(t, view(second), view(marked))
	assert.Equal(t, view(second), view(press(t, marked, "space")), "and back")
	assert.Equal(t, view(m), view(press(t, m, "space")), "on the name it does nothing")
}
