package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// noon is a time in the middle of the local day, so adding hours stays on
// the same date.
var noon = time.Date(2026, 11, 20, 12, 0, 0, 123456789, time.Local)

func dayFile(t time.Time) string { return t.Local().Format("2006-01-02") + ".jsonl" }

func restEntry(id string, at time.Time) core.HistoryEntry {
	saved := core.NewREST("get")
	saved.REST.URL = "https://x/{{id}}"
	sent := core.NewREST("get")
	sent.REST.URL = "https://x/1"
	return core.HistoryEntry{
		ID: id, At: at, Ref: "c/get", Environment: "dev", Saved: saved, Sent: sent,
		Result: core.Result{Kind: core.KindREST, Started: at, Duration: 1500 * time.Millisecond,
			REST: &core.RESTResult{Status: 200, StatusText: "OK", Proto: "HTTP/1.1", Size: 5,
				Headers: []core.Pair{{Name: "A", Value: "b", Enabled: true}}, Body: []byte(`h"i<é`)}},
	}
}

func grpcEntry(id string, at time.Time) core.HistoryEntry {
	saved := core.NewGRPC("call")
	saved.GRPC.Target = "localhost:1"
	saved.GRPC.Discovery.ProtoFiles = []string{"a.proto"}
	saved.GRPC.Timeout = 2 * time.Second
	saved.GRPC.Metadata = []core.Pair{}
	saved.Auth = core.Auth{Type: core.AuthAPIKey, HeaderName: "k", HeaderValue: "v"}
	return core.HistoryEntry{
		ID: id, At: at, Ref: "c/call", Saved: saved, Sent: saved,
		Result: core.Result{Kind: core.KindGRPC, Started: at, Duration: time.Millisecond,
			GRPC: &core.GRPCResult{Code: "OK", Message: "m", Details: []string{"{}"},
				Headers: []core.Pair{{Name: "h", Value: "v"}}, Trailers: []core.Pair{},
				Messages: []core.StreamMessage{{Direction: core.DirectionSent, At: at, JSON: `{"a":1}`}}}},
	}
}

func appendAll(t *testing.T, s *store.Store, es ...core.HistoryEntry) {
	t.Helper()
	for _, e := range es {
		require.NoError(t, s.AppendHistory(e))
	}
}

func TestAppendAndReadNewestFirst(t *testing.T) {
	s := open(t)
	e1 := restEntry("1", noon.AddDate(0, 0, -1))
	e2 := restEntry("2", noon.Add(time.Minute))
	e3 := grpcEntry("3", noon.Add(2*time.Minute))
	e4 := restEntry("4", noon.AddDate(0, 0, 1))
	appendAll(t, s, e2, e1, e3, e4)

	got, err := s.History(0)
	require.NoError(t, err)
	// Days newest first; within a day, the line appended last first.
	require.Equal(t, []core.HistoryEntry{e4, e3, e2, e1}, got)
}

func TestHistoryRoundTripsEveryShape(t *testing.T) {
	s := open(t)
	bin := restEntry("bin", noon)
	bin.Result.REST.Body = []byte{0xff, 0xfe, 0x00, 'a'}
	empty := restEntry("empty", noon.Add(time.Second))
	empty.Result.REST.Body = []byte{}
	empty.Result.REST.Headers = nil
	nobody := restEntry("nobody", noon.Add(2*time.Second))
	nobody.Result.REST.Body = nil
	failed := restEntry("failed", noon.Add(3*time.Second))
	failed.Result = core.Result{Kind: core.KindREST, Started: noon, Err: "dial failed"}
	// Written in UTC, read back as the same instant in the local zone.
	utc := restEntry("utc", noon.Add(6*time.Second).UTC())
	utc.Result.Started = utc.At
	es := []core.HistoryEntry{bin, empty, nobody, failed, utc, grpcEntry("g", noon.Add(5*time.Second))}
	appendAll(t, s, es...)
	es[4].At, es[4].Result.Started = utc.At.Local(), utc.At.Local()

	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, len(es))
	for i, e := range es {
		require.Equal(t, e, got[len(es)-1-i], e.ID)
	}
}

