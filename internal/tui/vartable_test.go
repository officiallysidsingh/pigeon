package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// varEditors are the two places a table of variables is edited: the
// editor of the environment staging, and the settings of a collection,
// each with the focus on the first row, and how to read the table and
// what is being edited back.
func varEditors(t *testing.T) map[string]struct {
	m     Model
	table func(Model) varTable
	edit  func(Model) lineEdit
} {
	t.Helper()
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthNone},
		Variables: stagingFake().envs[0].Variables}
	return map[string]struct {
		m     Model
		table func(Model) varTable
		edit  func(Model) lineEdit
	}{
		"environment": {press(t, editEnv(t, plain(t, stagingFake()), 1), "down"),
			func(m Model) varTable { return m.dlg.(envEditor).table },
			func(m Model) lineEdit { return m.dlg.(envEditor).edit }},
		"settings": {press(t, openSettings(t, plain(t, f), "orders-api"), "down", "down"),
			func(m Model) varTable { return m.dlg.(settingsDialog).table },
			func(m Model) lineEdit { return m.dlg.(settingsDialog).edit }},
	}
}

// varCellFooter is the hints while a cell of a table of variables is edited.
var varCellFooter = []string{"enter done", "tab next", "esc cancel", "ctrl+s save"}

func TestTabCommitsAndEditsTheNextVariableCell(t *testing.T) {
	for name, tt := range varEditors(t) {
		m := press(t, tt.m, "enter")
		assert.Equal(t, varCellFooter, m.footerHints(), name)
		m = press(t, typeText(t, m, "_v2"), "tab")
		require.True(t, tt.edit(m).on, name)
		assert.Equal(t, "base_url_v2", tt.table(m).vars[0].Name, "%s: the name is kept", name)
		assert.Equal(t, [2]int{0, 1}, [2]int{tt.table(m).row, tt.table(m).col}, name)
		assert.Equal(t, "https://staging.test", tt.edit(m).f.Value(), name)
		assert.Equal(t, varCellFooter, m.footerHints(), name)

		// on to the next row; its secret value is typed hidden
		m = press(t, typeText(t, m, "/v2"), "tab")
		assert.Equal(t, "https://staging.test/v2", tt.table(m).vars[0].Value, name)
		assert.Equal(t, [2]int{1, 0}, [2]int{tt.table(m).row, tt.table(m).col}, name)
		m = press(t, m, "tab")
		assert.Equal(t, [2]int{1, 1}, [2]int{tt.table(m).row, tt.table(m).col}, name)
		assert.NotContains(t, dialogText(m), "s3cr3t-token", name)
		assert.Contains(t, dialogText(m), "••••••••••••", name)

		// esc gives up only the cell being edited
		m = press(t, typeText(t, m, "x"), "esc")
		assert.False(t, tt.edit(m).on, name)
		assert.Equal(t, "s3cr3t-token", tt.table(m).vars[1].Value, name)
		assert.Equal(t, "base_url_v2", tt.table(m).vars[0].Name, name)
	}
}

func TestTabOnTheLastVariableCellAddsARow(t *testing.T) {
	for name, tt := range varEditors(t) {
		m := press(t, tt.m, "down", "right", "enter", "tab")
		require.True(t, tt.edit(m).on, name)
		require.Len(t, tt.table(m).vars, 3, name)
		assert.Equal(t, [2]int{2, 0}, [2]int{tt.table(m).row, tt.table(m).col}, "%s: the name of the new row", name)
		assert.Equal(t, core.Variable{}, tt.table(m).vars[2], name)

		// left empty, tab goes to its value and from there ends the
		// editing and drops the row
		m = press(t, m, "tab")
		assert.Equal(t, [2]int{2, 1}, [2]int{tt.table(m).row, tt.table(m).col}, name)
		m = press(t, m, "tab")
		assert.False(t, tt.edit(m).on, name)
		assert.Len(t, tt.table(m).vars, 2, name)
		assert.Equal(t, 1, tt.table(m).row, name)
		assert.Empty(t, m.message, name)

		// esc and enter drop a new row left empty too, wherever in it
		for _, keys := range [][]string{{"esc"}, {"enter"}, {"tab", "esc"}, {"tab", "enter"}, {"shift+tab"}} {
			got := press(t, press(t, m, "enter", "tab"), keys...)
			assert.Len(t, tt.table(got).vars, 2, "%s %v", name, keys)
			assert.Equal(t, 1, tt.table(got).row, "%s %v", name, keys)
		}
		// and the row that a adds
		got := press(t, m, "a", "esc")
		assert.Len(t, tt.table(got).vars, 2, name)
		assert.False(t, tt.edit(got).on, name)

		// a row with a name, or only a value, stays
		got = press(t, typeText(t, press(t, m, "enter", "tab"), "n"), "tab", "esc")
		assert.Equal(t, core.Variable{Name: "n"}, tt.table(got).vars[2], name)
		got = press(t, typeText(t, press(t, m, "enter", "tab", "tab"), "v"), "tab")
		require.Len(t, tt.table(got).vars, 4, name)
		assert.Equal(t, core.Variable{Value: "v"}, tt.table(got).vars[2], name)

		// ctrl+s on a new row left empty saves without it
		got = press(t, m, "enter", "tab", "ctrl+s")
		assert.Nil(t, got.dlg, name)
	}
}

