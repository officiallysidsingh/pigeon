package tui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// openSettings opens the settings of the container at ref.
func openSettings(t *testing.T, m Model, ref store.Ref) Model {
	t.Helper()
	m = press(t, selectRef(t, m, ref), "e")
	require.IsType(t, settingsDialog{}, m.dlg, footer(m))
	return m
}

func TestCollectionSettingsSaveAuthAndVariables(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "Orders.",
		Auth: core.Auth{Type: core.AuthInherit}, Variables: []core.Variable{{Name: "id", Value: "1"}}}
	m := openSettings(t, plain(t, f), "orders-api")
	box := dialogText(m)
	assert.Contains(t, box, "Settings")
	assert.Contains(t, box, "orders-api")
	assert.Contains(t, box, "Orders.")
	assert.Contains(t, box, " Auth             none")
	assert.Contains(t, box, "id")

	// the auth: bearer, with a token typed masked
	m = press(t, m, "down", "right")
	assert.Contains(t, dialogText(m), "bearer")
	m = press(t, m, "down", "enter")
	m = typeText(t, m, "s3cret")
	assert.NotContains(t, dialogText(m), "s3cret")
	m = press(t, m, "enter")
	assert.Contains(t, dialogText(m), "••••••••")
	m = press(t, m, "v")
	assert.Contains(t, dialogText(m), "s3cret")
	m = press(t, m, "down")
	assert.NotContains(t, dialogText(m), "s3cret", "leaving the field hides it")

	// a secret variable
	m = press(t, m, "a")
	m = typeText(t, m, "key")
	m = press(t, m, "enter", "right", "enter")
	m = typeText(t, m, "k3y")
	m = press(t, m, "enter", "s")
	assert.NotContains(t, dialogText(m), "k3y")
	next, save := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	assert.Contains(t, dialogText(m), "Saving…")
	m = settle(t, m, save).m
	assert.Nil(t, m.dlg)
	assert.Contains(t, footer(m), `Saved the settings of "orders-api"`)
	assert.Equal(t, core.Collection{Name: "orders-api", Description: "Orders.",
		Auth:      core.Auth{Type: core.AuthBearer, Token: "s3cret"},
		Variables: []core.Variable{{Name: "id", Value: "1"}, {Name: "key", Value: "k3y", Secret: true}}}, f.collections["orders-api"])
	assert.NotContains(t, footer(m), "s3cret")
}

func TestFolderSettingsSaveAuth(t *testing.T) {
	f := sampleFake()
	f.sources["orders-api/v1"] = store.AuthSource{Kind: "collection", Name: "orders-api", Type: core.AuthBearer}
	m := openSettings(t, plain(t, f), "orders-api/v1")
	box := dialogText(m)
	assert.Contains(t, box, "v1")
	assert.Contains(t, box, `inherits bearer auth from collection "orders-api"`)
	assert.NotContains(t, box, "Variables", "a folder has none")
	m = press(t, m, "down", "right", "right", "right")
	assert.Contains(t, dialogText(m), "basic")
	m = press(t, m, "down", "enter")
	m = typeText(t, m, "ann")
	m = press(t, m, "enter", "down", "enter")
	m = typeText(t, m, "pw")
	m = press(t, m, "ctrl+s")
	assert.Nil(t, m.dlg)
	assert.Equal(t, core.Folder{Name: "v1", Auth: core.Auth{Type: core.AuthBasic, Username: "ann", Password: "pw"}},
		f.folders["orders-api/v1"])
	assert.Contains(t, f.calls, "SaveFolder orders-api/v1")
}

func TestSettingsAreForContainers(t *testing.T) {
	m := press(t, selectRef(t, plain(t, sampleFake()), listOrders), "e")
	assert.Nil(t, m.dlg)
	assert.Contains(t, footer(m), "Settings are for collections and folders")
	assert.Nil(t, press(t, plain(t, newFake()), "e").dlg, "nothing selected")
}

