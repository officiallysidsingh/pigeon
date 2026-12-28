package store_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestRoundTripExamples(t *testing.T) {
	for _, name := range []string{"create-order.yaml", "check-rate-limit.yaml"} {
		t.Run(name, func(t *testing.T) {
			s, root := openAt(t)
			coll, err := s.CreateCollection("c")
			require.NoError(t, err)
			want := testdata(t, name)
			put(t, root, "collections/c/orig.yaml", string(want))

			r, err := s.LoadRequest(store.Ref("c/orig"))
			require.NoError(t, err)
			require.NoError(t, s.SaveRequest(store.Ref(string(coll)+"/copy"), r))

			got, err := os.ReadFile(filepath.Join(root, "collections", "c", "copy.yaml"))
			require.NoError(t, err)
			require.Equal(t, string(want), string(got))
		})
	}
}

func TestLoadRESTExampleValues(t *testing.T) {
	s, root := openAt(t)
	_, err := s.CreateCollection("c")
	require.NoError(t, err)
	put(t, root, "collections/c/o.yaml", string(testdata(t, "create-order.yaml")))
	r, err := s.LoadRequest("c/o")
	require.NoError(t, err)
	require.Equal(t, core.Request{
		Name: "Create order",
		Kind: core.KindREST,
		REST: &core.RESTSpec{
			Method:          "POST",
			URL:             "{{base_url}}/v1/orders",
			Params:          []core.Pair{{Name: "dry_run", Value: "false", Enabled: true}},
			Headers:         []core.Pair{{Name: "Content-Type", Value: "application/json", Enabled: true}},
			Body:            core.Body{Type: core.BodyJSON, Content: "{\"item\": \"book\", \"qty\": 2}\n"},
			Timeout:         30 * time.Second,
			FollowRedirects: true,
			VerifyTLS:       true,
		},
		Auth: core.Auth{Type: core.AuthBearer, Token: "{{token}}"},
	}, r)
}

