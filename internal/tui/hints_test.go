package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// hintContext is one place the footer is shown in: how to get there, in a
// plain 100×30 window, and the hints it shows when there is room for all.
type hintContext struct {
	name  string
	build func(t *testing.T) Model
	want  string
}

// longBody is a response whose body does not fit the response pane.
func longBody() core.Result {
	res := created()
	res.REST.Body = []byte(`{"lines":[` + strings.Repeat("1,", 60) + `1]}`)
	return res
}

// sending is m after ctrl+s, with the send still running.
func sending(t *testing.T, m Model) Model {
	t.Helper()
	next, _ := m.Update(keyMsg("ctrl+s"))
	require.True(t, next.(Model).resp.sending)
	return next.(Model)
}

// hintContexts are the contexts the footer's hints are pinned in.
func hintContexts() []hintContext {
	rest := func(t *testing.T) Model { return openREST(t, sampleFake(), "orders-api/create-order") }
	grpc := func(t *testing.T) Model { return openREST(t, grpcFake(), notifyRef) }
	answered := func(t *testing.T) Model {
		f := sampleFake()
		f.result = longBody()
		return sendPlain(t, f)
	}
	const (
		tail     = "tab pane  ? help  q quit"
		reqTail  = "[ ] tabs  tab pane  ctrl+e env  ? help  q quit"
		sideHead = "enter open  n new  N folder  / filter  H history  "
		stream   = "ctrl+s send message  ctrl+d done sending  ctrl+x cancel  "
	)
	return []hintContext{
		{"sidebar, empty workspace", func(t *testing.T) Model { return plain(t, newFake()) },
			"N new collection  ? help  q quit"},
		{"sidebar, on a request", func(t *testing.T) Model { return selectRef(t, plain(t, sampleFake()), "orders-api/list-orders") },
			sideHead + tail + "  r rename  c duplicate  m move  d delete"},
		{"sidebar, on a folder", func(t *testing.T) Model { return selectRef(t, plain(t, sampleFake()), "orders-api/v1") },
			sideHead + "e settings  " + tail + "  r rename  m move  d delete"},
		{"sidebar, on a collection", func(t *testing.T) Model { return selectRef(t, plain(t, sampleFake()), "orders-api") },
			sideHead + "e settings  " + tail + "  r rename  d delete"},
		{"request, nothing open", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "tab") },
			"tab pane  ctrl+e env  ? help  q quit"},
		{"request, REST, plain row", rest, "ctrl+s send  enter edit  " + reqTail},
		{"request, REST, the body's text", func(t *testing.T) Model { return jsonBody(t, sampleFake()) },
			"ctrl+s send  enter edit  " + reqTail + "  ctrl+o editor"},
		{"request, an empty table", func(t *testing.T) Model { return press(t, rest(t), "]", "down", "down") },
			"ctrl+s send  a add  " + reqTail},
		{"request, on a table row", func(t *testing.T) Model { return press(t, rest(t), "]", "down", "down", "a") },
			"ctrl+s send  enter edit  a add  x remove  space on/off  " + reqTail},
		{"request, gRPC", grpc, "ctrl+s send  enter edit  ctrl+p method  ctrl+g template  " + reqTail},
		{"request, gRPC, on a table row", func(t *testing.T) Model { return press(t, grpc(t), "]", "down", "down", "a") },
			"ctrl+s send  enter edit  a add  x remove  space on/off  ctrl+p method  ctrl+g template  " + reqTail},
		{"request, a send in flight", func(t *testing.T) Model { return sending(t, rest(t)) },
			"ctrl+x cancel  enter edit  " + reqTail},
		{"sidebar, a send in flight", func(t *testing.T) Model { return press(t, sending(t, rest(t)), "shift+tab") },
			"ctrl+x cancel  " + sideHead + tail + "  r rename  c duplicate  m move  d delete"},
		{"response, a send in flight", func(t *testing.T) Model { return press(t, sending(t, rest(t)), "tab") },
			"ctrl+x cancel  z expand  " + tail},
		{"request, a stream open", func(t *testing.T) Model { m, _, _ := chatStream(t, "{}"); return m },
			stream + reqTail},
		{"request, a stream open, the message", func(t *testing.T) Model {
			m, _, _ := chatStream(t, "{}")
			return press(t, m, "down", "down")
		}, stream + "enter edit  " + reqTail + "  ctrl+o editor"},
		{"response, a stream open", func(t *testing.T) Model {
			m, _, _ := chatStream(t, "{}")
			return press(t, m, "tab")
		}, stream + "z expand  " + tail},
		{"response, a server stream open", func(t *testing.T) Model {
			m, _ := openStream(t, streamFake("Count", newFakeStream()))
			return m
		}, "ctrl+x cancel  z expand  " + tail},
		{"response", answered, "[ ] tabs  ↑/↓ scroll  g/G top/end  z expand  y copy  " + tail},
		{"response, zoomed", func(t *testing.T) Model { return press(t, answered(t), "z") },
			"[ ] tabs  ↑/↓ scroll  g/G top/end  z restore  y copy  " + tail},
		{"response, one that fits", func(t *testing.T) Model {
			f := sampleFake()
			f.result = created()
			return sendPlain(t, f)
		}, "[ ] tabs  z expand  y copy  " + tail},
		{"response, nothing yet", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "tab", "tab") },
			"z expand  " + tail},
		{"history list", func(t *testing.T) Model { return press(t, plain(t, historyFake()), "H") },
			"enter view  o reopen  / filter  H back  ? help  q quit"},
		{"history list, empty", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "H") },
			"/ filter  H back  ? help  q quit"},
		{"request, a history entry", func(t *testing.T) Model { return press(t, plain(t, historyFake()), "H", "enter", "tab") },
			reqTail},
	}
}