func TestTabPastANewVariableInTheMiddle(t *testing.T) {
	// a row added between two others and left empty is dropped when tab
	// leaves it; the editing goes on in the row that was below it
	for name, tt := range varEditors(t) {
		m := press(t, tt.m, "a", "tab", "tab")
		require.True(t, tt.edit(m).on, name)
		assert.Len(t, tt.table(m).vars, 2, name)
		assert.Equal(t, [2]int{1, 0}, [2]int{tt.table(m).row, tt.table(m).col}, name)
		assert.Equal(t, "token", tt.edit(m).f.Value(), name)

		// named, it stays
		m = press(t, typeText(t, press(t, tt.m, "a"), "n"), "tab", "tab")
		assert.Len(t, tt.table(m).vars, 3, name)
		assert.Equal(t, [2]int{2, 0}, [2]int{tt.table(m).row, tt.table(m).col}, name)
	}
}

func TestShiftTabGoesBackInVariables(t *testing.T) {
	for name, tt := range varEditors(t) {
		m := press(t, tt.m, "down", "enter")
		m = press(t, typeText(t, m, "2"), "shift+tab")
		require.True(t, tt.edit(m).on, name)
		assert.Equal(t, "token2", tt.table(m).vars[1].Name, name)
		assert.Equal(t, [2]int{0, 1}, [2]int{tt.table(m).row, tt.table(m).col}, "%s: to the value of the row above", name)
		m = press(t, m, "shift+tab")
		assert.Equal(t, [2]int{0, 0}, [2]int{tt.table(m).row, tt.table(m).col}, name)

		// on the first cell it stays, the text typed still there
		m = press(t, typeText(t, m, "x"), "shift+tab")
		require.True(t, tt.edit(m).on, name)
		assert.Equal(t, [2]int{0, 0}, [2]int{tt.table(m).row, tt.table(m).col}, name)
		assert.Equal(t, "base_urlx", tt.edit(m).f.Value(), name)
		assert.Len(t, tt.table(m).vars, 2, name)
	}
}

func TestTabInAFieldThatIsNotACell(t *testing.T) {
	// the environment's name, and an auth field of the settings
	m := press(t, editEnv(t, plain(t, stagingFake()), 1), "enter")
	f := sampleFake()
	f.collections["orders-api"] = core.Collection{Name: "orders-api", Auth: core.Auth{Type: core.AuthBearer, Token: "t0"},
		Variables: []core.Variable{{Name: "id"}}}
	s := press(t, openSettings(t, plain(t, f), "orders-api"), "down", "down", "enter")
	for name, m := range map[string]Model{"environment": m, "settings": s} {
		assert.Equal(t, []string{"enter done", "esc cancel", "ctrl+s save"}, m.footerHints(), name)
		for _, k := range []string{"tab", "shift+tab"} {
			next, cmd := m.Update(keyMsg(k))
			assert.Nil(t, cmd, "%s %s", name, k)
			assert.Equal(t, view(m), view(next.(Model)), "%s %s", name, k)
		}
	}
}

// TestVariableCellHintsAct presses every key hinted while a cell of a
// table of variables is edited, and shift+tab: each does something.
func TestVariableCellHintsAct(t *testing.T) {
	for name, tt := range varEditors(t) {
		m := typeText(t, press(t, tt.m, "down", "enter"), "x")
		for _, hint := range append(m.footerHints(), "shift+tab back") {
			k, _ := SplitHint(hint)
			next, cmd := m.Update(keyMsg(k))
			assert.True(t, cmd != nil || view(next.(Model)) != view(m), "%s: %q does nothing", name, hint)
		}
	}
}

func TestShiftTabOutOfANewLastVariable(t *testing.T) {
	// back out of a row just added below the last: to the value above it
	for name, tt := range varEditors(t) {
		for _, keys := range [][]string{{"down", "right", "enter", "tab", "shift+tab"}, {"down", "a", "shift+tab"}} {
			first := tt.table(tt.m).vars[0]
			m := press(t, tt.m, keys...)
			require.True(t, tt.edit(m).on, "%s %v", name, keys)
			require.Len(t, tt.table(m).vars, 2, "%s %v", name, keys)
			assert.Equal(t, [2]int{1, 1}, [2]int{tt.table(m).row, tt.table(m).col}, "%s %v", name, keys)
			m = press(t, typeText(t, m, "Z"), "enter")
			assert.Equal(t, "s3cr3t-tokenZ", tt.table(m).vars[1].Value, "%s %v", name, keys)
			assert.Equal(t, first, tt.table(m).vars[0], "%s %v", name, keys)
		}
	}
}
