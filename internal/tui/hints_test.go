package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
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
		headTail = "[ ] tabs  ←/→ move  tab pane  ctrl+e env  ? help  q quit" // on the first line
		barTail  = "←/→ tabs  tab pane  ctrl+e env  ? help  q quit"           // on the tab bar
		sideHead = "enter open  n new  N new folder  / filter  H history  "
		boxHead  = "enter open/close  n new  N new folder  / filter  H history  "
		stream   = "ctrl+s send message  ctrl+d done sending  ctrl+x cancel  "
	)
	return []hintContext{
		{"sidebar, empty workspace", func(t *testing.T) Model { return plain(t, newFake()) },
			"N new collection  ? help  q quit"},
		{"sidebar, on a request", func(t *testing.T) Model { return selectRef(t, plain(t, sampleFake()), "orders-api/list-orders") },
			sideHead + tail + "  r rename  c duplicate  m move  d delete  J/K reorder"},
		{"sidebar, on a folder", func(t *testing.T) Model { return selectRef(t, plain(t, sampleFake()), "orders-api/v1") },
			boxHead + "e settings  R run  " + tail + "  r rename  m move  d delete  J/K reorder"},
		{"sidebar, on a collection", func(t *testing.T) Model { return selectRef(t, plain(t, sampleFake()), "orders-api") },
			boxHead + "e settings  R run  " + tail + "  r rename  d delete"},
		{"request, nothing open", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "tab") },
			"tab pane  ctrl+e env  ? help  q quit"},
		{"request, REST, first line, the method", rest, "ctrl+s send  enter change  " + headTail},
		{"request, REST, the path of a file body", func(t *testing.T) Model { tree(t); return onFileBody(t, "") },
			"ctrl+s send  enter browse  i type  " + reqTail},
		{"request, REST, the file of a part", func(t *testing.T) Model { tree(t); return onPartFile(t, "") },
			"ctrl+s send  enter browse  i type  a add  x remove  space on/off  " + reqTail},
		{"request, REST, first line, the URL", func(t *testing.T) Model { return press(t, rest(t), "right") },
			"ctrl+s send  enter edit  " + headTail},
		{"request, REST, tab bar", func(t *testing.T) Model { return press(t, rest(t), "down") },
			"ctrl+s send  enter open  " + barTail},
		{"request, gRPC, tab bar", func(t *testing.T) Model { return press(t, grpc(t), "down", "right") },
			"ctrl+s send  enter open  a add  ctrl+p method  ctrl+g template  " + barTail},
		{"request, REST, the body's text", func(t *testing.T) Model { return jsonBody(t, sampleFake()) },
			"ctrl+s send  enter edit  " + reqTail + "  ctrl+o editor"},
		{"request, an empty table", func(t *testing.T) Model { return press(t, rest(t), "]", "down", "down") },
			"ctrl+s send  a add  " + reqTail},
		{"request, on a table row", func(t *testing.T) Model { return press(t, rest(t), "]", "down", "down", "a", "n", "enter") },
			"ctrl+s send  enter edit  a add  x remove  space on/off  " + reqTail},
		{"request, a row just removed", func(t *testing.T) Model {
			return press(t, rest(t), "]", "down", "down", "a", "n", "enter", "x", "up", "down")
		}, "ctrl+s send  a add  u undo  " + reqTail},
		{"request, a row just removed, on a row", func(t *testing.T) Model {
			return press(t, rest(t), "]", "down", "down", "a", "n", "enter", "a", "n", "enter", "x", "up", "down")
		}, "ctrl+s send  enter edit  a add  x remove  space on/off  u undo  " + reqTail},
		{"request, gRPC", grpc, "ctrl+s send  enter edit  ctrl+p method  ctrl+g template  " + headTail},
		{"request, gRPC, on a table row", func(t *testing.T) Model { return press(t, grpc(t), "]", "down", "down", "a", "n", "enter") },
			"ctrl+s send  enter edit  a add  x remove  space on/off  ctrl+p method  ctrl+g template  " + reqTail},
		{"request, a send in flight", func(t *testing.T) Model { return sending(t, rest(t)) },
			"ctrl+x cancel  enter change  " + headTail},
		{"sidebar, a send in flight", func(t *testing.T) Model { return press(t, sending(t, rest(t)), "shift+tab") },
			"ctrl+x cancel  " + sideHead + tail + "  r rename  c duplicate  m move  d delete  J/K reorder"},
		{"response, a send in flight", func(t *testing.T) Model { return press(t, sending(t, rest(t)), "tab") },
			"ctrl+x cancel  " + tail},
		{"request, a stream open", func(t *testing.T) Model { m, _, _ := chatStream(t, "{}"); return m },
			stream + headTail},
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
		{"response, tab bar", func(t *testing.T) Model { return press(t, answered(t), "up") },
			"enter open  g/G top/end  ←/→ tabs  z expand  w unwrap  / search  y copy  " + tail},
		{"response", answered, "[ ] tabs  ↑/↓ scroll  g/G top/end  z expand  w unwrap  / search  y copy  " + tail},
		{"response, zoomed", func(t *testing.T) Model { return press(t, answered(t), "z") },
			"[ ] tabs  ↑/↓ scroll  g/G top/end  z restore  w unwrap  / search  y copy  " + tail},
		{"response, one that fits", func(t *testing.T) Model {
			f := sampleFake()
			f.result = created()
			return sendPlain(t, f)
		}, "[ ] tabs  z expand  w unwrap  / search  y copy  " + tail},
		{"response, nothing yet", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "tab", "tab") }, tail},
		{"history list", func(t *testing.T) Model { return press(t, plain(t, historyFake()), "H") },
			"enter view  o reopen  / filter  H back  ? help  q quit  d delete  D clear"},
		{"history list, empty", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "H") },
			"/ filter  H back  ? help  q quit  D clear"},
		{"request, a history entry", func(t *testing.T) Model { return press(t, plain(t, historyFake()), "H", "enter", "tab") },
			"o reopen  H back  " + headTail},
		{"response, a history entry", func(t *testing.T) Model {
			return press(t, plain(t, historyFake()), "H", "down", "down", "enter", "tab", "tab")
		}, "o reopen  H back  [ ] tabs  z expand  " + tail},
		{"history list, an entry shown", func(t *testing.T) Model { return press(t, plain(t, historyFake()), "H", "enter") },
			"enter view  o reopen  / filter  H back  tab pane  ? help  q quit  d delete  D clear"},
		{"sidebar, a filter kept", func(t *testing.T) Model { return press(t, plain(t, sampleFake()), "/", "l", "i", "enter") },
			"esc clear filter  " + sideHead + tail + "  r rename  c duplicate  m move  d delete"},
		{"sidebar, a filter kept, on a folder", func(t *testing.T) Model {
			return press(t, plain(t, sampleFake()), "/", "v", "1", "enter")
		}, "esc clear filter  n new  N new folder  / filter  H history  e settings  R run  " + tail + "  r rename  m move  d delete"},
		{"sidebar, a filter kept with no matches", func(t *testing.T) Model {
			return press(t, plain(t, sampleFake()), "/", "z", "z", "enter")
		}, "esc clear filter  N new collection  / filter  H history  " + tail},
		{"request, gRPC, no method chosen", func(t *testing.T) Model {
			return openREST(t, withNotify(func(r *core.Request) { r.GRPC.Service, r.GRPC.Method = "", "" }), notifyRef)
		}, "ctrl+s send  enter edit  ctrl+p method  " + headTail},
		{"request, gRPC, the method", func(t *testing.T) Model { return press(t, grpc(t), "right") },
			"ctrl+s send  enter edit  ctrl+p method  ctrl+g template  " + headTail},
		{"request, a choice row", func(t *testing.T) Model { return press(t, rest(t), "down", "down") },
			"ctrl+s send  enter change  " + reqTail},
		{"request, a checkbox row", func(t *testing.T) Model { return press(t, rest(t), "[", "[", "down", "down", "down") },
			"ctrl+s send  enter toggle  " + reqTail},
		{"sidebar, a filter kept, in a matching folder", func(t *testing.T) Model {
			f := sampleFake()
			must(f.CreateFolder("orders-api/v1", "deep"))
			return press(t, plain(t, f), "/", "v", "1", "enter", "down")
		}, "esc clear filter  " + boxHead + "e settings  R run  " + tail + "  r rename  m move  d delete"},
		{"response, the call failed", func(t *testing.T) Model {
			f := sampleFake()
			f.result = core.Result{Kind: core.KindREST, Err: "connection refused"}
			return sendPlain(t, f)
		}, "z expand  " + tail},
		{"response, not sent", func(t *testing.T) Model {
			f := sampleFake()
			f.sendErr = assert.AnError
			return sendPlain(t, f)
		}, "z expand  " + tail},
		{"response, a binary body", func(t *testing.T) Model {
			f := sampleFake()
			f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Body: []byte{0xff, 0xfe}, Size: 2}}
			return sendPlain(t, f)
		}, "[ ] tabs  z expand  " + tail},
		{"response, an empty body", func(t *testing.T) Model {
			f := sampleFake()
			f.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204, StatusText: "No Content"}}
			return sendPlain(t, f)
		}, "[ ] tabs  z expand  " + tail},
		{"response, cut lines too long for the pane", func(t *testing.T) Model {
			f := sampleFake()
			f.result = created()
			f.result.REST.Body = []byte(strings.Repeat("x", 300))
			return press(t, sendPlain(t, f), "w")
		}, "[ ] tabs  ←/→ sideways  z expand  w wrap  / search  y copy  " + tail},
		{"response, wrapped lines too long for the pane", func(t *testing.T) Model {
			f := sampleFake()
			f.result = created()
			f.result.REST.Body = []byte(strings.Repeat("x", 300))
			return sendPlain(t, f)
		}, "[ ] tabs  z expand  w unwrap  / search  y copy  " + tail},
		{"response, nothing yet, lines cut", func(t *testing.T) Model {
			return press(t, plain(t, sampleFake()), "tab", "tab", "w")
		}, tail},
		{"response, a stream open, cut lines too long for the pane", func(t *testing.T) Model {
			s := newFakeStream()
			m, read := openStream(t, streamFake("Count", s))
			s.emit(received(1, `{"text":"`+strings.Repeat("x", 300)+`"}`))
			m, _ = pump(t, m, read, 1)
			return press(t, m, "w")
		}, "ctrl+x cancel  ←/→ sideways  z expand  w wrap  / search  y copy  " + tail},
		{"request, a secret", func(t *testing.T) Model {
			f := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthBearer, Token: "t0ken-value"})
			return press(t, openREST(t, f, listOrders), "[", "[", "[", "down", "down", "down")
		}, "ctrl+s send  enter edit  v reveal  " + reqTail},
		{"request, a secret revealed", func(t *testing.T) Model {
			f := withAuth(sampleFake(), listOrders, core.Auth{Type: core.AuthBearer, Token: "t0ken-value"})
			return press(t, openREST(t, f, listOrders), "[", "[", "[", "down", "down", "down", "v")
		}, "ctrl+s send  enter edit  v hide  " + reqTail},
		{"response, nothing yet, zoomed", func(t *testing.T) Model {
			return press(t, plain(t, sampleFake()), "tab", "tab", "z")
		}, "z restore  " + tail},
		{"request, a client stream open", func(t *testing.T) Model {
			m, _ := openStream(t, streamFake("Collect", newFakeStream()))
			return press(t, m, "shift+tab")
		}, stream + headTail},
		{"request, a server stream open", func(t *testing.T) Model {
			m, _ := openStream(t, streamFake("Count", newFakeStream()))
			return press(t, m, "shift+tab")
		}, "ctrl+x cancel  " + headTail},
		{"request, a stream half-closed", func(t *testing.T) Model {
			m, _, _ := chatStream(t, "{}")
			return halfClosed(t, m)
		}, "ctrl+x cancel  " + headTail},
		{"response, a stream half-closed", func(t *testing.T) Model {
			m, _, _ := chatStream(t, "{}")
			return press(t, halfClosed(t, m), "tab")
		}, "ctrl+x cancel  z expand  " + tail},
		{"results of a run, nothing yet", func(t *testing.T) Model { return running(t, runFake()) },
			"ctrl+x stop  f failures  esc close  ? help"},
		{"results of a run going on", func(t *testing.T) Model {
			f := runFake()
			return deliver(t, running(t, f), f, nil, passes(0, 2)...).m
		}, "ctrl+x stop  enter open  f failures  esc close  ? help"},
		{"results of a run that ended, the failures", func(t *testing.T) Model {
			f := runFake()
			return press(t, deliver(t, running(t, f), f, &runEnd{}, lineAt(0, engine.RunFailed)).m, "f")
		}, "enter open  f all  r again  esc close  ? help"},
		{"response, a stream ended", func(t *testing.T) Model {
			s := newFakeStream()
			m, read := openStream(t, streamFake("Count", s))
			s.emit(numbered(1))
			s.end(core.Result{Kind: core.KindGRPC, GRPC: grpcOK().GRPC})
			return settle(t, m, read).m
		}, "[ ] tabs  z expand  w unwrap  / search  y copy  " + tail},
	}
}