func TestAppendWritesOneVersionedLine(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", noon), restEntry("2", noon.Add(time.Second)))
	b, err := os.ReadFile(filepath.Join(root, "history", dayFile(noon)))
	require.NoError(t, err)
	lines := strings.SplitAfter(string(b), "\n")
	require.Len(t, lines, 3)
	require.Equal(t, "", lines[2])
	for _, l := range lines[:2] {
		require.True(t, strings.HasPrefix(l, `{"v":1,`), l)
		require.True(t, strings.HasSuffix(l, "}\n"), l)
		require.Equal(t, 1, strings.Count(l, "\n"))
	}
	require.Contains(t, lines[0], `"duration_ns":1500000000`)
	require.Contains(t, lines[0], `"at":"2026-11-20T12:00:00.123456789`)
	require.Contains(t, lines[0], `"body_encoding":"utf8"`)
}

func TestAppendMarksBinaryBody(t *testing.T) {
	s, root := openAt(t)
	e := restEntry("1", noon)
	e.Result.REST.Body = []byte{0xff, 0xfe}
	appendAll(t, s, e)
	b, err := os.ReadFile(filepath.Join(root, "history", dayFile(noon)))
	require.NoError(t, err)
	require.Contains(t, string(b), `"body":"//4="`)
	require.Contains(t, string(b), `"body_encoding":"base64"`)
}

func TestAppendMode0600(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", noon))
	fi, err := os.Stat(filepath.Join(root, "history", dayFile(noon)))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestAppendRefusesSymlink(t *testing.T) {
	s, root := openAt(t)
	target := filepath.Join(t.TempDir(), "elsewhere")
	require.NoError(t, os.WriteFile(target, nil, 0o600))
	require.NoError(t, os.Symlink(target, filepath.Join(root, "history", dayFile(noon))))
	require.Error(t, s.AppendHistory(restEntry("1", noon)))
	b, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Empty(t, b)
}

func TestAppendErrors(t *testing.T) {
	s, root := openAt(t)
	bad := restEntry("1", time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC))
	require.Error(t, s.AppendHistory(bad), "a time JSON cannot hold")
	entries, err := os.ReadDir(filepath.Join(root, "history"))
	require.NoError(t, err)
	require.Empty(t, entries, "nothing is created for an entry that cannot be encoded")

	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	require.Error(t, s.AppendHistory(restEntry("1", noon)))
}

func TestHistoryMissingDirectory(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	got, err := s.History(0)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestHistoryDirectoryIsAFile(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	put(t, root, "history", "x")
	_, err := s.History(0)
	require.Error(t, err)
}

func TestHistorySkipsCorruptLine(t *testing.T) {
	s, root := openAt(t)
	good1, good2 := restEntry("1", noon), restEntry("2", noon.Add(time.Second))
	appendAll(t, s, good1)
	f, err := os.OpenFile(filepath.Join(root, "history", dayFile(noon)), os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString("not json\n\n{\"v\":2,\"id\":\"future\"}\n{\"id\":\"nov\"}\n" +
		"{\"v\":1,\"at\":\"yesterday\"}\n" +
		"{\"v\":1,\"id\":\"b\",\"sent\":{\"kind\":\"rest\",\"rest\":{}},\"result\":{\"rest\":{\"body\":\"!!\",\"body_encoding\":\"base64\"}}}\n" +
		"{\"v\":1,\"id\":\"e\",\"sent\":{\"kind\":\"rest\",\"rest\":{}},\"result\":{\"rest\":{\"body\":\"x\",\"body_encoding\":\"rot13\"}}}\n" +
		"{\"v\":1,\"id\":\"partial\n")
	require.NoError(t, err)
	require.NoError(t, f.Close())
	appendAll(t, s, good2)

	got, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, []core.HistoryEntry{good2, good1}, got)
}

func TestHistoryLimit(t *testing.T) {
	s := open(t)
	var es []core.HistoryEntry
	for i, d := range []int{-2, -2, -1, 0, 0} {
		es = append(es, restEntry(string(rune('a'+i)), noon.AddDate(0, 0, d).Add(time.Duration(i)*time.Second)))
	}
	appendAll(t, s, es...)

	got, err := s.History(1)
	require.NoError(t, err)
	require.Equal(t, []core.HistoryEntry{es[4]}, got)

	got, err = s.History(3)
	require.NoError(t, err)
	require.Equal(t, []core.HistoryEntry{es[4], es[3], es[2]}, got)

	got, err = s.History(100)
	require.NoError(t, err)
	require.Len(t, got, 5)

	got, err = s.History(-1)
	require.NoError(t, err)
	require.Len(t, got, 5)
}

func TestHistoryIgnoresOtherFiles(t *testing.T) {
	s, root := openAt(t)
	e := restEntry("1", noon)
	appendAll(t, s, e)
	line := `{"v":1,"id":"other","sent":{"kind":"rest","rest":{}}}` + "\n"
	for _, name := range []string{"notes.txt", "2026-13-45.jsonl", "2026-11-20.jsonl.bak", "x2026-11-20.jsonl", "2026-1-2.jsonl"} {
		put(t, root, "history/"+name, line)
	}
	require.NoError(t, os.Mkdir(filepath.Join(root, "history", "2026-11-21.jsonl"), 0o700))
	other := filepath.Join(t.TempDir(), "2026-11-22.jsonl")
	require.NoError(t, os.WriteFile(other, []byte(line), 0o600))
	require.NoError(t, os.Symlink(other, filepath.Join(root, "history", "2026-11-22.jsonl")))

	got, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, []core.HistoryEntry{e}, got)
}

