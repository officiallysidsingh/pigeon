package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const envQuestion = `Save changes to "staging"?`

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
			m = press(t, m, "esc")
			require.IsType(t, envEditor{}, m.dlg, "%v %s: back to the editor", size, k)
			assert.Len(t, m.dlg.(envEditor).table.vars, 1, "the edits are kept")
			m = send(t, m, keyMsg(k)).m
			assert.True(t, send(t, m, keyMsg("d")).quit, "%v %s", size, k)
			assert.Len(t, f.envs[0].Variables, 2, "nothing was saved")
		}
	}
}

func TestQuitAsksAboutUnsavedSettingsEdits(t *testing.T) {
	const question = `Save changes to the settings of "orders-api"?`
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
			m = press(t, res.m, "esc")
			require.IsType(t, settingsDialog{}, m.dlg, "%v %s", size, k)
			assert.Equal(t, core.AuthBearer, m.dlg.(settingsDialog).auth.Type)
			m = send(t, m, keyMsg(k)).m
			assert.True(t, send(t, m, keyMsg("d")).quit, "%v %s", size, k)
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
	assert.True(t, confirmQuit(t, m, "ctrl+c").quit, "only whether to quit is asked")
	m = openSettings(t, plain(t, sampleFake()), "orders-api")
	assert.True(t, confirmQuit(t, m, "ctrl+c").quit)
	m = press(t, editEnv(t, plain(t, stagingFake()), 1), "down", "x", "esc")
	assert.Contains(t, view(m), envQuestion, "esc asks the same question")
	m = press(t, m, "d")
	assert.Nil(t, m.dlg)
}

func TestQuitDuringASaveWaitsForIt(t *testing.T) {
	f := stagingFake()
	m := changedEnv(t, f, 100, 30)
	next, save := m.Update(keyMsg("ctrl+s"))
	res := send(t, next.(Model), keyMsg("ctrl+c"))
	require.False(t, res.quit, "not while the save runs")
	assert.Equal(t, " saving…", trimRight(footer(res.m)))
	res = settle(t, res.m, save)
	require.False(t, res.quit)
	asksToQuit(t, res.m)
	assert.True(t, send(t, res.m, keyMsg("y")).quit, "then it asks, and quits")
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
	m = settle(t, send(t, next.(Model), keyMsg("ctrl+c")).m, save).m
	asksToQuit(t, m)
	assert.True(t, send(t, m, keyMsg("y")).quit)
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
	assert.Contains(t, view(res.m), `Save changes to "local"?`)
	assert.True(t, send(t, res.m, keyMsg("d")).quit)
}

func TestQuitAsksAboutTheDialogThenTheRequest(t *testing.T) {
	f := stagingFake()
	m := invalidDraft(t, Options{Backend: f, NoColor: true})
	m = press(t, editEnv(t, m, 1), "down", "x")
	m = press(t, m, "ctrl+c")
	assert.Contains(t, view(m), envQuestion)
	res := send(t, m, keyMsg("d"))
	require.False(t, res.quit)
	assert.True(t, strings.Contains(view(res.m), `"List orders" could not be saved: the method cannot be empty. Discard it?`))
	assert.True(t, send(t, res.m, keyMsg("y")).quit)
}

func TestDialogBehindAQuestionFollowsTheWindow(t *testing.T) {
	m := changedEnv(t, stagingFake(), 70, 20)
	m = press(t, m, "ctrl+c")
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}).m
	m = press(t, m, "esc")
	require.IsType(t, envEditor{}, m.dlg)
	box := m.dialogBox()
	assert.Len(t, box, 28, "as tall as the window now allows")
	assert.Equal(t, 100, displayWidth(box[0]))
	fresh := send(t, changedEnv(t, stagingFake(), 70, 20), tea.WindowSizeMsg{Width: 100, Height: 30}).m
	assert.Equal(t, fresh.dialogBox(), box, "laid out as an editor resized while it was shown")

	s := changedSettings(t, sampleFake(), 70, 20)
	s = send(t, press(t, s, "ctrl+c"), tea.WindowSizeMsg{Width: 100, Height: 30}).m
	s = press(t, s, "esc")
	assert.Len(t, s.dialogBox(), 28)
}

