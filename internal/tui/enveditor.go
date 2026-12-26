package tui

import (
	"errors"
	"reflect"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// envLoadedMsg carries the environment picker number gen loaded to edit.
type envLoadedMsg struct {
	gen int
	env core.Environment
	err error
}

// envSavedMsg reports the save of editor number gen: env written in place
// of the environment called old. A new environment, one with old empty,
// is then written to config.yaml as the active one: chooseErr is why that
// could not be done.
type envSavedMsg struct {
	gen       int
	old       string
	env       core.Environment
	err       error
	chooseErr error
}

// envDeletedMsg reports the environment called name deleted.
type envDeletedMsg struct {
	name string
	err  error
}

// envEditor edits an environment, as editor number gen: its name, then its
// variables. It is as large as the window allows.
type envEditor struct {
	gen     int
	old     string           // the name it was loaded with; empty for a new one
	saved   core.Environment // as loaded
	name    string
	table   varTable
	focus   int // 0 the name, 1 the table
	edit    lineEdit
	problem string // why the last save was refused
	saving  bool
	height  int // of its content
	cw      int // the width of its content
}

// newEnvEditor edits e, called old in the store, or a new environment when
// old is empty, in a window m.
func (m Model) newEnvEditor(gen int, old string, e core.Environment) envEditor {
	w, h := m.fullContent()
	return envEditor{gen: gen, old: old, saved: e, name: e.Name, table: newVarTable(e.Variables), height: h, cw: w}
}

// boxWidth asks for the whole window.
func (envEditor) boxWidth() int { return fullWidth }

// resized fits the editor to the window, and the field being edited.
func (d envEditor) resized(m Model) dialog {
	d.cw, d.height = m.fullContent()
	if d.edit.on {
		_, _, w := d.place(d.cw)
		d.edit.f = d.edit.f.resize(w)
	}
	return d
}

// work is the environment as edited.
func (d envEditor) work() core.Environment {
	return core.Environment{Name: d.name, Variables: cloneList(d.table.vars)}
}

// modified reports whether there is anything to save: a new environment,
// or one edited.
func (d envEditor) modified() bool {
	saved := core.Environment{Name: d.saved.Name, Variables: cloneList(d.saved.Variables)}
	return d.old == "" || !reflect.DeepEqual(d.work(), saved)
}

// The rows of the editor's content: the name, and the table's heading.
const (
	envNameRow  = 1
	envTableRow = 3
	envLabelW   = 6
)

// tableHeight is how many lines the table has in content w cells wide:
// its heading and its rows, above a blank line, the line for problems and
// the lines of keys.
func (d envEditor) tableHeight(w int) int {
	return max(d.height-envTableRow-2-len(hintLines(styles{plain: true}, d.context(), w)), 2)
}

// place is where the field being edited goes in content w cells wide: its
// x, its row and its width.
func (d envEditor) place(w int) (x, y, width int) {
	if d.focus == 0 {
		return envLabelW + 2, envNameRow, w - envLabelW - 3
	}
	name, value := varCells(w)
	y = envTableRow + 1 + d.table.row - d.table.tableStart(d.tableHeight(w)-1, true)
	return varCellX(d.table.col, w), y, [...]int{name, value}[d.table.col]
}

func (d envEditor) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case d.saving:
		return m, nil
	case d.edit.on:
		return d.editKey(m, msg)
	}
	return d.navKey(m, msg.String())
}

// navKey handles a key while no field is being edited.
func (d envEditor) navKey(m Model, k string) (Model, tea.Cmd) {
	switch k {
	case "esc":
		if d.modified() {
			return m.askDiscard(d, false), nil
		}
		return m.closeDialog(), nil
	case "ctrl+s":
		return d.save(m)
	case "enter", "i":
		return m.keepDialog(d.startEdit(m)), nil
	case "a":
		d.focus, d.table = 1, d.table.add()
		d = d.startEdit(m)
		d.edit.fresh = true
		return m.keepDialog(d), nil
	}
	if f, ok := envMoves[k]; ok {
		d = f(d)
	}
	return m.keepDialog(d), nil
}

