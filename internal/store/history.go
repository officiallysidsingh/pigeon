package store

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

const (
	historyDir  = "history"
	dayLayout   = "2006-01-02"
	dayExt      = ".jsonl"
	encodingUTF = "utf8"
	encodingB64 = "base64"
)

// checkTail is endsTorn. Tests replace it to make the check fail.
var checkTail = endsTorn

// removeFile deletes a file. Tests replace it to make one deletion fail.
var removeFile = os.Remove

// historyLine is one line of a day file. Its fields are serialised in this
// order, so "v" comes first. The request and the gRPC result are written with
// the json tags of the core types; a REST result needs its own shape for the
// body.
type historyLine struct {
	V           int           `json:"v"`
	ID          string        `json:"id"`
	At          time.Time     `json:"at"`
	Ref         string        `json:"ref"`
	Environment string        `json:"environment"`
	Saved       core.Request  `json:"saved"`
	Sent        core.Request  `json:"sent"`
	Result      historyResult `json:"result"`
}

type historyResult struct {
	Kind       core.Kind        `json:"kind"`
	Started    time.Time        `json:"started"`
	DurationNS int64            `json:"duration_ns"`
	REST       *historyREST     `json:"rest"`
	GRPC       *core.GRPCResult `json:"grpc"`
	Err        string           `json:"err"`
	// Reason is left out of a line whose result has none, as it was before
	// results had one.
	Reason core.Reason `json:"reason,omitempty"`
	// Checks and Captures are left out of a line whose request has none.
	Checks   []core.CheckResult   `json:"checks,omitempty"`
	Captures []core.CaptureResult `json:"captures,omitempty"`
}

// historyREST holds the body as text when it is valid UTF-8 (body_encoding
// "utf8") and as base64 otherwise. A null body is a nil one.
type historyREST struct {
	Status       int         `json:"status"`
	StatusText   string      `json:"status_text"`
	Proto        string      `json:"proto"`
	Headers      []core.Pair `json:"headers"`
	Body         *string     `json:"body"`
	BodyEncoding string      `json:"body_encoding"`
	Size         int64       `json:"size"`
	Truncated    bool        `json:"truncated"`
}

func newHistoryLine(e core.HistoryEntry) historyLine {
	r := e.Result
	out := historyResult{Kind: r.Kind, Started: r.Started, DurationNS: int64(r.Duration), GRPC: r.GRPC, Err: r.Err, Reason: r.Reason,
		Checks: r.Checks, Captures: r.Captures}
	if r.REST != nil {
		out.REST = newHistoryREST(r.REST)
	}
	return historyLine{V: fileVersion, ID: e.ID, At: e.At, Ref: e.Ref, Environment: e.Environment,
		Saved: e.Saved, Sent: e.Sent, Result: out}
}

func newHistoryREST(r *core.RESTResult) *historyREST {
	out := &historyREST{Status: r.Status, StatusText: r.StatusText, Proto: r.Proto, Headers: r.Headers,
		BodyEncoding: encodingUTF, Size: r.Size, Truncated: r.Truncated}
	switch {
	case r.Body == nil:
	case utf8.Valid(r.Body):
		s := string(r.Body)
		out.Body = &s
	default:
		s := base64.StdEncoding.EncodeToString(r.Body)
		out.Body, out.BodyEncoding = &s, encodingB64
	}
	return out
}

// entry converts a line back, or reports why its body cannot be read.
func (l historyLine) entry() (core.HistoryEntry, error) {
	r := l.Result
	res := core.Result{Kind: r.Kind, Started: r.Started, Duration: time.Duration(r.DurationNS), GRPC: r.GRPC, Err: r.Err, Reason: r.Reason,
		Checks: r.Checks, Captures: r.Captures}
	if r.REST != nil {
		rest, err := r.REST.result()
		if err != nil {
			return core.HistoryEntry{}, err
		}
		res.REST = rest
	}
	return core.HistoryEntry{ID: l.ID, At: l.At, Ref: l.Ref, Environment: l.Environment,
		Saved: l.Saved, Sent: l.Sent, Result: res}, nil
}

func (h *historyREST) result() (*core.RESTResult, error) {
	out := &core.RESTResult{Status: h.Status, StatusText: h.StatusText, Proto: h.Proto, Headers: h.Headers,
		Size: h.Size, Truncated: h.Truncated}
	if h.Body == nil {
		return out, nil
	}
	switch h.BodyEncoding {
	case encodingUTF, "":
		out.Body = []byte(*h.Body)
	case encodingB64:
		b, err := base64.StdEncoding.DecodeString(*h.Body)
		if err != nil {
			return nil, err
		}
		out.Body = b
	default:
		return nil, fmt.Errorf("unknown body encoding %q", h.BodyEncoding)
	}
	return out, nil
}

