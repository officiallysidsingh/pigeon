package tui

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
)

// slowLookup makes f's first MethodOf wait for release, and records the
// context it was given; later calls answer at once.
type slowLookup struct {
	release chan struct{}
	started chan struct{}
	result  chan tea.Msg
	mu      sync.Mutex
	ctx     context.Context
}

func slow(f *fakeBackend) *slowLookup {
	s := &slowLookup{release: make(chan struct{}), started: make(chan struct{}), result: make(chan tea.Msg, 1)}
	method := f.method
	f.methodHook = func(ctx context.Context) (rpc.Method, error) {
		s.mu.Lock()
		first := s.ctx == nil
		if first {
			s.ctx = ctx
		}
		s.mu.Unlock()
		if first {
			close(s.started)
			<-s.release
		}
		return method, nil
	}
	return s
}

// cancelled reports whether the lookup's context was cancelled.
func (s *slowLookup) cancelled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx != nil && s.ctx.Err() != nil
}

// startLookup presses ctrl+g on m and starts the look-up, which waits for
// release, returning once it is waiting.
func (s *slowLookup) startLookup(t *testing.T, m Model) Model {
	t.Helper()
	next, cmd := m.Update(keyMsg("ctrl+g"))
	require.NotNil(t, cmd)
	go func() { s.result <- cmd() }()
	select {
	case <-s.started:
	case <-time.After(guard):
		t.Fatal("the look-up did not start")
	}
	return next.(Model)
}

// finish lets the look-up go and gives its result to m.
func (s *slowLookup) finish(t *testing.T, m Model) Model {
	t.Helper()
	close(s.release)
	select {
	case msg := <-s.result:
		return send(t, m, msg).m
	case <-time.After(guard):
		t.Fatal("the look-up did not finish")
	}
	return m
}

func TestTemplateLookupShowsAndCancels(t *testing.T) {
	for _, key := range []string{"ctrl+x", "esc"} {
		f := withMessage(grpcFake(), `{"text": "mine"}`)
		s := slow(f)
		m := s.startLookup(t, openREST(t, f, notifyRef))
		assert.Equal(t, " looking up the method…", trimRight(footer(m)), key)
		next, again := m.Update(keyMsg("ctrl+g"))
		assert.Nil(t, again, "a second ctrl+g is ignored")
		m = press(t, next.(Model), key)
		m = s.finish(t, m)
		assert.True(t, s.cancelled(), key)
		assert.Nil(t, m.dlg, key)
		assert.Equal(t, `{"text": "mine"}`, work(m).GRPC.Message, key)
		assert.NotContains(t, footer(m), "looking up", key)
	}
}

func TestLateTemplateLeavesDialogsAlone(t *testing.T) {
	for _, tt := range []struct {
		name string
		keys []string
		want any
	}{
		{"delete", []string{"shift+tab", "d"}, confirmDialog{}},
		{"rename", []string{"shift+tab", "r"}, promptDialog{}},
		{"picker", []string{"ctrl+p"}, methodPicker{}},
		{"discard", []string{"enter", "ctrl+u", "enter", "q", "y"}, discardDialog{}},
	} {
		f := withMessage(grpcFake(), `{"text": "mine"}`)
		s := slow(f)
		m := s.startLookup(t, openREST(t, f, notifyRef))
		if tt.name == "discard" {
			f.fail["SaveRequest"] = errors.New("disk full") // so that quitting asks
		}
		m = press(t, m, tt.keys...)
		require.IsType(t, tt.want, m.dlg, tt.name)
		shown := view(m)
		m = s.finish(t, m)
		assert.IsType(t, tt.want, m.dlg, tt.name)
		assert.Equal(t, shown, view(m), tt.name)
		assert.Equal(t, `{"text": "mine"}`, work(m).GRPC.Message, tt.name)
		assert.True(t, s.cancelled(), "%s: opening a dialog cancels the lookup", tt.name)
	}

	// the leave question, while a stream is open
	st := newFakeStream()
	f := withMessage(streamFake("Chat", st), `{"text": "mine"}`)
	s := slow(f)
	m := s.startLookup(t, openREST(t, f, notifyRef))
	next, cmd := m.Update(keyMsg("ctrl+s"))
	m, cmd = drive(t, next.(Model), cmd)
	m, read := drive(t, m, cmd)
	require.True(t, m.streaming())
	m = press(t, m, "shift+tab", "down", "down", "down", "enter")
	require.IsType(t, leaveDialog{}, m.dlg)
	m = s.finish(t, m)
	assert.IsType(t, leaveDialog{}, m.dlg)
	assert.Equal(t, `{"text": "mine"}`, work(m).GRPC.Message)
	assert.True(t, s.cancelled(), "sending cancels the look-up")
	st.Cancel()
	_ = settle(t, m, read)
}

