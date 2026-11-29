package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestTreeSurvivesBrokenFiles(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/good.yaml", "version: 1\nname: Good\nkind: rest\nrest:\n  method: GET\n  url: http://x\n")
	put(t, root, "collections/c/empty.yaml", "")
	put(t, root, "collections/c/list.yaml", "- a\n")
	put(t, root, "collections/c/newer.yaml", "version: 2\nname: Newer\nkind: rest\n")
	require.NoError(t, os.Mkdir(filepath.Join(root, "collections", "c", "dir.yaml"), 0o700))

	nodes, err := s.Tree()
	require.NoError(t, err)
	require.Len(t, nodes, 1)
	c := nodes[0]
	require.Equal(t, store.NodeCollection, c.Type)
	require.Len(t, c.Children, 5)

	by := map[string]store.Node{}
	for _, n := range c.Children {
		by[string(n.Ref)] = n
	}
	good := by["c/good"]
	require.NoError(t, good.Err)
	require.Equal(t, "Good", good.Name)
	require.Equal(t, store.NodeRequest, good.Type)
	require.Equal(t, core.KindREST, good.Kind)
	require.Equal(t, "GET", good.Label)

	for _, name := range []string{"empty", "list", "newer"} {
		n := by["c/"+name]
		require.Equal(t, store.NodeRequest, n.Type, name)
		var fe *store.FileError
		require.ErrorAs(t, n.Err, &fe, name)
		require.Equal(t, filepath.Join(root, "collections", "c", name+".yaml"), fe.Path, name)
		require.Equal(t, name, n.Name, "broken requests are named after their file")
	}
	d := by["c/dir.yaml"]
	require.Equal(t, store.NodeFolder, d.Type)
	require.NoError(t, d.Err)
	require.Equal(t, "dir.yaml", d.Name)
}

func TestTreeOrderLabelsAndIgnoredFiles(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/stray.yaml", "version: 1\n")
	put(t, root, "collections/b-coll/collection.yaml", "version: 1\nname: alpha Display\n")
	put(t, root, "collections/a-coll/z-req.yaml", "version: 1\nname: Zed\nkind: rest\nrest:\n  method: DELETE\n  url: u\n")
	put(t, root, "collections/a-coll/a-req.yaml", "version: 1\nname: apple\nkind: grpc\ngrpc:\n  target: t\n")
	put(t, root, "collections/a-coll/B-req.yaml", "version: 1\nname: Banana\nkind: rest\nrest:\n  method: GET\n  url: u\n")
	put(t, root, "collections/a-coll/notes.txt", "ignore me")
	put(t, root, "collections/a-coll/.yaml", "version: 1\n")
	put(t, root, "collections/a-coll/folder.yaml", "version: 1\nname: x\n")
	put(t, root, "collections/a-coll/zf/folder.yaml", "version: 1\nname: Alpha folder\n")
	put(t, root, "collections/a-coll/mf/inner.yaml", "version: 1\nname: Inner\nkind: rest\nrest:\n  method: GET\n  url: u\n")

	nodes, err := s.Tree()
	require.NoError(t, err)
	require.Len(t, nodes, 2)
	// "alpha Display" (dir b-coll) sorts before "a-coll" since names, not
	// slugs, are compared: "a-coll" < "alpha display" ("-" < "l").
	require.Equal(t, "a-coll", nodes[0].Name)
	require.Equal(t, "alpha Display", nodes[1].Name)

	var names, labels []string
	for _, n := range nodes[0].Children {
		names = append(names, n.Name)
		labels = append(labels, n.Label)
	}
	require.Equal(t, []string{"Alpha folder", "mf", "apple", "Banana", "Zed"}, names)
	require.Equal(t, []string{"", "", "gRPC", "GET", "DELETE"}, labels)
	require.Equal(t, store.NodeFolder, nodes[0].Children[0].Type)
	require.Equal(t, store.Ref("a-coll/mf"), nodes[0].Children[1].Ref)
	require.Len(t, nodes[0].Children[1].Children, 1)
}

func TestTreeEmpty(t *testing.T) {
	nodes, err := open(t).Tree()
	require.NoError(t, err)
	require.Empty(t, nodes)
}

func TestTreeBrokenMetadataAndUnreadableDir(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/collection.yaml", "- nope\n")
	put(t, root, "collections/c/f/inner.yaml", "version: 1\nname: I\nkind: rest\n")
	readOnly(t, filepath.Join(root, "collections", "c", "f"), 0)

	nodes, err := s.Tree()
	require.NoError(t, err)
	c := nodes[0]
	var fe *store.FileError
	require.ErrorAs(t, c.Err, &fe)
	require.Equal(t, "c", c.Name)
	require.Len(t, c.Children, 1)
	require.ErrorAs(t, c.Children[0].Err, &fe, "unreadable folder is flagged, not fatal")
}

func TestTreeUnreadableCollectionDir(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/x.yaml", "version: 1\n")
	readOnly(t, filepath.Join(root, "collections", "c"), 0)
	nodes, err := s.Tree()
	require.NoError(t, err)
	var fe *store.FileError
	require.ErrorAs(t, nodes[0].Err, &fe)
}

func TestTreeFailsWithoutCollectionsDir(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.Remove(filepath.Join(root, "collections")))
	_, err := s.Tree()
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
}

func TestTreeListFailureWithReadableMetadata(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/f/folder.yaml", "version: 1\nname: F\n")
	// Searchable but not listable: folder.yaml loads, the listing fails.
	readOnly(t, filepath.Join(root, "collections", "c", "f"), 0o100)
	nodes, err := s.Tree()
	require.NoError(t, err)
	f := nodes[0].Children[0]
	require.Equal(t, "F", f.Name)
	var fe *store.FileError
	require.ErrorAs(t, f.Err, &fe)
}

func TestTreeSortTiesBreakByRef(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/b.yaml", "version: 1\nname: Same\nkind: rest\n")
	put(t, root, "collections/c/a.yaml", "version: 1\nname: same\nkind: rest\n")
	nodes, err := s.Tree()
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/a"), nodes[0].Children[0].Ref)
	require.Equal(t, store.Ref("c/b"), nodes[0].Children[1].Ref)
}
