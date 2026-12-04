package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const envQuestion = `Discard changes to environment "staging"? y/n`

// changedEnv is the environment editor on staging, with a variable deleted
// and not saved, in a plain window w by h.
func changedEnv(t *testing.T, f *fakeBackend, w, h int) Model {
	t.Helper()
	m := editEnv(t, start(t, Options{Backend: f, NoColor: true}, 100, 30), 1)
	m = press(t, m, "down", "x")
	return send(t, m, tea.WindowSizeMsg{Width: w, Height: h}).m
}

// changedSettings is the settings of orders-api with the auth type changed
// and not saved, in a plain window w by h.
func changedSettings(t *testing.T, f *fakeBackend, w, h int) Model {
	t.Helper()
	m := openSettings(t, start(t, Options{Backend: f, NoColor: true}, 100, 30), "orders-api")
	m = press(t, m, "down", "right")
	return send(t, m, tea.WindowSizeMsg{Width: w, Height: h}).m
}

func TestQuitAsksAboutUnsavedEnvironmentEdits(t *testing.T) {
	for _, size := range [][2]int{{100, 30}, {70, 20}} {
		keys := []string{"ctrl+c"}
		if size[0] < minWidth {
			keys = append(keys, "q") // q is a command in a window too small to edit in
		}
		for _, k := range keys {
			f := stagingFake()
			m := changedEnv(t, f, size[0], size[1])
			res := send(t, m, keyMsg(k))
			require.False(t, res.quit, "%v %s", size, k)
			m = res.m
			assert.Contains(t, view(m), envQuestion, "%v %s", size, k)
			m = press(t, m, "n")
			require.IsType(t, envEditor{}, m.dlg, "%v %s: back to the editor", size, k)
			assert.Len(t, m.dlg.(envEditor).table.vars, 1, "the edits are kept")
			m = send(t, m, keyMsg(k)).m
			assert.True(t, send(t, m, keyMsg("y")).quit, "%v %s", size, k)
			assert.Len(t, f.envs[0].Variables, 2, "nothing was saved")
		}
	}
}

func TestQuitAsksAboutUnsavedSettingsEdits(t *testing.T) {
	const question = `Discard changes to the settings of "orders-api"? y/n`
	for _, size := range [][2]int{{100, 30}, {70, 20}} {
		keys := []string{"ctrl+c"}
		if size[0] < minWidth {
			keys = append(keys, "q")
		}
		for _, k := range keys {
			m := changedSettings(t, sampleFake(), size[0], size[1])
			res := send(t, m, keyMsg(k))
			require.False(t, res.quit, "%v %s", size, k)
			assert.Contains(t, view(res.m), question, "%v %s", size, k)
			m = press(t, res.m, "n")
			require.IsType(t, settingsDialog{}, m.dlg, "%v %s", size, k)
			assert.Equal(t, core.AuthBearer, m.dlg.(settingsDialog).auth.Type)
			m = send(t, m, keyMsg(k)).m
			assert.True(t, send(t, m, keyMsg("y")).quit, "%v %s", size, k)
		}
	}
}

func TestQuestionAboutADialogStaysInATinyWindow(t *testing.T) {
	m := changedEnv(t, stagingFake(), 70, 20)
	m = press(t, m, "ctrl+c")
	for _, k := range []string{"q", "ctrl+c", "x"} {
		res := send(t, m, keyMsg(k))
		assert.False(t, res.quit, k)
		assert.Equal(t, view(m), view(res.m), k)
	}
	assert.NotContains(t, view(m), "\x1b")
	saving := changedEnv(t, stagingFake(), 100, 30)
	next, _ := saving.Update(keyMsg("ctrl+s"))
	assert.NotContains(t, view(press(t, next.(Model), "ctrl+c")), "\x1b", "the saving… footer")
	big := send(t, press(t, changedEnv(t, stagingFake(), 100, 30), "ctrl+c"), keyMsg("ctrl+c"))
	assert.True(t, big.quit, "in a window that shows it, ctrl+c on the question quits without the edits")
}