func TestHistoryReadsVeryLongLines(t *testing.T) {
	s := open(t)
	big := restEntry("big", noon)
	big.Result.REST.Body = []byte(strings.Repeat("x", 3<<20))
	small := restEntry("small", noon.Add(time.Second))
	appendAll(t, s, small, big, small)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 3)
	require.Equal(t, big, got[1])
}

func TestHistoryUnreadableFile(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", noon))
	p := filepath.Join(root, "history", dayFile(noon))
	require.NoError(t, os.Chmod(p, 0))
	t.Cleanup(func() { _ = os.Chmod(p, 0o600) })
	_, err := s.History(0)
	require.Error(t, err)
	require.Contains(t, err.Error(), dayFile(noon))
}

func TestPruneHistory(t *testing.T) {
	s, root := openAt(t)
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.Local)
	names := map[string]bool{ // name: kept
		dayFile(now.AddDate(0, 0, -31)): false,
		dayFile(now.AddDate(0, 0, -45)): false,
		dayFile(now.AddDate(0, 0, -30)): true, // exactly 30 days ago is kept
		dayFile(now.AddDate(0, 0, -29)): true,
		dayFile(now):                    true,
		dayFile(now.AddDate(0, 0, 3)):   true,
		"notes.txt":                     true,
		"2026-13-45.jsonl":              true,
		"old.jsonl":                     true,
	}
	for name := range names {
		put(t, root, "history/"+name, "{}\n")
	}
	require.NoError(t, os.Mkdir(filepath.Join(root, "history", "2000-01-01.jsonl"), 0o700))

	require.NoError(t, s.PruneHistory(now, 30))
	for name, kept := range names {
		require.Equal(t, kept, fileExists(filepath.Join(root, "history", name)), name)
	}
	require.DirExists(t, filepath.Join(root, "history", "2000-01-01.jsonl"))
}

func TestPruneHistoryDisabled(t *testing.T) {
	s, root := openAt(t)
	put(t, root, "history/2000-01-01.jsonl", "{}\n")
	for _, days := range []int{0, -5} {
		require.NoError(t, s.PruneHistory(time.Now(), days))
		require.FileExists(t, filepath.Join(root, "history", "2000-01-01.jsonl"))
	}
}

func TestPruneHistoryMissingDirectory(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	require.NoError(t, s.PruneHistory(time.Now(), 30))
}

func TestPruneHistoryDirectoryIsAFile(t *testing.T) {
	s, root := openAt(t)
	require.NoError(t, os.RemoveAll(filepath.Join(root, "history")))
	put(t, root, "history", "x")
	require.Error(t, s.PruneHistory(time.Now(), 30))
}

func fileExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestAppendAfterATornLine(t *testing.T) {
	s, root := openAt(t)
	good1, good2 := restEntry("1", noon), restEntry("2", noon.Add(time.Second))
	appendAll(t, s, good1)
	path := filepath.Join(root, "history", dayFile(noon))
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = f.WriteString(`{"v":1,"id":"torn","ref":"c/g`)
	require.NoError(t, err)
	require.NoError(t, f.Close())

	appendAll(t, s, good2)
	got, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, []core.HistoryEntry{good2, good1}, got)
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, 3, strings.Count(string(b), "\n"), "the fragment is ended, not joined")
	require.Equal(t, os.FileMode(0o600), fileMode(t, path))
}

