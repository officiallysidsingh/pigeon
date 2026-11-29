package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

// keyMsg turns a key name as Keys writes it into the message a terminal
// would produce.
func keyMsg(k string) tea.KeyPressMsg {
	special := map[string]tea.KeyPressMsg{
		"enter":     {Code: tea.KeyEnter},
		"esc":       {Code: tea.KeyEscape},
		"tab":       {Code: tea.KeyTab},
		"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
		"up":        {Code: tea.KeyUp},
		"down":      {Code: tea.KeyDown},
		"left":      {Code: tea.KeyLeft},
		"right":     {Code: tea.KeyRight},
		"backspace": {Code: tea.KeyBackspace},
		"space":     {Code: tea.KeySpace, Text: " "},
		"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
		"ctrl+s":    {Code: 's', Mod: tea.ModCtrl},
		"home":      {Code: tea.KeyHome},
		"pgdown":    {Code: tea.KeyPgDown},
		"f1":        {Code: tea.KeyF1},
	}
	if m, ok := special[k]; ok {
		return m
	}
	r := []rune(k)
	return tea.KeyPressMsg{Code: r[0], Text: k}
}

// result is a model after some input, with the commands it asked for run
// to completion.
type result struct {
	m    Model
	quit bool
}

// settle runs cmd and every command that follows from it, feeding each
// message back into the model, and reports whether the program would quit.
func settle(t *testing.T, m Model, cmd tea.Cmd) result {
	t.Helper()
	queue := []tea.Cmd{cmd}
	res := result{m: m}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case tea.QuitMsg:
			res.quit = true
		default:
			next, nc := res.m.Update(msg)
			res.m = next.(Model)
			queue = append(queue, nc)
		}
	}
	return res
}

// send delivers msg and settles what follows.
func send(t *testing.T, m Model, msg tea.Msg) result {
	t.Helper()
	next, cmd := m.Update(msg)
	return settle(t, next.(Model), cmd)
}

// press types each key in turn. It fails the test if a key quits.
func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		res := send(t, m, keyMsg(k))
		require.False(t, res.quit, "key %q quit", k)
		m = res.m
	}
	return m
}

// start makes a model for o, runs its Init and gives it a window.
func start(t *testing.T, o Options, w, h int) Model {
	t.Helper()
	m := New(o)
	m = settle(t, m, m.Init()).m
	return send(t, m, tea.WindowSizeMsg{Width: w, Height: h}).m
}

// plain starts a NoColor model on b at 100×30.
func plain(t *testing.T, b Backend) Model {
	t.Helper()
	return start(t, Options{Backend: b, NoColor: true}, 100, 30)
}

func view(m Model) string { return m.View().Content }

// lines splits the view into rows.
func lines(m Model) []string { return strings.Split(view(m), "\n") }

// footer is the bottom row of the view.
func footer(m Model) string {
	l := lines(m)
	return l[len(l)-1]
}

// typeText types s one character at a time.
func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m = press(t, m, string(r))
	}
	return m
}
