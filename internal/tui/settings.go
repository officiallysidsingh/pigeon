package tui

import (
	"reflect"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// settingsValues are what the settings dialog edits: the description, the
// auth and, for a collection, the variables.
type settingsValues struct {
	desc string
	auth core.Auth
	vars []core.Variable
	// order is the running order, which is kept as it was loaded.
	order []string
}

// settingsLoadedMsg carries the settings dialog number gen loaded: the
// container's name and settings, where a folder's inherited auth comes
// from, and its description made ready to show.
type settingsLoadedMsg struct {
	gen    int
	name   string
	values settingsValues
	src    source
	lines  []string
	err    error
}

// settingsSavedMsg reports the save of the settings of dialog number gen,
// of the container called name.
type settingsSavedMsg struct {
	gen  int
	name string
	err  error
	tree treeMsg // the tree read after the save
}

// descRenderedMsg carries rendering number seq of the description of
// settings dialog number gen.
type descRenderedMsg struct {
	gen, seq int
	lines    []string
}

// settingsDialog edits the settings of a collection or a folder, as dialog
// number gen: its name, which is not changed here, its description, its
// auth and, for a collection, its variables. It is as large as the window
// allows.
type settingsDialog struct {
	gen     int
	ref     store.Ref
	folder  bool
	loading bool
	err     error // the settings could not be loaded
	name    string
	saved   settingsValues
	desc    string
	auth    core.Auth
	table   varTable
	src     source // where a folder's inherited auth comes from
	focus   int    // in stops
	edit    lineEdit
	text    textEdit // the description being edited
	shown   bool     // the focused auth secret is revealed
	descV   pager    // the description, rendered
	seq     int      // the number of the last rendering
	problem string
	saving  bool
	height  int // of its content
	cw      int // the width of its content
}

// textEdit is the description being edited in a text area, with what it
// held before, as the body's text area keeps.
type textEdit struct {
	on      bool
	a       area
	initial string
	orig    string
}

// openSettings opens the settings of the selected collection or folder,
// loading them in a command.
func (m Model) openSettings() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		return m, nil
	case !r.container():
		m.message = "Settings are for collections and folders"
		return m, nil
	}
	m.settingsGen++
	w, h := m.fullContent()
	d := settingsDialog{gen: m.settingsGen, ref: r.ref, folder: r.typ == store.NodeFolder, loading: true, name: r.name,
		height: h, cw: w, descV: newPager(nil)}
	m, _ = m.openDialog(d) // a key of the sidebar: no dialog is open
	return m, loadSettings(m.backend, m.st, d)
}

// loadSettings loads the settings d edits and renders the description.
func loadSettings(b Backend, st styles, d settingsDialog) tea.Cmd {
	return func() tea.Msg {
		msg := settingsLoadedMsg{gen: d.gen}
		if d.folder {
			f, err := b.LoadFolder(d.ref)
			msg.name, msg.values, msg.err = f.Name, settingsValues{desc: f.Description, auth: f.Auth, order: f.Order}, err
			src, srcErr := b.AuthSource(d.ref)
			msg.src = source{loaded: true, src: src, err: srcErr}
		} else {
			c, err := b.LoadCollection(d.ref)
			msg.name, msg.values, msg.err = c.Name, settingsValues{desc: c.Description, auth: c.Auth, vars: c.Variables, order: c.Order}, err
		}
		msg.lines = renderDescription(st, msg.values.desc, d.cw-1)
		return msg
	}
}

// gotSettingsLoaded shows the settings loaded, unless they are for a dialog
// that has gone.
func (m Model) gotSettingsLoaded(msg settingsLoadedMsg) Model {
	d, ok := m.dlg.(settingsDialog)
	if !ok || d.gen != msg.gen {
		return m
	}
	d.loading, d.err = false, msg.err
	if msg.err != nil {
		return m.keepDialog(d)
	}
	d.name, d.saved, d.src = msg.name, msg.values, msg.src
	d.desc, d.auth, d.table = msg.values.desc, msg.values.auth, newVarTable(msg.values.vars)
	d.descV = newPager(msg.lines).resize(d.cw-1, d.descHeight())
	return m.keepDialog(d)
}

// values are the settings as edited.
func (d settingsDialog) values() settingsValues {
	return settingsValues{desc: d.desc, auth: d.auth, vars: cloneList(d.table.vars), order: d.saved.order}
}

// modified reports whether the settings have changes not saved.
func (d settingsDialog) modified() bool {
	saved := d.saved
	saved.vars = cloneList(saved.vars)
	return !d.loading && d.err == nil && !reflect.DeepEqual(d.values(), saved)
}