func fileMode(t *testing.T, p string) os.FileMode {
	t.Helper()
	fi, err := os.Stat(p)
	require.NoError(t, err)
	return fi.Mode().Perm()
}

// inZone makes zone the local time zone until the test ends.
func inZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	require.NoError(t, err)
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })
	return loc
}

func TestHistoryReturnsLocalTimes(t *testing.T) {
	s, root := openAt(t)
	zone := inZone(t, "Asia/Kolkata")
	line := `{"v":1,"id":"x","at":"2026-11-20T23:30:00.5Z","sent":{"kind":"grpc","grpc":{}},"result":{"started":"2026-11-21T01:00:00+01:00",` +
		`"grpc":{"messages":[{"at":"2026-11-20T12:00:00-08:00","json":"{}"}]}}}` + "\n"
	put(t, root, "history/2026-11-21.jsonl", line)

	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 1)
	at, started, msg := got[0].At, got[0].Result.Started, got[0].Result.GRPC.Messages[0].At
	for _, tm := range []time.Time{at, started, msg} {
		require.Same(t, time.Local, tm.Location())
	}
	require.True(t, time.Date(2026, 11, 20, 23, 30, 0, 5e8, time.UTC).Equal(at))
	require.Equal(t, "2026-11-21 05:00:00.5 +0530 IST", at.String())
	require.True(t, time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC).Equal(started))
	require.True(t, time.Date(2026, 11, 20, 20, 0, 0, 0, time.UTC).Equal(msg))
	require.Equal(t, zone.String(), at.Location().String())

	// A time that was never set stays the zero time.
	put(t, root, "history/2026-11-22.jsonl", `{"v":1,"id":"z","sent":{"kind":"rest","rest":{}}}`+"\n")
	got, err = s.History(1)
	require.NoError(t, err)
	require.Equal(t, time.Time{}, got[0].Result.Started)
}

func TestDayFileFollowsTheLocalZone(t *testing.T) {
	instant := time.Date(2026, 11, 20, 23, 30, 0, 0, time.UTC)
	for zone, day := range map[string]string{
		"UTC":                 "2026-11-20",
		"Asia/Kolkata":        "2026-11-21",
		"America/Los_Angeles": "2026-11-20",
		"Pacific/Auckland":    "2026-11-21",
	} {
		s, root := openAt(t)
		inZone(t, zone)
		e := restEntry("1", instant)
		appendAll(t, s, e)
		require.FileExists(t, filepath.Join(root, "history", day+".jsonl"), zone)
		got, err := s.History(0)
		require.NoError(t, err)
		require.Len(t, got, 1, zone)
		require.True(t, instant.Equal(got[0].At), zone)
	}
}

func TestPruneUsesTheLocalDate(t *testing.T) {
	now := time.Date(2026, 11, 20, 23, 30, 0, 0, time.UTC)
	for zone, kept := range map[string][]string{
		// It is already the 21st in Kolkata: with one day kept, the 20th stays and the 19th goes.
		"Asia/Kolkata": {"2026-11-20.jsonl"},
		// It is still the 20th in Los Angeles: the 19th stays.
		"America/Los_Angeles": {"2026-11-19.jsonl", "2026-11-20.jsonl"},
	} {
		s, root := openAt(t)
		inZone(t, zone)
		put(t, root, "history/2026-11-19.jsonl", "{}\n")
		put(t, root, "history/2026-11-20.jsonl", "{}\n")
		require.NoError(t, s.PruneHistory(now, 1))
		var left []string
		es, err := os.ReadDir(filepath.Join(root, "history"))
		require.NoError(t, err)
		for _, e := range es {
			left = append(left, e.Name())
		}
		require.Equal(t, kept, left, zone)
	}
}