// envMoves are the keys that move about the editor and change its table.
var envMoves = map[string]func(envEditor) envEditor{
	"up":    func(d envEditor) envEditor { return d.vertical(-1) },
	"k":     func(d envEditor) envEditor { return d.vertical(-1) },
	"down":  func(d envEditor) envEditor { return d.vertical(1) },
	"j":     func(d envEditor) envEditor { return d.vertical(1) },
	"left":  func(d envEditor) envEditor { return d.inTable(func(t varTable) varTable { return t.side(-1) }) },
	"right": func(d envEditor) envEditor { return d.inTable(func(t varTable) varTable { return t.side(1) }) },
	"x":     func(d envEditor) envEditor { return d.inTable(varTable.remove) },
	"space": func(d envEditor) envEditor { return d.inTable(varTable.toggleSecret) },
	"s":     func(d envEditor) envEditor { return d.inTable(varTable.toggleSecret) },
	"v":     func(d envEditor) envEditor { return d.inTable(varTable.toggleReveal) },
}

// inTable applies f to the table when it has the focus.
func (d envEditor) inTable(f func(varTable) varTable) envEditor {
	if d.focus == 1 {
		d.table = f(d.table)
	}
	return d
}

// vertical moves the focus a row up (n = -1) or down (n = 1): between the
// name and the table's rows. Leaving a row hides its revealed value.
func (d envEditor) vertical(n int) envEditor {
	switch {
	case d.focus == 0 && n > 0:
		d.focus = 1
	case d.focus == 1 && d.table.row+n < 0:
		d.focus, d.table.reveal = 0, false
	case d.focus == 1 && d.table.row+n < len(d.table.vars):
		d.table = d.table.setRow(d.table.row + n)
	}
	return d
}

// startEdit edits the focused name or cell in a field; a secret value not
// revealed echoes bullets.
func (d envEditor) startEdit(m Model) envEditor {
	_, _, w := d.place(d.cw)
	switch {
	case d.focus == 0:
		d.edit = startEdit(m.st, d.name, w, false)
	case len(d.table.vars) > 0:
		d.edit = startEdit(m.st, d.table.cell(), w, d.table.editsHidden())
	}
	return d
}

// editKey handles a key while a field is being edited: enter stops
// editing, keeping the text, and esc stops without it; ctrl+s keeps it and
// saves; the keys of CellKeys go from cell to cell of the table; every
// other key edits.
func (d envEditor) editKey(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	k := msg.String()
	step, steps := cellSteps[k]
	switch {
	case k == "esc":
		return m.keepDialog(d.cancelEdit()), nil
	case k == "enter":
		return m.keepDialog(d.stopEdit()), nil
	case k == "ctrl+s":
		return d.stopEdit().save(m)
	case steps:
		return m.keepDialog(d.stepCell(m, step)), nil
	}
	var cmd tea.Cmd
	d.edit.f, cmd = d.edit.f.Update(msg)
	return m.keepDialog(d), cmd
}

// cancelEdit stops editing without the text; a row just added and still
// empty is removed.
func (d envEditor) cancelEdit() envEditor {
	if d.focus == 1 {
		d.table = d.table.settle(d.edit.fresh)
	}
	d.edit = lineEdit{}
	return d
}

// stopEdit keeps the text of the field being edited; a row just added and
// still empty is removed.
func (d envEditor) stopEdit() envEditor {
	if d.focus == 0 {
		d.name = strings.TrimSpace(d.edit.value())
	} else {
		d.table = d.table.set(d.edit.value()).settle(d.edit.fresh)
	}
	d.edit = lineEdit{}
	return d
}

// stepCell does what tab (n = 1) or shift+tab (n = -1) does while a cell
// of the table is being edited: keep its text and edit the cell the table
// steps to, if any. While the name is edited it does nothing.
func (d envEditor) stepCell(m Model, n int) envEditor {
	if d.focus == 0 {
		return d
	}
	t, to := d.table.set(d.edit.value()).step(n, d.edit.fresh)
	if to == stepStay {
		return d
	}
	d.table, d.edit = t, lineEdit{}
	if to != stepDone {
		d = d.startEdit(m)
		d.edit.fresh = to == stepFresh
	}
	return d
}

// paste puts pasted text in the field being edited.
func (d envEditor) paste(m Model, msg tea.PasteMsg) Model {
	if d.edit.on && !d.saving {
		d.edit.f, _ = d.edit.f.Update(msg)
	}
	return m.keepDialog(d)
}

