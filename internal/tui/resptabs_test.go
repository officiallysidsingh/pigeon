package tui

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// answeredTall is a plain interface with a response of two tabs whose body
// is longer than the pane, the response pane focused.
func answeredTall(t *testing.T) (Model, *fakeBackend) {
	t.Helper()
	f := sampleFake()
	f.result = restBody(numberedLines(100))
	f.result.REST.Headers = created().REST.Headers
	return sendPlain(t, f), f
}

func TestResponseTabBar(t *testing.T) {
	m, _ := answeredTall(t)
	require.True(t, hasTabs(m))
	require.False(t, onRespTabs(m))
	assert.Equal(t, " [Body]  Headers (1)", responsePane(m)[0])

	m = press(t, m, "up")
	require.True(t, onRespTabs(m))
	assert.Equal(t, ">[Body]  Headers (1)", responsePane(m)[0])
	m = press(t, m, "up", "k")
	assert.True(t, onRespTabs(m), "up stays")

	m = press(t, m, "right")
	assert.Equal(t, 1, m.resp.tab)
	assert.Equal(t, "> Body  [Headers (1)]", responsePane(m)[0])
	m = press(t, m, "right")
	assert.Equal(t, 0, m.resp.tab, "it wraps")
	m = press(t, m, "left")
	assert.Equal(t, 1, m.resp.tab)
	assert.True(t, onRespTabs(m))

	m = press(t, m, "left", "down")
	assert.False(t, onRespTabs(m))
	assert.Equal(t, " line 1", responsePane(m)[1], "down comes back to the body and does not scroll it")
	assert.Equal(t, " [Body]  Headers (1)", responsePane(m)[0])
	m = press(t, m, "up", "enter")
	assert.False(t, onRespTabs(m))
	assert.Equal(t, " line 1", responsePane(m)[1])

	// nothing is marked in a pane without the focus
	m = press(t, press(t, m, "up"), "tab")
	assert.Equal(t, " [Body]  Headers (1)", responsePane(m)[0])
}

func TestUpScrollsBeforeItReachesTheTabs(t *testing.T) {
	m, _ := answeredTall(t)
	m = press(t, m, "down", "down")
	require.Equal(t, " line 3", responsePane(m)[1])
	m = press(t, m, "up", "up")
	assert.Equal(t, " line 1", responsePane(m)[1])
	assert.False(t, onRespTabs(m))
	m = press(t, m, "up")
	assert.True(t, onRespTabs(m))
}

func TestResponseKeysStillActFromTheTabs(t *testing.T) {
	m, _ := answeredTall(t)
	m = press(t, m, "up")
	require.True(t, onRespTabs(m))
	assert.NotEqual(t, " line 1", responsePane(press(t, m, "pgdown"))[1], "a page down scrolls the body")
	assert.Equal(t, 1, press(t, m, "]").resp.tab)
	assert.True(t, onRespTabs(press(t, m, "]")), "and the focus stays on the tabs")
	assert.True(t, press(t, m, "/").resp.search.prompt)
	assert.True(t, press(t, m, "z").expanded)
	assert.True(t, onRespTabs(press(t, m, "z")))
}

func TestANewResponseLeavesTheTabs(t *testing.T) {
	m, f := answeredTall(t)
	m = press(t, m, "up")
	require.True(t, onRespTabs(m))

	again := press(t, m, "ctrl+s")
	assert.False(t, again.resp.onTabs, "a new response starts on its body")
	assert.Equal(t, " line 2", responsePane(press(t, again, "down"))[1], "and the arrows scroll it")

	f.result, f.sendErr = restBody("x"), errors.New("refused")
	failed := press(t, m, "ctrl+s")
	assert.False(t, onRespTabs(failed))
	assert.Equal(t, view(failed), view(press(t, failed, "up")), "a failure has no tabs to go to")
	f.sendErr = nil
}

func TestNoTabBarStopWithoutTabs(t *testing.T) {
	none := press(t, openREST(t, sampleFake(), "orders-api/create-order"), "tab")
	require.Equal(t, PaneResponse, none.focus)
	assert.False(t, onRespTabs(press(t, none, "up")), "no response")

	chat, _, _ := chatStream(t, "{}")
	stream := press(t, chat, "tab")
	require.False(t, hasTabs(stream))
	assert.False(t, onRespTabs(press(t, stream, "up")), "a stream with only its messages")
	assert.Equal(t, view(stream), view(press(t, stream, "up", "left", "right", "enter")))

	// a flag left on is not believed once the tabs are gone
	stream.resp.onTabs = true
	assert.False(t, onRespTabs(stream))
	assert.NotContains(t, footer(stream), "←/→ tabs")
}

func TestScrollingTheBodyLeavesTheTabs(t *testing.T) {
	for _, key := range []string{"pgdown", "G"} {
		m, _ := answeredTall(t)
		m = press(t, m, "up")
		require.True(t, onRespTabs(m))
		m = press(t, m, key)
		assert.False(t, onRespTabs(m), key)
		top := responsePane(m)[1]
		assert.NotEqual(t, top, responsePane(press(t, m, "up"))[1], "%s: up scrolls again", key)
	}
}
