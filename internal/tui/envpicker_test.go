package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// withEnvs adds environments called names, each with no variables, to f.
func withEnvs(f *fakeBackend, names ...string) *fakeBackend {
	for _, n := range names {
		f.envs = append(f.envs, core.Environment{Name: n})
	}
	return f
}

// header is the top row of the view.
func header(m Model) string { return lines(m)[0] }

// dialogText is the open dialog's box, as drawn.
func dialogText(m Model) string { return strings.Join(m.dialogBox(), "\n") }

func TestHeaderShowsEnvironment(t *testing.T) {
	f := withEnvs(sampleFake(), "local", "staging")
	m := plain(t, f)
	assert.True(t, strings.HasSuffix(header(m), " env: none (ctrl+e)  ? help "), header(m))
	f.cfg.Environment = "staging"
	m = plain(t, f)
	assert.True(t, strings.HasSuffix(header(m), " env: staging (ctrl+e)  ? help "), header(m))
}

func TestStoredEnvironmentMissingFallsBackToNone(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	f.cfg = store.Config{Environment: "gone", HistoryDays: 30}
	m := plain(t, f)
	assert.Contains(t, header(m), "env: none")
	assert.Empty(t, m.env)
	assert.NotContains(t, f.calls, "SaveConfig", "the config is not rewritten until the user picks one")
	assert.Equal(t, "gone", f.cfg.Environment)

	f.fail["Environments"] = errors.New("environments: \x1b[31mbroken")
	f.cfg.Environment = "local"
	m = plain(t, f)
	assert.Contains(t, header(m), "env: none", "environments that cannot be listed: none")
	assert.Contains(t, footer(m), `environments: \x1b[31mbroken`)
}

func TestPickerSelectPersists(t *testing.T) {
	f := withEnvs(sampleFake(), "local", "staging")
	f.cfg = store.Config{Environment: "local", HistoryDays: 12}
	m := press(t, plain(t, f), "ctrl+e")
	require.IsType(t, envPicker{}, m.dlg)
	box := dialogText(m)
	assert.Contains(t, box, "Environment")
	assert.Contains(t, box, "   none")
	assert.Contains(t, box, " > local ✓")
	assert.Contains(t, box, "   staging")
	assert.Less(t, strings.Index(box, "none"), strings.Index(box, "local"))
	assert.Less(t, strings.Index(box, "local"), strings.Index(box, "staging"))
	assert.Equal(t, dialogHints("env-picker"), m.footerHints())

	m = press(t, m, "down")
	assert.Contains(t, dialogText(m), " > staging")
	next, cmd := m.Update(keyMsg("enter"))
	m = next.(Model)
	assert.Nil(t, m.dlg)
	assert.Contains(t, header(m), "env: local (ctrl+e)", "the header changes once the choice is written")
	m = settle(t, m, cmd).m
	assert.Contains(t, header(m), "env: staging (ctrl+e)")
	assert.Equal(t, store.Config{Environment: "staging", HistoryDays: 12}, f.cfg, "the rest of the config is kept")

	m = press(t, m, "ctrl+e", "up", "up", "enter")
	assert.Contains(t, header(m), "env: none")
	assert.Empty(t, f.cfg.Environment)
}

func TestPickerFilters(t *testing.T) {
	f := withEnvs(sampleFake(), "local", "staging", "Stage EU")
	m := press(t, plain(t, f), "ctrl+e")
	m = typeText(t, m, "STA")
	box := dialogText(m)
	assert.NotContains(t, box, "none")
	assert.NotContains(t, box, "local")
	assert.Contains(t, box, " > staging")
	m = send(t, m, tea.PasteMsg{Content: "ge"}).m
	assert.Contains(t, dialogText(m), " > Stage EU")
	m = press(t, m, "up", "enter")
	assert.Equal(t, "Stage EU", m.env)

	m = press(t, m, "ctrl+e")
	m = typeText(t, m, "zzz")
	assert.Contains(t, dialogText(m), "No environments match.")
	m = press(t, m, "enter")
	assert.IsType(t, envPicker{}, m.dlg, "nothing to select")
	m = press(t, m, "esc")
	assert.Nil(t, m.dlg)
	assert.Equal(t, "Stage EU", m.env)
}

func TestPickerShowsWhatIsHappening(t *testing.T) {
	f := sampleFake()
	m := plain(t, f)
	next, cmd := m.Update(keyMsg("ctrl+e"))
	m = next.(Model)
	assert.Contains(t, dialogText(m), "Loading…")
	assert.Equal(t, dialogHints("env-picker-busy"), m.footerHints())
	m = press(t, m, "enter")
	assert.IsType(t, envPicker{}, m.dlg, "nothing to select while loading")
	m = settle(t, m, cmd).m
	assert.Contains(t, dialogText(m), " > none", "no environments: none only")

	f.fail["Environments"] = errors.New("environments: \x1b[2Jgone")
	m = press(t, plain(t, f), "ctrl+e")
	assert.Contains(t, dialogText(m), `environments: \x1b[2Jgone`)
	m = press(t, m, "esc")
	assert.Nil(t, m.dlg)
}

func TestPickerResultForAnotherPickerIgnored(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	m := plain(t, f)
	next, stale := m.Update(keyMsg("ctrl+e"))
	m = press(t, next.(Model), "esc", "ctrl+e")
	m = settle(t, m, stale).m
	assert.Contains(t, dialogText(m), "local", "the open picker has its own list")
	m = press(t, m, "esc")
	m = settle(t, m, stale).m
	assert.Nil(t, m.dlg)
}

