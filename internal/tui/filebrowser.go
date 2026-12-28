package tui

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// The browser is built on the dialog pattern, a list as the move dialog
// is, rather than on the Bubbles file picker: the picker reads the disk
// when it is drawn and when a key opens an entry, draws a file's name as
// it is, escape sequences included, and drops the error of a directory it
// cannot read.

// browserRows is how many entries the browser shows at once, room
// allowing, and browserWidth how wide its box is.
const (
	browserRows  = 12
	browserWidth = 76
)

// brokenText is said of a link that leads nowhere, and dotfilesText under
// the list while the names that start with a dot are shown.
const (
	brokenText   = "broken link"
	dotfilesText = "Showing names that start with a dot (H hides them)."
)

// readError says why a directory could not be read, without its path:
// that is the browser's title.
func readError(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return "Cannot read this directory: " + pe.Err.Error()
	}
	return err.Error()
}

// fileEntry is one entry of a directory, links followed.
type fileEntry struct {
	name   string
	dir    bool
	size   int64
	broken bool // a link that leads nowhere, or an entry that cannot be read
}

// dirMsg carries the entries of dir for browser number gen, or why it
// could not be read.
type dirMsg struct {
	gen     int
	dir     string
	entries []fileEntry
	err     error
}

// fileBrowser picks a file for the path at stop at, cell col, or for the
// choices of a run when back is set, which it then goes back to: it lists a
// directory, directories first.
type fileBrowser struct {
	gen     int
	at      stop
	col     int
	back    *runForm
	dir     string
	entries []fileEntry
	cursor  int
	rows    int    // how many entries are shown at once
	hidden  bool   // dotfiles are shown
	want    string // the name the mark goes to when the entries arrive
	loading bool   // nothing has been listed yet
	err     error  // why dir could not be read
}

// startDir is the directory the browser starts in for a cell holding the
// path cell: the directory of that path when it is absolute and exists,
// otherwise the home directory, otherwise the working directory. A path
// with a {{variable}} in it names no directory yet.
func startDir(cell, home, wd string, exists func(string) bool) string {
	dir := filepath.Dir(cell)
	switch {
	case filepath.IsAbs(cell) && !strings.Contains(cell, "{{") && exists(dir):
		return dir
	case home != "" && exists(home):
		return home
	}
	return wd
}

// isDir reports whether path is a directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// readDir lists dir for browser number gen: directories first, each group
// by name, dotfiles only when hidden is set. Links are followed.
func readDir(gen int, dir string, hidden bool) dirMsg {
	if abs, _ := filepath.Abs(dir); abs != "" {
		dir = abs // the path chosen is whole, whatever the browser was started with
	}
	found, err := os.ReadDir(dir)
	if err != nil {
		return dirMsg{gen: gen, dir: dir, err: err}
	}
	var entries []fileEntry
	for _, f := range found {
		if !hidden && strings.HasPrefix(f.Name(), ".") {
			continue
		}
		e := fileEntry{name: f.Name()}
		if info, err := os.Stat(filepath.Join(dir, f.Name())); err != nil {
			e.broken = true
		} else {
			e.dir, e.size = info.IsDir(), info.Size()
		}
		entries = append(entries, e)
	}
	slices.SortStableFunc(entries, func(a, b fileEntry) int {
		if a.dir != b.dir {
			return cmp.Compare(btoi(b.dir), btoi(a.dir))
		}
		return cmp.Compare(a.name, b.name)
	})
	return dirMsg{gen: gen, dir: dir, entries: entries}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// browse opens the file browser for the file path with the focus, which
// the caller has checked is one, and finds where it starts.
func (m Model) browse() (Model, tea.Cmd) {
	e, _ := m.ed()
	s := e.at()
	d := fileBrowser{at: s, col: e.col}
	m, _ = m.openDialog(d) // a key of the request pane: no dialog is open
	return m.browseFrom(d, e.value(s, e.col))
}

// browseFrom shows d in the open dialog's place, starting from the path
// cell.
func (m Model) browseFrom(d fileBrowser, cell string) (Model, tea.Cmd) {
	m.browseGen++
	gen := m.browseGen
	d.gen, d.rows, d.loading, d.want = gen, m.browserRows(), true, filepath.Base(cell)
	m = m.keepDialog(d)
	return m, func() tea.Msg {
		home, _ := os.UserHomeDir()
		wd, _ := os.Getwd()
		return readDir(gen, startDir(cell, home, wd, isDir), false)
	}
}

// browserRows is how many entries the browser shows in this window.
func (m Model) browserRows() int { return max(min(browserRows, m.height-10), 1) }

// gotDir shows the entries read, unless they are for a browser that has
// gone or for a directory it has left.
func (m Model) gotDir(msg dirMsg) Model {
	d, ok := m.dlg.(fileBrowser)
	if !ok || d.gen != msg.gen {
		return m
	}
	d.loading, d.dir, d.entries, d.err, d.cursor = false, msg.dir, msg.entries, msg.err, 0
	for i, e := range d.entries {
		if e.name == d.want {
			d.cursor = i
		}
	}
	d.want = ""
	return m.keepDialog(d)
}

// read lists dir in d's place, as a new browser number so that an answer
// still on its way for another directory is dropped. The mark goes to the
// entry named want.
func (d fileBrowser) read(m Model, dir, want string) (Model, tea.Cmd) {
	m.browseGen++
	d.gen, d.want = m.browseGen, want
	gen, hidden := d.gen, d.hidden
	return m.keepDialog(d), func() tea.Msg { return readDir(gen, dir, hidden) }
}

func (d fileBrowser) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	k := msg.String()
	switch {
	case k == "esc":
		return d.leave(m), nil
	case d.loading:
		return m, nil
	case k == "left" || k == "backspace":
		return d.read(m, filepath.Dir(d.dir), filepath.Base(d.dir))
	case d.err != nil:
		return m, nil
	case k == "H":
		d.hidden = !d.hidden
		return d.read(m, d.dir, d.marked().name)
	case len(d.entries) == 0:
		return m, nil
	case k == "enter" || k == "right":
		return d.open(m)
	}
	d.cursor = d.moved(k)
	return m.keepDialog(d), nil
}