func TestUnchangedDialogsDoNotAsk(t *testing.T) {
	m := editEnv(t, plain(t, stagingFake()), 1)
	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit)
	m = openSettings(t, plain(t, sampleFake()), "orders-api")
	assert.True(t, send(t, m, keyMsg("ctrl+c")).quit)
	m = press(t, editEnv(t, plain(t, stagingFake()), 1), "down", "x", "esc")
	assert.Contains(t, view(m), envQuestion, "esc asks the same question")
	m = press(t, m, "y")
	assert.Nil(t, m.dlg)
}

func TestQuitDuringASaveWaitsForIt(t *testing.T) {
	f := stagingFake()
	m := changedEnv(t, f, 100, 30)
	next, save := m.Update(keyMsg("ctrl+s"))
	res := send(t, next.(Model), keyMsg("ctrl+c"))
	require.False(t, res.quit, "not while the save runs")
	assert.Equal(t, " saving…", trimRight(footer(res.m)))
	assert.True(t, settle(t, res.m, save).quit, "then it quits")
	assert.Len(t, f.envs[0].Variables, 1)

	f = stagingFake()
	f.fail["SaveEnvironment"] = errors.New("disk full")
	m = changedEnv(t, f, 100, 30)
	next, save = m.Update(keyMsg("ctrl+s"))
	m = send(t, next.(Model), keyMsg("ctrl+c")).m
	res = settle(t, m, save)
	assert.False(t, res.quit, "a failed save goes back to the dialog")
	require.IsType(t, envEditor{}, res.m.dlg)
	assert.Contains(t, dialogText(res.m), "disk full")

	g := sampleFake()
	m = changedSettings(t, g, 100, 30)
	next, save = m.Update(keyMsg("ctrl+s"))
	m = send(t, next.(Model), keyMsg("ctrl+c")).m
	assert.True(t, settle(t, m, save).quit)
}

func TestWaitingQuitAsksAboutAChangedDialog(t *testing.T) {
	s := newFakeStream()
	f := streamFake("Count", s)
	withEnvs(f, "local")
	m, read := cancelledStream(t, f, s)
	m = press(t, m, "q", "ctrl+e", "down", "ctrl+t", "down", "a")
	m = typeText(t, m, "v")
	m = press(t, m, "enter")
	require.IsType(t, envEditor{}, m.dlg)
	m, read = drive(t, m, read) // Done
	m, record := drive(t, m, read)
	res := settle(t, m, record)
	require.False(t, res.quit, "the changed editor asks first")
	assert.Contains(t, view(res.m), `Discard changes to environment "local"? y/n`)
	assert.True(t, send(t, res.m, keyMsg("y")).quit)
}

func TestQuitAsksAboutTheDialogThenTheRequest(t *testing.T) {
	f := stagingFake()
	m := invalidDraft(t, Options{Backend: f, NoColor: true})
	m = press(t, editEnv(t, m, 1), "down", "x")
	m = press(t, m, "ctrl+c")
	assert.Contains(t, view(m), envQuestion)
	res := send(t, m, keyMsg("y"))
	require.False(t, res.quit)
	assert.True(t, strings.Contains(view(res.m), `Discard unsaved changes to "List orders"? y/n`))
	assert.True(t, send(t, res.m, keyMsg("y")).quit)
}

func TestDialogBehindAQuestionFollowsTheWindow(t *testing.T) {
	m := changedEnv(t, stagingFake(), 70, 20)
	m = press(t, m, "ctrl+c")
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}).m
	m = press(t, m, "n")
	require.IsType(t, envEditor{}, m.dlg)
	box := m.dialogBox()
	assert.Len(t, box, 28, "as tall as the window now allows")
	assert.Equal(t, 96, displayWidth(box[0]))
	fresh := send(t, changedEnv(t, stagingFake(), 70, 20), tea.WindowSizeMsg{Width: 100, Height: 30}).m
	assert.Equal(t, fresh.dialogBox(), box, "laid out as an editor resized while it was shown")

	s := changedSettings(t, sampleFake(), 70, 20)
	s = send(t, press(t, s, "ctrl+c"), tea.WindowSizeMsg{Width: 100, Height: 30}).m
	s = press(t, s, "n")
	assert.Len(t, s.dialogBox(), 28)
}
