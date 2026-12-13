package store_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// at is an entry with id sent from ref at the time at.
func at(id, ref string, at time.Time) core.HistoryEntry {
	e := restEntry(id, at)
	e.Ref = ref
	return e
}

// unreadableLines are lines History skips: not JSON, and of a newer version.
const unreadableLines = "not json\n{\"v\":2,\"id\":\"future\",\"ref\":\"orders/a\"}\n"

// addRaw appends text to the day file of day.
func addRaw(t *testing.T, root string, day time.Time, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(root, "history", dayFile(day)), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, f.Close())
}

// noRead makes the day file of day unreadable until the test ends.
func noRead(t *testing.T, root string, day time.Time) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	p := filepath.Join(root, "history", dayFile(day))
	require.NoError(t, os.Chmod(p, 0))
	t.Cleanup(func() { _ = os.Chmod(p, 0o600) })
}

// ids are the IDs of the history, newest first.
func ids(t *testing.T, s *store.Store) []string {
	t.Helper()
	es, err := s.History(0)
	require.NoError(t, err)
	out := []string{}
	for _, e := range es {
		out = append(out, e.ID)
	}
	return out
}

func dayText(t *testing.T, root string, day time.Time) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "history", dayFile(day)))
	require.NoError(t, err)
	return string(b)
}

var (
	yesterday = noon.AddDate(0, 0, -1)
	before    = noon.AddDate(0, 0, -2)
)

func TestHistorySkipsAnUnreadableDay(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", before), restEntry("2", yesterday), restEntry("3", noon))
	noRead(t, root, yesterday)

	got, err := s.History(0)
	var skipped *store.HistorySkipped
	require.ErrorAs(t, err, &skipped)
	require.Len(t, skipped.Files, 1)
	require.Contains(t, err.Error(), dayFile(yesterday))
	var file *store.FileError
	require.ErrorAs(t, err, &file)
	require.Len(t, got, 2)
	require.Equal(t, "3", got[0].ID)
	require.Equal(t, "1", got[1].ID)

	got, err = s.History(1)
	require.NoError(t, err, "the limit was reached before the day that cannot be read")
	require.Len(t, got, 1)
}

func TestHistoryCount(t *testing.T) {
	s, root := openAt(t)
	n, err := s.HistoryCount()
	require.NoError(t, err)
	require.Zero(t, n)

	appendAll(t, s, restEntry("1", yesterday), restEntry("2", noon), restEntry("3", noon))
	addRaw(t, root, noon, unreadableLines+"{\"v\":1,\"id\":\"torn")
	n, err = s.HistoryCount()
	require.NoError(t, err)
	require.Equal(t, 3, n)

	noRead(t, root, yesterday)
	n, err = s.HistoryCount()
	require.ErrorAs(t, err, new(*store.HistorySkipped))
	require.Equal(t, 2, n)
}

// mixed puts entries of several collections in the history: 1 and 2 are of
// "orders", on two days.
func mixed(t *testing.T, s *store.Store) {
	t.Helper()
	appendAll(t, s, at("1", "orders/a", yesterday), at("2", "orders/f/b", noon),
		at("3", "orders-api/a", noon), at("4", "x/orders", noon))
}

func TestCollectionHistoryCount(t *testing.T) {
	s := open(t)
	mixed(t, s)
	n, err := s.CollectionHistoryCount("orders")
	require.NoError(t, err)
	require.Equal(t, 2, n)
	n, err = s.CollectionHistoryCount("none")
	require.NoError(t, err)
	require.Zero(t, n)
}

func TestDeleteHistoryEntry(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", yesterday), restEntry("2", noon))
	addRaw(t, root, noon, unreadableLines)
	appendAll(t, s, restEntry("3", noon))
	addRaw(t, root, noon, "{\"v\":1,\"id\":\"torn")
	old := dayText(t, root, yesterday)
	lines := strings.Split(dayText(t, root, noon), "\n")

	require.NoError(t, s.DeleteHistoryEntry("2"))
	require.Equal(t, []string{"3", "1"}, ids(t, s))
	require.Equal(t, strings.Join(lines[1:], "\n")+"\n", dayText(t, root, noon), "the other lines are kept as they were")
	require.Equal(t, old, dayText(t, root, yesterday))
	require.Equal(t, os.FileMode(0o600), fileMode(t, filepath.Join(root, "history", dayFile(noon))))

	require.NoError(t, s.DeleteHistoryEntry("1"))
	require.NoFileExists(t, filepath.Join(root, "history", dayFile(yesterday)), "a day left empty is removed")

	now := dayText(t, root, noon)
	require.NoError(t, s.DeleteHistoryEntry("gone"))
	require.NoError(t, s.DeleteHistoryEntry("future"), "a line History skips is no entry")
	require.Equal(t, now, dayText(t, root, noon))
}