// check finds why the environment cannot be saved, focusing what is wrong.
func (d envEditor) check() (envEditor, bool) {
	if strings.TrimSpace(d.name) == "" {
		d.problem, d.focus = "the environment needs a name", 0
		return d, false
	}
	if row, problem := checkVariables(d.table.vars); row >= 0 {
		d.problem, d.focus, d.table = problem, 1, d.table.setRow(row)
		return d, false
	}
	return d, true
}

// committed is the editor with the text of a field still being edited
// kept, as enter would keep it.
func (d envEditor) committed() envEditor {
	if d.edit.on {
		return d.stopEdit()
	}
	return d
}

// save writes the environment in a command, with the text of a field
// still being edited, once it is valid, and makes a
// new one the active environment in the same command.
func (d envEditor) save(m Model) (Model, tea.Cmd) {
	if m.busy {
		return m.keepDialog(d), nil
	}
	d, ok := d.committed().check()
	if !ok {
		return m.keepDialog(d), nil
	}
	d.saving, d.problem = true, ""
	m.busy = true
	b, gen, old, env := m.backend, d.gen, d.old, d.work()
	return m.keepDialog(d), func() tea.Msg {
		msg := envSavedMsg{gen: gen, old: old, env: env, err: b.SaveEnvironment(old, env)}
		if msg.err == nil && old == "" {
			msg.chooseErr = chooseEnv(b, env.Name)
		}
		return msg
	}
}

// gotEnvSaved closes the editor once its environment is written. The
// active environment follows a rename, and a new environment becomes the
// active one. A failure is shown in the editor, or in the footer when the
// editor has gone.
func (m Model) gotEnvSaved(msg envSavedMsg) (Model, tea.Cmd) {
	m.busy = false
	d, open := m.dlg.(envEditor)
	open = open && d.gen == msg.gen
	switch {
	case msg.err != nil && open:
		d.saving, d.problem = false, friendly(msg.err)
		if errors.Is(msg.err, store.ErrExists) {
			d.focus = 0
		}
		return m.keepDialog(d).afterDialogSave(false, nil)
	case msg.err != nil:
		m.fail(msg.err)
		return m.afterDialogSave(false, nil)
	case open:
		m = m.closeDialog()
	}
	m.envSaved(msg)
	m.forgetKnown()
	return m.afterDialogSave(true, nil)
}

// envSaved says in the footer that the environment of msg is saved, and
// makes it the active one when it is new and config.yaml names it, or when
// it is the active one renamed.
func (m *Model) envSaved(msg envSavedMsg) {
	name := `environment "` + clean(msg.env.Name) + `"`
	switch {
	case msg.old == "" && msg.chooseErr != nil:
		m.message, m.failed = "Saved "+name+", but could not switch to it: "+friendly(msg.chooseErr), true
	case msg.old == "":
		m.env, m.message = msg.env.Name, "Saved and switched to "+name
	default:
		if msg.old == m.env {
			m.env = msg.env.Name
		}
		if msg.old == m.resp.env { // where a captured value would be saved
			m.resp.env = msg.env.Name
		}
		m.message = "Saved " + name
	}
}

func (d envEditor) view(st styles, w int) (string, []string) {
	nameCell := fit(clean(d.name), w-envLabelW-3)
	if d.focus == 0 && d.edit.on {
		nameCell = d.edit.f.View()
	} else {
		nameCell = st.element(nameCell, d.focus == 0)
	}
	body := []string{"", " " + pad("Name", envLabelW) + gutter(d.focus == 0) + nameCell, ""}
	table := d.table.lines(st, w, d.tableHeight(w), d.focus == 1, d.edit, func(s string) string { return s })
	for len(table) < d.tableHeight(w) {
		table = append(table, "")
	}
	body = append(body, table...)
	note := ""
	switch {
	case d.saving:
		note = st.busy.Render("Saving…")
	case d.problem != "":
		note = st.err.Render(truncate(d.problem, w-1))
	}
	title := "Environment"
	if d.old == "" {
		title = "New environment"
	}
	return title, append(append(body, "", " "+note), hintLines(st, d.context(), w)...)
}

func (d envEditor) typing() bool { return d.edit.on }