// TestFooterForEachContext pins the footer of every context, in a window
// wide enough for all of its hints.
func TestFooterForEachContext(t *testing.T) {
	for _, c := range hintContexts() {
		m := send(t, c.build(t), windowSize(200, 30)).m
		assert.Equal(t, " "+c.want, trimRight(footer(m)), c.name)
		assert.Equal(t, strings.Split(c.want, "  "), m.hints(), c.name)
	}
}

// TestFooterAt80KeepsThePrimaryActionAndHelp checks that a narrow window
// keeps the first hint of each context and the help key, whole, and that
// every hint it shows is whole and in the context's order.
func TestFooterAt80KeepsThePrimaryActionAndHelp(t *testing.T) {
	for _, c := range hintContexts() {
		for _, w := range []int{80, 100, 120} {
			m := send(t, c.build(t), windowSize(w, 24)).m
			all := m.hints()
			shown := strings.Split(strings.TrimSpace(footer(m)), "  ")
			require.LessOrEqual(t, displayWidth(trimRight(footer(m))), w, "%s at %d", c.name, w)
			assert.Equal(t, all[0], shown[0], "%s at %d: the first hint", c.name, w)
			assert.Contains(t, shown, "? help", "%s at %d", c.name, w)
			at := 0
			for _, h := range shown {
				i := indexFrom(all, h, at)
				require.GreaterOrEqual(t, i, 0, "%s at %d: %q is not a whole hint in order", c.name, w, h)
				at = i + 1
			}
		}
	}
}

// indexFrom is the index of s in list at or after from, or -1.
func indexFrom(list []string, s string, from int) int {
	for i := from; i < len(list); i++ {
		if list[i] == s {
			return i
		}
	}
	return -1
}

// hintKeys are the keys a hint names: those of a combined hint, or the one
// key before its text.
func hintKeys(t *testing.T, hint string) []string {
	t.Helper()
	combined := map[string][]string{"[ ]": {"[", "]"}, "↑/↓": {"up", "down"}, "g/G": {"g", "G"}}
	keys, _ := splitHint(hint)
	require.NotEmpty(t, keys, hint)
	if ks, ok := combined[keys]; ok {
		return ks
	}
	return []string{keys}
}

// TestEveryHintedKeyActsInItsContext presses every key the footer hints in
// every context: each changes what is drawn or starts a command. A hint
// that names two keys, such as g/G, passes when one of them acts, since
// which one does depends on where the view is scrolled to. No command is
// run: some would copy to the clipboard or start an editor. Cancelling a
// send changes nothing drawn until the send returns, so the send's cancel
// function is watched instead.
func TestEveryHintedKeyActsInItsContext(t *testing.T) {
	for _, c := range hintContexts() {
		m := send(t, c.build(t), windowSize(200, 30)).m
		cancelled := false
		if cancel := m.resp.cancel; m.resp.sending {
			m.resp.cancel = func() { cancelled = true; cancel() }
		}
		for _, hint := range m.hints() {
			acts := false
			for _, k := range hintKeys(t, hint) {
				action, bound := lookup(m.keyPane(), k)
				require.True(t, bound, "%s: %q hints %q, which Keys does not list", c.name, hint, k)
				assert.NotEmpty(t, action)
				next, cmd := m.Update(keyMsg(k))
				acts = acts || cmd != nil || cancelled || view(next.(Model)) != view(m)
			}
			assert.True(t, acts, "%s: %q does nothing", c.name, hint)
		}
	}
}

