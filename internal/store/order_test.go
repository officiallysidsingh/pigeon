package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// orderedAt is a workspace whose collection "c", in the given order (YAML,
// or none), holds the folders fa and fb and the requests ra and rb.
func orderedAt(t *testing.T, order string) (*store.Store, string) {
	t.Helper()
	s, root := openAt(t)
	meta := "version: 1\nname: C\n"
	if order != "" {
		meta += "order: " + order + "\n"
	}
	put(t, root, "collections/c/collection.yaml", meta)
	put(t, root, "collections/c/fa/folder.yaml", "version: 1\nname: fa\n")
	put(t, root, "collections/c/fb/in.yaml", "version: 1\nname: in\nkind: rest\n")
	put(t, root, "collections/c/ra.yaml", "version: 1\nname: ra\nkind: rest\n")
	put(t, root, "collections/c/rb.yaml", "version: 1\nname: rb\nkind: rest\n")
	return s, root
}

// inOrder lists the references directly inside the container at ref, as the
// tree has them.
func inOrder(t *testing.T, s *store.Store, ref store.Ref) []string {
	t.Helper()
	nodes, err := s.Tree()
	require.NoError(t, err)
	n := nodeAt(nodes, ref)
	require.NotNil(t, n, ref)
	out := []string{}
	for _, c := range n.Children {
		out = append(out, string(c.Ref))
	}
	return out
}

func nodeAt(nodes []store.Node, ref store.Ref) *store.Node {
	for i := range nodes {
		if nodes[i].Ref == ref {
			return &nodes[i]
		}
		if n := nodeAt(nodes[i].Children, ref); n != nil {
			return n
		}
	}
	return nil
}

func orderOf(t *testing.T, s *store.Store, ref store.Ref) []string {
	t.Helper()
	c, err := s.LoadCollection(ref)
	require.NoError(t, err)
	return c.Order
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(b)
}

func TestOrderRoundTrip(t *testing.T) {
	s, root := orderedAt(t, "")
	c, err := s.LoadCollection("c")
	require.NoError(t, err)
	require.Empty(t, c.Order)
	require.NoError(t, s.SaveCollection("c", c))
	require.NotContains(t, read(t, root, "collections/c/collection.yaml"), "order")

	c.Order = []string{"rb", "fa"}
	require.NoError(t, s.SaveCollection("c", c))
	require.Contains(t, read(t, root, "collections/c/collection.yaml"), "\norder: [rb, fa]\n")
	got, err := s.LoadCollection("c")
	require.NoError(t, err)
	require.Equal(t, c, got)

	f := core.Folder{Name: "fb", Auth: core.Auth{Type: core.AuthInherit}, Order: []string{"in"}}
	require.NoError(t, s.SaveFolder("c/fb", f))
	require.Contains(t, read(t, root, "collections/c/fb/folder.yaml"), "\norder: [in]\n")
	gotF, err := s.LoadFolder("c/fb")
	require.NoError(t, err)
	require.Equal(t, f, gotF)
}

func TestOrderNamedTwice(t *testing.T) {
	s, root := orderedAt(t, "[ra, rb, ra]")
	put(t, root, "collections/c/fa/folder.yaml", "version: 1\nname: fa\norder: [x, x]\n")
	_, err := s.LoadCollection("c")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	require.Equal(t, filepath.Join(root, "collections", "c", "collection.yaml"), fe.Path)
	_, text := fe.Problem()
	require.Equal(t, `order names "ra" twice`, text)
	_, err = s.LoadFolder("c/fa")
	require.ErrorAs(t, err, &fe)
	require.Equal(t, []string{"c/fa", "c/fb", "c/ra", "c/rb"}, inOrder(t, s, "c"), "the rest still loads")
}

func TestTreeFollowsTheOrder(t *testing.T) {
	for _, tt := range []struct {
		name, order string
		want        []string
	}{
		{"none", "", []string{"c/fa", "c/fb", "c/ra", "c/rb"}},
		{"mixed", "[rb, fb, ra, fa]", []string{"c/rb", "c/fb", "c/ra", "c/fa"}},
		{"the unlisted after", "[rb]", []string{"c/rb", "c/fa", "c/fb", "c/ra"}},
		{"names that are not there", "[gone, rb, '', a/b]", []string{"c/rb", "c/fa", "c/fb", "c/ra"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := orderedAt(t, tt.order)
			require.Equal(t, tt.want, inOrder(t, s, "c"))
		})
	}
}

