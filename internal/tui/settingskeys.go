package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// setKind is what kind of thing a stop of the settings dialog is.
type setKind int

// The kinds of stop: the description, the auth type, an auth field, a row
// of the variables and the empty table.
const (
	setDesc setKind = iota
	setType
	setField
	setRow
	setEmpty
)

// setStop is one place the focus can be in the settings dialog.
type setStop struct {
	kind setKind
	what what // an auth field
	i    int  // a row
}

// stops lists the places the focus can go: the description, the auth type
// and its fields, then, for a collection, the variables.
func (d settingsDialog) stops() []setStop {
	out := []setStop{{kind: setDesc}, {kind: setType}}
	for _, w := range authFields[d.auth.Type] {
		out = append(out, setStop{kind: setField, what: w})
	}
	switch {
	case d.folder:
	case len(d.table.vars) == 0:
		out = append(out, setStop{kind: setEmpty})
	default:
		for i := range d.table.vars {
			out = append(out, setStop{kind: setRow, i: i})
		}
	}
	return out
}

// at is the stop with the focus.
func (d settingsDialog) at() setStop { return d.stops()[d.focus] }

// rowStop is the stop of row i of the variables.
func (d settingsDialog) rowStop(i int) int { return 2 + len(authFields[d.auth.Type]) + i }

func (d settingsDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch {
	case d.loading || d.err != nil:
		if msg.String() == "esc" {
			return m.closeDialog(), nil
		}
		return m, nil
	case d.saving:
		return m, nil
	case d.text.on:
		return d.textKey(m, msg)
	case d.edit.on:
		return d.editKey(m, msg)
	}
	return d.navKey(m, msg.String())
}

// navKey handles a key while nothing is being edited.
func (d settingsDialog) navKey(m Model, k string) (Model, tea.Cmd) {
	switch k {
	case "esc":
		if d.modified() {
			return m.keepDialog(settingsDiscardDialog{d: d}), nil
		}
		return m.closeDialog(), nil
	case "ctrl+s":
		return d.save(m)
	case "ctrl+o":
		return d.external(m)
	case "enter", "i":
		return d.activate(m)
	case "a":
		if d.folder {
			return m, nil
		}
		d.table = d.table.add()
		d.focus = d.rowStop(d.table.row)
		return d.activate(m)
	}
	if f, ok := settingsMoves[k]; ok {
		d = f(d)
	}
	return m.keepDialog(d), nil
}

// settingsMoves are the keys that move about the dialog and change a
// choice or the table.
var settingsMoves = map[string]func(settingsDialog) settingsDialog{
	"up":     func(d settingsDialog) settingsDialog { return d.move(-1) },
	"k":      func(d settingsDialog) settingsDialog { return d.move(-1) },
	"down":   func(d settingsDialog) settingsDialog { return d.move(1) },
	"j":      func(d settingsDialog) settingsDialog { return d.move(1) },
	"left":   func(d settingsDialog) settingsDialog { return d.side(-1) },
	"right":  func(d settingsDialog) settingsDialog { return d.side(1) },
	"space":  settingsDialog.space,
	"s":      func(d settingsDialog) settingsDialog { return d.inTable(varTable.toggleSecret) },
	"x":      func(d settingsDialog) settingsDialog { return d.inTable(varTable.remove).fix() },
	"v":      settingsDialog.reveal,
	"pgup":   func(d settingsDialog) settingsDialog { d.descV = d.descV.scroll("pgup"); return d },
	"pgdown": func(d settingsDialog) settingsDialog { d.descV = d.descV.scroll("pgdown"); return d },
}

// move moves the focus n stops, hiding what was revealed.
func (d settingsDialog) move(n int) settingsDialog {
	i := d.focus + n
	if i < 0 || i >= len(d.stops()) {
		return d
	}
	d.focus, d.shown = i, false
	if s := d.at(); s.kind == setRow {
		d.table = d.table.setRow(s.i)
	} else {
		d.table.reveal = false
	}
	return d
}

// fix keeps the focus on a stop that exists, after the stops changed.
func (d settingsDialog) fix() settingsDialog {
	d.focus = max(min(d.focus, len(d.stops())-1), 0)
	return d
}

// side changes the auth type by n, or moves across the focused row.
func (d settingsDialog) side(n int) settingsDialog {
	switch d.at().kind {
	case setType:
		d.auth.Type = core.AuthType(next(choices[wAuthType].values, string(d.auth.Type), n))
	case setRow:
		d.table = d.table.side(n)
	}
	return d
}

// space changes the auth type, or marks the focused row secret or not.
func (d settingsDialog) space() settingsDialog {
	if d.at().kind == setType {
		return d.side(1)
	}
	return d.inTable(varTable.toggleSecret)
}