func TestTemplateResultAppliedOnlyWhenNothingChanged(t *testing.T) {
	f := withMessage(grpcFake(), `{"text": "mine"}`)
	next, _ := openREST(t, f, notifyRef).Update(keyMsg("ctrl+g"))
	m := next.(Model)
	gen, ref := m.tmpl.gen, m.open.ref
	result := templateMsg{gen: gen, ref: ref, skeleton: skeleton()}

	// a dialog open: every way of opening one cancels the look-up, so this
	// sets it directly to check the last guard
	d := m
	d.dlg = confirmDialog{name: "x"}
	assert.IsType(t, confirmDialog{}, send(t, d, result).m.dlg)

	// another method chosen meanwhile
	e := m.open.ed
	m2 := m
	m2.setEd(e.change(func(r *core.Request) { r.GRPC.Method = "Other" }))
	after := send(t, m2, result).m
	assert.Nil(t, after.dlg)
	assert.Equal(t, `{"text": "mine"}`, work(after).GRPC.Message)
	assert.False(t, after.tmpl.on, "the lookup is over")

	// an earlier lookup's result
	assert.Nil(t, send(t, m, templateMsg{gen: gen - 1, ref: ref, skeleton: skeleton()}).m.dlg)
	// the one asked for asks
	assert.IsType(t, templateDialog{}, send(t, m, result).m.dlg)
}

func TestLookupForAnotherMethodIsDropped(t *testing.T) {
	f := grpcFake()
	s := slow(f)
	m := s.startLookup(t, openREST(t, f, notifyRef))
	m = press(t, m, "ctrl+p", "down", "down", "enter") // Count
	require.Equal(t, "Count", work(m).GRPC.Method)
	m = s.finish(t, m)
	assert.Equal(t, rpc.Skeleton(echoMethod("Count").Input), work(m).GRPC.Message)
	assert.Nil(t, m.dlg)
}

func TestLookupCancelledBySendSwitchAndQuit(t *testing.T) {
	for _, keys := range [][]string{{"ctrl+s"}, {"shift+tab", "down", "down", "down", "enter"}} {
		f := grpcFake()
		f.result = grpcOK()
		s := slow(f)
		m := s.startLookup(t, openREST(t, f, notifyRef))
		m = press(t, m, keys...)
		_ = s.finish(t, m)
		assert.True(t, s.cancelled(), "%v", keys)
	}
	f := grpcFake()
	s := slow(f)
	m := s.startLookup(t, openREST(t, f, notifyRef))
	res := confirmQuit(t, m, "q")
	assert.True(t, res.quit)
	_ = s.finish(t, res.m)
	assert.True(t, s.cancelled())
}