// TestUnsavedEnvironmentCanBeSaved: the question asked before an editor
// with changes closes offers to save them: s saves and closes, d drops
// them, esc goes back. y and n answer nothing there.
func TestUnsavedEnvironmentCanBeSaved(t *testing.T) {
	f := stagingFake()
	m := press(t, changedEnv(t, f, 100, 30), "esc")
	require.IsType(t, editsQuestion{}, m.dlg)
	box := trimAll(m.dialogBox())
	assert.Equal(t, `│ Save changes to "staging"?`, strings.TrimRight(strings.TrimSuffix(box[2], "│"), " "))
	assert.Equal(t, "│ s save   d discard   esc cancel", strings.TrimRight(strings.TrimSuffix(box[4], "│"), " "))
	assert.Equal(t, " s save  d discard  esc cancel", trimRight(footer(m)))
	for _, k := range []string{"y", "n", "q", "enter"} {
		assert.Equal(t, view(m), view(press(t, m, k)), "%s answers nothing", k)
	}
	saved := press(t, m, "s")
	assert.Nil(t, saved.dlg)
	assert.Len(t, f.envs[0].Variables, 1, "the change is written")
	assert.Contains(t, footer(saved), `Saved environment "staging"`)

	// the settings ask the same way
	g := sampleFake()
	s := press(t, changedSettings(t, g, 100, 30), "esc")
	assert.Contains(t, dialogText(s), `Save changes to the settings of "orders-api"?`)
	assert.Contains(t, dialogText(s), "s save   d discard   esc cancel")
	s = press(t, s, "s")
	assert.Nil(t, s.dlg)
	assert.Equal(t, core.AuthBearer, g.collections["orders-api"].Auth.Type)

	// asked for quitting, s saves and then quits, in a window of any size
	for _, size := range [][2]int{{100, 30}, {70, 20}} {
		f = stagingFake()
		res := send(t, press(t, changedEnv(t, f, size[0], size[1]), "ctrl+c"), keyMsg("s"))
		assert.True(t, res.quit, "%v", size)
		assert.Len(t, f.envs[0].Variables, 1, "%v", size)
	}

	// a new environment whose name was cleared is asked about by no name
	blank := press(t, plain(t, withEnvs(sampleFake())), "ctrl+e", "ctrl+n", "x", "enter", "enter", "ctrl+u", "enter", "esc")
	require.IsType(t, editsQuestion{}, blank.dlg)
	assert.Contains(t, dialogText(blank), `Save changes to ""?`)
}

// TestSavingFromTheQuestionCanBeRefused: a save asked for from the
// question that cannot be done goes back to the dialog, which says why,
// and a quit it was asked for is given up.
func TestSavingFromTheQuestionCanBeRefused(t *testing.T) {
	// the environment is not valid
	f := stagingFake()
	m := press(t, editEnv(t, plain(t, f), 1), "down", "a", "esc", "a")
	m = press(t, typeText(t, m, "token"), "enter", "ctrl+c")
	require.IsType(t, editsQuestion{}, m.dlg)
	res := send(t, m, keyMsg("s"))
	assert.False(t, res.quit)
	require.IsType(t, envEditor{}, res.m.dlg)
	assert.Contains(t, dialogText(res.m), `two variables are called "token"`)
	assert.False(t, res.m.quitting)
	assert.NotContains(t, f.calls, "SaveEnvironment staging staging")

	// the write fails
	f = stagingFake()
	f.fail["SaveEnvironment"] = errors.New("disk full")
	res = send(t, press(t, changedEnv(t, f, 100, 30), "ctrl+c"), keyMsg("s"))
	assert.False(t, res.quit)
	require.IsType(t, envEditor{}, res.m.dlg)
	assert.Contains(t, dialogText(res.m), "disk full")
	assert.False(t, res.m.quitting)

	// another change is running
	busy := press(t, changedEnv(t, stagingFake(), 100, 30), "ctrl+c")
	busy.busy = true
	res = send(t, busy, keyMsg("s"))
	assert.False(t, res.quit)
	require.IsType(t, envEditor{}, res.m.dlg)
	assert.False(t, res.m.quitting)

	// from esc, a save that works closes the dialog and does not quit
	res = send(t, press(t, changedEnv(t, stagingFake(), 100, 30), "esc"), keyMsg("s"))
	assert.False(t, res.quit)
	assert.Nil(t, res.m.dlg)
}

