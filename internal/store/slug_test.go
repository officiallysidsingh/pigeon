package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// The two ways Unicode spells "é": one code point (NFC), or "e" followed by
// a combining accent (NFD).
const (
	cafeNFC = "Café"
	cafeNFD = "Café"
)

func TestSlugKeepsLettersOfAnyScript(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Get order", "get-order"},
		{"注文", "注文"},
		{"Заказ №5", "заказ-5"},
		{"ऑर्डर", "ऑर्डर"},
		{cafeNFD, "café"},
		{cafeNFC, "café"},
		{"CAFÉ", "café"},
		{"🐦", "untitled"},
		{"مرحبا 🐦 x", "مرحبا-x"},
		{`a/b\c..d`, "a-b-c-d"},
		{"", "untitled"},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, store.Slug(tt.in), tt.in)
	}
}

// legacySlug is the rule file names were made with before letters of every
// script were kept.
func legacySlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "untitled"
	}
	return b.String()
}

func TestSlugOfAnASCIINameIsUnchanged(t *testing.T) {
	names := []string{"Create order", "GET /v1/users/{id}", "  spaced  out  ", "Already-slug_1", "A  B", "---", "",
		"v2.1 (beta)", "100%", `back\slash`, "../../etc/passwd", "UPPER lower 123", "tab\there", "a.b.c", "~!@#$%^&*()"}
	for _, n := range names {
		require.Equal(t, legacySlug(n), store.Slug(n), n)
	}
}