func TestSettingsLoadAndSaveFailures(t *testing.T) {
	f := sampleFake()
	f.fail["LoadCollection"] = errors.New("collection.yaml: \x1b[31mbroken")
	m := plain(t, f)
	next, load := selectRef(t, m, "orders-api").Update(keyMsg("e"))
	m = next.(Model)
	assert.Contains(t, dialogText(m), "Loading…")
	assert.Equal(t, dialogHints("settings-busy"), m.footerHints())
	m = settle(t, m, load).m
	assert.Contains(t, dialogText(m), `collection.yaml: \x1b[31mbroken`)
	m = press(t, m, "ctrl+s", "down", "esc")
	assert.Nil(t, m.dlg, "a failed load has nothing to edit")
	delete(f.fail, "LoadCollection")

	f.fail["SaveCollection"] = errors.New("disk full")
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "down", "right", "ctrl+s")
	require.IsType(t, settingsDialog{}, m.dlg)
	assert.Contains(t, dialogText(m), "disk full")

	f.fail["AuthSource"] = errors.New("folder.yaml: bad")
	m = press(t, m, "esc", "d")
	m = openSettings(t, m, "orders-api/v1")
	assert.Contains(t, dialogText(m), "folder.yaml: bad")
}

func TestSettingsVariablesChecked(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthInherit},
		Variables: []core.Variable{{Name: "id", Value: "1"}}}
	m := openSettings(t, plain(t, f), "orders-api")
	m = press(t, m, "down", "down", "a")
	m = typeText(t, m, "id")
	m = press(t, m, "enter", "up", "up", "ctrl+s")
	assert.Contains(t, dialogText(m), `two variables are called "id"`)
	assert.Equal(t, 1, m.dlg.(settingsDialog).table.row)
	assert.NotContains(t, f.calls, "SaveCollection orders-api")
	m = press(t, m, "x", "x", "x", "a", "esc", "esc")
	require.IsType(t, editsQuestion{}, m.dlg)
	assert.Contains(t, dialogText(m), `Save changes to the settings of "orders-api"?`)
	m = press(t, m, "esc")
	assert.IsType(t, settingsDialog{}, m.dlg)
	m = press(t, m, "esc", "d")
	assert.Nil(t, m.dlg)
	assert.Len(t, f.collections["orders-api"].Variables, 1)
}

func TestSettingsDescriptionEditedInPlace(t *testing.T) {
	f := sampleFake()
	m := openSettings(t, plain(t, f), "orders-api")
	assert.Contains(t, dialogText(m), "No description. Press enter to write one.")
	m = press(t, m, "enter")
	assert.Equal(t, dialogHints("settings-text"), m.footerHints())
	m = typeText(t, m, "# Orders")
	m = press(t, m, "enter")
	m = typeText(t, m, "Line two")
	m = send(t, m, tea.PasteMsg{Content: "\nPasted"}).m
	assert.NotNil(t, m.View().Cursor)
	m = press(t, m, "esc")
	assert.Equal(t, "# Orders\nLine two\nPasted", m.dlg.(settingsDialog).desc)
	assert.Contains(t, dialogText(m), "Orders")
	m = press(t, m, "ctrl+s")
	assert.Equal(t, "# Orders\nLine two\nPasted", f.collections["orders-api"].Description)

	// text the area would change is edited outside
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "a\tb", Auth: core.Auth{Type: core.AuthInherit}}
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "enter")
	assert.Contains(t, footer(m), "ctrl+o")
	assert.False(t, m.dlg.(settingsDialog).typing())
}

func TestSettingsDescriptionInExternalEditor(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "hello", Auth: core.Auth{Type: core.AuthInherit}}
	report := filepath.Join(t.TempDir(), "report")
	m := start(t, Options{Backend: f, NoColor: true, Editor: helperEditor("upper", report)}, 100, 30)
	m.exec = runNow
	m.tempDir = t.TempDir()
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "ctrl+o")
	assert.Equal(t, "HELLO", m.dlg.(settingsDialog).desc)
	path, perm := reported(t, report)
	assert.True(t, strings.HasSuffix(path, ".md"), path)
	assert.Equal(t, "600", perm)
	m = press(t, m, "enter", "ctrl+o")
	assert.Equal(t, "HELLO", m.dlg.(settingsDialog).desc, "the area closes, keeping its text")

	// an editor that fails changes nothing, and a late result for a dialog that has gone is dropped
	m.editor = helperEditor("fail", report)
	m = press(t, m, "ctrl+o")
	assert.Contains(t, footer(m), "exit status 3")
	m = press(t, m, "down", "ctrl+o")
	assert.Equal(t, "HELLO", m.dlg.(settingsDialog).desc, "ctrl+o is for the description")
	m = send(t, m.closeDialog(), editedMsg{settings: m.dlg.(settingsDialog).gen, text: "late"}).m
	assert.Nil(t, m.dlg)
}

