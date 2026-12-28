package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

const request = "version: 1\nname: x\nkind: rest\nrest: {method: GET, url: 'http://x'}\n"

// planned is a workspace with the collection c, which has the requests a and
// b, the folder f with the request z, and an order; and another collection
// with a broken request in it.
func planned(t *testing.T) *engine.Engine {
	t.Helper()
	s := newStore(t)
	put(t, "collections/c/collection.yaml", "version: 1\nname: c\norder: [b, f, gone]\n")
	put(t, "collections/c/f/folder.yaml", "version: 1\nname: f\norder: [lost]\n")
	for _, name := range []string{"a", "b", "f/z", "f/g/y"} {
		put(t, "collections/c/"+name+".yaml", request)
	}
	put(t, "collections/other/bad.yaml", "nope: [")
	return &engine.Engine{Store: s}
}

func TestPlanFollowsTheOrder(t *testing.T) {
	e := planned(t)
	for _, tt := range []struct {
		ref  store.Ref
		want []store.Ref
	}{
		{"c", []store.Ref{"c/b", "c/f/g/y", "c/f/z", "c/a"}},
		{"c/f", []store.Ref{"c/f/g/y", "c/f/z"}},
		{"c/a", []store.Ref{"c/a"}},
	} {
		p, err := e.Plan(tt.ref, false)
		require.NoError(t, err)
		require.Equal(t, tt.ref, p.Ref)
		require.Equal(t, tt.want, p.Requests)
	}
	for _, ref := range []store.Ref{"", "nope", "c/nope", "c/f/nope", "../c", "c/"} {
		_, err := e.Plan(ref, false)
		require.ErrorIs(t, err, store.ErrNotFound, ref)
	}
}

func TestPlanOfTwins(t *testing.T) {
	e := planned(t)
	put(t, "collections/c/f.yaml", request)
	p, err := e.Plan("c/f", false)
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"c/f"}, p.Requests)
	p, err = e.Plan("c/f", true)
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"c/f/g/y", "c/f/z"}, p.Requests)
	_, err = e.Plan("c/a", true)
	require.ErrorIs(t, err, store.ErrNotFound)
	p, err = e.Plan("c/f/z", false)
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"c/f/z"}, p.Requests)
}

func TestPlanNamesEveryBrokenFile(t *testing.T) {
	e := planned(t)
	put(t, "collections/c/collection.yaml", "nope: [")
	put(t, "collections/c/f/z.yaml", "nope: [")
	put(t, "collections/c/f/g/folder.yaml", "nope: [")
	for ref, want := range map[store.Ref][]string{
		"c":       {"collection.yaml", "folder.yaml", "z.yaml"},
		"c/f/g":   {"collection.yaml", "folder.yaml"},
		"c/f/z":   {"collection.yaml", "z.yaml"},
		"c/f/g/y": {"collection.yaml", "folder.yaml"},
	} {
		_, err := e.Plan(ref, false)
		var broken *engine.BrokenFilesError
		require.ErrorAs(t, err, &broken, ref)
		require.Len(t, broken.Errs, len(want), ref)
		for i, name := range want {
			require.ErrorContains(t, broken.Errs[i], name)
			require.ErrorContains(t, err, name)
		}
	}
}

func TestPlanSaysWhatIsAbsent(t *testing.T) {
	e := planned(t)
	inC := engine.Absent{Ref: "c", Type: store.NodeCollection, Name: "gone"}
	inF := engine.Absent{Ref: "c/f", Type: store.NodeFolder, Name: "lost"}
	for ref, want := range map[store.Ref][]engine.Absent{"c": {inC, inF}, "c/f": {inF}, "c/f/g": nil, "c/a": nil} {
		p, err := e.Plan(ref, false)
		require.NoError(t, err)
		require.Equal(t, want, p.Absent, ref)
	}
}

func TestPlanOfAWorkspaceThatCannotBeRead(t *testing.T) {
	s := newStore(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "collections")))
	_, err := (&engine.Engine{Store: s}).Plan("c", false)
	require.Error(t, err)
	require.NotErrorIs(t, err, store.ErrNotFound)
}
