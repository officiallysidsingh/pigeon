package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFooterShowsKeysForTheContext(t *testing.T) {
	base := selectRef(t, plain(t, sampleFake()), "orders-api/list-orders")
	for _, tt := range []struct {
		keys []string
		want string
	}{
		{[]string{"/"}, " type to filter  enter keep  esc clear"},
		{[]string{"N"}, " enter confirm  esc cancel"},
		{[]string{"r"}, " enter confirm  esc cancel"},
		{[]string{"n"}, " ←/→ or r/g choose  enter confirm  esc cancel"},
		{[]string{"n", "enter"}, " enter confirm  esc cancel"},
		{[]string{"m"}, " ↑/↓ choose  enter move  esc cancel"},
		{[]string{"d"}, " y delete  n cancel"},
		{[]string{"?"}, " ↑/↓ scroll  esc, q or ? close"},
	} {
		m := press(t, base, tt.keys...)
		assert.Equal(t, tt.want, trimRight(footer(m)), "%v", tt.keys)
		assert.NotContains(t, footer(m), "n new", "%v", tt.keys)

		// a message still comes first
		m = send(t, m, errMsg{err: errors.New("boom")}).m
		assert.Equal(t, " boom", trimRight(footer(m)), "%v", tt.keys)
	}
	assert.Contains(t, footer(press(t, base, "/", "enter")), "n new")
}

func trimRight(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	return s
}

func TestDialogHintsTable(t *testing.T) {
	seen := map[string]bool{}
	for _, h := range DialogHints {
		assert.False(t, seen[h.Context], h.Context)
		seen[h.Context] = true
		assert.NotEmpty(t, h.Hints, h.Context)
		assert.Equal(t, h.Hints, dialogHints(h.Context))
	}
	for _, c := range []string{"filter", "name", "kind", "move", "delete", "help"} {
		assert.True(t, seen[c], c)
	}
	assert.Nil(t, dialogHints("nowhere"))
}
