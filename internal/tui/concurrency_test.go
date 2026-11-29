package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

func count(calls []string, prefix string) int {
	n := 0
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func TestOlderTreeDropped(t *testing.T) {
	f := sampleFake()
	m := plain(t, f)
	older := reload(f, "", false, m.gen+1)
	must(f.CreateCollection("zeta"))
	newer := reload(f, "", false, m.gen+2)
	m = send(t, m, newer).m
	m = send(t, m, older).m
	assert.Contains(t, sidebar(m), "  ▾ zeta")
}

func TestOneChangeAtATime(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	f.calls = nil
	next, first := m.Update(keyMsg("c"))
	require.NotNil(t, first)
	m = next.(Model)
	next, second := m.Update(keyMsg("c"))
	m = next.(Model)
	assert.Nil(t, second)
	assert.Contains(t, footer(m), "working…")

	m = settle(t, m, first).m
	assert.Equal(t, 1, count(f.calls, "Duplicate"))
	assert.NotContains(t, footer(m), "working…")
	_ = press(t, m, "c")
	assert.Equal(t, 2, count(f.calls, "Duplicate"))
}

func TestFailedChangeEndsTheWait(t *testing.T) {
	f := sampleFake()
	f.fail["Duplicate"] = errors.New("nope")
	m := press(t, selectRef(t, plain(t, f), "orders-api/list-orders"), "c")
	assert.Contains(t, footer(m), "nope")
	m = press(t, m, "f1")
	assert.NotContains(t, footer(m), "working…")
	delete(f.fail, "Duplicate")
	_ = press(t, m, "c")
	assert.Equal(t, 2, count(f.calls, "Duplicate"))
}

func TestMutationKeysWaitForAChange(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "orders-api/list-orders")
	next, pending := m.Update(keyMsg("c"))
	require.NotNil(t, pending)
	m = next.(Model)
	assert.Contains(t, footer(m), "working…")
	for _, k := range []string{"n", "N", "r", "c", "m", "d"} {
		next, cmd := m.Update(keyMsg(k))
		got := next.(Model)
		assert.Nil(t, cmd, k)
		assert.Nil(t, got.dlg, k)
		assert.Contains(t, footer(got), "working…", k)
	}
	// everything else still works
	moved := press(t, m, "j")
	assert.Equal(t, store.Ref("orders-api/create-order"), moved.sel)
	assert.True(t, press(t, m, "/").filtering)
	assert.True(t, press(t, m, "?").help)
	assert.Equal(t, PaneRequest, press(t, m, "tab").focus)
	assert.True(t, send(t, m, keyMsg("q")).quit)
}

func TestDeletedWhileLoading(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "go-notify/notify")
	next, load := m.Update(keyMsg("enter"))
	m = press(t, next.(Model), "d", "y")
	assert.Nil(t, m.open)
	assert.Empty(t, m.opening)
	msg := load() // the load had already read the file
	m = send(t, m, msg).m
	assert.Nil(t, m.open)
}

func TestOpenedRequestStaysWhenATreeArrives(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "go-notify/notify")
	next, load := m.Update(keyMsg("enter"))
	m = send(t, next.(Model), reload(f, "", false, m.gen)).m
	assert.Equal(t, store.Ref("go-notify/notify"), m.opening)
	m = settle(t, m, load).m
	require.NotNil(t, m.open)
}

func TestLoadFailureClearsPending(t *testing.T) {
	f := sampleFake()
	f.fail["LoadRequest"] = errors.New("gone")
	m := press(t, selectRef(t, plain(t, f), "go-notify/notify"), "enter")
	assert.Empty(t, m.opening)
	require.NotNil(t, m.open)
	assert.Equal(t, " gone", requestPane(m))
}

func TestOlderLoadOfTheSameRequestDropped(t *testing.T) {
	f := sampleFake()
	m := selectRef(t, plain(t, f), "go-notify/notify")
	next, first := m.Update(keyMsg("enter"))
	m = next.(Model)
	old := first()
	r := f.reqs["go-notify/notify"]
	r.Name = "Notify v2"
	f.reqs["go-notify/notify"] = r
	next, second := m.Update(keyMsg("enter"))
	m = next.(Model)
	newer := second()

	got := send(t, send(t, m, old).m, newer).m
	assert.Equal(t, "Notify v2", got.open.req.Name)
	got = send(t, send(t, m, newer).m, old).m
	assert.Equal(t, "Notify v2", got.open.req.Name)
}