// halfClosed is m, with a stream open, after ctrl+d: the close is asked
// for and not yet written.
func halfClosed(t *testing.T, m Model) Model {
	t.Helper()
	next, _ := m.Update(keyMsg("ctrl+d"))
	require.True(t, next.(Model).resp.stream.closeAsked)
	return next.(Model)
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
			wayOut := "q quit"
			if m.run.on {
				wayOut = "esc close"
			}
			assert.Contains(t, shown, wayOut, "%s at %d", c.name, w)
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
	combined := map[string][]string{"[ ]": {"[", "]"}, "↑/↓": {"up", "down"}, "g/G": {"g", "G"}, "←/→": {"left", "right"},
		"J/K": {"J", "K"}}
	keys, _ := SplitHint(hint)
	require.NotEmpty(t, keys, hint)
	if ks, ok := combined[keys]; ok {
		return ks
	}
	return []string{keys}
}

// TestEveryHintedKeyActsInItsContext presses every key the footer hints in
// every context: each does what its hint says, which shows as a change in
// what is drawn or as a command started. A key that only refuses does not
// count: every refusal of a key is a message in the footer, set as the key
// is handled, while what a key really does never is (a result that is
// reported there, such as "copied", arrives later with a command's
// message). A hint that names two keys, such as g/G, passes when one of
// them acts, since which one does depends on where the view is scrolled
// to. No command is run: some would copy to the clipboard or start an
// editor. Cancelling a send changes nothing drawn until the send returns,
// so the send's cancel function is watched instead.
func TestEveryHintedKeyActsInItsContext(t *testing.T) {
	for _, c := range hintContexts() {
		m := send(t, c.build(t), windowSize(200, 30)).m
		require.Empty(t, m.message, c.name)
		cancelled := false
		if stop := m.run.cancel; m.run.on {
			m.run.cancel = func() { cancelled = true; stop() }
		}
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
				after := next.(Model)
				assert.Empty(t, after.message, "%s: %q only says %q", c.name, hint, after.message)
				assert.False(t, after.failed, "%s: %q fails", c.name, hint)
				acts = acts || cmd != nil || cancelled || view(after) != view(m)
			}
			assert.True(t, acts, "%s: %q does nothing", c.name, hint)
		}
	}
}