func TestHistorySkipsALineWithoutARequest(t *testing.T) {
	s, root := openAt(t)
	good := `{"v":1,"id":"rest","sent":{"kind":"rest","rest":{}}}` + "\n" +
		`{"v":1,"id":"grpc","sent":{"kind":"grpc","grpc":{}}}` + "\n"
	bad := `{"v":1,"id":"none","at":"2026-12-02T10:00:00Z"}` + "\n" +
		`{"v":1,"id":"no-rest","sent":{"kind":"rest"}}` + "\n" +
		`{"v":1,"id":"no-grpc","sent":{"kind":"grpc","rest":{}}}` + "\n" +
		`{"v":1,"id":"other-kind","sent":{"kind":"soap","rest":{},"grpc":{}}}` + "\n" +
		`{"v":1,"id":"saved-only","saved":{"kind":"rest","rest":{}}}` + "\n"
	put(t, root, "history/2026-12-02.jsonl", bad+good+bad)

	got, err := s.History(0)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, "grpc", got[0].ID)
	require.Equal(t, "rest", got[1].ID)
}

func TestHistoryKeepsTheReason(t *testing.T) {
	s, root := openAt(t)
	failed := restEntry("failed", noon)
	failed.Result = core.Result{Kind: core.KindREST, Started: noon, Err: "dial failed", Reason: core.ReasonRefused}
	appendAll(t, s, failed, restEntry("ok", noon.Add(time.Second)))

	got, err := s.History(0)
	require.NoError(t, err)
	require.Equal(t, core.ReasonRefused, got[1].Result.Reason)
	b, err := os.ReadFile(filepath.Join(root, "history", dayFile(noon)))
	require.NoError(t, err)
	lines := strings.SplitAfter(string(b), "\n")
	require.Contains(t, lines[0], `"reason":"refused"`)
	require.NotContains(t, lines[1], `"reason"`, "a line without a reason is written as before")
	require.Empty(t, got[0].Result.Reason, "and read as one with no reason")
}

func TestHistoryKeepsResults(t *testing.T) {
	s, root := openAt(t)
	e := restEntry("checked", noon)
	e.Result.Checks = []core.CheckResult{{Check: core.Check{Subject: core.SubjectStatus, Condition: core.CondEquals, Value: "1", Enabled: true},
		State: core.CheckFailed, Got: "200", Want: `"1"`, Reason: "r", Message: 2}}
	e.Result.Captures = []core.CaptureResult{{Capture: core.Capture{Name: "a", From: core.SubjectBody, Secret: true, Enabled: true},
		State: core.CheckPassed, Value: "never written", Shown: "***"}}
	appendAll(t, s, e, restEntry("plain", noon.Add(time.Second)))
	b, err := os.ReadFile(filepath.Join(root, "history", dayFile(noon)))
	require.NoError(t, err)
	lines := strings.SplitAfter(string(b), "\n")
	require.NotContains(t, lines[0], "never written")
	require.NotContains(t, lines[1], "checks")
	require.NotContains(t, lines[1], "captures")
	got, err := s.History(0)
	require.NoError(t, err)
	e.Result.Captures[0].Value = ""
	require.Equal(t, e.Result.Checks, got[1].Result.Checks)
	require.Equal(t, e.Result.Captures, got[1].Result.Captures)
	require.Nil(t, got[0].Result.Checks)
}

func TestHistoryEntry(t *testing.T) {
	s, root := openAt(t)
	appendAll(t, s, restEntry("1", before), restEntry("2", yesterday), restEntry("3", noon))
	addRaw(t, root, noon, "not json \"1\"\n")
	for _, id := range []string{"3", "1"} {
		got, err := s.HistoryEntry(id)
		require.NoError(t, err)
		require.Equal(t, id, got.ID)
		require.NotNil(t, got.Result.REST)
	}
	_, err := s.HistoryEntry("4")
	require.ErrorIs(t, err, store.ErrNotFound)
	require.NoError(t, s.DeleteHistoryEntry("2"))
	_, err = s.HistoryEntry("2")
	require.ErrorIs(t, err, store.ErrNotFound)

	noRead(t, root, before)
	_, err = s.HistoryEntry("3")
	require.NoError(t, err, "the day it is on can be read")
	_, err = s.HistoryEntry("1")
	var skipped *store.HistorySkipped
	require.ErrorAs(t, err, &skipped, "it may be on the day that cannot be read")
}

func TestHistoryEntryDirectoryIsAFile(t *testing.T) {
	s, root := openAt(t)
	dir := filepath.Join(root, "history")
	require.NoError(t, os.RemoveAll(dir))
	require.NoError(t, os.WriteFile(dir, nil, 0o600))
	_, err := s.HistoryEntry("1")
	require.Error(t, err)
	require.NotErrorIs(t, err, store.ErrNotFound)
}