// TestFailedSaveQuestionGivesTheReason: the question asked before quitting
// without the edits to a request says why they could not be saved.
func TestFailedSaveQuestionGivesTheReason(t *testing.T) {
	m := press(t, invalidDraft(t, Options{NoColor: true}), "q")
	require.IsType(t, discardDialog{}, m.dlg)
	box := trimAll(m.dialogBox())
	assert.Equal(t, `│ "List orders" could not be saved: the method cannot be empty. Discard it? │`, box[2])
	assert.Equal(t, "│ y discard   n cancel", strings.TrimRight(strings.TrimSuffix(box[4], "│"), " "))
	assert.Equal(t, " y discard  n cancel", trimRight(footer(m)))
	assert.NotContains(t, dialogText(m), "rest:")
	assert.Nil(t, press(t, m, "n").dlg)
	assert.True(t, send(t, m, keyMsg("y")).quit)

	// the write failed
	f := sampleFake()
	f.fail["SaveRequest"] = errors.New("open orders-api/list-orders.yaml: permission denied.")
	failed := confirmQuit(t, setURL(t, openREST(t, f, "orders-api/list-orders"), "https://example.test/x"), "q")
	assert.False(t, failed.quit, "a write that fails after yes asks about the edits")
	said := func(m Model) string {
		return strings.Join(strings.Fields(strings.NewReplacer("│", " ", "\n", " ").Replace(dialogText(m))), " ")
	}
	assert.Contains(t, said(failed.m),
		`"List orders" could not be saved: open orders-api/list-orders.yaml: permission denied. Discard it?`)

	// another change is still running
	busy := setURL(t, openREST(t, sampleFake(), "orders-api/list-orders"), "https://example.test/x")
	busy.busy = true
	busy = press(t, busy, "q")
	assert.Contains(t, dialogText(busy), `"List orders" could not be saved: another change is still running. Discard it?`)

	// a long name and a long reason: the name is cut, the question takes a
	// few lines at most, and nothing is wider than the box
	g := sampleFake()
	long := g.reqs["orders-api/list-orders"]
	long.Name = strings.Repeat("name ", 40)
	g.reqs["orders-api/list-orders"] = long
	g.fail["SaveRequest"] = errors.New(strings.Repeat("the disk is full and so on ", 30))
	narrow := start(t, Options{Backend: g, NoColor: true}, 80, 24)
	narrow = setURL(t, press(t, selectRef(t, narrow, "orders-api/list-orders"), "enter", "tab"), "https://example.test/x")
	res := confirmQuit(t, narrow, "q")
	require.IsType(t, discardDialog{}, res.m.dlg)
	box = res.m.dialogBox()
	assert.LessOrEqual(t, len(box), 4+discardLines+1)
	for _, l := range box {
		assert.Equal(t, 76, displayWidth(l), l)
	}
	assert.Contains(t, box[2], `│ "name name name`)
	assert.Contains(t, said(res.m), `…" could not be saved: the disk is full`)
	assert.Contains(t, box[len(box)-4], "…", "the reason is cut")
}

// TestFullWindowDialogsCoverThePanes: a dialog that has the whole window
// covers every cell between the header and the footer, so that no part of
// a pane shows beside it.
func TestFullWindowDialogsCoverThePanes(t *testing.T) {
	for name, m := range map[string]Model{
		"environment": changedEnv(t, stagingFake(), 100, 30),
		"settings":    changedSettings(t, sampleFake(), 100, 30),
		"at 80x24":    changedSettings(t, sampleFake(), 80, 24),
	} {
		rows := lines(m)
		box := m.dialogBox()
		require.Len(t, box, len(rows)-2, name)
		for i, l := range box {
			assert.Equal(t, l, rows[1+i], "%s row %d", name, i)
			assert.Equal(t, m.width, displayWidth(l), "%s row %d", name, i)
		}
		for _, glyph := range []string{"▶", "Collections", "Response", "┐┌", "││"} {
			assert.NotContains(t, strings.Join(rows[1:len(rows)-1], "\n"), glyph, name)
		}
		assert.True(t, strings.HasPrefix(rows[1], "┌─ "), name)
		assert.True(t, strings.HasPrefix(rows[2], "│ "), name)
		c := press(t, m, "up", "up", "up", "enter").View().Cursor
		require.NotNil(t, c, name)
		assert.Positive(t, c.X, name)
	}
	// a small dialog still leaves the panes in view
	assert.Contains(t, view(press(t, plain(t, sampleFake()), "d")), "Collections")
}

