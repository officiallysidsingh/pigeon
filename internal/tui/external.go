package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// editorFileMsg says the body, or the description of the settings dialog
// number settings when that is set, was written to path, in the private
// directory dir, to be edited.
type editorFileMsg struct {
	ref       store.Ref
	settings  int
	dir, path string
	err       error
}

// editorExitMsg says the editor of the file at path finished.
type editorExitMsg struct {
	ref       store.Ref
	settings  int
	dir, path string
	err       error
}

// editedMsg carries the body back from the external editor, or the
// description of the settings dialog number settings when that is set.
type editedMsg struct {
	ref      store.Ref
	settings int
	text     string
	err      error
}

// editorOf is the command that edits a file: o.Editor, or else the
// command in $VISUAL, or in $EDITOR when that is not set, split on
// spaces, or else vi.
func editorOf(o Options) func(path string) *exec.Cmd {
	if o.Editor != nil {
		return o.Editor
	}
	var words []string
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if o.Getenv != nil && len(words) == 0 {
			words = strings.Fields(o.Getenv(name))
		}
	}
	if len(words) == 0 {
		words = []string{"vi"}
	}
	return func(path string) *exec.Cmd {
		return exec.Command(words[0], append(words[1:], path)...) //nolint:noctx // runs until the user leaves it, as from a shell
	}
}

// textStop is what the text area edits: the gRPC message or the body.
func (e editor) textStop() what {
	if e.grpc() {
		return wMessage
	}
	return wBodyText
}

// notForTheEditor is what ctrl+o says on a row that is not the body or
// the message.
const notForTheEditor = "Only text can be opened in the editor"

// openEditor writes the body to a file only the user can read, in a
// private temporary directory, for the external editor. While the text
// area is open it closes first, keeping its text.
func (m Model) openEditor() (Model, tea.Cmd) {
	e, ok := m.ed()
	switch {
	case !ok || (m.viewingHistory() && m.readOnly()):
		return m, nil
	case e.at().kind != stopText:
		m.message = notForTheEditor
		return m, nil
	}
	if e.edit.on {
		m = m.stopEdit()
		e, _ = m.ed()
	}
	ext := ".txt"
	if e.grpc() || e.work.REST.Body.Type == core.BodyJSON {
		ext = ".json"
	}
	ref, root, body := m.open.ref, m.tempDir, e.value(e.at(), 0)
	return m, func() tea.Msg {
		dir, path, err := writeTemp(root, "body"+ext, body)
		return editorFileMsg{ref: ref, dir: dir, path: path, err: err}
	}
}

// writeTemp writes data to a file called name, readable by the user only,
// in a new private directory under root. When the write fails the
// directory, with whatever part of data reached it, is removed.
func writeTemp(root, name, data string) (dir, path string, err error) {
	dir, err = os.MkdirTemp(root, "pigeon-")
	if err != nil {
		return "", "", err
	}
	path = filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		_ = os.RemoveAll(dir) // the write already failed; that error is the one to show
		return "", "", err
	}
	return dir, path, nil
}

// runEditor runs the editor on the file written, with the terminal
// released to it.
func (m Model) runEditor(msg editorFileMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.fail(msg.err)
		return m, nil
	}
	return m, m.exec(m.editor(msg.path), func(err error) tea.Msg {
		return editorExitMsg{ref: msg.ref, settings: msg.settings, dir: msg.dir, path: msg.path, err: err}
	})
}

// readBack reads the file the editor finished with and removes its
// directory.
func readBack(msg editorExitMsg) tea.Cmd {
	return func() tea.Msg {
		defer func() { _ = os.RemoveAll(msg.dir) }()
		if msg.err != nil {
			return editedMsg{ref: msg.ref, settings: msg.settings, err: msg.err}
		}
		data, err := os.ReadFile(msg.path)
		return editedMsg{ref: msg.ref, settings: msg.settings, text: string(data), err: err}
	}
}

// gotEditedText puts the text back from the external editor: the
// description of a settings dialog, or the body.
func (m Model) gotEditedText(msg editedMsg) (Model, tea.Cmd) {
	if msg.settings != 0 && msg.err == nil {
		return m.gotDescription(msg)
	}
	return m.gotEdited(msg), nil
}

// gotEdited puts the edited text in the body, dropping a final newline
// the editor added; a failure keeps the text as it was and says why.
func (m Model) gotEdited(msg editedMsg) Model {
	e, ok := m.ed()
	switch {
	case msg.err != nil:
		m.fail(msg.err)
	case msg.settings != 0:
	case ok && m.open.ref == msg.ref:
		t := texts[e.textStop()]
		text := msg.text
		if !strings.HasSuffix(t.get(e.work), "\n") {
			text = strings.TrimSuffix(text, "\n")
		}
		m.setEd(e.change(func(r *core.Request) { _ = t.set(r, text) }))
	}
	return m
}