func TestRoundTripAllFields(t *testing.T) {
	s := open(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	r := core.NewREST("Everything")
	r.REST.URL = "http://x"
	r.REST.Timeout = 90 * time.Second
	r.REST.FollowRedirects = false
	r.REST.VerifyTLS = false
	r.REST.Body = core.Body{
		Type: core.BodyMultipart,
		Form: []core.Pair{{Name: "a", Value: "b"}},
		Parts: []core.Part{
			{Name: "p", Value: "v", Enabled: true},
			{Name: "f", File: "x.bin"},
		},
		File: "body.bin",
	}
	r.Auth = core.Auth{Type: core.AuthAPIKey, HeaderName: "X-Key", HeaderValue: "v",
		Username: "u", Password: "p"}
	ref, err := s.CreateRequest(coll, r)
	require.NoError(t, err)
	got, err := s.LoadRequest(ref)
	require.NoError(t, err)
	require.Equal(t, r, got)

	g := core.NewGRPC("G")
	g.GRPC.Target = "h:1"
	g.GRPC.Messages = []string{`{"text": "{{a}}"}`, "", "{\n  \"text\": \"b\"\n}\n"}
	g.GRPC.TLS = core.TLSInsecure
	g.GRPC.Discovery = core.Discovery{Source: core.DiscoveryProto,
		ProtoFiles: []string{"a.proto"}, ImportPaths: []string{"."}}
	g.GRPC.Service, g.GRPC.Method, g.GRPC.Message = "s.S", "M", "{}"
	g.GRPC.Metadata = []core.Pair{{Name: "k", Value: "v", Enabled: true}}
	g.GRPC.Timeout = 5 * time.Second
	gref, err := s.CreateRequest(coll, g)
	require.NoError(t, err)
	gg, err := s.LoadRequest(gref)
	require.NoError(t, err)
	require.Equal(t, g, gg)
}

func TestDefaultsWhenFieldsAbsent(t *testing.T) {
	s, root := openAt(t)
	_, err := s.CreateCollection("c")
	require.NoError(t, err)
	put(t, root, "collections/c/min.yaml", `version: 1
name: Min
kind: rest
rest:
  method: GET
  url: http://x
  params:
    - {name: a, value: b}
`)
	put(t, root, "collections/c/g.yaml", `version: 1
name: G
kind: grpc
`)
	put(t, root, "collections/c/r.yaml", `version: 1
name: R
kind: rest
`)
	r, err := s.LoadRequest("c/min")
	require.NoError(t, err)
	require.True(t, r.REST.FollowRedirects)
	require.True(t, r.REST.VerifyTLS)
	require.Equal(t, 30*time.Second, r.REST.Timeout)
	require.Equal(t, core.BodyNone, r.REST.Body.Type)
	require.Equal(t, core.AuthInherit, r.Auth.Type)
	require.Equal(t, []core.Pair{{Name: "a", Value: "b", Enabled: true}}, r.REST.Params,
		"enabled defaults to true")

	g, err := s.LoadRequest("c/g")
	require.NoError(t, err)
	require.Equal(t, core.TLSPlaintext, g.GRPC.TLS)
	require.Equal(t, core.DiscoveryReflection, g.GRPC.Discovery.Source)
	require.Zero(t, g.GRPC.Timeout)

	rr, err := s.LoadRequest("c/r")
	require.NoError(t, err)
	require.Equal(t, "GET", rr.REST.Method)
}

func TestLoadRequestErrors(t *testing.T) {
	s, root := openAt(t)
	_, err := s.CreateCollection("c")
	require.NoError(t, err)
	tests := []struct{ name, body, want string }{
		{"empty", "", "empty"},
		{"list", "- a\n", "yaml"},
		{"no version", "name: x\nkind: rest\n", "missing version"},
		{"newer", "version: 2\nname: x\nkind: rest\n", "unsupported version 2"},
		{"unknown field", "version: 1\nname: x\nkind: rest\nbogus: 1\n", "bogus"},
		{"unknown kind", "version: 1\nname: x\nkind: soap\n", `unknown kind "soap"`},
		{"bad timeout", "version: 1\nname: x\nkind: rest\nrest:\n  timeout: soon\n", "timeout"},
		{"bad grpc timeout", "version: 1\nname: x\nkind: grpc\ngrpc:\n  timeout: soon\n", "timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			put(t, root, "collections/c/bad.yaml", tt.body)
			_, err := s.LoadRequest("c/bad")
			var fe *store.FileError
			require.ErrorAs(t, err, &fe)
			require.Equal(t, filepath.Join(root, "collections", "c", "bad.yaml"), fe.Path)
			require.ErrorContains(t, err, tt.want)
			require.ErrorContains(t, err, "bad.yaml")
		})
	}
}

func TestLoadRequestMissing(t *testing.T) {
	s := open(t)
	_, err := s.LoadRequest("c/nope")
	require.ErrorIs(t, err, store.ErrNotFound)
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
}