func TestPickerCancelledWheneverItCloses(t *testing.T) {
	ctxOf := func(f *fakeBackend) *context.Context {
		var ctx context.Context
		f.catalogHook = func(c context.Context) (*rpc.Catalog, error) { ctx = c; return testCatalog(), nil }
		return &ctx
	}
	for _, keys := range [][]string{{"esc"}, {"enter"}} {
		f := grpcFake()
		ctx := ctxOf(f)
		m := press(t, openREST(t, f, notifyRef), "ctrl+p")
		require.NoError(t, (*ctx).Err())
		m = press(t, m, keys...)
		assert.Nil(t, m.dlg)
		assert.Error(t, (*ctx).Err(), "%v", keys)
	}
	f := grpcFake()
	ctx := ctxOf(f)
	m := press(t, openREST(t, f, notifyRef), "ctrl+p")
	must("", f.Delete(notifyRef))
	m = send(t, m, reload(f, "", false, m.gen+1)).m
	assert.Nil(t, m.dlg, "the picker closes with its request")
	assert.Error(t, (*ctx).Err())
}

func TestDialogsNeverReplaceEachOther(t *testing.T) {
	m := press(t, plain(t, sampleFake()), "d")
	require.IsType(t, confirmDialog{}, m.dlg)
	refused, ok := m.openDialog(kindDialog{})
	assert.False(t, ok)
	assert.IsType(t, confirmDialog{}, refused.dlg)
	opened, ok := m.closeDialog().openDialog(kindDialog{})
	assert.True(t, ok)
	assert.IsType(t, kindDialog{}, opened.dlg)

	// only a dialog's own next step replaces it
	assert.IsType(t, confirmDialog{}, m.keepDialog(kindDialog{}).dlg, "an unrelated dialog is refused")
	assert.IsType(t, confirmDialog{}, m.keepDialog(confirmDialog{name: "x"}).dlg)
	assert.Equal(t, "x", m.keepDialog(confirmDialog{name: "x"}).dlg.(confirmDialog).name, "the same kind, changed")
	assert.Nil(t, m.closeDialog().keepDialog(kindDialog{}).dlg, "nothing open, nothing kept")
	k := press(t, plain(t, sampleFake()), "down", "n")
	require.IsType(t, kindDialog{}, k.dlg)
	assert.IsType(t, promptDialog{}, k.keepDialog(promptDialog{}).dlg, "the kind leads to the name")
	assert.IsType(t, kindDialog{}, k.keepDialog(confirmDialog{}).dlg)
}

// TestOnlyDialogHelpersSetTheDialog checks that every dialog is opened,
// replaced by its next step or closed through the helpers, which never
// replace an open dialog by another and cancel what a closed one owns.
func TestOnlyDialogHelpersSetTheDialog(t *testing.T) {
	allowed := map[string]bool{"openDialog": true, "keepDialog": true, "closeDialog": true}
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		require.NoError(t, err)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || allowed[fn.Name.Name] {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				a, ok := n.(*ast.AssignStmt)
				if !ok {
					return true
				}
				for _, l := range a.Lhs {
					if s, ok := l.(*ast.SelectorExpr); ok && s.Sel.Name == "dlg" {
						t.Errorf("%s: %s sets the dialog directly", path, fn.Name.Name)
					}
				}
				return true
			})
		}
	}
}

func TestPickerWaitsForNoDialog(t *testing.T) {
	f := grpcFake()
	m := openREST(t, f, notifyRef)
	m = press(t, m, "enter", "end")
	m = typeText(t, m, "1")
	m = press(t, m, "enter")
	next, save := m.Update(keyMsg("ctrl+p"))
	m = press(t, next.(Model), "q")
	require.IsType(t, discardDialog{}, m.dlg, "quitting while the save runs asks")
	m = settle(t, m, save).m
	assert.IsType(t, discardDialog{}, m.dlg, "the picker does not replace the question")
}

func TestTemplateQuestionClosesWithItsRequest(t *testing.T) {
	f := withMessage(grpcFake(), "{}")
	m := press(t, openREST(t, f, notifyRef), "ctrl+g")
	require.IsType(t, templateDialog{}, m.dlg)
	must("", f.Delete(notifyRef))
	m = send(t, m, reload(f, "", false, m.gen+1)).m
	assert.Nil(t, m.dlg)
}
