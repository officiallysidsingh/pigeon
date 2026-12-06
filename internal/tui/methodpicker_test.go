package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// pickerBody is the open picker's content, each line trimmed on the right.
func pickerBody(t *testing.T, m Model) []string {
	t.Helper()
	_, ok := m.dlg.(methodPicker)
	require.True(t, ok, "the picker is open")
	_, body := m.dlg.view(m.st, m.dialogBoxWidth()-2)
	for i, l := range body {
		body[i] = trimRight(l)
	}
	return body
}

// pickRow is a row of the picker as drawn without colour.
func pickRow(selected bool, label, kind string) string {
	mark := "   "
	if selected {
		mark = " > "
	}
	return trimRight(mark + pad(label, 55) + "  " + kind)
}

// echoRows are the picker's rows for testCatalog, the first selected.
func echoRows() []string {
	return []string{
		pickRow(true, "notify.v1.Notifier/Send", "unary"),
		pickRow(false, echoService+"/Echo", "unary"),
		pickRow(false, echoService+"/Count", "server stream"),
		pickRow(false, echoService+"/Collect", "client stream"),
		pickRow(false, echoService+"/Chat", "bidi"),
		pickRow(false, echoService+"/Fail", "unary"),
		pickRow(false, echoService+"/Shape", "unary"),
	}
}

func TestMethodPickerLists(t *testing.T) {
	f := grpcFake()
	f.cfg.Environment = "local"
	withEnvs(f, "local")
	m := openREST(t, f, notifyRef)
	f.calls = nil
	next, cmd := m.Update(keyMsg("ctrl+p"))
	m = next.(Model)
	assert.Equal(t, []string{"", " /", "", " Discovering…", "", " esc close"}, pickerBody(t, m))
	assert.Contains(t, view(m), "Pick a method")
	m = settle(t, m, cmd).m
	assert.Equal(t, []string{"Catalog go-notify/notify local"}, f.calls, "nothing to save")
	body := pickerBody(t, m)
	assert.Equal(t, []string{"", " /", ""}, body[:3])
	assert.Equal(t, echoRows(), body[3:10])
	assert.Equal(t, []string{"", " type to filter · ↑/↓ choose · enter pick · ctrl+r rediscover · esc close"}, body[10:])
	assert.Equal(t, " type to filter  ↑/↓ choose  enter pick  ctrl+r rediscover  esc close", trimRight(footer(m)))

	m = press(t, m, "down", "down", "down")
	assert.Equal(t, pickRow(true, echoService+"/Collect", "client stream"), pickerBody(t, m)[6])
	m = press(t, m, "up", "up", "up", "up", "up")
	assert.Equal(t, pickRow(true, "notify.v1.Notifier/Send", "unary"), pickerBody(t, m)[3])
	for range 10 {
		m = press(t, m, "down")
	}
	assert.Equal(t, pickRow(true, echoService+"/Shape", "unary"), pickerBody(t, m)[9])

	// the cursor is the terminal's, in the filter
	m = typeText(t, m, "ch")
	assertCursorAfter(t, m, "/ch", "/ch")

	m = press(t, m, "esc")
	assert.Nil(t, m.dlg)
	assert.False(t, m.modified())
}

func TestMethodPickerInColour(t *testing.T) {
	m := start(t, Options{Backend: grpcFake()}, 100, 30)
	m = press(t, selectRef(t, m, notifyRef), "enter", "tab", "ctrl+p")
	v := view(m)
	assert.Contains(t, v, rgb(Mocha.Subtext0)+"mserver stream", "kinds are dimmed: subtext0 on the dialog's ground")
	assert.Contains(t, v, rgb(Mocha.Subtext1)+"munary", "and subtext1 on the selected row's")
	assert.NotContains(t, v, rgb(Mocha.Overlay2)+"mserver stream")
	assert.Contains(t, v, "48;2;69;71;90", "the selected row is surface1")
}