func TestTreeOrderOfAFolderAndOfTwins(t *testing.T) {
	s, root := orderedAt(t, "[rb]")
	put(t, root, "collections/c/fb/folder.yaml", "version: 1\nname: fb\norder: [z, in]\n")
	put(t, root, "collections/c/fb/z.yaml", "version: 1\nname: z\nkind: rest\n")
	require.Equal(t, []string{"c/fb/z", "c/fb/in"}, inOrder(t, s, "c/fb"))

	// a request and a folder of one file name can only be made by hand
	put(t, root, "collections/c/rb/in.yaml", "version: 1\nname: in\nkind: rest\n")
	nodes, err := s.Tree()
	require.NoError(t, err)
	twins := nodes[0].Children[:2]
	require.Equal(t, store.Ref("c/rb"), twins[0].Ref)
	require.Equal(t, store.NodeRequest, twins[0].Type)
	require.Equal(t, store.Ref("c/rb"), twins[1].Ref)
	require.Equal(t, store.NodeFolder, twins[1].Type)

	put(t, root, "collections/c/fa.yaml", "version: 1\nname: fa\nkind: rest\n")
	moved, err := s.Shift("c/fa", 1)
	require.NoError(t, err)
	require.True(t, moved)
	require.Equal(t, []string{"rb", "fb", "fa", "ra"}, orderOf(t, s, "c"), "each name is written once")
}

func TestTreeSaysWhatIsAbsent(t *testing.T) {
	s, _ := orderedAt(t, "[gone, rb, '', a/b]")
	nodes, err := s.Tree()
	require.NoError(t, err)
	require.Equal(t, []string{"gone", "", "a/b"}, nodes[0].Absent)
	s, _ = orderedAt(t, "[rb, fa]")
	nodes, err = s.Tree()
	require.NoError(t, err)
	require.Empty(t, nodes[0].Absent)
}

func TestShift(t *testing.T) {
	s, root := orderedAt(t, "")
	shift := func(ref store.Ref, by int, moved bool, want ...string) {
		t.Helper()
		got, err := s.Shift(ref, by)
		require.NoError(t, err)
		require.Equal(t, moved, got)
		require.Equal(t, want, orderOf(t, s, "c"))
	}
	got, err := s.Shift("c/fa", -1)
	require.NoError(t, err)
	require.False(t, got)
	require.NotContains(t, read(t, root, "collections/c/collection.yaml"), "order", "nothing moved, nothing written")
	shift("c/ra", -1, true, "fa", "ra", "fb", "rb") // past a folder
	shift("c/ra", -1, true, "ra", "fa", "fb", "rb")
	shift("c/ra", -1, false, "ra", "fa", "fb", "rb")
	shift("c/fb", 1, true, "ra", "fa", "rb", "fb")
	shift("c/fb", 1, false, "ra", "fa", "rb", "fb")
	require.Equal(t, []string{"c/ra", "c/fa", "c/rb", "c/fb"}, inOrder(t, s, "c"))

	// a folder without folder.yaml gets one
	put(t, root, "collections/c/fb/z.yaml", "version: 1\nname: z\nkind: rest\n")
	moved, err := s.Shift("c/fb/z", -1)
	require.NoError(t, err)
	require.True(t, moved)
	f, err := s.LoadFolder("c/fb")
	require.NoError(t, err)
	require.Equal(t, "fb", f.Name)
	require.Equal(t, []string{"z", "in"}, f.Order)

	// a name that is not there goes once the order is written
	s, _ = orderedAt(t, "[gone, rb]")
	shift("c/rb", 1, true, "fa", "rb", "fb", "ra")
}

func TestShiftRefusals(t *testing.T) {
	s, root := orderedAt(t, "[ra, ra]")
	_, err := s.Shift("c", 1)
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.Shift("c/none", 1)
	require.ErrorIs(t, err, store.ErrNotFound)
	before := read(t, root, "collections/c/collection.yaml")
	_, err = s.Shift("c/ra", 1)
	var fe *store.FileError
	require.ErrorAs(t, err, &fe, "a file that cannot be read is not written over")
	require.Equal(t, before, read(t, root, "collections/c/collection.yaml"))

	s, root = orderedAt(t, "")
	readOnly(t, filepath.Join(root, "collections", "c"), 0o500)
	moved, err := s.Shift("c/ra", 1)
	require.Error(t, err)
	require.False(t, moved)
	readOnly(t, filepath.Join(root, "collections", "c"), 0o300)
	_, err = s.Shift("c/ra", 1)
	require.Error(t, err, "its neighbours cannot be read")
}

