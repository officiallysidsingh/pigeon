package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// notifyRef is the gRPC request of sampleFake.
const notifyRef store.Ref = "go-notify/notify"

// withNotify is sampleFake with the gRPC request changed by f.
func withNotify(f func(r *core.Request)) *fakeBackend {
	b := sampleFake()
	r := b.reqs[notifyRef]
	g := *r.GRPC
	r.GRPC = &g
	f(&r)
	b.reqs[notifyRef] = r
	return b
}

func TestGRPCEditorPopulates(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, notifyRef)
	assert.Equal(t, f.reqs[notifyRef], work(m))
	rows := paneLines(m)
	assert.Equal(t, "> localhost:50051"+strings.Repeat(" ", 19)+"notify.v1.Notifier/Send ctrl+s send", rows[0])
	assert.Equal(t, " [Message]  Metadata   Auth   Settings   Tests", rows[1])
	assert.Equal(t, " Empty. Press enter to type.", rows[2])
	assert.Contains(t, lines(m)[1], "▶ Request · Notify")
	assert.NotContains(t, view(m), "gRPC editing arrives")

	for _, want := range []string{
		"  Message  [Metadata]  Auth   Settings   Tests",
		"  Message   Metadata  [Auth]  Settings   Tests",
		"  Message   Metadata   Auth  [Settings]  Tests",
		"  Message   Metadata   Auth   Settings  [Tests]",
		" [Message]  Metadata   Auth   Settings   Tests",
	} {
		m = press(t, m, "]")
		assert.Equal(t, want, paneLines(m)[1])
	}
	m = press(t, m, "[", "[")
	assert.Equal(t, "  Message   Metadata   Auth  [Settings]  Tests", paneLines(m)[1])
}

func TestGRPCHeadWithoutAMethod(t *testing.T) {
	m := openREST(t, withNotify(func(r *core.Request) { r.GRPC.Service, r.GRPC.Method = "", "" }), notifyRef)
	assert.Equal(t, "> localhost:50051"+strings.Repeat(" ", 29)+"pick a method ctrl+s send", paneLines(m)[0])
	// the method takes no typing and no choice
	m = press(t, m, "right", "space")
	assert.False(t, m.typing())
	assert.False(t, m.modified())
	assert.Equal(t, "  localhost:50051"+strings.Repeat(" ", 28)+">pick a method ctrl+s send", paneLines(m)[0])

	c := start(t, Options{Backend: withNotify(func(r *core.Request) { r.GRPC.Service = "" })}, 100, 30)
	c = press(t, selectRef(t, c, notifyRef), "enter")
	assert.Contains(t, lines(c)[paneRow(c, 0)], rgb(Mocha.Overlay2)+"mpick a method", "pick a method is dimmed")
}

func TestGRPCMethodNameStaysVisible(t *testing.T) {
	const service = "very.long.package.name.v1.NotificationService"
	m := start(t, Options{Backend: withNotify(func(r *core.Request) { r.GRPC.Service = service }), NoColor: true}, 80, 24)
	m = press(t, selectRef(t, m, notifyRef), "enter", "tab")
	row := paneLines(m)[0]
	assert.Equal(t, "> localhost:500…  …ificationService/Send ctrl+s send", row)

	c := start(t, Options{Backend: sampleFake()}, 100, 30)
	c = press(t, selectRef(t, c, notifyRef), "enter")
	assert.Contains(t, lines(c)[paneRow(c, 0)], rgb(Mocha.Sapphire)+"mnotify.v1.Notifier/Send", "the method is sapphire")
}

func TestGRPCEditTarget(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, notifyRef)
	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "{{host}}:9")
	assertCursorAfter(t, m, "{{host}}:9", "{{host}}:9")
	m = press(t, m, "enter")
	assert.Equal(t, "{{host}}:9", work(m).GRPC.Target)
	assert.True(t, m.modified())
	assert.Equal(t, "localhost:50051", f.reqs[notifyRef].GRPC.Target, "nothing is saved yet")
	assert.Contains(t, lines(m)[1], "Request · ● Notify")

	// opening another request saves it
	press(t, m, "shift+tab", "down", "down", "down", "enter")
	assert.Equal(t, "{{host}}:9", f.reqs[notifyRef].GRPC.Target)
}

func TestGRPCMessageTab(t *testing.T) {
	m := openREST(t, sampleFake(), notifyRef)
	m = press(t, m, "down", "down", "enter")
	m = typeText(t, m, `{"to": "x"}`)
	m = press(t, m, "esc")
	assert.Equal(t, `{"to": "x"}`, work(m).GRPC.Message)
	assert.Equal(t, `>{"to": "x"}`, paneLines(m)[2])

	// a message the text area cannot hold exactly is edited outside
	m = openREST(t, withNotify(func(r *core.Request) { r.GRPC.Message = "{\t}" }), notifyRef)
	m = press(t, m, "down", "down", "enter")
	assert.False(t, m.typing())
	assert.Contains(t, footer(m), "press ctrl+o to edit it in your editor")
	assert.Equal(t, ">{    }", paneLines(m)[2])
}