func TestMethodPickerFilter(t *testing.T) {
	m := press(t, openREST(t, grpcFake(), notifyRef), "ctrl+p")
	m = typeText(t, m, "CHAT")
	assert.Equal(t, []string{"", " /CHAT", "", pickRow(true, echoService+"/Chat", "bidi"), "",
		" type to filter · ↑/↓ choose · enter pick · ctrl+r rediscover · esc close"}, pickerBody(t, m))
	m = press(t, m, "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "e")
	assert.Equal(t, []string{
		pickRow(false, "notify.v1.Notifier/Send", "unary"),
		pickRow(false, echoService+"/Echo", "unary"),
		pickRow(false, echoService+"/Count", "server stream"),
		pickRow(false, echoService+"/Collect", "client stream"),
		pickRow(true, echoService+"/Chat", "bidi"),
		pickRow(false, echoService+"/Fail", "unary"),
		pickRow(false, echoService+"/Shape", "unary"),
	}, pickerBody(t, m)[3:10], "every name has an e; the selection stays")
	m = press(t, m, "down")
	m = typeText(t, m, "c")
	assert.Equal(t, pickRow(true, echoService+"/Fail", "unary"), pickerBody(t, m)[7], "the selection is kept in the list")
	m = press(t, m, "backspace", "backspace")
	m = typeText(t, m, "notify")
	assert.Equal(t, pickRow(true, "notify.v1.Notifier/Send", "unary"), pickerBody(t, m)[3], "or goes to the first")
	m = press(t, m, "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	m = typeText(t, m, "ec")
	m = typeText(t, m, "zz")
	assert.Equal(t, " No methods match.", pickerBody(t, m)[3])
	m = press(t, m, "down", "up", "enter")
	_, open := m.dlg.(methodPicker)
	assert.True(t, open, "enter with nothing listed does nothing")
	m = paste(t, m, "x\ny")
	assert.Equal(t, " /eczzx y", pickerBody(t, m)[1])
}

func TestMethodPickerDiscoveryError(t *testing.T) {
	f := grpcFake()
	f.catalogErr = errors.New("connect to localhost:50051: \x1b[31mconnection refused, and a reason long enough to wrap")
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	assert.Equal(t, []string{"", " /", "",
		` connect to localhost:50051: \x1b[31mconnection refused, and a reason long`,
		" enough to wrap",
		"", " ctrl+r retry · esc close"}, pickerBody(t, m))
	assert.NotContains(t, view(m), "\x1b")
	assert.Equal(t, " ctrl+r retry  esc close", trimRight(footer(m)))
	m = press(t, m, "enter", "down")
	assert.Contains(t, pickerBody(t, m)[3], "refused", "nothing to choose")

	c := start(t, Options{Backend: f}, 100, 30)
	c = press(t, selectRef(t, c, notifyRef), "enter", "tab", "ctrl+p")
	assert.Contains(t, view(c), rgb(Mocha.Red)+"mconnect to", "in the error style")
}

func TestMethodPickerNeedsATarget(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Target = ""
	m := openREST(t, f, notifyRef)
	f.calls = nil
	m = press(t, m, "ctrl+p")
	assert.Equal(t, []string{"", " Enter the server address (host:port) first.", "", " esc close"}, pickerBody(t, m),
		"there is nothing to filter, so no filter is drawn")
	assert.Nil(t, m.dlg.caret())
	// the filter is not drawn, so nothing may reach it
	filter := func(m Model) string { return m.dlg.(methodPicker).filter.Value() }
	assert.Empty(t, filter(typeText(t, m, "x")), "typing does nothing")
	assert.Empty(t, filter(paste(t, m, "x")), "nor does a paste")
	assert.Equal(t, " esc close", trimRight(footer(m)))
	assert.Empty(t, f.calls, "nothing is discovered")
	next, cmd := m.Update(keyMsg("ctrl+r"))
	assert.Nil(t, cmd, "and there is nothing to try again")
	assert.Equal(t, view(m), view(next.(Model)))
	m = press(t, m, "esc")
	assert.Nil(t, m.dlg)
	require.True(t, m.editing(), "the target is ready to type")
	assert.Equal(t, wTarget, m.open.ed.edit.at.what)
	assert.Equal(t, PaneRequest, m.focus)
	m = press(t, typeText(t, m, "localhost:1"), "enter")
	assert.Equal(t, "localhost:1", work(m).GRPC.Target)
}

func TestMethodPickerSaysWhichVariablesHaveNoValue(t *testing.T) {
	f := grpcFake()
	f.catalogErr = &core.MissingVariablesError{Names: []string{"host", "port"}}
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	assert.Equal(t, []string{" No value for {{host}}, {{port}}. Pick an environment (ctrl+e) or add them",
		" to one."}, pickerBody(t, m)[3:5])
}

func TestMethodPickerExplainsAServerThatIsDown(t *testing.T) {
	f := grpcFake()
	f.catalogErr = core.WithReason(core.ReasonRefused, errors.New(`connect to localhost:50051: rpc error: code = `+
		`Unavailable desc = connection error: desc = "transport: Error while dialing: dial tcp [::1]:50051: connect: connection refused"`))
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	assert.Equal(t, []string{"", " /", "", " Could not connect to localhost:50051: connection refused. Is the server",
		" running?", "", " ctrl+r retry · esc close"}, pickerBody(t, m), "as the response pane words it")
}

func TestMethodPickerRefresh(t *testing.T) {
	f := grpcFake()
	f.catalogErr = errors.New("refused")
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	f.catalogErr = nil
	f.calls = nil
	next, cmd := m.Update(keyMsg("ctrl+r"))
	m = next.(Model)
	assert.Equal(t, " Discovering…", pickerBody(t, m)[3])
	m = settle(t, m, cmd).m
	assert.Equal(t, []string{"ForgetCatalog go-notify/notify ", "Catalog go-notify/notify "}, f.calls)
	assert.Equal(t, echoRows(), pickerBody(t, m)[3:10])

	// a failure to forget is shown
	f.fail["ForgetCatalog"] = errors.New("cannot forget")
	m = press(t, m, "ctrl+r")
	assert.Equal(t, " cannot forget", pickerBody(t, m)[3])
}

func TestMethodPickerCancelsDiscovery(t *testing.T) {
	f := grpcFake()
	var cancelled bool
	f.catalogHook = func(ctx context.Context) (*rpc.Catalog, error) {
		<-ctx.Done()
		cancelled = true
		return testCatalog(), nil
	}
	m := openREST(t, f, notifyRef)
	next, cmd := m.Update(keyMsg("ctrl+p"))
	m = press(t, next.(Model), "esc")
	assert.Nil(t, m.dlg)
	m = settle(t, m, cmd).m
	assert.True(t, cancelled)
	assert.Nil(t, m.dlg, "the late result is dropped")

	// a result for an earlier picker is dropped too
	next, first := m.Update(keyMsg("ctrl+p"))
	m = next.(Model)
	next, second := m.Update(keyMsg("ctrl+r"))
	m = next.(Model)
	f.catalogHook = nil
	m = settle(t, m, second).m
	assert.Equal(t, echoRows(), pickerBody(t, m)[3:10])
	f.catalogHook = func(context.Context) (*rpc.Catalog, error) {
		return &rpc.Catalog{Services: []rpc.Service{{Name: "late.Service"}}}, nil
	}
	m = settle(t, m, first).m
	assert.Equal(t, echoRows(), pickerBody(t, m)[3:10])
}

func TestMethodPickerEmptyServer(t *testing.T) {
	f := grpcFake()
	f.catalog = &rpc.Catalog{Services: []rpc.Service{{Name: "empty.Service"}}}
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	assert.Equal(t, " The server has no methods.", pickerBody(t, m)[3])
}

func TestMethodPickerScrolls(t *testing.T) {
	f := grpcFake()
	var methods []rpc.Method
	for i := range 25 {
		mt := echoMethod("Echo")
		mt.Name = fmt.Sprintf("M%02d", i)
		methods = append(methods, mt)
	}
	f.catalog = &rpc.Catalog{Services: []rpc.Service{{Name: "s", Methods: methods}}}
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	body := pickerBody(t, m)
	assert.Len(t, body, 3+pickerRows+2)
	for range 15 {
		m = press(t, m, "down")
	}
	body = pickerBody(t, m)
	assert.Equal(t, pickRow(false, "pigeon.test.v1.EchoService/M06", "unary"), body[3])
	assert.Equal(t, pickRow(true, "pigeon.test.v1.EchoService/M15", "unary"), body[3+pickerRows-1])
}

func TestMethodPickerSanitizesNames(t *testing.T) {
	f := grpcFake()
	mt := echoMethod("Echo")
	mt.Service, mt.Name = "a\x1b[2Jb", "c\x07"+strings.Repeat("d", 60)
	f.catalog = &rpc.Catalog{Services: []rpc.Service{{Name: mt.Service, Methods: []rpc.Method{mt}}}}
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	assert.Equal(t, pickRow(true, "…"+strings.Repeat("d", 54), "unary"), pickerBody(t, m)[3],
		"a long name keeps its end")
	m = press(t, m, "enter")
	assert.Equal(t, "a\x1b[2Jb", work(m).GRPC.Service, "the name is kept as it is")
	assert.NotContains(t, view(m), "\x1b")
}

func TestChoosingMethodFillsEmptyMessage(t *testing.T) {
	f := grpcFake()
	m := press(t, openREST(t, f, notifyRef), "ctrl+p", "down", "down", "enter")
	assert.Nil(t, m.dlg)
	g := work(m).GRPC
	assert.Equal(t, echoService, g.Service)
	assert.Equal(t, "Count", g.Method)
	assert.Equal(t, rpc.Skeleton(echoMethod("Count").Input), g.Message)
	assert.True(t, m.modified())
	assert.Contains(t, paneLines(m)[0], echoService+"/Count")
	assert.NotContains(t, footer(m), "ctrl+g replaces", "no note")

	// a message of only spaces is filled too
	f = grpcFake()
	f.reqs[notifyRef].GRPC.Message = "  \n "
	m = press(t, openREST(t, f, notifyRef), "ctrl+p", "enter")
	assert.Equal(t, rpc.Skeleton(notifySend().Input), work(m).GRPC.Message)
}

func TestChoosingMethodKeepsExistingMessage(t *testing.T) {
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Message = `{"text": "hi"}`
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	m = typeText(t, m, "chat")
	m = press(t, m, "enter")
	assert.Equal(t, "Chat", work(m).GRPC.Method)
	assert.Equal(t, `{"text": "hi"}`, work(m).GRPC.Message)
	assert.Equal(t, " "+keptMessage, trimRight(footer(m)))
}

func TestPickerSavesFirst(t *testing.T) {
	f := grpcFake()
	m := openREST(t, f, notifyRef)
	m = press(t, m, "enter", "end")
	m = typeText(t, m, "1")
	f.calls = nil
	m = press(t, m, "ctrl+p")
	assert.False(t, m.open.ed.edit.on, "editing stops")
	assert.Equal(t, []string{"SaveRequest go-notify/notify", "Tree", "Catalog go-notify/notify "}, f.calls)
	assert.Equal(t, "localhost:500511", f.reqs[notifyRef].GRPC.Target)
	_, open := m.dlg.(methodPicker)
	assert.True(t, open)

	// a request with no target is saved too; there is nothing to discover
	m = press(t, m, "esc", "enter", "ctrl+u", "enter")
	f.calls = nil
	m = press(t, m, "ctrl+p")
	assert.Equal(t, []string{"SaveRequest go-notify/notify", "Tree"}, f.calls)
	assert.Empty(t, f.reqs[notifyRef].GRPC.Target)
	require.IsType(t, methodPicker{}, m.dlg)

	// a request that cannot be saved is not discovered
	m = press(t, m, "esc")
	e := m.open.ed
	e.work.GRPC.TLS = "x"
	m.setEd(e)
	f.calls = nil
	m = press(t, m, "ctrl+p")
	assert.Empty(t, f.calls)
	assert.Nil(t, m.dlg)
	assert.Contains(t, footer(m), ` Unknown tls mode "x"`)
}

func TestEnterOnTheMethodOpensThePicker(t *testing.T) {
	m := press(t, openREST(t, grpcFake(), notifyRef), "right", "enter")
	_, open := m.dlg.(methodPicker)
	assert.True(t, open)
}

func TestPickerOnlyForGRPC(t *testing.T) {
	m := openREST(t, grpcFake(), "orders-api/list-orders")
	next, cmd := m.Update(keyMsg("ctrl+p"))
	assert.Nil(t, cmd)
	assert.Equal(t, view(m), view(next.(Model)))
	m = press(t, plain(t, grpcFake()), "tab", "ctrl+p")
	assert.Nil(t, m.dlg, "nothing open")
}

func TestPickerWhenTheRequestIsGone(t *testing.T) {
	f := grpcFake()
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	must("", f.Delete(notifyRef))
	m = send(t, m, reload(f, "", false, m.gen+1)).m
	require.Nil(t, m.open)
	m = press(t, m, "enter")
	assert.Nil(t, m.dlg)
	assert.Nil(t, m.open)
}

func TestKindNames(t *testing.T) {
	for k, want := range map[rpc.MethodKind]string{rpc.Unary: "unary", rpc.ServerStream: "server stream",
		rpc.ClientStream: "client stream", rpc.Bidi: "bidi"} {
		assert.Equal(t, want, kindName(k))
	}
}

func TestPickerInASmallWindow(t *testing.T) {
	m := press(t, openREST(t, grpcFake(), notifyRef), "ctrl+p")
	m = send(t, m, tea.WindowSizeMsg{Width: 60, Height: 20}).m
	res := send(t, m, keyMsg("q"))
	assert.False(t, res.quit, "q is typed into the filter, not quitting")
}

func TestPickingAMethodReplacesAnUntouchedTemplate(t *testing.T) {
	// the message is still the template of the method chosen before: the
	// new method's template replaces it, with nothing asked or said
	f := grpcFake()
	f.reqs[notifyRef].GRPC.Message = rpc.Skeleton(notifySend().Input)
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	m = press(t, typeText(t, m, "count"), "enter")
	assert.Equal(t, "Count", work(m).GRPC.Method)
	assert.Equal(t, rpc.Skeleton(echoMethod("Count").Input), work(m).GRPC.Message)
	assert.Empty(t, m.message)

	// an edited message is kept, and the footer says how to replace it
	f = grpcFake()
	f.reqs[notifyRef].GRPC.Message = `{"text": "hi"}`
	m = press(t, openREST(t, f, notifyRef), "ctrl+p")
	m = press(t, typeText(t, m, "count"), "enter")
	assert.Equal(t, `{"text": "hi"}`, work(m).GRPC.Message)
	assert.Equal(t, " Message kept. ctrl+g replaces it with the new method's template", trimRight(footer(m)))
	assert.False(t, m.failed)

	// so is the template of a method the server no longer lists
	f = grpcFake()
	r := f.reqs[notifyRef]
	r.GRPC.Method, r.GRPC.Message = "Gone", rpc.Skeleton(notifySend().Input)
	f.reqs[notifyRef] = r
	m = press(t, openREST(t, f, notifyRef), "ctrl+p")
	m = press(t, typeText(t, m, "count"), "enter")
	assert.Equal(t, rpc.Skeleton(notifySend().Input), work(m).GRPC.Message)
	assert.Contains(t, footer(m), "Message kept.")
}

func TestPickerNamesAProblemWithoutItsSection(t *testing.T) {
	f := grpcFake()
	f.catalog, f.catalogErr = nil, &core.ValidationError{Problems: []string{"grpc: proto discovery needs at least one proto file"}}
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	assert.Contains(t, dialogText(m), " Proto discovery needs at least one proto file")
	assert.NotContains(t, view(m), "grpc: ")
	assert.NotContains(t, view(m), "invalid request")
}