func TestSettingsSaveReloadsWhatDependsOnThem(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, "orders-api/v1/get-order")
	calls := func(prefix string) int {
		return len(slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return !strings.HasPrefix(c, prefix) }))
	}
	before := [3]int{calls("Tree"), calls("AuthSource orders-api/v1/get-order"), calls("Resolver")}
	m = press(t, m, "shift+tab")
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "down", "right", "ctrl+s")
	assert.Nil(t, m.dlg)
	assert.Equal(t, [3]int{before[0] + 1, before[1] + 1, before[2] + 1},
		[3]int{calls("Tree"), calls("AuthSource orders-api/v1/get-order"), calls("Resolver")})
}

func TestSettingsLayout(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthAPIKey, HeaderName: "X",
		HeaderValue: "{{key}}"}}
	m := openSettings(t, start(t, Options{Backend: f, NoColor: true}, 80, 24), "orders-api")
	assert.Len(t, m.dialogBox(), 22)
	assert.Contains(t, dialogText(m), "{{key}}", "a single reference is not masked")
	m = press(t, m, "down", "down", "enter")
	assert.NotNil(t, m.View().Cursor)
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}).m
	assert.Len(t, m.dialogBox(), 28)
	m = press(t, m, "esc", "down", "enter")
	assert.NotNil(t, m.View().Cursor, "the value")
	m = press(t, m, "esc", "down", "a")
	assert.NotNil(t, m.View().Cursor, "a new variable's name")
	m = press(t, m, "esc", "up", "up", "up", "up", "enter")
	assert.True(t, m.dlg.(settingsDialog).text.on)
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.NotNil(t, m.View().Cursor, "the description")
	m = typeText(t, m, "x")

	small := send(t, press(t, m, "esc", "esc"), tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.Contains(t, view(small), `Save changes to the settings of "orders-api"?`)
}

func TestSettingsWithoutColour(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "# T\n\n- a",
		Auth: core.Auth{Type: core.AuthBearer, Token: "t"}, Variables: []core.Variable{{Name: "s", Value: "v", Secret: true}}}
	base := selectRef(t, plain(t, f), "orders-api")
	for _, keys := range [][]string{{"e"}, {"e", "enter"}, {"e", "down", "down", "v"}, {"e", "down", "down", "enter"},
		{"e", "down", "down", "down", "right", "enter"}, {"e", "down", "right", "esc"}} {
		assert.NotContains(t, view(press(t, base, keys...)), "\x1b", "after %v", keys)
	}
}