// inTable applies f to the table when a row has the focus.
func (d settingsDialog) inTable(f func(varTable) varTable) settingsDialog {
	if d.at().kind == setRow {
		d.table = f(d.table)
	}
	return d
}

// reveal shows or hides the focused secret: an auth field or a variable's
// value.
func (d settingsDialog) reveal() settingsDialog {
	if s := d.at(); s.kind == setField && secretFields[s.what] {
		d.shown = !d.shown
	}
	return d.inTable(varTable.toggleReveal)
}

// activate does what enter does on the focused stop: edit the
// description, an auth field or a cell, or change the auth type.
func (d settingsDialog) activate(m Model) (Model, tea.Cmd) {
	_, _, w, h := d.place()
	switch s := d.at(); s.kind {
	case setDesc:
		if err := areaRefusal(d.desc); err != nil {
			m.fail(err)
			return m, nil
		}
		a := newArea(m.st, d.desc, w, h)
		d.text = textEdit{on: true, a: a, initial: a.Value(), orig: d.desc}
	case setType:
		d = d.side(1)
	case setField:
		v := authText(d.auth, s.what)
		d.edit = startEdit(m.st, v, w, secretFields[s.what] && !d.shown && !revealsNothing(v))
	case setRow:
		d.edit = startEdit(m.st, d.table.cell(), w, d.table.editsHidden())
	}
	return m.keepDialog(d), nil
}

// editKey handles a key while an auth field or a cell is being edited.
func (d settingsDialog) editKey(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter":
		return m.keepDialog(d.stopEdit()), nil
	case "ctrl+s":
		return d.stopEdit().save(m)
	}
	var cmd tea.Cmd
	d.edit.f, cmd = d.edit.f.Update(msg)
	return m.keepDialog(d), cmd
}

// stopEdit keeps the text of the field being edited.
func (d settingsDialog) stopEdit() settingsDialog {
	if s := d.at(); s.kind == setField {
		d.auth = setAuthText(d.auth, s.what, d.edit.value())
	} else {
		d.table = d.table.set(d.edit.value())
	}
	d.edit = lineEdit{}
	return d
}

// textKey handles a key while the description is being edited: esc stops
// editing, keeping the text, and renders it again; ctrl+o goes on in the
// external editor; ctrl+s saves; every other key edits.
func (d settingsDialog) textKey(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		d, cmd := d.stopText().render(m)
		return m.keepDialog(d), cmd
	case "ctrl+o":
		return d.external(m)
	case "ctrl+s":
		return d.stopText().save(m)
	}
	var cmd tea.Cmd
	d.text.a, cmd = d.text.a.Update(msg)
	return m.keepDialog(d), cmd
}

// stopText keeps the description being edited: typed back to what the area
// started with, it is the description as it was.
func (d settingsDialog) stopText() settingsDialog {
	if v := d.text.a.Value(); v != d.text.initial {
		d.desc = v
	}
	d.text = textEdit{}
	return d
}

// paste puts pasted text in the field or the area being edited.
func (d settingsDialog) paste(m Model, msg tea.PasteMsg) Model {
	switch {
	case d.saving:
	case d.text.on:
		d.text.a, _ = d.text.a.Update(msg)
	case d.edit.on:
		d.edit.f, _ = d.edit.f.Update(msg)
	}
	return m.keepDialog(d)
}

// external writes the description to a file only the user can read, for
// the external editor; the area closes first, keeping its text.
func (d settingsDialog) external(m Model) (Model, tea.Cmd) {
	if d.at().kind != setDesc {
		return m, nil
	}
	if d.text.on {
		d = d.stopText()
	}
	root, text, gen := m.tempDir, d.desc, d.gen
	return m.keepDialog(d), func() tea.Msg {
		dir, path, err := writeTemp(root, "description.md", text)
		return editorFileMsg{settings: gen, dir: dir, path: path, err: err}
	}
}

// gotDescription puts the description back from the external editor, and
// renders it, unless the dialog has gone.
func (m Model) gotDescription(msg editedMsg) (Model, tea.Cmd) {
	d, ok := m.dlg.(settingsDialog)
	if !ok || d.gen != msg.settings {
		return m, nil
	}
	text := msg.text
	if len(text) > 0 && text[len(text)-1] == '\n' && (d.desc == "" || d.desc[len(d.desc)-1] != '\n') {
		text = text[:len(text)-1]
	}
	d.desc = text
	d, cmd := d.render(m)
	return m.keepDialog(d), cmd
}

// authText is the auth field w of a.
func authText(a core.Auth, w what) string { return texts[w].get(core.Request{Auth: a}) }

// setAuthText is a with its field w set to v.
func setAuthText(a core.Auth, w what, v string) core.Auth {
	r := core.Request{Auth: a}
	_ = texts[w].set(&r, v) // the auth fields take any text
	return r.Auth
}
