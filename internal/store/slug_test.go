package store_test

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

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
	for _, n := range []string{"..", ".", "a/../b", `..\..`, "/", "注文/../作成", "x\x00y", "a\u2215b", ".hidden", "ａ／ｂ",
		"\u2764\ufe0f", "\u2600\ufe0f API", "x\u180bz", "a\U000e0100b", "\u0301", " \u0301abc", "\u3164", "\u3164x\u3164",
		"a\ufe0f\u0301", "\ufe0f\u0301a", "e\u0301\u0301", "\u200d", "a\u034fb", "\u115f\u1160", "x \u0301 y"} {
		got := store.Slug(n)
		require.NotContains(t, got, "/", n)
		require.NotContains(t, got, `\`, n)
		require.NotContains(t, got, ".", n)
		require.NotContains(t, got, "\x00", n)
		require.NotEmpty(t, got, n)
		for i, r := range got {
			require.False(t, unicode.Is(unicode.Variation_Selector, r), "%q: %U in %q", n, r, got)
			require.False(t, unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r), "%q: %U in %q", n, r, got)
			require.False(t, i == 0 && unicode.IsMark(r), "%q: %q starts with a mark", n, got)
		}
		require.False(t, strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-"), "%q: %q", n, got)
	}
}

func TestSlugIsNeverInvisible(t *testing.T) {
	tests := []struct{ in, want string }{
		{"\u2764\ufe0f", "untitled"},                 // a heart and the selector that draws it as an emoji
		{"\u2600\ufe0f API", "api"},                  // a sun, likewise
		{"x\u180bz", "xz"},                           // a Mongolian variation selector
		{"a\U000e0100b", "ab"},                       // a selector of the supplement
		{"\u0301", "untitled"},                       // a combining accent alone
		{" \u0301abc", "abc"},                        // one with nothing to combine with
		{"\u3164", "untitled"},                       // the Hangul filler, a letter that draws nothing
		{"a \u0301b", "a-b"},                         // a stray mark separates like any other character
		{"e\u0301\u0323x", "\u1eb9\u0301x"},          // marks after a letter are kept
		{"ऑर्डर", "ऑर्डर"},                           // as are the marks of a script that needs them
		{"\u2764\ufe0f\u200d\U0001f525", "untitled"}, // a joined emoji
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, store.Slug(tt.in), "%q", tt.in)
	}
}

func TestSlugFoldsAfterLowerCasing(t *testing.T) {
	// lower-casing can leave a letter and a mark that compose
	for _, pair := range [][2]string{
		{"\u0130\u0301", "\u00ed"}, // I with dot above, then an acute: i-acute
		{"\u0386\u0345", "\u1fb4"}, // Greek capital alpha with tonos, then iota subscript
		{"\u0391\u0301\u0345", "\u1fb4"},
	} {
		require.Equal(t, store.Slug(pair[1]), store.Slug(pair[0]), "%q and %q", pair[0], pair[1])
		s := open(t)
		_, err := s.CreateCollection(pair[1])
		require.NoError(t, err)
		_, err = s.CreateCollection(pair[0])
		require.ErrorIs(t, err, store.ErrExists, "%q and %q are the same name", pair[0], pair[1])
	}
}

func TestSlugIsAtMost150Bytes(t *testing.T) {
	cjk := strings.Repeat("注", 100)
	got := store.Slug(cjk)
	require.Equal(t, strings.Repeat("注", 50), got, "cut between letters")
	require.True(t, utf8.ValidString(got))
	require.True(t, strings.HasPrefix(cjk, got))

	ascii := strings.Repeat("a", 150)
	require.Equal(t, ascii, store.Slug(ascii))
	require.Equal(t, ascii, store.Slug(ascii+"b"))
	// a letter of two bytes that would straddle the limit is left out
	require.Equal(t, strings.Repeat("a", 149), store.Slug(strings.Repeat("a", 149)+"\u00e9\u00e9"))
	// no dash is left at the end
	require.Equal(t, strings.Repeat("a", 149), store.Slug(strings.Repeat("a", 149)+" b"))
	// a letter is not parted from its marks: here the limit falls between them
	base := strings.Repeat("a", 144)
	marked := "\u0915\u094d\u0937" // ka, virama, ssa: 9 bytes
	got = store.Slug(base + marked)
	require.Equal(t, base+"\u0915\u094d", got, "ssa does not fit; ka keeps its mark")
	got = store.Slug(strings.Repeat("a", 146) + "x\u0301\u0302\u0303\u0304")
	require.Equal(t, strings.Repeat("a", 146), got, "x goes with the marks that did not all fit")
	for _, n := range []string{cjk, ascii + "b", base + marked, strings.Repeat("e\u0301\u0323", 80), strings.Repeat("ab ", 80)} {
		got := store.Slug(n)
		require.LessOrEqual(t, len(got), 150, n)
		require.True(t, utf8.ValidString(got), n)
		last, _ := utf8.DecodeLastRuneInString(got)
		require.NotEqual(t, '-', last, n)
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

// TestRenameToANameTheFileSystemMayTakeForItsOwn renames items to names
// whose slug a file system that ignores case, or the form of a sigma,
// takes for the file they are in. Whatever the file system, the item
// keeps one file, and no number is added to its name.
func TestRenameToANameTheFileSystemMayTakeForItsOwn(t *testing.T) {
	s, root := openAt(t)
	req := "version: 1\nname: %s\nkind: rest\nrest:\n  method: GET\n  url: http://x\n"
	put(t, root, "collections/c/Abc.yaml", strings.Replace(req, "%s", "Abc", 1))
	got, err := s.Rename("c/Abc", "abc")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/abc"), got)
	require.Equal(t, []string{"c", "c/abc"}, refs(t, s))

	sigma, err := s.CreateRequest("c", core.NewREST("ας"))
	require.NoError(t, err)
	got, err = s.Rename(sigma, "ασ")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/ασ"), got)
	require.Equal(t, []string{"c", "c/abc", "c/ασ"}, refs(t, s))
	r, err := s.LoadRequest(got)
	require.NoError(t, err)
	require.Equal(t, "ασ", r.Name)

	folder, err := s.CreateFolder("c", "οδος")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/οδος"), folder)
	got, err = s.Rename(folder, "οδοσ")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/οδοσ"), got)

	require.NoError(t, s.SaveEnvironment(core.Environment{Name: "ας"}))
	require.NoError(t, s.RenameEnvironment("ας", core.Environment{Name: "ασ"}))
	require.Equal(t, []string{"ασ.yaml"}, envFiles(t, root))
	env, err := s.LoadEnvironment("ασ")
	require.NoError(t, err)
	require.Equal(t, "ασ", env.Name)
}

func TestMoveIntoThePlaceItIsInChangesNothing(t *testing.T) {
	s, root := openAt(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	req, err := s.CreateRequest(coll, core.NewREST("Straße"))
	require.NoError(t, err)
	folder, err := s.CreateFolder(coll, "Größe")
	require.NoError(t, err)
	inner, err := s.CreateRequest(folder, core.NewREST("Maß"))
	require.NoError(t, err)
	before := refs(t, s)

	for ref, parent := range map[store.Ref]store.Ref{req: coll, folder: coll, inner: folder} {
		got, err := s.Move(ref, parent)
		require.NoError(t, err, ref)
		require.Equal(t, ref, got)
	}
	require.Equal(t, before, refs(t, s))
	require.FileExists(t, filepath.Join(root, "collections", "c", "straße.yaml"))

	// what is not there is still not found
	_, err = s.Move("c/ghost", coll)
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestSlugIsNeverEmpty(t *testing.T) {
	marks := strings.Repeat("́", 100)
	got := store.Slug("x" + marks)
	require.NotEmpty(t, got)
	require.LessOrEqual(t, len(got), 150)
	require.True(t, strings.HasPrefix(got, "x"), "%q", got)
	require.True(t, utf8.ValidString(got))
	require.Equal(t, "x"+strings.Repeat("\u0301", 16), got, "no more marks than any writing puts on a letter")
	got = store.Slug("ab" + marks)
	require.Equal(t, "ab"+strings.Repeat("\u0301", 16), got)
	// a long name made of such letters is cut between them, and never to nothing
	got = store.Slug(strings.Repeat("x"+marks, 20))
	require.Equal(t, strings.Repeat("x"+strings.Repeat("\u0301", 16), 4), got)
	// marks of four bytes each: a letter with all it keeps still fits
	got = store.Slug(strings.Repeat("\U00010a0d", 2) + strings.Repeat("\U000e0100", 3) + "y" + strings.Repeat("\U0001e8d0", 100) + "z")
	require.Equal(t, "y"+strings.Repeat("\U0001e8d0", 16)+"z", got)
	require.Equal(t, "untitled", store.Slug(marks))

	// a name like that can be given to anything
	s, root := openAt(t)
	name := "x" + marks
	coll, err := s.CreateCollection(name)
	require.NoError(t, err)
	require.Equal(t, store.Ref(store.Slug(name)), coll)
	ref, err := s.CreateRequest(coll, core.NewREST(name))
	require.NoError(t, err)
	r, err := s.LoadRequest(ref)
	require.NoError(t, err)
	require.Equal(t, name, r.Name)
	_, err = s.CreateFolder(coll, name+"!")
	require.NoError(t, err)
	require.NoError(t, s.SaveEnvironment(core.Environment{Name: name}))
	require.Equal(t, []string{store.Slug(name) + ".yaml"}, envFiles(t, root))
	env, err := s.LoadEnvironment(name)
	require.NoError(t, err)
	require.Equal(t, name, env.Name)
}

// TestSlugOfGeneratedNames makes names out of the pieces that have gone
// wrong before, with a fixed seed, and checks what every slug must be.
func TestSlugOfGeneratedNames(t *testing.T) {
	pieces := []string{"a", "Z", "9", "é", "é", "ß", "İ", "Σ", "ς", "注", "文", "ऑ", "र्", "क", "्", "́", "̣",
		"ͅ", "️", "᠋", "\U000e0100", "ㅤ", "\u200d", "͏", "❤", "☀", "🐦", "🚀", " ", "-", "_", "/", `\`,
		".", "..", "\x00", "№", "مرحبا", "Заказ", strings.Repeat("́", 90), strings.Repeat("注", 60), strings.Repeat("a", 149),
		strings.Repeat("-", 200), strings.Repeat("ẹ́", 40), strings.Repeat("️", 80)}
	rng := rand.New(rand.NewPCG(2026, 12))
	for range 500 {
		var b strings.Builder
		for range 1 + rng.IntN(12) {
			b.WriteString(pieces[rng.IntN(len(pieces))])
		}
		name := b.String()
		got := store.Slug(name)
		require.NotEmpty(t, got, "%q", name)
		require.LessOrEqual(t, len(got), 150, "%q", name)
		require.True(t, utf8.ValidString(got), "%q", name)
		require.False(t, strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-"), "%q: %q", name, got)
		require.False(t, strings.ContainsAny(got, `/\.`+"\x00"), "%q: %q", name, got)
		for i, r := range got {
			require.False(t, i == 0 && unicode.IsMark(r), "%q: %q starts with a mark", name, got)
			require.False(t, unicode.Is(unicode.Variation_Selector, r), "%q: %U", name, r)
			require.False(t, unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r), "%q: %U", name, r)
		}
		require.Equal(t, got, store.Slug(got), "%q: the slug of a slug is itself", name)
	}
}