func TestDeleteHistoryEntryUnreadableDay(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", yesterday), restEntry("2", noon))
	noRead(t, root, noon)
	require.NoError(t, s.DeleteHistoryEntry("1"), "found on a day that can be read")
	err := s.DeleteHistoryEntry("2")
	require.ErrorAs(t, err, new(*store.HistorySkipped), "it may be on the day that cannot be read")
}

func TestClearHistory(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, s.ClearHistory())
	appendAll(t, s, restEntry("1", yesterday), restEntry("2", noon))
	addRaw(t, root, noon, unreadableLines)
	put(t, root, "history/notes.txt", "mine")

	require.NoError(t, s.ClearHistory())
	require.Empty(t, ids(t, s))
	require.NoFileExists(t, filepath.Join(root, "history", dayFile(noon)))
	require.NoFileExists(t, filepath.Join(root, "history", dayFile(yesterday)))
	require.FileExists(t, filepath.Join(root, "history", "notes.txt"))
}

func TestDeleteCollectionHistory(t *testing.T) {
	s, root := openAt(t)
	mixed(t, s)
	addRaw(t, root, noon, unreadableLines)

	require.NoError(t, s.DeleteCollectionHistory("orders"))
	require.Equal(t, []string{"4", "3"}, ids(t, s))
	require.NoFileExists(t, filepath.Join(root, "history", dayFile(yesterday)))
	require.True(t, strings.HasSuffix(dayText(t, root, noon), unreadableLines), "a line that is no entry is kept")
}

func TestDeleteCollectionHistoryUnreadableDay(t *testing.T) {
	s, root := openAt(t)
	mixed(t, s)
	appendAll(t, s, at("5", "orders/a", before))
	noRead(t, root, yesterday)

	err := s.DeleteCollectionHistory("orders")
	require.ErrorAs(t, err, new(*store.HistorySkipped))
	require.Contains(t, err.Error(), dayFile(yesterday))
	n, _ := s.CollectionHistoryCount("orders")
	require.Zero(t, n, "the days that can be read are done")
}

func TestHistoryRemovalDirectoryIsAFile(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	put(t, root, "history", "x")
	_, err := s.HistoryCount()
	require.Error(t, err)
	_, err = s.CollectionHistoryCount("c")
	require.Error(t, err)
	require.Error(t, s.DeleteHistoryEntry("1"))
	require.Error(t, s.ClearHistory())
	require.Error(t, s.DeleteCollectionHistory("c"))
}

func TestDeleteCollectionRemovesItsHistory(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	other, err := s.CreateCollection("d")
	require.NoError(t, err)
	appendAll(t, s, at("1", string(req), noon), at("2", string(other)+"/x", noon))

	require.NoError(t, s.Delete(coll))
	require.NoDirExists(t, filepath.Join(root, "collections", "c"))
	require.Equal(t, []string{"2"}, ids(t, s))
}

func TestDeleteRequestOrFolderKeepsHistory(t *testing.T) {
	s := open(t)
	coll, req := seed(t, s)
	folder, err := s.CreateFolder(coll, "Admin")
	require.NoError(t, err)
	appendAll(t, s, at("1", string(req), noon), at("2", string(folder)+"/x", noon))

	require.NoError(t, s.Delete(req))
	require.NoError(t, s.Delete(folder))
	require.Equal(t, []string{"2", "1"}, ids(t, s))
}

func TestDeleteCollectionHistoryKept(t *testing.T) {
	s, root := openAt(t)
	coll, req := seed(t, s)
	appendAll(t, s, at("1", string(req), noon))
	noRead(t, root, noon)

	err := s.Delete(coll)
	var kept *store.HistoryKeptError
	require.ErrorAs(t, err, &kept)
	require.ErrorAs(t, err, new(*store.HistorySkipped))
	require.Contains(t, err.Error(), "its history could not be deleted: ")
	require.NoDirExists(t, filepath.Join(root, "collections", "c"), "the collection is gone all the same")
}

// TestDeleteDoesNotLoseAnAppend: an entry recorded while another is being
// deleted from the same day is kept.
func TestDeleteDoesNotLoseAnAppend(t *testing.T) {
	s := open(t)
	const n = 200
	for i := range n {
		appendAll(t, s, restEntry(fmt.Sprintf("old-%d", i), noon))
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range n {
			assert.NoError(t, s.AppendHistory(restEntry(fmt.Sprintf("new-%d", i), noon)))
		}
	}()
	go func() {
		defer wg.Done()
		for i := range n {
			assert.NoError(t, s.DeleteHistoryEntry(fmt.Sprintf("old-%d", i)))
		}
	}()
	wg.Wait()
	got := ids(t, s)
	require.Len(t, got, n, "every new entry and no old one")
}