// leave closes the browser, or goes back to the choices it is for.
func (d fileBrowser) leave(m Model) Model {
	if d.back != nil {
		return m.keepDialog(*d.back)
	}
	return m.closeDialog()
}

// marked is the entry with the mark, if there is any.
func (d fileBrowser) marked() fileEntry {
	if len(d.entries) == 0 {
		return fileEntry{}
	}
	return d.entries[d.cursor]
}

// moved is where the mark is after key k.
func (d fileBrowser) moved(k string) int {
	last := len(d.entries) - 1
	switch k {
	case "up", "k":
		return max(d.cursor-1, 0)
	case "down", "j":
		return min(d.cursor+1, last)
	case "pgup":
		return max(d.cursor-d.rows, 0)
	case "pgdown":
		return min(d.cursor+d.rows, last)
	case "g":
		return 0
	case "G":
		return last
	}
	return d.cursor
}

// open enters the directory marked, or chooses the file marked: its path
// goes into the cell as one edit.
func (d fileBrowser) open(m Model) (Model, tea.Cmd) {
	e := d.marked()
	path := filepath.Join(d.dir, e.name)
	switch {
	case e.broken:
		m.message, m.failed = clean(e.name)+": "+brokenText, true
		return m, nil
	case e.dir:
		return d.read(m, path, "")
	}
	if d.back != nil {
		return d.back.chose(m, path)
	}
	m = m.closeDialog()
	at, col := d.at, d.col
	return m.withEditor(func(e editor) editor {
		e, _ = e.put(at, col, path) // a path is never refused
		return e
	})
}

// leadsTo are the choices the browser goes back to.
func (d fileBrowser) leadsTo(next dialog) bool {
	_, ok := next.(runForm)
	return ok
}

// resized fits the list to the window.
func (d fileBrowser) resized(m Model) dialog {
	d.rows = m.browserRows()
	return d
}

func (fileBrowser) boxWidth() int { return browserWidth }

// view is the directory as the title, cut from the left, and its entries:
// a directory ends with a slash and a file has its size.
func (d fileBrowser) view(st styles, w int) (string, []string) {
	body := append([]string{""}, d.list(st, w)...)
	if d.hidden && !d.loading {
		body = append(body, "", " "+st.dim.Render(dotfilesText))
	}
	title := "Choose a file"
	if d.dir != "" {
		title = truncateLeft(clean(d.dir), w-4)
	}
	return title, append(append(body, ""), hintLines(st, d.context(), w)...)
}

// list is the entries shown, or what there is instead.
func (d fileBrowser) list(st styles, w int) []string {
	switch {
	case d.loading:
		return []string{" " + st.dim.Render("Reading…")}
	case d.err != nil:
		var out []string
		for _, l := range wrapWords(clean(readError(d.err)), w-1) {
			out = append(out, " "+st.err.Render(l))
		}
		return out
	case len(d.entries) == 0:
		return []string{" " + st.dim.Render("Nothing here.")}
	}
	var out []string
	start := scroll(0, d.cursor, len(d.entries), d.rows)
	for i := start; i < min(start+d.rows, len(d.entries)); i++ {
		line := d.line(st, d.entries[i], w-4)
		if i == d.cursor {
			out = append(out, st.paint(st.choice, " > "+line))
		} else {
			out = append(out, "   "+line)
		}
	}
	return out
}

// line is one entry, w cells wide: its name, then what it is at the right.
func (d fileBrowser) line(st styles, e fileEntry, w int) string {
	note := core.FormatSize(e.size)
	switch {
	case e.broken:
		note = brokenText
	case e.dir:
		return st.key.Render(truncate(clean(e.name)+"/", w))
	}
	return fit(clean(e.name), w-len(note)-1) + " " + st.dim.Render(note)
}

func (fileBrowser) typing() bool { return false }

// context is the browser's entry in DialogHints: while it reads its first
// directory, with a directory it could not read, with one that shows
// nothing, or with entries.
func (d fileBrowser) context() string {
	switch {
	case d.loading:
		return "browser-busy"
	case d.err != nil:
		return "browser-failed"
	case len(d.entries) == 0:
		return "browser-empty"
	}
	return "browser"
}

func (fileBrowser) caret() *tea.Cursor { return nil }