// context is the editor's entry in DialogHints: while a cell of the table
// or the name is being edited, or neither.
func (d envEditor) context() string {
	switch {
	case d.edit.on && d.focus == 1:
		return "env-cell"
	case d.edit.on:
		return "env-edit"
	}
	return "env-editor"
}

// caret is in the field being edited.
func (d envEditor) caret() *tea.Cursor {
	if !d.edit.on {
		return nil
	}
	c := d.edit.f.Cursor()
	x, y, _ := d.place(d.cw)
	c.X += x
	c.Y += y
	return c
}

// leadsTo is the editor's next step: the question before discarding its
// changes.
func (envEditor) leadsTo(next dialog) bool {
	_, ok := next.(editsQuestion)
	return ok
}

// unsaved reports whether the environment has changes not saved; text
// typed in a field that is still open counts.
func (d envEditor) unsaved() bool { return d.committed().modified() }

// busySaving reports whether the environment is being saved.
func (d envEditor) busySaving() bool { return d.saving }

// saveQuestion is asked before closing with the changes.
func (d envEditor) saveQuestion() string {
	name := d.old
	if name == "" {
		name = d.name
	}
	return `Save changes to "` + clean(name) + `"?`
}

// envNamePrompt asks for the name of a new environment, as editor number
// gen, then edits it.
type envNamePrompt struct {
	gen   int
	field field
}

func (d envNamePrompt) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m.closeDialog(), nil
	case "enter":
		if strings.TrimSpace(d.field.Value()) == "" {
			m.message = typeAName
			return m, nil
		}
		return m.keepDialog(m.newEnvEditor(d.gen, "", core.Environment{Name: strings.TrimSpace(d.field.Value())})), nil
	}
	var cmd tea.Cmd
	d.field, cmd = d.field.Update(msg)
	return m.keepDialog(d), cmd
}

func (d envNamePrompt) view(st styles, _ int) (string, []string) {
	return "New environment", []string{"", " " + d.field.View(), "", hintLine(st, "name", " · ")}
}

func (envNamePrompt) typing() bool { return true }

func (envNamePrompt) context() string { return "name" }

// caret is on the field, after the space before it.
func (d envNamePrompt) caret() *tea.Cursor {
	c := d.field.Cursor()
	c.X++
	c.Y += promptFieldRow
	return c
}

// paste puts pasted text in the field.
func (d envNamePrompt) paste(m Model, msg tea.PasteMsg) Model {
	d.field, _ = d.field.Update(msg)
	return m.keepDialog(d)
}

// resized fits the field to the window.
func (d envNamePrompt) resized(m Model) dialog {
	d.field = d.field.resize(m.promptWidth())
	return d
}

// leadsTo is the prompt's next step: the editor.
func (envNamePrompt) leadsTo(next dialog) bool {
	_, ok := next.(envEditor)
	return ok
}

// envDeleteDialog asks before deleting the environment called name.
type envDeleteDialog struct{ name string }

func (d envDeleteDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	yes := msg.String() == "y"
	if yes && m.busy {
		return m, nil // asked again once the change running has finished
	}
	m = m.closeDialog()
	if !yes {
		return m, nil
	}
	m.busy = true
	b, name := m.backend, d.name
	return m, func() tea.Msg { return envDeletedMsg{name: name, err: b.DeleteEnvironment(name)} }
}

// question is what the dialog asks.
func (d envDeleteDialog) question() string { return `Delete environment "` + clean(d.name) + `"? y/n` }

func (d envDeleteDialog) view(st styles, w int) (string, []string) {
	return "Delete", []string{"", " " + truncate(d.question(), w-1), "", hintLine(st, "delete", "   ")}
}

func (envDeleteDialog) typing() bool { return false }

func (envDeleteDialog) context() string { return "delete" }

func (envDeleteDialog) caret() *tea.Cursor { return nil }

// gotEnvDeleted says the environment is gone; when it was the active one,
// none is.
func (m Model) gotEnvDeleted(msg envDeletedMsg) (Model, tea.Cmd) {
	m.busy = false
	if msg.err != nil {
		m.fail(msg.err)
		return m, nil
	}
	if msg.name == m.env {
		m.env = ""
	}
	m.message = `Deleted environment "` + clean(msg.name) + `"`
	m.forgetKnown()
	return m, nil
}