func TestSettingsDetails(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthInherit},
		Variables: []core.Variable{{Name: "a", Value: "1"}}}
	m := plain(t, f)

	// results for a dialog that has gone are dropped
	next, load := selectRef(t, m, "orders-api").Update(keyMsg("e"))
	m = settle(t, next.(Model).closeDialog(), load).m
	assert.Nil(t, m.dlg)

	// space changes the auth type, and marks a row secret
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "up", "down", "space")
	assert.Equal(t, core.AuthBearer, m.dlg.(settingsDialog).auth.Type)
	m = press(t, m, "left")
	m = press(t, m, "down", "space", "down", "down")
	assert.True(t, m.dlg.(settingsDialog).table.vars[0].Secret)

	// a description saved while it is being edited; keys and pastes wait for the save
	m = press(t, m, "up", "up", "enter")
	m = typeText(t, m, "d")
	next, save := m.Update(keyMsg("ctrl+s"))
	m = next.(Model)
	m = send(t, press(t, m, "x", "esc"), tea.PasteMsg{Content: "p"}).m
	require.IsType(t, settingsDialog{}, m.dlg)
	assert.Equal(t, "d", m.dlg.(settingsDialog).desc)
	m = settle(t, m, save).m
	assert.Nil(t, m.dlg)
	assert.Equal(t, "d", f.collections["orders-api"].Description)

	// a save that fails after its dialog has gone says so in the footer
	f.fail["SaveCollection"] = errors.New("disk full")
	m = openSettings(t, m, "orders-api")
	next, save = m.Update(keyMsg("ctrl+s"))
	m = settle(t, next.(Model).closeDialog(), save).m
	assert.Contains(t, footer(m), "disk full")
	delete(f.fail, "SaveCollection")
	m = openSettings(t, m, "orders-api")
	next, save = m.Update(keyMsg("ctrl+s"))
	m = settle(t, next.(Model).closeDialog(), save).m
	assert.Contains(t, footer(m), `Saved the settings of "orders-api"`)

	// a rendering overtaken by another is dropped
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "enter")
	m = typeText(t, m, "first")
	next, first := m.Update(keyMsg("esc"))
	m = press(t, next.(Model), "enter", "end")
	m = typeText(t, m, " second")
	m = press(t, m, "esc")
	m = settle(t, m, first).m
	assert.Contains(t, dialogText(m), "firstd second")

	// a folder has no variables to add
	m = press(t, m, "esc", "d")
	m = openSettings(t, m, "orders-api/v1")
	m = press(t, m, "down", "down", "down", "a")
	assert.Equal(t, 1, m.dlg.(settingsDialog).focus, "the last stop")
	m = send(t, m, tea.PasteMsg{Content: "nothing is being edited"}).m
	assert.NotContains(t, dialogText(m), "nothing is being edited")
	m = press(t, m, "esc")
	assert.Nil(t, m.dlg)

	// enter on an empty table does nothing
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthNone}}
	m = openSettings(t, m, "orders-api")
	m = press(t, m, "down", "down", "enter")
	assert.False(t, m.dlg.(settingsDialog).typing())
	assert.False(t, editsQuestion{}.typing())
	assert.Nil(t, editsQuestion{}.caret())
}

func TestSettingsKeys(t *testing.T) {
	f := sampleFake()
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "line " + string(rune('a'+i%26))
	}
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: strings.Join(lines, "\n\n"),
		Auth: core.Auth{Type: core.AuthBearer}}
	m := openSettings(t, plain(t, f), "orders-api")
	assert.Contains(t, dialogText(m), "line a")
	m = press(t, m, "pgdown")
	scrolled := m.dlg.(settingsDialog).descV
	assert.Positive(t, scrolled.vp.YOffset(), "pgdown scrolls the description")
	m = press(t, m, "pgup")
	scrolled = m.dlg.(settingsDialog).descV
	assert.Zero(t, scrolled.vp.YOffset())
	m = press(t, m, "j", "enter")
	assert.Equal(t, core.AuthBasic, m.dlg.(settingsDialog).auth.Type, "enter changes the type")
	m = press(t, m, "left", "k")
	assert.Equal(t, core.AuthBearer, m.dlg.(settingsDialog).auth.Type)
	assert.Equal(t, 0, m.dlg.(settingsDialog).focus)
	m = press(t, m, "j", "j", "enter")
	m = send(t, m, tea.PasteMsg{Content: "pasted"}).m
	m = press(t, m, "enter")
	assert.Equal(t, "pasted", m.dlg.(settingsDialog).auth.Token)
}