func TestSaveRequestRejectsUnsavable(t *testing.T) {
	s := open(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	for name, r := range map[string]core.Request{
		"bad kind": {Name: "x", Kind: "soap"},
		"rest nil": {Name: "x", Kind: core.KindREST},
		"grpc nil": {Name: "x", Kind: core.KindGRPC},
	} {
		err := s.SaveRequest(store.Ref(string(coll)+"/x"), r)
		require.Error(t, err, name)
	}
	r := core.NewREST("x")
	require.ErrorIs(t, s.SaveRequest("nope/x", r), store.ErrNotFound)
}

func TestSaveRequestWithoutURLRoundTrips(t *testing.T) {
	s, root := openAt(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)

	draft := core.NewREST("Draft")
	draft.REST.Body = core.Body{Type: core.BodyJSON, Content: "{}"}
	ref, err := s.CreateRequest(coll, draft)
	require.NoError(t, err)
	require.NoError(t, s.SaveRequest(ref, draft))
	got, err := s.LoadRequest(ref)
	require.NoError(t, err)
	require.Equal(t, draft, got)
	b, err := os.ReadFile(filepath.Join(root, "collections", "c", "draft.yaml"))
	require.NoError(t, err)
	require.Contains(t, string(b), "\n  url: \"\"\n", "an empty URL, as the format writes it")

	// a gRPC request with no target and no method picked
	call := core.NewGRPC("Call")
	gref, err := s.CreateRequest(coll, call)
	require.NoError(t, err)
	gotCall, err := s.LoadRequest(gref)
	require.NoError(t, err)
	require.Equal(t, "Call", gotCall.Name)
	require.Equal(t, core.KindGRPC, gotCall.Kind)
	require.Empty(t, gotCall.GRPC.Target+gotCall.GRPC.Service+gotCall.GRPC.Method)
	require.NoError(t, gotCall.ValidateDraft())

	// nor one that reads proto files and names none yet
	files := core.NewGRPC("Files")
	files.GRPC.Discovery.Source = core.DiscoveryProto
	fref, err := s.CreateRequest(coll, files)
	require.NoError(t, err)
	gotFiles, err := s.LoadRequest(fref)
	require.NoError(t, err)
	require.Equal(t, core.DiscoveryProto, gotFiles.GRPC.Discovery.Source)
	require.Empty(t, gotFiles.GRPC.Discovery.ProtoFiles)
	require.NoError(t, gotFiles.ValidateDraft())

	// none is a broken file in the tree
	nodes, err := s.Tree()
	require.NoError(t, err)
	require.Len(t, nodes[0].Children, 3)
	for _, n := range nodes[0].Children {
		require.NoError(t, n.Err, n.Ref)
	}
}

func TestSaveRequestMode0600(t *testing.T) {
	s, root := openAt(t)
	_, ref := seed(t, s)
	fi, err := os.Stat(filepath.Join(root, "collections", "c", "get-x.yaml"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	require.NoError(t, s.SaveRequest(ref, core.NewREST("Get x")))
	fi, err = os.Stat(filepath.Join(root, "collections", "c", "get-x.yaml"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	cfi, err := os.Stat(filepath.Join(root, "collections", "c"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), cfi.Mode().Perm())

	entries, err := os.ReadDir(filepath.Join(root, "collections", "c"))
	require.NoError(t, err)
	for _, e := range entries {
		require.NotContains(t, e.Name(), "tmp", "no temp file left behind")
	}
}

func TestCreateRequestClash(t *testing.T) {
	s := open(t)
	coll, _ := seed(t, s)
	_, err := s.CreateRequest(coll, core.NewREST("Get x"))
	require.ErrorIs(t, err, store.ErrExists)

	// A folder with the same slug clashes too, in both directions.
	_, err = s.CreateFolder(coll, "Get x")
	require.ErrorIs(t, err, store.ErrExists)
	f, err := s.CreateFolder(coll, "Sub")
	require.NoError(t, err)
	_, err = s.CreateRequest(coll, core.NewREST("Sub"))
	require.ErrorIs(t, err, store.ErrExists)
	_ = f

	_, err = s.CreateRequest("missing", core.NewREST("a"))
	require.ErrorIs(t, err, store.ErrNotFound)
	_, err = s.CreateRequest("..", core.NewREST("a"))
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.CreateRequest("", core.NewREST("a"))
	require.ErrorIs(t, err, store.ErrInvalidRef)
}

func TestReservedName(t *testing.T) {
	s := open(t)
	coll, req := seed(t, s)
	for _, name := range []string{"collection", "Folder", "FOLDER!"} {
		_, err := s.CreateRequest(coll, core.NewREST(name))
		require.ErrorIs(t, err, store.ErrReservedName, name)
	}
	_, err := s.Rename(req, "collection")
	require.ErrorIs(t, err, store.ErrReservedName)
	require.ErrorIs(t, s.SaveRequest("c/collection", core.NewREST("x")), store.ErrReservedName)
	_, err = s.LoadRequest("c/folder")
	require.ErrorIs(t, err, store.ErrReservedName)
}

func TestRequestRefNeedsCollection(t *testing.T) {
	s := open(t)
	_, err := s.LoadRequest("lonely")
	require.ErrorIs(t, err, store.ErrInvalidRef)
}

func TestRenameMovesFile(t *testing.T) {
	s, root := openAt(t)
	_, req := seed(t, s)
	got, err := s.Rename(req, "Fetch the X")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/fetch-the-x"), got)
	require.NoFileExists(t, filepath.Join(root, "collections", "c", "get-x.yaml"))
	r, err := s.LoadRequest(got)
	require.NoError(t, err)
	require.Equal(t, "Fetch the X", r.Name)
	require.Equal(t, "http://x", r.REST.URL)

	// Same slug, different display name: stays in place.
	same, err := s.Rename(got, "fetch the x!")
	require.NoError(t, err)
	require.Equal(t, got, same)
	r, err = s.LoadRequest(same)
	require.NoError(t, err)
	require.Equal(t, "fetch the x!", r.Name)

	// Clash.
	_, err = s.CreateRequest("c", core.NewREST("Other"))
	require.NoError(t, err)
	_, err = s.Rename(got, "Other")
	require.ErrorIs(t, err, store.ErrExists)

	_, err = s.Rename("c/ghost", "x")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestRenameFolderAndCollection(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	folder, err := s.CreateFolder(coll, "Admin")
	require.NoError(t, err)
	inner, err := s.CreateRequest(folder, core.NewREST("Cancel"))
	require.NoError(t, err)
	_ = req

	nf, err := s.Rename(folder, "Staff")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/staff"), nf)
	f, err := s.LoadFolder(nf)
	require.NoError(t, err)
	require.Equal(t, "Staff", f.Name)
	_, err = s.LoadRequest(store.Ref("c/staff/cancel"))
	require.NoError(t, err)
	require.NoDirExists(t, filepath.Join(root, "collections", "c", "admin"))
	_ = inner

	nc, err := s.Rename(coll, "Orders API")
	require.NoError(t, err)
	require.Equal(t, store.Ref("orders-api"), nc)
	c, err := s.LoadCollection(nc)
	require.NoError(t, err)
	require.Equal(t, "Orders API", c.Name)
	_, err = s.LoadRequest("orders-api/staff/cancel")
	require.NoError(t, err)

	// Same slug: rename in place.
	again, err := s.Rename(nc, "orders api")
	require.NoError(t, err)
	require.Equal(t, nc, again)

	other, err := s.CreateCollection("Other")
	require.NoError(t, err)
	_, err = s.Rename(other, "Orders API")
	require.ErrorIs(t, err, store.ErrExists)
}

func TestMove(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	folder, err := s.CreateFolder(coll, "Admin")
	require.NoError(t, err)
	other, err := s.CreateCollection("Other")
	require.NoError(t, err)

	got, err := s.Move(req, folder)
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/admin/get-x"), got)
	require.NoFileExists(t, filepath.Join(root, "collections", "c", "get-x.yaml"))
	_, err = s.LoadRequest(got)
	require.NoError(t, err)

	gotF, err := s.Move(folder, other)
	require.NoError(t, err)
	require.Equal(t, store.Ref("other/admin"), gotF)
	_, err = s.LoadRequest("other/admin/get-x")
	require.NoError(t, err)

	_, err = s.Move(coll, other)
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.Move(gotF, gotF)
	require.ErrorIs(t, err, store.ErrInvalidRef)
	sub, err := s.CreateFolder(gotF, "Deep")
	require.NoError(t, err)
	_, err = s.Move(gotF, sub)
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.Move(gotF, "nowhere")
	require.ErrorIs(t, err, store.ErrNotFound)
	_, err = s.Move("other/ghost", coll)
	require.ErrorIs(t, err, store.ErrNotFound)
	_, err = s.Move(gotF, "")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.Move("", coll)
	require.ErrorIs(t, err, store.ErrInvalidRef)

	// Clash at the destination.
	_, err = s.CreateRequest(coll, core.NewREST("Get x"))
	require.NoError(t, err)
	_, err = s.CreateRequest(other, core.NewREST("Get x"))
	require.NoError(t, err)
	_, err = s.Move("other/get-x", coll)
	require.ErrorIs(t, err, store.ErrExists)

	// A request cannot be moved into another request.
	_, err = s.Move("other/get-x", "c/get-x")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestDuplicate(t *testing.T) {
	s := open(t)
	_, req := seed(t, s)
	dup, err := s.Duplicate(req)
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/get-x-copy"), dup)
	r, err := s.LoadRequest(dup)
	require.NoError(t, err)
	require.Equal(t, "Get x copy", r.Name)
	require.Equal(t, "http://x", r.REST.URL)

	_, err = s.Duplicate(req)
	require.ErrorIs(t, err, store.ErrExists)
	_, err = s.Duplicate("c/ghost")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestDelete(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	require.NoError(t, s.Delete(req))
	require.NoFileExists(t, filepath.Join(root, "collections", "c", "get-x.yaml"))
	require.ErrorIs(t, s.Delete(req), store.ErrNotFound)
	require.ErrorIs(t, s.Delete(".."), store.ErrInvalidRef)
	require.NoError(t, s.Delete(coll))
	require.NoDirExists(t, filepath.Join(root, "collections", "c"))
}

func TestDeleteFolderRemovesChildren(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	folder, err := s.CreateFolder(coll, "Admin")
	require.NoError(t, err)
	sub, err := s.CreateFolder(folder, "Deep")
	require.NoError(t, err)
	_, err = s.CreateRequest(sub, core.NewREST("Leaf"))
	require.NoError(t, err)

	require.NoError(t, s.Delete(folder))
	require.NoDirExists(t, filepath.Join(root, "collections", "c", "admin"))
	_, err = s.LoadRequest("c/admin/deep/leaf")
	require.ErrorIs(t, err, store.ErrNotFound)
	_, err = s.LoadRequest("c/get-x")
	require.NoError(t, err, "siblings survive")
}

func TestAuthChainOrder(t *testing.T) {
	s := open(t)
	coll, _ := seed(t, s)
	require.NoError(t, s.SaveCollection(coll, core.Collection{Name: "c",
		Auth: core.Auth{Type: core.AuthBearer, Token: "coll"}}))
	outer, err := s.CreateFolder(coll, "Outer")
	require.NoError(t, err)
	require.NoError(t, s.SaveFolder(outer, core.Folder{Name: "Outer",
		Auth: core.Auth{Type: core.AuthBasic, Username: "outer"}}))
	inner, err := s.CreateFolder(outer, "Inner")
	require.NoError(t, err)
	require.NoError(t, s.SaveFolder(inner, core.Folder{Name: "Inner",
		Auth: core.Auth{Type: core.AuthAPIKey, HeaderName: "inner"}}))
	r := core.NewREST("Leaf")
	r.Auth = core.Auth{Type: core.AuthInherit}
	ref, err := s.CreateRequest(inner, r)
	require.NoError(t, err)

	chain, err := s.AuthChain(ref)
	require.NoError(t, err)
	require.Equal(t, []core.Auth{
		{Type: core.AuthInherit},
		{Type: core.AuthAPIKey, HeaderName: "inner"},
		{Type: core.AuthBasic, Username: "outer"},
		{Type: core.AuthBearer, Token: "coll"},
	}, chain)

	_, err = s.AuthChain("c/ghost")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestAuthChainBrokenMetadata(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	f, err := s.CreateFolder(coll, "F")
	require.NoError(t, err)
	ref, err := s.CreateRequest(f, core.NewREST("Leaf"))
	require.NoError(t, err)
	put(t, root, "collections/c/f/folder.yaml", "- nope\n")
	_, err = s.AuthChain(ref)
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)

	put(t, root, "collections/c/f/folder.yaml", "version: 1\nname: F\n")
	put(t, root, "collections/c/collection.yaml", "- nope\n")
	_, err = s.AuthChain(ref)
	require.ErrorAs(t, err, &fe)
}

func TestRefCannotEscapeWorkspace(t *testing.T) {
	s := open(t)
	for _, ref := range []store.Ref{"../x", "a/../../x", "/etc/passwd", "a//b", ""} {
		_, err := s.LoadRequest(ref)
		require.ErrorIs(t, err, store.ErrInvalidRef, string(ref))
	}
}

func TestEveryMethodValidatesRefs(t *testing.T) {
	s := open(t)
	bad := []store.Ref{"../x", "a/../../x", "/etc/passwd", "a//b", "", `a\b`, "a/",
		".", "a/./b", "./a", "a/."}
	for _, ref := range bad {
		name := string(ref)
		r := core.NewREST("x")
		require.ErrorIs(t, s.SaveRequest(ref, r), store.ErrInvalidRef, name)
		_, err := s.CreateRequest(ref, r)
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		_, err = s.CreateFolder(ref, "x")
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		_, err = s.Rename(ref, "x")
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		_, err = s.Move(ref, "c")
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		_, err = s.Duplicate(ref)
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		require.ErrorIs(t, s.Delete(ref), store.ErrInvalidRef, name)
		_, err = s.LoadCollection(ref)
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		require.ErrorIs(t, s.SaveCollection(ref, core.Collection{}), store.ErrInvalidRef, name)
		_, err = s.LoadFolder(ref)
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		require.ErrorIs(t, s.SaveFolder(ref, core.Folder{}), store.ErrInvalidRef, name)
		_, err = s.Shift(ref, 1)
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
		_, err = s.AuthChain(ref)
		require.ErrorIs(t, err, store.ErrInvalidRef, name)
	}
}

func TestRenameBrokenRequestFails(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/bad.yaml", "- nope\n")
	_, err := s.Rename("c/bad", "good")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	require.FileExists(t, filepath.Join(root, "collections", "c", "bad.yaml"))
}

func TestEmptyListsAreWrittenForGRPCDiscovery(t *testing.T) {
	s, root := openAt(t)
	coll, err := s.CreateCollection("c")
	require.NoError(t, err)
	g := core.NewGRPC("G")
	g.GRPC.Target = "h:1"
	_, err = s.CreateRequest(coll, g)
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(root, "collections", "c", "g.yaml"))
	require.NoError(t, err)
	require.Contains(t, string(b), "    proto_files: []\n    import_paths: []\n")
	require.NotContains(t, string(b), "timeout")
}

// outside makes a directory outside the workspace holding things that must
// never be read, written or removed, and a symlink to it inside collections/.
func outside(t *testing.T, root string) string {
	t.Helper()
	out := t.TempDir()
	put(t, out, "sub/keep.txt", "keep")
	put(t, out, "secret.yaml", "version: 1\nname: Secret\nkind: rest\n")
	require.NoError(t, os.Symlink(out, filepath.Join(root, "collections", "link")))
	return out
}

func TestSymlinkedDirectoryComponentIsRefused(t *testing.T) {
	s, root := openAt(t)
	out := outside(t, root)

	_, err := s.LoadRequest("link/secret")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	require.ErrorIs(t, s.SaveRequest("link/x", core.NewREST("x")), store.ErrInvalidRef)
	require.ErrorIs(t, s.Delete("link/sub"), store.ErrInvalidRef)
	require.ErrorIs(t, s.Delete("link"), store.ErrInvalidRef)
	_, err = s.CreateFolder("link", "f")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.CreateRequest("link", core.NewREST("x"))
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.Rename("link/sub", "y")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.LoadCollection("link")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	require.ErrorIs(t, s.SaveCollection("link", core.Collection{Name: "x"}), store.ErrInvalidRef)
	_, err = s.LoadFolder("link/sub")
	require.ErrorIs(t, err, store.ErrInvalidRef)

	coll, req := seed(t, s)
	_, err = s.Move(req, "link")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_ = coll

	require.FileExists(t, filepath.Join(out, "sub", "keep.txt"))
	require.NoFileExists(t, filepath.Join(out, "x.yaml"))
	require.NoFileExists(t, filepath.Join(out, "collection.yaml"))
	require.NoDirExists(t, filepath.Join(out, "f"))
	require.FileExists(t, filepath.Join(root, "collections", "c", "get-x.yaml"))
}

func TestSymlinkedRequestFileIsRefused(t *testing.T) {
	s, root := openAt(t)
	out := outside(t, root)
	coll, _ := seed(t, s)
	require.NoError(t, os.Symlink(filepath.Join(out, "secret.yaml"),
		filepath.Join(root, "collections", "c", "x.yaml")))

	_, err := s.LoadRequest("c/x")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	require.ErrorIs(t, s.SaveRequest("c/x", core.NewREST("x")), store.ErrInvalidRef)
	require.ErrorIs(t, s.Delete("c/x"), store.ErrInvalidRef)
	_, err = s.Rename("c/x", "z")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_, err = s.Duplicate("c/x")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	_ = coll

	b, err := os.ReadFile(filepath.Join(out, "secret.yaml"))
	require.NoError(t, err)
	require.Equal(t, "version: 1\nname: Secret\nkind: rest\n", string(b))
}

func TestAuthSource(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	outer, err := s.CreateFolder(coll, "Outer")
	require.NoError(t, err)
	inner, err := s.CreateFolder(outer, "Inner")
	require.NoError(t, err)
	r := core.NewREST("Leaf")
	ref, err := s.CreateRequest(inner, r)
	require.NoError(t, err)
	check := func(want store.AuthSource, above store.AuthSource) {
		t.Helper()
		got, err := s.AuthSource(ref)
		require.NoError(t, err)
		require.Equal(t, want, got)
		got, err = s.AuthSourceAbove(ref)
		require.NoError(t, err)
		require.Equal(t, above, got)
	}

	// nothing sets auth
	check(store.AuthSource{}, store.AuthSource{})

	// the collection
	require.NoError(t, s.SaveCollection(coll, core.Collection{Name: "C", Auth: core.Auth{Type: core.AuthBearer}}))
	fromColl := store.AuthSource{Kind: "collection", Name: "C", Type: core.AuthBearer}
	check(fromColl, fromColl)

	// a nested folder's parent
	require.NoError(t, s.SaveFolder(outer, core.Folder{Name: "Outer", Auth: core.Auth{Type: core.AuthBasic}}))
	fromOuter := store.AuthSource{Kind: "folder", Name: "Outer", Type: core.AuthBasic}
	check(fromOuter, fromOuter)

	// the folder holding the request
	require.NoError(t, s.SaveFolder(inner, core.Folder{Name: "Inner", Auth: core.Auth{Type: core.AuthAPIKey}}))
	fromInner := store.AuthSource{Kind: "folder", Name: "Inner", Type: core.AuthAPIKey}
	check(fromInner, fromInner)

	// the request's own
	r.Auth = core.Auth{Type: core.AuthNone}
	require.NoError(t, s.SaveRequest(ref, r))
	check(store.AuthSource{Kind: "request", Name: "Leaf", Type: core.AuthNone}, fromInner)

	// containers without a metadata file inherit and are walked past
	require.NoError(t, os.Remove(filepath.Join(root, "collections", "c", "outer", "inner", "folder.yaml")))
	check(store.AuthSource{Kind: "request", Name: "Leaf", Type: core.AuthNone}, fromOuter)
	require.NoError(t, os.Remove(filepath.Join(root, "collections", "c", "outer", "folder.yaml")))
	require.NoError(t, os.Remove(filepath.Join(root, "collections", "c", "collection.yaml")))
	check(store.AuthSource{Kind: "request", Name: "Leaf", Type: core.AuthNone}, store.AuthSource{})
}

func TestAuthSourceErrors(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	f, err := s.CreateFolder(coll, "F")
	require.NoError(t, err)
	ref, err := s.CreateRequest(f, core.NewREST("Leaf"))
	require.NoError(t, err)
	put(t, root, "collections/c/f/folder.yaml", "- nope\n")
	var fe *store.FileError
	_, err = s.AuthSource(ref)
	require.ErrorAs(t, err, &fe)
	_, err = s.AuthSourceAbove(ref)
	require.ErrorAs(t, err, &fe)
	_, err = s.AuthSource("c/ghost")
	require.ErrorIs(t, err, store.ErrNotFound)
}

func TestAuthSourceAboveAFolder(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	outer, err := s.CreateFolder(coll, "Outer")
	require.NoError(t, err)
	inner, err := s.CreateFolder(outer, "Inner")
	require.NoError(t, err)
	got, err := s.AuthSourceAbove(inner)
	require.NoError(t, err)
	require.Equal(t, store.AuthSource{}, got)

	require.NoError(t, s.SaveCollection(coll, core.Collection{Name: "C", Auth: core.Auth{Type: core.AuthBearer}}))
	require.NoError(t, s.SaveFolder(inner, core.Folder{Name: "Inner", Auth: core.Auth{Type: core.AuthBasic}}))
	got, err = s.AuthSourceAbove(inner)
	require.NoError(t, err)
	require.Equal(t, store.AuthSource{Kind: "collection", Name: "C", Type: core.AuthBearer}, got, "its own setting is left out")
	got, err = s.AuthSource(inner)
	require.NoError(t, err)
	require.Equal(t, store.AuthSource{Kind: "folder", Name: "Inner", Type: core.AuthBasic}, got)

	require.NoError(t, s.SaveFolder(outer, core.Folder{Name: "Outer", Auth: core.Auth{Type: core.AuthNone}}))
	got, err = s.AuthSourceAbove(inner)
	require.NoError(t, err)
	require.Equal(t, store.AuthSource{Kind: "folder", Name: "Outer", Type: core.AuthNone}, got)

	put(t, root, "collections/c/outer/inner/folder.yaml", "- nope\n")
	var fe *store.FileError
	_, err = s.AuthSourceAbove(inner)
	require.ErrorAs(t, err, &fe)
}