func TestSlugIsAlwaysOneSafeSegment(t *testing.T) {
	for _, n := range []string{"..", ".", "a/../b", `..\..`, "/", "注文/../作成", "x\x00y", "a∕b", ".hidden", "ａ／ｂ"} {
		got := store.Slug(n)
		require.NotContains(t, got, "/", n)
		require.NotContains(t, got, `\`, n)
		require.NotContains(t, got, ".", n)
		require.NotContains(t, got, "\x00", n)
		require.NotEmpty(t, got, n)
	}
}

func TestExistingASCIIWorkspaceKeepsItsRefs(t *testing.T) {
	s, root := openAt(t)
	req := "version: 1\nname: %s\nkind: rest\nrest:\n  method: GET\n  url: http://x\n"
	put(t, root, "collections/orders-api/collection.yaml", "version: 1\nname: Orders API\n")
	put(t, root, "collections/orders-api/create-order.yaml", strings.Replace(req, "%s", "Create order", 1))
	put(t, root, "collections/orders-api/admin/folder.yaml", "version: 1\nname: Admin\n")
	put(t, root, "collections/orders-api/admin/cancel-order.yaml", strings.Replace(req, "%s", "Cancel order", 1))
	// written by the old rule, which dropped the letter é
	put(t, root, "collections/orders-api/caf.yaml", strings.Replace(req, "%s", cafeNFC, 1))
	put(t, root, "collections/plain/get.yaml", strings.Replace(req, "%s", "Get everything", 1))

	require.Equal(t, []string{"orders-api", "orders-api/admin", "orders-api/admin/cancel-order", "orders-api/caf",
		"orders-api/create-order", "plain", "plain/get"}, refs(t, s))

	// saving and loading use the reference as it is on disk
	r, err := s.LoadRequest("orders-api/caf")
	require.NoError(t, err)
	r.REST.URL = "http://y"
	require.NoError(t, s.SaveRequest("orders-api/caf", r))
	require.FileExists(t, filepath.Join(root, "collections", "orders-api", "caf.yaml"))

	// a new item with an ASCII name gets the file name it always got
	ref, err := s.CreateRequest("orders-api", core.NewREST("List orders"))
	require.NoError(t, err)
	require.Equal(t, store.Ref("orders-api/list-orders"), ref)
	// a moved item keeps its file name, whatever its display name
	moved, err := s.Move("plain/get", "orders-api")
	require.NoError(t, err)
	require.Equal(t, store.Ref("orders-api/get"), moved)
}

// refs lists the reference of every node of the tree, depth first.
func refs(t *testing.T, s *store.Store) []string {
	t.Helper()
	nodes, err := s.Tree()
	require.NoError(t, err)
	var out []string
	var walk func([]store.Node)
	walk = func(ns []store.Node) {
		for _, n := range ns {
			out = append(out, string(n.Ref))
			walk(n.Children)
		}
	}
	walk(nodes)
	return out
}

func TestRefsInAnyScript(t *testing.T) {
	s, root := openAt(t)
	coll, err := s.CreateCollection("注文")
	require.NoError(t, err)
	require.Equal(t, store.Ref("注文"), coll)
	folder, err := s.CreateFolder(coll, "Заказ №5")
	require.NoError(t, err)
	require.Equal(t, store.Ref("注文/заказ-5"), folder)
	r := core.NewREST("作成")
	r.REST.URL = "http://x"
	ref, err := s.CreateRequest(folder, r)
	require.NoError(t, err)
	require.Equal(t, store.Ref("注文/заказ-5/作成"), ref)
	require.FileExists(t, filepath.Join(root, "collections", "注文", "заказ-5", "作成.yaml"))

	got, err := s.LoadRequest("注文/заказ-5/作成")
	require.NoError(t, err)
	require.Equal(t, r, got)
	require.Equal(t, []string{"注文", "注文/заказ-5", "注文/заказ-5/作成"}, refs(t, s))

	// what a reference may not be has not changed
	for _, bad := range []store.Ref{"注文/../作成", "../注文", "/注文", `注文\作成`, "注文//作成", "注文/./作成", "注文/..",
		"注文/", ".", ".."} {
		_, err := s.LoadRequest(bad)
		require.ErrorIs(t, err, store.ErrInvalidRef, string(bad))
	}
	_, err = s.LoadRequest("注文/collection")
	require.ErrorIs(t, err, store.ErrReservedName)
	_, err = s.LoadRequest("注文/заказ-5/folder")
	require.ErrorIs(t, err, store.ErrReservedName)
	_, err = s.LoadRequest("注文")
	require.ErrorIs(t, err, store.ErrInvalidRef, "a request needs a collection")
}

func TestCreateTwoNamesWithTheSameSlug(t *testing.T) {
	s, root := openAt(t)
	a, err := s.CreateCollection("🐦")
	require.NoError(t, err)
	b, err := s.CreateCollection("🚀")
	require.NoError(t, err)
	c, err := s.CreateCollection("✨")
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"untitled", "untitled-2", "untitled-3"}, []store.Ref{a, b, c})
	require.DirExists(t, filepath.Join(root, "collections", "untitled-2"))
	got, err := s.LoadCollection(b)
	require.NoError(t, err)
	require.Equal(t, "🚀", got.Name)

	r1, err := s.CreateRequest(a, core.NewREST("🐦"))
	require.NoError(t, err)
	r2, err := s.CreateRequest(a, core.NewREST("🚀"))
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"untitled/untitled", "untitled/untitled-2"}, []store.Ref{r1, r2})
	require.FileExists(t, filepath.Join(root, "collections", "untitled", "untitled-2.yaml"))

	// a folder and a request share the names of one place
	f, err := s.CreateFolder(a, "✨")
	require.NoError(t, err)
	require.Equal(t, store.Ref("untitled/untitled-3"), f)

	// ASCII names that only differ in punctuation
	x, err := s.CreateRequest(a, core.NewREST("Get x"))
	require.NoError(t, err)
	y, err := s.CreateRequest(a, core.NewREST("get-x!"))
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"untitled/get-x", "untitled/get-x-2"}, []store.Ref{x, y})
}

func TestCreateSameNameIsRefused(t *testing.T) {
	s, root := openAt(t)
	coll, err := s.CreateCollection(cafeNFC)
	require.NoError(t, err)
	require.Equal(t, store.Ref("café"), coll)
	for _, name := range []string{cafeNFC, "CAFÉ", cafeNFD, "café", "CAFÉ"} {
		_, err := s.CreateCollection(name)
		require.ErrorIs(t, err, store.ErrExists, "collection %q", name)
		var taken *store.TakenError
		require.ErrorAs(t, err, &taken)
		require.Equal(t, name, taken.Name)
		require.Equal(t, `"`+name+`" already exists`, err.Error())
	}
	_, err = s.CreateRequest(coll, core.NewREST(cafeNFD))
	require.NoError(t, err)
	_, err = s.CreateFolder(coll, "Menü")
	require.NoError(t, err)
	for _, name := range []string{cafeNFC, "CAFÉ", cafeNFD, "MENÜ", "Menü"} {
		_, err := s.CreateRequest(coll, core.NewREST(name))
		require.ErrorIs(t, err, store.ErrExists, "request %q", name)
		_, err = s.CreateFolder(coll, name)
		require.ErrorIs(t, err, store.ErrExists, "folder %q", name)
	}
	entries, err := os.ReadDir(filepath.Join(root, "collections"))
	require.NoError(t, err)
	require.Len(t, entries, 1, "nothing was made for a refused name")

	// a file that cannot be loaded goes by its file name, as in the tree
	put(t, root, "collections/café/broken.yaml", "- a\n")
	_, err = s.CreateRequest(coll, core.NewREST("Broken"))
	require.ErrorIs(t, err, store.ErrExists)
	// files that are not requests have no name to clash with
	put(t, root, "collections/café/notes.txt", "x")
	_, err = s.CreateRequest(coll, core.NewREST("notes.txt"))
	require.NoError(t, err)
}

func TestRenameAmongNamesWithTheSameSlug(t *testing.T) {
	s, _ := openAt(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	a, err := s.CreateRequest(coll, core.NewREST("A!"))
	require.NoError(t, err)
	b, err := s.CreateRequest(coll, core.NewREST("A?"))
	require.NoError(t, err)
	require.Equal(t, []store.Ref{"c/a", "c/a-2"}, []store.Ref{a, b})

	// the name of another item is refused, even where the file would not move
	_, err = s.Rename(a, "a?")
	require.ErrorIs(t, err, store.ErrExists)
	// a new spelling of its own name keeps the file
	got, err := s.Rename(b, "a??")
	require.NoError(t, err)
	require.Equal(t, b, got)
	// its own name again changes nothing
	got, err = s.Rename(b, "a??")
	require.NoError(t, err)
	require.Equal(t, b, got)
	// a name whose slug is taken gets the next free one
	c, err := s.CreateRequest(coll, core.NewREST("Other"))
	require.NoError(t, err)
	got, err = s.Rename(c, "a.")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/a-3"), got)

	// folders and collections likewise
	f1, err := s.CreateFolder(coll, "🐦")
	require.NoError(t, err)
	f2, err := s.CreateFolder(coll, "Docs")
	require.NoError(t, err)
	got, err = s.Rename(f2, "🚀")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/untitled-2"), got)
	_, err = s.Rename(f1, "🚀")
	require.ErrorIs(t, err, store.ErrExists)
	_, err = s.CreateCollection("🐦")
	require.NoError(t, err)
	got, err = s.Rename(coll, "🚀")
	require.NoError(t, err)
	require.Equal(t, store.Ref("untitled-2"), got)
	_, err = s.Rename(got, "🐦")
	require.ErrorIs(t, err, store.ErrExists)
}

func TestMoveAmongNamesWithTheSameSlug(t *testing.T) {
	s, root := openAt(t)
	from, err := s.CreateCollection("from")
	require.NoError(t, err)
	to, err := s.CreateCollection("to")
	require.NoError(t, err)
	_, err = s.CreateRequest(to, core.NewREST("🐦"))
	require.NoError(t, err)
	_, err = s.CreateFolder(to, "Docs")
	require.NoError(t, err)

	// another name, the same file name: the next free one
	r, err := s.CreateRequest(from, core.NewREST("🚀"))
	require.NoError(t, err)
	got, err := s.Move(r, to)
	require.NoError(t, err)
	require.Equal(t, store.Ref("to/untitled-2"), got)
	f, err := s.CreateFolder(from, "✨")
	require.NoError(t, err)
	got, err = s.Move(f, to)
	require.NoError(t, err)
	require.Equal(t, store.Ref("to/untitled-3"), got)
	require.DirExists(t, filepath.Join(root, "collections", "to", "untitled-3"))

	// the same name is refused, whatever the file is called
	put(t, root, "collections/from/odd.yaml", "version: 1\nname: docs\nkind: rest\n")
	_, err = s.Move("from/odd", to)
	require.ErrorIs(t, err, store.ErrExists)
	var taken *store.TakenError
	require.ErrorAs(t, err, &taken)
	require.Equal(t, "docs", taken.Name)

	// a request that cannot be loaded moves under its file name
	put(t, root, "collections/from/broken.yaml", "- a\n")
	got, err = s.Move("from/broken", to)
	require.NoError(t, err)
	require.Equal(t, store.Ref("to/broken"), got)
}

func TestDuplicateAmongNamesWithTheSameSlug(t *testing.T) {
	s, _ := openAt(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	a, err := s.CreateRequest(coll, core.NewREST("注文"))
	require.NoError(t, err)
	_, err = s.CreateRequest(coll, core.NewREST("注文-copy"))
	require.NoError(t, err)
	dup, err := s.Duplicate(a)
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/注文-copy-2"), dup)
	r, err := s.LoadRequest(dup)
	require.NoError(t, err)
	require.Equal(t, "注文 copy", r.Name)
	_, err = s.Duplicate(a)
	require.ErrorIs(t, err, store.ErrExists)
}

func TestNamesCannotBeReadWithoutPermission(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	folder, err := s.CreateFolder(coll, "Admin")
	require.NoError(t, err)
	other, err := s.CreateCollection("other")
	require.NoError(t, err)

	// the names in c cannot be listed, though its files can be opened
	readOnly(t, filepath.Join(root, "collections", "c"), 0o300)
	_, err = s.CreateFolder(coll, "F")
	require.ErrorIs(t, err, os.ErrPermission)
	_, err = s.CreateRequest(coll, core.NewREST("New"))
	require.ErrorIs(t, err, os.ErrPermission)
	_, err = s.Rename(req, "Other")
	require.ErrorIs(t, err, os.ErrPermission)
	_, err = s.Rename(folder, "Staff")
	require.ErrorIs(t, err, os.ErrPermission)
	_, err = s.Move("other", coll)
	require.ErrorIs(t, err, store.ErrInvalidRef)
	r, err := s.CreateRequest(other, core.NewREST("Mine"))
	require.NoError(t, err)
	_, err = s.Move(r, coll)
	require.ErrorIs(t, err, os.ErrPermission)

	readOnly(t, filepath.Join(root, "collections"), 0o300)
	_, err = s.CreateCollection("New")
	require.ErrorIs(t, err, os.ErrPermission)
}