// AppendHistory adds e as one line to the day file of its date (At in local
// time), creating the file with mode 0600. The line is written with a single
// write on a file opened for appending, so two processes cannot interleave
// one. A file that ends in a torn line gets a newline first, in the same write,
// so the new line is not joined to it. A symbolic link at the file's path is refused.
func (s *Store) AppendHistory(e core.HistoryEntry) error {
	line, err := json.Marshal(newHistoryLine(e))
	if err != nil {
		return err
	}
	s.history.Lock()
	defer s.history.Unlock()
	path := filepath.Join(s.root, historyDir, e.At.Local().Format(dayLayout)+dayExt)
	if isSymlink(path) {
		return &FileError{Path: path, Err: errors.New("is a symbolic link")}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	torn, err := checkTail(f)
	if err != nil {
		return errors.Join(err, f.Close())
	}
	if torn {
		line = append([]byte{'\n'}, line...)
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

// dayFile is a day file of the history directory.
type dayFile struct {
	name string
	day  time.Time // midnight, local time
}

// dayFiles lists the day files, newest first. Anything else in the
// directory, and a missing directory, is ignored.
func (s *Store) dayFiles() ([]dayFile, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, historyDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []dayFile
	for _, de := range entries {
		name := de.Name()
		day, perr := time.ParseInLocation(dayLayout+dayExt, name, time.Local)
		if perr == nil && de.Type().IsRegular() {
			files = append(files, dayFile{name: name, day: day})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].name > files[j].name })
	return files, nil
}

// History returns up to limit entries, newest first; limit 0 (or less)
// returns them all. Every time in an entry (At, Result.Started and the At of
// each stream message) is returned in the local time zone with no monotonic
// reading, however it was written; a time that was never set is the zero
// time. A line that cannot be read is skipped, and so is a line
// of a newer format version or without the request that was sent. A day
// file that cannot be read is skipped too: the entries of the others come
// back with a HistorySkipped error that names it.
func (s *Store) History(limit int) ([]core.HistoryEntry, error) {
	var out []core.HistoryEntry
	full := false
	skipped, err := s.eachDay(func(_ string, lines [][]byte) bool {
		for i := len(lines) - 1; i >= 0 && !full; i-- {
			if e, ok := parseHistoryLine(lines[i]); ok {
				out = append(out, e)
			}
			full = limit > 0 && len(out) == limit
		}
		return !full
	})
	if err != nil {
		return nil, err
	}
	return out, skippedErr(skipped)
}

// HistoryEntry reads the entry with id, looking at the newest day first. One
// that is not there is ErrNotFound, unless a day could not be read, which
// may hold it: that is a HistorySkipped.
func (s *Store) HistoryEntry(id string) (core.HistoryEntry, error) {
	var out core.HistoryEntry
	found := false
	skipped, err := s.eachDay(func(_ string, lines [][]byte) bool {
		for _, l := range slices.Backward(lines) {
			// a line that does not hold the ID need not be parsed, bodies and all
			if !bytes.Contains(l, []byte(id)) {
				continue
			}
			if e, ok := parseHistoryLine(l); ok && e.ID == id {
				out, found = e, true
				break
			}
		}
		return !found
	})
	switch {
	case err != nil:
		return core.HistoryEntry{}, err
	case found:
		return out, nil
	case len(skipped) > 0:
		return core.HistoryEntry{}, skippedErr(skipped)
	}
	return core.HistoryEntry{}, ErrNotFound
}

// parseHistoryLine decodes one line; ok is false for one that is not a
// version 1 entry, or that does not hold the request that was sent.
func parseHistoryLine(b []byte) (core.HistoryEntry, bool) {
	var l historyLine
	if json.Unmarshal(b, &l) != nil || l.V != fileVersion || !hasSpec(l.Sent) {
		return core.HistoryEntry{}, false
	}
	e, err := l.entry()
	return localTimes(e), err == nil
}

// hasSpec reports whether r is of a known kind and holds the spec of that
// kind.
func hasSpec(r core.Request) bool {
	switch r.Kind {
	case core.KindREST:
		return r.REST != nil
	case core.KindGRPC:
		return r.GRPC != nil
	}
	return false
}

// localTimes puts every time of e in the local zone, whatever offset it was
// written with. A time that was never set stays the zero time.
func localTimes(e core.HistoryEntry) core.HistoryEntry {
	e.At = local(e.At)
	e.Result.Started = local(e.Result.Started)
	if e.Result.GRPC != nil {
		for i := range e.Result.GRPC.Messages {
			m := &e.Result.GRPC.Messages[i]
			m.At = local(m.At)
		}
	}
	return e
}

func local(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.Local()
}

// readLines reads every line of a file, however long.
func readLines(path string) ([][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return splitLines(f)
}

// splitLines reads r to its end and returns its lines without their ends.
func splitLines(r io.Reader) ([][]byte, error) {
	var lines [][]byte
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			lines = append(lines, bytes.TrimSuffix(line, []byte("\n")))
		}
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// PruneHistory deletes the day files dated strictly more than days days
// before the local date of now; days of 0 or less deletes nothing. A file
// that cannot be deleted does not stop the others.
func (s *Store) PruneHistory(now time.Time, days int) error {
	if days <= 0 {
		return nil
	}
	files, err := s.dayFiles()
	if err != nil {
		return err
	}
	y, m, d := now.Local().Date()
	cutoff := time.Date(y, m, d-days, 0, 0, 0, 0, time.Local)
	var errs []error
	for _, f := range files {
		if f.day.Before(cutoff) {
			errs = append(errs, removeFile(filepath.Join(s.root, historyDir, f.name)))
		}
	}
	return errors.Join(errs...)
}

// endsTorn reports whether the file ends in a line that was not finished.
func endsTorn(f tailReader) (bool, error) {
	fi, err := f.Stat()
	if err != nil || fi.Size() == 0 {
		return false, err
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], fi.Size()-1); err != nil {
		return false, err
	}
	return last[0] != '\n', nil
}

// tailReader is the part of a file that endsTorn uses.
type tailReader interface {
	io.ReaderAt
	Stat() (fs.FileInfo, error)
}