func TestGRPCMessageColoured(t *testing.T) {
	m := start(t, Options{Backend: withNotify(func(r *core.Request) { r.GRPC.Message = `{"to": "x"}` })}, 100, 30)
	m = press(t, selectRef(t, m, notifyRef), "enter")
	assert.Contains(t, lines(m)[paneRow(m, 2)], rgb(Mocha.Green)+`m"x"`, "strings are green")

	// a very large message is shown as it is
	big := `{"to": "` + strings.Repeat("x", maxDisplayMessage) + `"}`
	m = start(t, Options{Backend: withNotify(func(r *core.Request) { r.GRPC.Message = big })}, 100, 30)
	m = press(t, selectRef(t, m, notifyRef), "enter")
	assert.NotContains(t, lines(m)[paneRow(m, 2)], rgb(Mocha.Green)+`m"x`)
}

func TestGRPCMessageInTheExternalEditor(t *testing.T) {
	f := withNotify(func(r *core.Request) { r.GRPC.Message = `{"to": "x"}` })
	report := filepath.Join(t.TempDir(), "report")
	m := start(t, Options{Backend: f, NoColor: true, Editor: helperEditor("upper", report)}, 100, 30)
	m.exec = runNow
	m = press(t, selectRef(t, m, notifyRef), "enter", "tab", "down", "down", "ctrl+o")
	assert.Equal(t, `{"TO": "X"}`, work(m).GRPC.Message)
	path, _ := reported(t, report)
	assert.Equal(t, ".json", filepath.Ext(path))
	_, err := os.Stat(filepath.Dir(path))
	assert.True(t, os.IsNotExist(err))
}

func TestGRPCMetadataTab(t *testing.T) {
	f := sampleFake()
	m := openREST(t, f, notifyRef)
	m = press(t, m, "]", "down", "down")
	assert.Equal(t, ">No rows. Press a to add one.", paneLines(m)[3])
	m = press(t, m, "a")
	m = typeText(t, m, "x-api-key")
	m = press(t, m, "enter", "right", "enter")
	m = typeText(t, m, "{{key}}")
	m = press(t, m, "enter")
	assert.Equal(t, []core.Pair{{Name: "x-api-key", Value: "{{key}}", Enabled: true}}, work(m).GRPC.Metadata)
	assert.Equal(t, "  Message  [Metadata (1)]  Auth   Settings   Tests", paneLines(m)[1])
	assert.Nil(t, f.reqs[notifyRef].GRPC.Metadata, "the saved copy is apart from the working copy")
	assert.Nil(t, m.open.ed.saved.GRPC.Metadata)

	m = press(t, m, "space")
	assert.Equal(t, "  Message  [Metadata]  Auth   Settings   Tests", paneLines(m)[1])
	m = press(t, m, "x")
	assert.Empty(t, work(m).GRPC.Metadata)
}

func TestGRPCAuthTab(t *testing.T) {
	f := sampleFake()
	f.sources[notifyRef] = store.AuthSource{Kind: "collection", Name: "go-notify", Type: core.AuthBearer}
	m := openREST(t, f, notifyRef)
	m = press(t, m, "[", "[", "[")
	assert.Equal(t, []string{" Type             inherit", `                  inherits bearer auth from collection "go-notify"`},
		paneLines(m)[2:4])
	m = press(t, m, "down", "down", "right", "right", "down", "enter")
	m = typeText(t, m, "t0k")
	m = press(t, m, "enter")
	assert.Equal(t, core.Auth{Type: core.AuthBearer, Token: "t0k"}, work(m).Auth)
}

