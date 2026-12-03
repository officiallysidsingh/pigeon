package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// fileVersion is the only on-disk format version this build reads and writes.
const fileVersion = 1

// The errors callers can test for with errors.Is.
var (
	// ErrExists means the name is already taken in that place.
	ErrExists = errors.New("already exists")
	// ErrNotFound means no such request, folder or collection.
	ErrNotFound = errors.New("not found")
	// ErrInvalidRef means a reference that is malformed or not allowed here.
	ErrInvalidRef = errors.New("invalid reference")
	// ErrReservedName means a name that would collide with a metadata file.
	ErrReservedName = errors.New("reserved name")
)

// TakenError is the ErrExists of a display name another item in the same
// place already has. It names the name.
type TakenError struct{ Name string }

// Error says which name is taken.
func (e *TakenError) Error() string { return `"` + e.Name + `" ` + ErrExists.Error() }

// Is makes errors.Is(err, ErrExists) true.
func (*TakenError) Is(target error) bool { return target == ErrExists }

// FileError is the error for any failure to load a file. It names the file.
type FileError struct {
	Path string
	Err  error
}

// Error includes the path of the file and the problem found in it.
func (e *FileError) Error() string { return e.Path + ": " + e.Err.Error() }

// Unwrap returns the underlying problem.
func (e *FileError) Unwrap() error { return e.Err }

// Problem is what is wrong with the file, for a reader who knows neither
// Go nor the YAML library: the line it is at, 0 when the problem has none,
// and the text without their names for things. Further problems follow the
// first after "; ", each with its line.
func (e *FileError) Problem() (line int, text string) {
	var (
		first *yaml.LoadError
		all   *yaml.LoadErrors
		op    *fs.PathError
	)
	switch {
	case errors.As(e.Err, &first):
	case errors.As(e.Err, &op):
		return 0, op.Err.Error() // without the path, which e has
	default:
		return 0, e.Err.Error()
	}
	text = plainYAML(first.Message)
	if errors.As(e.Err, &all) {
		for _, more := range all.Errors[1:] {
			text += fmt.Sprintf("; line %d: %s", more.Mark.Line, plainYAML(more.Message))
		}
	}
	return first.Mark.Line, text
}

// The YAML library's words for a key no field has, for the Go type it was
// filling, and for the value it found, which it quotes between backquotes.
var (
	unknownField = regexp.MustCompile(`^field (.+) not found in type \S+$`)
	goType       = regexp.MustCompile(` (in type|into) \S*\bstore\.\w+`)
	quotedValue  = regexp.MustCompile("(?s) `.*`")
)

// yamlKinds says in words what the YAML library calls by its tags.
var yamlKinds = strings.NewReplacer("!!seq", "a list", "!!map", "a mapping", "!!str", "text",
	"!!int", "a number", "!!float", "a number", "!!bool", "true or false")

// plainYAML is the YAML library's message without the names of this
// package's types, with the kinds of value in words, and without the value
// it found in the file: that may be the start of a secret.
func plainYAML(msg string) string {
	if m := unknownField.FindStringSubmatch(msg); m != nil {
		return `unknown field "` + m[1] + `"`
	}
	return yamlKinds.Replace(goType.ReplaceAllString(quotedValue.ReplaceAllString(msg, ""), ""))
}

// versioned is implemented by every file structure.
type versioned interface{ version() int }

// readYAML loads a strict YAML file into v and checks its version. Every
// failure is a *FileError.
func readYAML(path string, v versioned) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return &FileError{Path: path, Err: notFound(err)}
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			err = errors.New("file is empty")
		}
		return &FileError{Path: path, Err: err}
	}
	if err := checkVersion(v.version()); err != nil {
		return &FileError{Path: path, Err: err}
	}
	return nil
}

func checkVersion(v int) error {
	switch v {
	case fileVersion:
		return nil
	case 0:
		return fmt.Errorf("missing version field (want version: %d)", fileVersion)
	default:
		return fmt.Errorf("unsupported version %d (want %d)", v, fileVersion)
	}
}

// marshal encodes v as YAML indented by two spaces.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	err := errors.Join(enc.Encode(v), enc.Close())
	return buf.Bytes(), err
}

// writeYAML encodes v and writes it atomically with mode 0600.
func writeYAML(path string, v any) error {
	b, err := marshal(v)
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

// tempFile is the part of *os.File that writeAtomic uses.
type tempFile interface {
	Write(p []byte) (int, error)
	Sync() error
	Close() error
	Name() string
}

// createTemp makes the temporary file (exclusive, mode 0600). Tests replace
// it to make individual steps fail.
var createTemp = func(dir, pattern string) (tempFile, error) { return os.CreateTemp(dir, pattern) }

// writeAtomic writes data to a new temporary file next to path, syncs it, and
// renames it into place. The temporary file is removed on any failure.
func writeAtomic(path string, data []byte) error {
	f, err := createTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	if err := errors.Join(fill(f, data), f.Close()); err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	return nil
}

// fill writes data to f and flushes it to disk.
func fill(f tempFile, data []byte) error {
	if _, err := f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}

// exists reports whether something is on disk at path.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// renameFile gives a file another name. Tests replace it to make that
// fail.
var renameFile = os.Rename

// sameFile reports whether a and b are on disk and are one file, as two
// spellings of a name are on a file system that takes them for the same.
// Tests replace it to stand in for such a file system.
var sameFile = func(a, b string) bool {
	fa, err := os.Lstat(a)
	if err != nil {
		return false
	}
	fb, err := os.Lstat(b)
	return err == nil && os.SameFile(fa, fb)
}

// notFound turns "no such file" into ErrNotFound and leaves other errors alone.
func notFound(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}
