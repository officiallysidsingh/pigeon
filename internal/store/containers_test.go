package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

func TestCollectionRoundTrip(t *testing.T) {
	s, root := openAt(t)
	ref, err := s.CreateCollection("Orders API")
	require.NoError(t, err)
	require.Equal(t, store.Ref("orders-api"), ref)
	c, err := s.LoadCollection(ref)
	require.NoError(t, err)
	require.Equal(t, core.Collection{Name: "Orders API", Auth: core.Auth{Type: core.AuthInherit}}, c)

	want := core.Collection{
		Name: "Orders API", Description: "all of it",
		Auth: core.Auth{Type: core.AuthBearer, Token: "{{token}}"},
		Variables: []core.Variable{
			{Name: "base_url", Value: "https://x"},
			{Name: "token", Value: "abc", Secret: true},
		},
	}
	require.NoError(t, s.SaveCollection(ref, want))
	got, err := s.LoadCollection(ref)
	require.NoError(t, err)
	require.Equal(t, want, got)

	b, err := os.ReadFile(filepath.Join(root, "collections", "orders-api", "collection.yaml"))
	require.NoError(t, err)
	require.Equal(t, `version: 1
name: Orders API
description: all of it
auth:
  type: bearer
  token: '{{token}}'
variables:
  - {name: base_url, value: 'https://x'}
  - {name: token, value: abc, secret: true}
`, string(b))

	_, err = s.CreateCollection("orders api")
	require.ErrorIs(t, err, store.ErrExists)
}

func TestCollectionWithoutMetadataFile(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/plain/x.yaml", "version: 1\n")
	c, err := s.LoadCollection("plain")
	require.NoError(t, err)
	require.Equal(t, "plain", c.Name)
	require.Equal(t, core.AuthInherit, c.Auth.Type)

	_, err = s.LoadCollection("ghost")
	require.ErrorIs(t, err, store.ErrNotFound)
	require.ErrorIs(t, s.SaveCollection("ghost", core.Collection{}), store.ErrNotFound)
	_, err = s.LoadCollection("plain/sub")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	require.ErrorIs(t, s.SaveCollection("plain/sub", core.Collection{}), store.ErrInvalidRef)

	// Renaming a collection that has no metadata file creates one.
	got, err := s.Rename("plain", "Fancy")
	require.NoError(t, err)
	c, err = s.LoadCollection(got)
	require.NoError(t, err)
	require.Equal(t, "Fancy", c.Name)
}

func TestCollectionFileErrors(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/collection.yaml", "version: 1\nname: c\nbogus: 1\n")
	_, err := s.LoadCollection("c")
	var fe *store.FileError
	require.ErrorAs(t, err, &fe)
	require.ErrorContains(t, err, "bogus")

	put(t, root, "collections/c/collection.yaml", "version: 3\n")
	_, err = s.LoadCollection("c")
	require.ErrorContains(t, err, "unsupported version 3")
	_, err = s.Rename("c", "d")
	require.ErrorAs(t, err, &fe)
}

func TestFolderRoundTrip(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	ref, err := s.CreateFolder(coll, "Admin Tools")
	require.NoError(t, err)
	require.Equal(t, store.Ref("c/admin-tools"), ref)
	f, err := s.LoadFolder(ref)
	require.NoError(t, err)
	require.Equal(t, core.Folder{Name: "Admin Tools", Auth: core.Auth{Type: core.AuthInherit}}, f)

	want := core.Folder{Name: "Admin Tools", Description: "d", Auth: core.Auth{Type: core.AuthNone}}
	require.NoError(t, s.SaveFolder(ref, want))
	got, err := s.LoadFolder(ref)
	require.NoError(t, err)
	require.Equal(t, want, got)

	put(t, root, "collections/c/bare/x.yaml", "version: 1\n")
	f, err = s.LoadFolder("c/bare")
	require.NoError(t, err)
	require.Equal(t, "bare", f.Name)

	_, err = s.LoadFolder("c/ghost")
	require.ErrorIs(t, err, store.ErrNotFound)
	require.ErrorIs(t, s.SaveFolder("c/ghost", want), store.ErrNotFound)
	_, err = s.LoadFolder("c")
	require.ErrorIs(t, err, store.ErrInvalidRef)
	require.ErrorIs(t, s.SaveFolder("c", want), store.ErrInvalidRef)
	_, err = s.CreateFolder("ghost", "x")
	require.ErrorIs(t, err, store.ErrNotFound)
	_, err = s.CreateFolder(coll, "Admin Tools")
	require.ErrorIs(t, err, store.ErrExists)
}

func TestFolderRejectsCollectionFields(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "collections/c/f/folder.yaml", "version: 1\nname: f\nvariables: []\n")
	_, err := s.LoadFolder("c/f")
	require.ErrorContains(t, err, "variables")
}

func TestCreateFailsWithoutPermission(t *testing.T) {
	s, root := openAt(t)
	coll, _ := seed(t, s)
	readOnly(t, filepath.Join(root, "collections", "c"), 0o500)
	_, err := s.CreateFolder(coll, "F")
	require.Error(t, err)
	_, err = s.CreateRequest(coll, core.NewREST("New"))
	require.Error(t, err)
	_, err = s.Rename("c/get-x", "Other")
	require.Error(t, err)
	_, err = s.Move("c/get-x", coll)
	require.NoError(t, err, "it is there already")
	require.Error(t, s.Delete("c/get-x"))

	readOnly(t, filepath.Join(root, "collections"), 0o500)
	_, err = s.CreateCollection("New")
	require.Error(t, err)
	_, err = s.Rename(coll, "Elsewhere")
	require.Error(t, err)
	require.Error(t, s.Delete(coll))
}

func TestMoveAndRenameFailures(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	dst, err := s.CreateCollection("dst")
	require.NoError(t, err)
	readOnly(t, filepath.Join(root, "collections", "dst"), 0o500)
	_, err = s.Move(req, dst)
	require.Error(t, err)
	got, err := s.Move(req, coll)
	require.NoError(t, err, "it is there already")
	require.Equal(t, req, got)
}