// TestTheGuardRejectsAKeyThatOnlyRefuses checks the guard's own rule on
// keys that are not hinted because they refuse: each leaves a message, so
// hinting any of them would fail the guard.
func TestTheGuardRejectsAKeyThatOnlyRefuses(t *testing.T) {
	empty := sampleFake()
	empty.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 204}}
	binary := sampleFake()
	binary.result = core.Result{Kind: core.KindREST, REST: &core.RESTResult{Status: 200, Body: []byte{0xff}, Size: 1}}
	chat, _, _ := chatStream(t, "{}")
	for name, tt := range map[string]struct {
		m       Model
		key     string
		refuses bool
	}{
		"duplicate a folder":      {selectRef(t, plain(t, sampleFake()), "orders-api/v1"), "c", true},
		"move a collection":       {selectRef(t, plain(t, sampleFake()), "orders-api"), "m", true},
		"reorder a collection":    {selectRef(t, plain(t, sampleFake()), "orders-api"), "J", true},
		"settings of a request":   {selectRef(t, plain(t, sampleFake()), "orders-api/list-orders"), "e", true},
		"new request, no tree":    {plain(t, newFake()), "n", true},
		"copy a binary body":      {sendPlain(t, binary), "y", true},
		"edit during a stream":    {chat, "enter", true},
		"template during stream":  {chat, "ctrl+g", true},
		"copy an empty body":      {sendPlain(t, empty), "y", true},
		"duplicate a request":     {selectRef(t, plain(t, sampleFake()), "orders-api/list-orders"), "c", false},
		"enter on an empty table": {press(t, openREST(t, sampleFake(), "orders-api/create-order"), "]", "down", "down"), "enter", false},
	} {
		hinted := false
		for _, h := range tt.m.hints() {
			hinted = hinted || slices.Contains(hintKeys(t, h), tt.key)
		}
		next, cmd := tt.m.Update(keyMsg(tt.key))
		after := next.(Model)
		assert.Equal(t, tt.refuses, after.message != "", "%s: %q", name, after.message)
		if tt.refuses {
			assert.Nil(t, cmd, name)
			assert.False(t, hinted, "%s: a key that only refuses is hinted", name)
		}
		if name == "enter on an empty table" {
			assert.False(t, hinted, "%s: a key that does nothing is hinted", name)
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

func TestKeyFor(t *testing.T) {
	assert.Equal(t, "ctrl+s", keyFor(actSend))
	assert.Equal(t, "ctrl+e", keyFor(actEnvPicker))
	assert.Equal(t, "q", keyFor(actQuit), "the first key of the row")
	assert.Empty(t, keyFor("no such action"))
	assert.Equal(t, keyFor(actSend)+" send", sendLabel)
	assert.Equal(t, keyFor(actEnvPicker), envKey)
}

// TestHeadLineNamesTheSendKeyOnlyWhenItSends checks that the first line
// leaves the send key's place blank, the line as wide as ever, whenever
// ctrl+s would not send: in a history entry, while a send runs and while a
// stream finishes.
func TestHeadLineNamesTheSendKeyOnlyWhenItSends(t *testing.T) {
	head := func(m Model) string {
		return cut(lines(m)[paneRow(m, 0)], m.layout.Request.X+1, m.layout.Request.X+m.layout.Request.W-1)
	}
	open := openREST(t, sampleFake(), "orders-api/create-order")
	assert.True(t, strings.HasSuffix(head(open), " ctrl+s send "), head(open))
	blank := strings.TrimSuffix(head(open), "ctrl+s send ") + strings.Repeat(" ", len("ctrl+s send "))
	assert.Equal(t, blank, head(sending(t, open)), "while a send runs")

	entry := press(t, plain(t, historyFake()), "H", "enter")
	assert.NotContains(t, head(entry), "ctrl+s")
	assert.Equal(t, displayWidth(head(open)), displayWidth(head(entry)))

	chat, _, _ := chatStream(t, "{}")
	assert.True(t, strings.HasSuffix(head(chat), " ctrl+s send "), "a stream that takes messages")
	assert.NotContains(t, head(halfClosed(t, chat)), "ctrl+s", "once the sending side is closed")
	closing, _ := chat.Update(keyMsg("ctrl+x"))
	assert.NotContains(t, head(closing.(Model)), "ctrl+s", "while the stream finishes")
	server, _ := openStream(t, streamFake("Count", newFakeStream()))
	assert.NotContains(t, head(server), "ctrl+s", "a server stream takes no more messages")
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

	// zoomed, the message is not above
	zoomed := press(t, m, "tab", "z")
	assert.Equal(t, "No messages yet. ctrl+s sends the message · ctrl+d finishes sending · ctrl+x cancels", said(zoomed))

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

// TestFooterWhileEditingTheMessageOfAnOpenStream checks that the keys of
// the stream are hinted while its message is edited: they work there too.
func TestFooterWhileEditingTheMessageOfAnOpenStream(t *testing.T) {
	m, _, _ := chatStream(t, "{}")
	m = send(t, press(t, m, "down", "down", "enter"), windowSize(200, 30)).m
	require.True(t, m.editing())
	assert.Equal(t, " esc done  ctrl+s send message  ctrl+d done sending  ctrl+x cancel  ctrl+o editor", trimRight(footer(m)))

	// once the sending side is closed only the cancel is left of them
	m = halfClosed(t, m)
	assert.Equal(t, " esc done  ctrl+x cancel  ctrl+o editor", trimRight(footer(m)))

	// and a request that is not streaming keeps the plain hints
	plain := press(t, jsonBody(t, sampleFake()), "enter")
	require.True(t, plain.editing())
	assert.Equal(t, " esc done  ctrl+s send  ctrl+o editor", trimRight(footer(plain)))
}