func TestGRPCSettingsTab(t *testing.T) {
	m := openREST(t, sampleFake(), notifyRef)
	m = press(t, m, "[", "[", "down", "down")
	assert.Equal(t, []string{
		">TLS              ‹ plaintext ›",
		" Discovery        reflection",
		" Timeout          none for streams, 30s for unary",
	}, paneLines(m)[2:])

	m = press(t, m, "right", "space")
	assert.Equal(t, core.TLSInsecure, work(m).GRPC.TLS)
	assert.Equal(t, ">TLS              ‹ tls insecure ›", paneLines(m)[2])
	m = press(t, m, "left", "left", "enter")
	assert.Equal(t, core.TLSOn, work(m).GRPC.TLS)

	m = press(t, m, "down", "enter")
	assert.Equal(t, core.DiscoveryProto, work(m).GRPC.Discovery.Source)
	assert.Equal(t, []string{
		" TLS              tls",
		">Discovery        ‹ proto ›",
		" Proto files",
		" No rows. Press a to add one.",
		" Import paths",
		" No rows. Press a to add one.",
		" Timeout          none for streams, 30s for unary",
	}, paneLines(m)[2:])

	m = press(t, m, "down", "a")
	m = typeText(t, m, "{{protos}}/notify.proto")
	assertCursorAfter(t, m, "{{protos}}/notify.proto", "{{protos}}/notify.proto")
	m = press(t, m, "enter", "a")
	m = typeText(t, m, "b.proto")
	m = press(t, m, "enter", "space", "right", "down", "a")
	m = typeText(t, m, "api")
	m = press(t, m, "enter")
	g := work(m).GRPC.Discovery
	assert.Equal(t, []string{"{{protos}}/notify.proto", "b.proto"}, g.ProtoFiles, "space does nothing on a path")
	assert.Equal(t, []string{"api"}, g.ImportPaths)
	assert.Equal(t, []string{
		" TLS              tls",
		" Discovery        proto",
		" Proto files",
		"      {{protos}}/notify.proto",
		"      b.proto",
		" Import paths",
		"     >api",
	}, paneLines(m)[2:], "the timeout is below what a roomy pane of 14 rows shows")
	m = press(t, m, "up", "x")
	assert.Equal(t, []string{"{{protos}}/notify.proto"}, work(m).GRPC.Discovery.ProtoFiles)

	// reflection hides the paths, and keeps them
	m = press(t, m, "up", "up", "space")
	assert.Equal(t, core.DiscoveryReflection, work(m).GRPC.Discovery.Source)
	assert.Len(t, paneLines(m), 5)
	assert.Equal(t, []string{"{{protos}}/notify.proto"}, work(m).GRPC.Discovery.ProtoFiles)
}

func TestGRPCTimeout(t *testing.T) {
	m := openREST(t, sampleFake(), notifyRef)
	m = press(t, m, "[", "[", "down", "down", "down", "down", "enter")
	assert.Contains(t, paneLines(m)[4], "none for streams, 30s for unary", "the field shows the placeholder")
	m = typeText(t, m, "5s")
	m = press(t, m, "enter")
	assert.Equal(t, 5*time.Second, work(m).GRPC.Timeout)
	assert.Equal(t, ">Timeout          5s", paneLines(m)[4])

	m = press(t, m, "enter", "ctrl+u")
	m = typeText(t, m, "later")
	m = press(t, m, "enter")
	assert.Contains(t, footer(m), "Not a duration. Examples: 30s, 2m, 500ms")
	assert.Equal(t, 5*time.Second, work(m).GRPC.Timeout)
	assert.True(t, m.editing(), "the text stays, to be put right")
	m = press(t, m, "esc")
	assert.Equal(t, 5*time.Second, work(m).GRPC.Timeout)

	m = press(t, m, "enter", "ctrl+u", "space", "enter")
	assert.Zero(t, work(m).GRPC.Timeout, "blank means none")
	assert.Equal(t, ">Timeout          none for streams, 30s for unary", paneLines(m)[4])
}

func TestGRPCSettingsFitTheWindow(t *testing.T) {
	f := withNotify(func(r *core.Request) {
		r.GRPC.Target = strings.Repeat("長", 60)
		r.GRPC.Service = strings.Repeat("s", 90)
		r.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto, ProtoFiles: []string{strings.Repeat("p", 200)},
			ImportPaths: []string{"i"}}
		r.GRPC.Metadata = []core.Pair{{Name: "a", Value: strings.Repeat("v", 200), Enabled: true}}
	})
	for _, size := range [][2]int{{80, 24}, {100, 30}} {
		for _, noColor := range []bool{true, false} {
			m := start(t, Options{Backend: f, NoColor: noColor}, size[0], size[1])
			m = press(t, selectRef(t, m, notifyRef), "enter", "tab")
			for _, keys := range [][]string{nil, {"enter"}, {"down"}, {"]"}, {"]", "down", "enter"}, {"[", "[", "down", "down", "down"},
				{"[", "[", "down", "down", "down", "enter"}, {"[", "[", "down", "down", "down", "down", "down", "down"}} {
				m := press(t, m, keys...)
				rows := lines(m)
				require.Len(t, rows, size[1])
				for i, row := range rows {
					assert.Equal(t, size[0], displayWidth(row), "%v %v %v row %d: %q", size, noColor, keys, i, row)
				}
			}
		}
	}
}

func TestGRPCScrollsLongSettings(t *testing.T) {
	f := withNotify(func(r *core.Request) {
		r.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto,
			ProtoFiles: []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}}
	})
	m := openREST(t, f, notifyRef)
	m = press(t, m, "[", "[")
	for range 20 {
		m = press(t, m, "down")
	}
	rows := paneLines(m)
	assert.Equal(t, ">Timeout          none for streams, 30s for unary", rows[len(rows)-1])
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}).m
	assert.Equal(t, rows, paneLines(m))
}
