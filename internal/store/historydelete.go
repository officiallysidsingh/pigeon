package store

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// HistorySkipped is the error of reading the history when day files could
// not be read: what was returned with it is of the other days.
type HistorySkipped struct{ Files []*FileError }

// Error names each file and what was wrong with it.
func (e *HistorySkipped) Error() string {
	parts := make([]string, len(e.Files))
	for i, f := range e.Files {
		parts[i] = f.Error()
	}
	return strings.Join(parts, "; ")
}

// Unwrap returns the error of each file.
func (e *HistorySkipped) Unwrap() []error {
	out := make([]error, len(e.Files))
	for i, f := range e.Files {
		out[i] = f
	}
	return out
}

// skippedErr is the error for files that could not be read, nil for none.
func skippedErr(files []*FileError) error {
	if len(files) == 0 {
		return nil
	}
	return &HistorySkipped{Files: files}
}

// HistoryKeptError is the error of deleting a collection whose history
// could not be deleted with it: the collection is gone.
type HistoryKeptError struct{ Err error }

func (e *HistoryKeptError) Error() string {
	return "its history could not be deleted: " + e.Err.Error()
}

// Unwrap returns why the history could not be deleted.
func (e *HistoryKeptError) Unwrap() error { return e.Err }

// eachDay reads the day files, newest first, and gives the lines of each to
// fn until it returns false. A file that cannot be read is skipped and
// returned.
func (s *Store) eachDay(fn func(path string, lines [][]byte) bool) ([]*FileError, error) {
	files, err := s.dayFiles()
	if err != nil {
		return nil, err
	}
	var skipped []*FileError
	for _, f := range files {
		path := filepath.Join(s.root, historyDir, f.name)
		lines, err := readLines(path)
		if err != nil {
			skipped = append(skipped, &FileError{Path: path, Err: err})
			continue
		}
		if !fn(path, lines) {
			break
		}
	}
	return skipped, nil
}

// inCollection reports whether e was sent from a request of collection.
func inCollection(collection Ref) func(core.HistoryEntry) bool {
	return func(e core.HistoryEntry) bool { return Ref(e.Ref).collection() == collection }
}

// countHistory counts the entries that match. With a HistorySkipped error
// the count is of the days that could be read.
func (s *Store) countHistory(match func(core.HistoryEntry) bool) (int, error) {
	n := 0
	skipped, err := s.eachDay(func(_ string, lines [][]byte) bool {
		for _, l := range lines {
			if e, ok := parseHistoryLine(l); ok && match(e) {
				n++
			}
		}
		return true
	})
	if err != nil {
		return 0, err
	}
	return n, skippedErr(skipped)
}

// HistoryCount is how many entries the history holds: the lines History
// returns with no limit.
func (s *Store) HistoryCount() (int, error) {
	return s.countHistory(func(core.HistoryEntry) bool { return true })
}

// CollectionHistoryCount is how many entries were sent from the requests
// of collection, by the path each was sent from.
func (s *Store) CollectionHistoryCount(collection Ref) (int, error) {
	return s.countHistory(inCollection(collection))
}

// without is the lines that are not entries that match, and whether that
// leaves any out. A line History skips is always kept.
func without(lines [][]byte, match func(core.HistoryEntry) bool) ([][]byte, bool) {
	var kept [][]byte
	for _, l := range lines {
		if e, ok := parseHistoryLine(l); !ok || !match(e) {
			kept = append(kept, l)
		}
	}
	return kept, len(kept) < len(lines)
}

// rewriteDay puts lines in the day file at path in place of what it holds,
// and removes the file when there are none.
func rewriteDay(path string, lines [][]byte) error {
	var err error
	if len(lines) == 0 {
		err = removeFile(path)
	} else {
		err = writeAtomic(path, append(bytes.Join(lines, []byte("\n")), '\n'))
	}
	if err != nil {
		return &FileError{Path: path, Err: err}
	}
	return nil
}

// DeleteHistoryEntry removes the entry with id from its day file, and the
// file when nothing is left in it. The other lines are kept as they are.
// An id no entry has is no error, unless a day could not be read, which
// may hold it: that is a HistorySkipped.
func (s *Store) DeleteHistoryEntry(id string) error {
	s.history.Lock()
	defer s.history.Unlock()
	var failed error
	found := false
	skipped, err := s.eachDay(func(path string, lines [][]byte) bool {
		kept, changed := without(lines, func(e core.HistoryEntry) bool { return e.ID == id })
		if changed {
			found, failed = true, rewriteDay(path, kept)
		}
		return !changed
	})
	if err != nil || found {
		return errors.Join(err, failed)
	}
	return skippedErr(skipped)
}

// DeleteCollectionHistory removes every entry sent from the requests of
// collection. A day that cannot be read or written does not stop the
// others.
func (s *Store) DeleteCollectionHistory(collection Ref) error {
	s.history.Lock()
	defer s.history.Unlock()
	var errs []error
	skipped, err := s.eachDay(func(path string, lines [][]byte) bool {
		if kept, changed := without(lines, inCollection(collection)); changed {
			errs = append(errs, rewriteDay(path, kept))
		}
		return true
	})
	if err != nil {
		return err
	}
	return errors.Join(append(errs, skippedErr(skipped))...)
}

// ClearHistory removes every day file, whatever its lines. A file that
// cannot be removed does not stop the others.
func (s *Store) ClearHistory() error {
	s.history.Lock()
	defer s.history.Unlock()
	files, err := s.dayFiles()
	if err != nil {
		return err
	}
	var errs []error
	for _, f := range files {
		errs = append(errs, removeFile(filepath.Join(s.root, historyDir, f.name)))
	}
	return errors.Join(errs...)
}
