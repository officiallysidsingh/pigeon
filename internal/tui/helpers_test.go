package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"
)

// keyMsg turns a key name as Keys writes it into the message a terminal
// would produce.
func keyMsg(k string) tea.KeyPressMsg {
	special := map[string]tea.KeyPressMsg{
		"enter":      {Code: tea.KeyEnter},
		"esc":        {Code: tea.KeyEscape},
		"tab":        {Code: tea.KeyTab},
		"shift+tab":  {Code: tea.KeyTab, Mod: tea.ModShift},
		"shift+up":   {Code: tea.KeyUp, Mod: tea.ModShift},
		"shift+down": {Code: tea.KeyDown, Mod: tea.ModShift},
		"up":         {Code: tea.KeyUp},
		"down":       {Code: tea.KeyDown},
		"left":       {Code: tea.KeyLeft},
		"right":      {Code: tea.KeyRight},
		"backspace":  {Code: tea.KeyBackspace},
		"space":      {Code: tea.KeySpace, Text: " "},
		"ctrl+c":     {Code: 'c', Mod: tea.ModCtrl},
		"ctrl+s":     {Code: 's', Mod: tea.ModCtrl},
		"home":       {Code: tea.KeyHome},
		"end":        {Code: tea.KeyEnd},
		"delete":     {Code: tea.KeyDelete},
		"pgdown":     {Code: tea.KeyPgDown},
		"pgup":       {Code: tea.KeyPgUp},
		"f1":         {Code: tea.KeyF1},
	}
	if m, ok := special[k]; ok {
		return m
	}
	if mod, name, ok := strings.Cut(k, "+"); ok && len(k) > 1 {
		return modified(mod, name)
	}
	r := []rune(k)
	return tea.KeyPressMsg{Code: r[0], Text: k}
}

// modified is the message for a key name with ctrl+ or alt+ in front.
func modified(mod, name string) tea.KeyPressMsg {
	codes := map[string]rune{"left": tea.KeyLeft, "right": tea.KeyRight, "backspace": tea.KeyBackspace,
		"delete": tea.KeyDelete}
	m := tea.KeyPressMsg{Mod: map[string]tea.KeyMod{"ctrl": tea.ModCtrl, "alt": tea.ModAlt}[mod]}
	if c, ok := codes[name]; ok {
		m.Code = c
	} else {
		m.Code = []rune(name)[0]
	}
	return m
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

// noTick is a ticker that never ticks: tests deliver tickMsg themselves.
func noTick(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }

// start makes a model for o, runs its Init and gives it a window. Its
// clock does not tick, and with no Clipboard in o it copies nowhere: a
// test never writes the real clipboard.
func start(t *testing.T, o Options, w, h int) Model {
	t.Helper()
	if o.Clipboard == nil {
		o.Clipboard = func(string) error { return nil }
	}
	m := New(o)
	m.every = noTick
	m.zone = time.UTC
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

func TestKeyMsgNames(t *testing.T) {
	for _, k := range append(candidateKeys(), "end", "delete", "ctrl+a", "ctrl+e", "ctrl+w", "ctrl+u", "ctrl+k",
		"alt+left", "ctrl+left", "alt+backspace", "ctrl+delete", "alt+b") {
		require.Equal(t, k, keyMsg(k).String())
	}
}