// TestCollectionAuthOffersNone: nothing is above a collection, so its auth
// type offers none where a folder's offers inherit. A collection whose
// file says inherit is shown as none, and is not changed by that.
func TestCollectionAuthOffersNone(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthInherit}}
	m := press(t, openSettings(t, plain(t, f), "orders-api"), "down")
	assert.Contains(t, dialogText(m), ">Auth             ‹ none ›")
	assert.NotContains(t, dialogText(m), "inherit")
	assert.NotContains(t, dialogText(m), "a collection that inherits has no auth")
	var seen []string
	for i := range 5 {
		seen = append(seen, string(m.dlg.(settingsDialog).authType()))
		if i < 4 {
			m = press(t, m, "right")
		}
	}
	assert.Equal(t, []string{"none", "bearer", "basic", "api_key", "none"}, seen)
	assert.Equal(t, "api_key", string(press(t, m, "left").dlg.(settingsDialog).authType()), "left goes round too")
	assert.Equal(t, "bearer", string(press(t, m, "space").dlg.(settingsDialog).authType()))
	assert.Equal(t, "bearer", string(press(t, m, "enter").dlg.(settingsDialog).authType()))

	// round to none again nothing has changed: esc closes without asking,
	// and a save of something else leaves the file's inherit as it is
	assert.False(t, m.dlg.(settingsDialog).modified())
	assert.Nil(t, press(t, m, "esc").dlg)
	m = press(t, m, "up", "enter")
	m = typeText(t, m, "Orders.")
	m = press(t, m, "esc", "ctrl+s")
	require.Nil(t, m.dlg)
	assert.Equal(t, core.Collection{Name: "orders-api", Description: "Orders.", Auth: core.Auth{Type: core.AuthInherit}},
		f.collections["orders-api"])

	// a collection saved with none says none, and one set to none is saved so
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthBearer, Token: "t"}}
	m = press(t, openSettings(t, plain(t, f), "orders-api"), "down", "left")
	assert.Contains(t, dialogText(m), ">Auth             ‹ none ›")
	m = press(t, m, "ctrl+s")
	assert.Equal(t, core.AuthNone, f.collections["orders-api"].Auth.Type)
	assert.Contains(t, dialogText(press(t, openSettings(t, plain(t, f), "orders-api"), "down")), ">Auth             ‹ none ›")

	// a folder still offers inherit
	folder := press(t, openSettings(t, plain(t, f), "orders-api/v1"), "down")
	assert.Contains(t, dialogText(folder), ">Auth             ‹ inherit ›")
	assert.Equal(t, core.AuthInherit, press(t, folder, "right", "left").dlg.(settingsDialog).auth.Type)
}

func TestSettingsFooterFollowsTheRow(t *testing.T) {
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Description: "Orders.",
		Auth: core.Auth{Type: core.AuthBasic, Username: "u", Password: "p"}, Variables: []core.Variable{{Name: "id", Value: "1"}}}
	m := openSettings(t, plain(t, f), "orders-api")
	for _, want := range []string{"settings-description", "settings-type", "settings-field", "settings-secret", "settings-variable"} {
		assert.Equal(t, want, m.dlg.context())
		assert.Equal(t, dialogHints(want), m.footerHints(), want)
		for _, h := range dialogHints(want) {
			assert.Contains(t, dialogText(m), h, want)
		}
		m = press(t, m, "down")
	}
	top := openSettings(t, plain(t, f), "orders-api")
	assert.NotContains(t, footer(top), "a add", "on the description")
	assert.NotContains(t, dialogText(top), "x remove")
	assert.Contains(t, footer(top), "ctrl+o editor")
	assert.NotContains(t, footer(press(t, top, "down", "down")), "v reveal", "a field that is not secret")

	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthInherit}}
	empty := press(t, openSettings(t, plain(t, f), "orders-api"), "down", "down")
	assert.Equal(t, "settings-no-variables", empty.dlg.context())
	assert.Contains(t, footer(empty), "a add")
	assert.NotContains(t, footer(empty), "x remove")

	folder := openSettings(t, plain(t, f), "orders-api/v1")
	assert.Equal(t, "settings-description", folder.dlg.context())
	assert.Equal(t, "settings-type", press(t, folder, "down").dlg.context())

	// moving from row to row does not move the rows
	small := send(t, openSettings(t, plain(t, sampleFake()), "orders-api"), tea.WindowSizeMsg{Width: 80, Height: 24}).m
	rows := func(m Model) []int {
		var out []int
		for i, l := range m.dialogBox() {
			if strings.Contains(l, "Variables") || strings.Contains(l, "Auth  ") || strings.Contains(l, "Description") {
				out = append(out, i)
			}
		}
		return out
	}
	at := rows(small)
	require.Len(t, at, 3)
	for range 6 {
		small = press(t, small, "down")
		assert.Equal(t, at, rows(small), small.dlg.context())
		assert.Contains(t, footer(small), "esc close", small.dlg.context())
	}
}