func TestPickerChoiceFailureKeepsEnvironment(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	f.fail["SaveConfig"] = errors.New("config.yaml: read-only")
	m := press(t, plain(t, f), "ctrl+e", "down", "enter")
	assert.Contains(t, header(m), "env: none")
	assert.Contains(t, footer(m), "config.yaml: read-only")

	f.fail = map[string]error{"Config": errors.New("config.yaml: bad")}
	f.calls = nil
	m = press(t, m, "ctrl+e", "down", "enter")
	assert.Contains(t, header(m), "env: none")
	assert.Contains(t, footer(m), "config.yaml: bad")
	assert.NotContains(t, f.calls, "SaveConfig")
}

func TestPickerChoiceWaitsForTheOneInFlight(t *testing.T) {
	f := withEnvs(sampleFake(), "local", "staging")
	m := plain(t, f)
	next, first := m.Update(keyMsg("ctrl+e"))
	m = settle(t, next.(Model), first).m
	next, first = press(t, m, "down").Update(keyMsg("enter"))
	m = press(t, next.(Model), "ctrl+e", "down", "down", "enter")
	assert.IsType(t, envPicker{}, m.dlg, "a second choice waits while the first is written")
	assert.Empty(t, m.env)
	m = settle(t, m, first).m
	assert.Equal(t, "local", m.env)
	m = press(t, m, "enter")
	assert.Equal(t, "staging", m.env, "then it can be made")
}

func TestPickerOpensWhileEditingButNotOverADialog(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	m := press(t, jsonBody(t, f), "enter")
	require.True(t, m.editing())
	m = press(t, m, "ctrl+e")
	require.IsType(t, envPicker{}, m.dlg)
	m = press(t, m, "down", "enter")
	assert.Equal(t, "local", m.env)
	assert.True(t, m.editing(), "the body is still being edited")

	m = press(t, m, "esc", "tab", "tab", "m")
	require.IsType(t, moveDialog{}, m.dlg)
	m = press(t, m, "ctrl+e")
	assert.IsType(t, moveDialog{}, m.dlg, "ctrl+e is not a command under another dialog")
}

func TestEnvironmentChangeWhileSendingAffectsNextSend(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	gate := make(chan struct{})
	f.sendHook = func(_ context.Context) (core.Result, error) { <-gate; return created(), nil }
	m := openREST(t, f, "orders-api/list-orders")
	next, sending := m.Update(keyMsg("ctrl+s"))
	m = press(t, next.(Model), "ctrl+e", "down", "enter")
	assert.Equal(t, "local", m.env, "allowed while a send runs")
	close(gate)
	m, _ = until(t, m, sending, func(m Model) bool { return m.resp.shown })
	f.sendHook = nil
	f.result = created()
	m = press(t, m, "ctrl+s")
	assert.Equal(t, []string{"Send orders-api/list-orders ", "Send orders-api/list-orders local"},
		slices.DeleteFunc(slices.Clone(f.calls), func(c string) bool { return !strings.HasPrefix(c, "Send ") }))
}

func TestPickerFitsTheWindow(t *testing.T) {
	m := press(t, plain(t, withEnvs(sampleFake(), "local")), "ctrl+e")
	m = typeText(t, m, "loc")
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24}).m
	assert.Equal(t, m.envFilterWidth(), m.dlg.(envPicker).filter.width)
	assert.Contains(t, dialogText(m), "/loc")
	assert.NotNil(t, m.View().Cursor, "the cursor is in the filter")
}

func TestPickerTypesQ(t *testing.T) {
	m := press(t, plain(t, withEnvs(sampleFake(), "qa")), "ctrl+e")
	res := send(t, m, keyMsg("q"))
	require.False(t, res.quit)
	assert.Contains(t, dialogText(res.m), " > qa")
	small := send(t, res.m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
	assert.False(t, send(t, small, keyMsg("q")).quit, "q types into the filter, even in a window too small to show it")
}

func TestPickerMarksAndStartsOnTheActiveEntry(t *testing.T) {
	m := press(t, plain(t, withEnvs(sampleFake(), "local", "staging")), "ctrl+e")
	assert.Contains(t, dialogText(m), " > none ✓", "none is active")
	assert.NotContains(t, dialogText(m), "local ✓")

	f := withEnvs(sampleFake(), "local", "staging")
	f.cfg.Environment = "staging"
	m = press(t, plain(t, f), "ctrl+e")
	assert.Contains(t, dialogText(m), " > staging ✓", "it opens on the active one")
	assert.NotContains(t, dialogText(m), "none ✓", "none is not marked")
	m = press(t, m, "enter")
	assert.Equal(t, "staging", m.env)
}

func TestEnvPickerFooterAt80KeepsEscClose(t *testing.T) {
	m := press(t, start(t, Options{Backend: withEnvs(sampleFake(), "local", "staging"), NoColor: true}, 80, 24), "ctrl+e")
	require.Equal(t, "env-picker", m.dlg.context())
	assert.True(t, strings.HasSuffix(strings.TrimRight(footer(m), " "), "esc close"), footer(m))
	assert.Contains(t, footer(m), "ctrl+t edit")
	assert.NotContains(t, footer(m), "ctrl+d delete", "the one before the last goes")
	assert.Contains(t, dialogText(m), "ctrl+d delete", "the dialog lists every key")
}