// TestHintsComeFromTheKeyTable checks that every hint is of a row of Keys
// that works in the pane, in the order of the rows' ranks, and that a row
// has a hint exactly when it has a rank.
func TestHintsComeFromTheKeyTable(t *testing.T) {
	for _, b := range Keys {
		assert.Equal(t, b.Rank > 0, b.Hint != "", "%v: a hint and a rank go together", b.Keys)
		if b.Rank == 0 {
			assert.Nil(t, b.When, "%v", b.Keys)
			assert.Nil(t, b.HintIn, "%v", b.Keys)
			assert.Empty(t, b.HintKeys, "%v", b.Keys)
			assert.False(t, b.Keep, "%v", b.Keys)
		}
	}
	for _, c := range hintContexts() {
		m := c.build(t)
		rank := 0
		for _, h := range m.paneHints() {
			assert.True(t, applies(h.b, m.keyPane()), "%s: %v", c.name, h.b.Keys)
			assert.GreaterOrEqual(t, h.b.Rank, rank, "%s: %v", c.name, h.b.Keys)
			rank = h.b.Rank
		}
	}
}

// TestHelpListsEveryBindingWhateverTheContext checks that help does not
// follow the footer: it lists every key of the pane, hinted now or not.
func TestHelpListsEveryBindingWhateverTheContext(t *testing.T) {
	m := plain(t, newFake())
	require.Equal(t, []string{"N new collection", "? help", "q quit"}, m.hints())
	text := m.helpText()
	for _, b := range bindingsFor(PaneSidebar) {
		assert.True(t, keyRow(strings.Join(b.Keys, " / "), b.Action).in(text), "%v", b.Keys)
	}
}

func TestHeaderShowsTheEnvironmentKey(t *testing.T) {
	f := withEnvs(sampleFake(), "local")
	assert.True(t, strings.HasSuffix(header(plain(t, f)), "env: none (ctrl+e)  ? help "), header(plain(t, f)))
	f.cfg.Environment = "local"
	assert.True(t, strings.HasSuffix(header(plain(t, f)), "env: local (ctrl+e)  ? help "), header(plain(t, f)))
	assert.NotContains(t, header(plain(t, f)), "▾")

	colour := start(t, Options{Backend: f}, 100, 30)
	assert.Contains(t, header(colour), colour.st.env.Render("local"))
	assert.Contains(t, header(colour), colour.st.key.Render("ctrl+e"))
}

func TestStreamEmptyState(t *testing.T) {
	const bidi = "No messages yet. ctrl+s sends the message above · ctrl+d finishes sending · ctrl+x cancels"
	said := func(m Model) string {
		return strings.Join(strings.Fields(strings.Join(responsePane(m)[1:], " ")), " ")
	}
	m, _, _ := chatStream(t, "{}")
	assert.Equal(t, bidi, said(m))
	narrow := send(t, m, windowSize(80, 24)).m
	assert.Equal(t, bidi, said(narrow), "it wraps to the pane")
	assert.Greater(t, len(responsePane(narrow)), 2)

	// once the sending side is closed only cancelling is left
	next, _ := m.Update(keyMsg("ctrl+d"))
	assert.Equal(t, "No messages yet. ctrl+x cancels", said(next.(Model)))

	server, _ := openStream(t, streamFake("Count", newFakeStream()))
	assert.Equal(t, "No messages yet. ctrl+x cancels", said(server))

	// a stream being cancelled says nothing more
	assert.Equal(t, "No messages yet.", said(press(t, server, "ctrl+x")))
}

func TestCopyIsCalledDuplicateEverywhere(t *testing.T) {
	for _, b := range Keys {
		if b.Action == actCopy {
			assert.Equal(t, "duplicate", b.Hint)
		}
	}
}