func TestOrderFollowsChanges(t *testing.T) {
	for _, tt := range []struct {
		name, order string
		change      func(*store.Store) (store.Ref, error)
		ref         store.Ref
		want        []string
	}{
		{"rename a request", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return s.Rename("c/rb", "New") }, "c/new", []string{"new", "fa", "ra"}},
		{"rename a folder", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return s.Rename("c/fa", "New") }, "c/new", []string{"rb", "new", "ra"}},
		{"rename to a name left in the list", "[rb, fa, new]", func(s *store.Store) (store.Ref, error) { return s.Rename("c/rb", "New") }, "c/new", []string{"new", "fa"}},
		{"rename what is not listed", "[fa]", func(s *store.Store) (store.Ref, error) { return s.Rename("c/rb", "New") }, "c/new", []string{"fa"}},
		{"move a request", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return s.Move("c/rb", "c/fa") }, "c/fa/rb", []string{"fa", "ra"}},
		{"move a folder", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return s.Move("c/fa", "c/fb") }, "c/fb/fa", []string{"rb", "ra"}},
		{"move the last one listed", "[rb]", func(s *store.Store) (store.Ref, error) { return s.Move("c/rb", "c/fb") }, "c/fb/rb", nil},
		{"delete a request", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return "", s.Delete("c/rb") }, "", []string{"fa", "ra"}},
		{"delete a folder", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return "", s.Delete("c/fa") }, "", []string{"rb", "ra"}},
		{"duplicate", "[rb, fa, ra]", func(s *store.Store) (store.Ref, error) { return s.Duplicate("c/rb") }, "c/rb-copy", []string{"rb", "rb-copy", "fa", "ra"}},
		{"duplicate with its name left in the list", "[rb-copy, rb]", func(s *store.Store) (store.Ref, error) { return s.Duplicate("c/rb") }, "c/rb-copy", []string{"rb", "rb-copy"}},
		{"duplicate what is not listed", "[fa]", func(s *store.Store) (store.Ref, error) { return s.Duplicate("c/rb") }, "c/rb-copy", []string{"fa"}},
		{"no list", "", func(s *store.Store) (store.Ref, error) { return s.Rename("c/rb", "New") }, "c/new", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := orderedAt(t, tt.order)
			ref, err := tt.change(s)
			require.NoError(t, err)
			require.Equal(t, tt.ref, ref)
			require.Equal(t, tt.want, orderOf(t, s, "c"))
		})
	}
}

// TestOrderNotWrittenWhenItStays checks that the file, comments and all, is
// left as it is when its list does not change.
func TestOrderNotWrittenWhenItStays(t *testing.T) {
	s, root := orderedAt(t, "[rb] # by hand")
	before := read(t, root, "collections/c/collection.yaml")
	_, err := s.Rename("c/rb", "RB")
	require.NoError(t, err)
	_, err = s.Move("c/ra", "c/fa")
	require.NoError(t, err)
	require.NoError(t, s.Delete("c/fa"))
	require.Equal(t, before, read(t, root, "collections/c/collection.yaml"))
}

// TestOrderOfACollectionRenamed checks that a container keeps its own list.
func TestOrderOfACollectionRenamed(t *testing.T) {
	s, _ := orderedAt(t, "[rb, ra]")
	ref, err := s.Rename("c", "D")
	require.NoError(t, err)
	require.Equal(t, []string{"rb", "ra"}, orderOf(t, s, ref))
	require.NoError(t, s.Delete(ref))
}

func TestBrokenOrderIsLeftAlone(t *testing.T) {
	s, root := orderedAt(t, "[ra, ra]")
	before := read(t, root, "collections/c/collection.yaml")
	_, err := s.Rename("c/ra", "New")
	require.NoError(t, err)
	require.NoError(t, s.Delete("c/rb"))
	require.Equal(t, before, read(t, root, "collections/c/collection.yaml"))
}

func TestOrderKeptError(t *testing.T) {
	err := error(&store.OrderKeptError{Ref: "c/x", Err: store.ErrNotFound})
	require.ErrorIs(t, err, store.ErrNotFound)
	var kept *store.OrderKeptError
	require.True(t, errors.As(err, &kept))
	require.Equal(t, "the order could not be saved: not found", err.Error())
}