// TestTextStillBeingTypedIsUnsaved quits while a field of the environment
// editor, or of the settings, is still open with text typed in it: that
// text is a change like one confirmed with enter, so the question is
// asked, and saving from the question writes it.
func TestTextStillBeingTypedIsUnsaved(t *testing.T) {
	f := stagingFake()
	m := typeText(t, press(t, editEnv(t, plain(t, f), 1), "enter"), "X")
	require.True(t, m.dlg.(envEditor).edit.on)
	res := send(t, m, keyMsg("ctrl+c"))
	require.False(t, res.quit, "the name typed is not dropped without asking")
	require.IsType(t, editsQuestion{}, res.m.dlg)
	back := press(t, res.m, "esc")
	assert.True(t, back.dlg.(envEditor).edit.on, "esc goes back to the field as it was")
	assert.Contains(t, dialogText(back), "stagingX")
	saved := send(t, res.m, keyMsg("s"))
	assert.True(t, saved.quit, "saved, then the quit goes on")
	assert.Contains(t, f.calls, "SaveEnvironment staging stagingX")

	// an open field whose text is what it was is no change
	same := confirmQuit(t, press(t, editEnv(t, plain(t, stagingFake()), 1), "enter"), "ctrl+c")
	assert.True(t, same.quit)

	// the settings: the description, an auth field and a cell of a variable
	for name, keys := range map[string][]string{
		"description": {"enter"},
		"auth field":  {"down", "right", "right", "down", "enter"},
		"variable":    {"down", "down", "a"},
	} {
		g := sampleFake()
		s := typeText(t, press(t, openSettings(t, plain(t, g), "orders-api"), keys...), "X")
		require.True(t, s.dlg.(settingsDialog).typing(), name)
		res = send(t, s, keyMsg("ctrl+c"))
		require.False(t, res.quit, name)
		require.IsType(t, editsQuestion{}, res.m.dlg, name)
		saved = send(t, res.m, keyMsg("s"))
		assert.True(t, saved.quit, name)
		assert.Contains(t, strings.Join(g.calls, "\n"), "SaveCollection orders-api", name)
		c := g.collections["orders-api"]
		assert.Contains(t, c.Description+c.Auth.Token+c.Auth.Username+fmt.Sprint(c.Variables), "X", "%s: what was typed is written", name)
	}
	open := confirmQuit(t, press(t, openSettings(t, plain(t, sampleFake()), "orders-api"), "enter"), "ctrl+c")
	assert.True(t, open.quit, "an open description not changed is no change")
}

func TestUnsavedQuestionIsDrawnOverItsDialog(t *testing.T) {
	for name, m := range map[string]Model{
		"settings":    changedSettings(t, sampleFake(), 80, 24),
		"environment": changedEnv(t, stagingFake(), 80, 24),
	} {
		behind := strings.Split(dialogText(m), "\n")[0] // the top border, with the dialog's title
		require.Contains(t, view(m), behind, name)
		m = press(t, m, "esc")
		require.IsType(t, editsQuestion{}, m.dlg, name)
		assert.Contains(t, view(m), "Unsaved changes", name)
		assert.Contains(t, view(m), "s save   d discard   esc cancel", name)
		assert.Contains(t, view(m), behind, "%s: the dialog it asks about is behind it", name)
		for _, r := range lines(m) {
			assert.Equal(t, 80, displayWidth(r), "%s: %q", name, r)
		}
		assert.Nil(t, m.View().Cursor, "%s: no cursor in the dialog behind", name)

		// the dialog behind follows the window
		wide := send(t, m, windowSize(100, 30)).m
		assert.Contains(t, view(wide), strings.Split(strings.Join(wide.boxOf(wide.dlg.(editsQuestion).back), "\n"), "\n")[0], name)

		back := press(t, m, "esc")
		assert.NotContains(t, view(back), "Unsaved changes", name)
		assert.Contains(t, view(back), behind, name)
	}
}

func TestGoldenUnsavedOverSettings(t *testing.T) {
	teatest.RequireEqualOutput(t, []byte(view(press(t, changedSettings(t, sampleFake(), 80, 24), "esc"))))
}