// committed is the dialog with the text still being edited kept, as enter
// would keep that of a field or a cell and esc that of the description.
func (d settingsDialog) committed() settingsDialog {
	switch {
	case d.edit.on:
		return d.stopEdit()
	case d.text.on:
		return d.stopText()
	}
	return d
}

// save writes the settings in a command, with the text still being
// edited, once the variables are valid, as
// a change: while another change runs it does nothing, and the tree is
// read again in the same command, as change number gen.
func (d settingsDialog) save(m Model) (Model, tea.Cmd) {
	if m.busy {
		return m, nil
	}
	d = d.committed()
	if row, problem := checkVariables(d.table.vars); row >= 0 {
		d.problem, d.table = problem, d.table.setRow(row)
		d.focus = d.rowStop(row)
		return m.keepDialog(d), nil
	}
	d.saving, d.problem = true, ""
	m.busy = true
	m.gen++
	b, v, ref, name, gen, folder, tree := m.backend, d.values(), d.ref, d.name, d.gen, d.folder, m.gen
	return m.keepDialog(d), func() tea.Msg {
		var err error
		if folder {
			err = b.SaveFolder(ref, core.Folder{Name: name, Description: v.desc, Auth: v.auth, Order: v.order})
		} else {
			err = b.SaveCollection(ref, core.Collection{Name: name, Description: v.desc, Auth: v.auth, Variables: v.vars, Order: v.order})
		}
		if err != nil {
			return settingsSavedMsg{gen: gen, name: name, err: err}
		}
		t := reload(b, "", false, tree)
		t.change = true
		return settingsSavedMsg{gen: gen, name: name, tree: t}
	}
}

// gotSettingsSaved closes the dialog once its settings are written, then
// reads again what depends on them: the sidebar, and where the open
// request's inherited auth comes from and what its variables can see. A
// failure is shown in the dialog, or in the footer when it has gone.
func (m Model) gotSettingsSaved(msg settingsSavedMsg) (Model, tea.Cmd) {
	m.busy = false
	d, open := m.dlg.(settingsDialog)
	open = open && d.gen == msg.gen
	switch {
	case msg.err != nil && open:
		d.saving, d.problem = false, friendly(msg.err)
		return m.keepDialog(d).afterDialogSave(false, nil)
	case msg.err != nil:
		m.fail(msg.err)
		return m.afterDialogSave(false, nil)
	case open:
		m = m.closeDialog()
	}
	m.message = `Saved the settings of "` + clean(msg.name) + `"`
	m, tree := m.gotTree(msg.tree)
	m.forgetKnown()
	reread := tea.Batch(tree, m.sourceCmd())
	return m.afterDialogSave(true, reread)
}

// render renders the description again, in a command, after it changed.
func (d settingsDialog) render(m Model) (settingsDialog, tea.Cmd) {
	d.seq++
	st, text, w, gen, seq := m.st, d.desc, d.cw-1, d.gen, d.seq
	return d, func() tea.Msg { return descRenderedMsg{gen: gen, seq: seq, lines: renderDescription(st, text, w)} }
}

// gotDescRendered shows the description rendered, unless the dialog has
// gone or it changed again since.
func (m Model) gotDescRendered(msg descRenderedMsg) Model {
	d, ok := m.dlg.(settingsDialog)
	if !ok || d.gen != msg.gen || d.seq != msg.seq {
		return m
	}
	d.descV = newPager(msg.lines).resize(d.cw-1, d.descHeight())
	return m.keepDialog(d)
}

// resized fits the dialog to the window, and what is being edited.
func (d settingsDialog) resized(m Model) dialog {
	d.cw, d.height = m.fullContent()
	d.descV = d.descV.resize(d.cw-1, d.descHeight())
	_, _, w, h := d.place()
	switch {
	case d.text.on:
		d.text.a = d.text.a.resize(w, h)
	case d.edit.on:
		d.edit.f = d.edit.f.resize(w)
	}
	return d
}

// boxWidth asks for the whole window.
func (settingsDialog) boxWidth() int { return fullWidth }

// leadsTo is the dialog's next step: the question before discarding its
// changes.
func (settingsDialog) leadsTo(next dialog) bool {
	_, ok := next.(editsQuestion)
	return ok
}

// unsaved reports whether the settings have changes not saved.
func (d settingsDialog) unsaved() bool { return d.committed().modified() }

// busySaving reports whether the settings are being saved.
func (d settingsDialog) busySaving() bool { return d.saving }

// saveQuestion is asked before closing with the changes.
func (d settingsDialog) saveQuestion() string {
	return `Save changes to the settings of "` + clean(d.name) + `"?`
}
