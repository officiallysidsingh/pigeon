package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// editing is the field or text area being typed into, if any. Only one
// of the two widgets is in use.
type editing struct {
	on      bool
	at      stop
	col     int
	multi   bool   // the text area, not a field
	line    field  // the field, when not multi
	area    area   // the text area, when multi
	initial string // the widget's text when it opened
	orig    string // the value before editing
	// fresh marks a cell of a table row that was just added: the row is
	// removed again if editing ends with nothing typed in it, but a check
	// or a capture only when esc or tab ends it.
	fresh bool
}

// ed is the editor of the open request, when one is open.
func (m Model) ed() (editor, bool) {
	if m.open == nil || m.open.err != nil {
		return editor{}, false
	}
	return m.open.ed, true
}

// setEd replaces the open request's editor, leaving earlier models theirs.
func (m *Model) setEd(e editor) {
	o := *m.open
	o.ed = e
	m.open = &o
}

// editing reports whether a field or the text area has the keys.
func (m Model) editing() bool {
	e, ok := m.ed()
	return ok && e.edit.on
}

// table is the table the focus is in, or nil.
func (e editor) table() grid {
	if s := e.at(); s.kind == stopRow {
		return gridOf(&e.work, s.what)
	}
	return nil
}

// onCell reports whether the focus is on a cell of kind k of a table that
// can be changed.
func onCell(m Model, k cellKind) bool {
	e, _ := m.ed()
	return onTableRow(m) && cellKindOf(e.table(), e.at().i, e.col) == k
}

// withEditor applies f to the editor, when a request is open. While a
// stream is open only the focus and the tab may change. Auth changed to
// inherit is looked up again.
func (m Model) withEditor(f func(editor) editor) (Model, tea.Cmd) {
	e, ok := m.ed()
	if !ok {
		return m, nil
	}
	after := f(e).fix()
	if !sameRequest(after.work, e.work) && m.readOnly() {
		return m, nil
	}
	m.setEd(after)
	if !inherits(e.work) && inherits(after.work) {
		return m, m.sourceCmd()
	}
	return m, nil
}

// value is the text of the stop s, in cell col of a table.
func (e editor) value(s stop, col int) string {
	if s.kind == stopRow {
		return gridOf(&e.work, s.what).cell(s.i, col)
	}
	return texts[s.what].get(e.work)
}

// write sets the text of the stop being edited to v; typing the text back
// to what the widget started with restores the value as it was. A value
// that does not fit is refused with the reason.
func (e editor) write(v string) (editor, error) {
	s, col := e.edit.at, e.edit.col
	if v == e.edit.initial {
		v = e.edit.orig
	}
	return e.put(s, col, v)
}

// put sets the text of the stop s, in cell col of a table, to v. A value
// that does not fit is refused with the reason.
func (e editor) put(s stop, col int, v string) (editor, error) {
	var err error
	e = e.change(func(r *core.Request) {
		if s.kind == stopRow {
			gridOf(r, s.what).setCell(s.i, col, v)
			return
		}
		err = texts[s.what].set(r, v)
	})
	return e, err
}

// typePath does what i does: start typing into a one-line text, also where
// enter browses for a file instead; elsewhere it does what enter does.
func (m Model) typePath() (Model, tea.Cmd) {
	if e, _ := m.ed(); onFilePath(m) {
		m.setEd(m.openField(e))
		return m, nil
	}
	return m.activate()
}

// activate does what enter does on the focused stop: go into the tab from
// the tab bar, start editing a text, or change a choice or a toggle.
func (m Model) activate() (Model, tea.Cmd) {
	e, ok := m.ed()
	switch {
	case !ok:
		return m, nil
	case e.at().kind == stopTabs:
		return m.withEditor(func(e editor) editor { return e.move(1) })
	case m.viewingHistory() && m.readOnly():
		return m, nil
	}
	return m.activateStop(e)
}

// activateStop is activate for a stop that holds a value.
func (m Model) activateStop(e editor) (Model, tea.Cmd) {
	switch e.at().kind {
	case stopChoice, stopToggle:
		return m.withEditor(editor.space)
	case stopField, stopRow:
		if m.readOnly() {
			return m, nil
		}
		return m.activateText(e)
	case stopText:
		if err := areaRefusal(e.value(e.at(), 0)); err != nil {
			m.fail(err)
			return m, nil
		}
		m.setEd(m.openArea(e))
	case stopPick:
		return m.pick()
	case stopMethod:
		return m.openMethodList()
	}
	return m, nil
}

// activateText is activateStop for a field or a cell.
func (m Model) activateText(e editor) (Model, tea.Cmd) {
	switch {
	case onFilePath(m):
		return m.browse()
	case onCell(m, cellPicked):
		return m.openPickList(), nil
	case onCell(m, cellMark):
		return m.withEditor(editor.switchSecret)
	}
	m.setEd(m.openField(e))
	return m, nil
}

// openField starts editing the focused text in a field.
func (m Model) openField(e editor) editor {
	s := e.at()
	orig := e.value(s, e.col)
	_, _, w := m.place(e, s, e.col)
	f := newField(m.st, "", orig, w).withPlaceholder(placeholderFor(s.what, w)) // the cursor is on its first cell
	if typedHidden(secretFields[s.what], e.revealed) {
		f = f.masked()
	}
	e.edit = editing{on: true, at: s, col: e.col, line: f, initial: f.Value(), orig: orig}
	return e
}

// openArea starts editing the body's text in the text area.
func (m Model) openArea(e editor) editor {
	s := e.at()
	orig := e.value(s, 0)
	_, _, w := m.place(e, s, 0)
	a := newArea(m.st, orig, w, m.areaHeight(e))
	e.edit = editing{on: true, at: s, multi: true, area: a, initial: a.Value(), orig: orig}
	return e
}

// editCommands are the keys that keep their meaning while typing.
var editCommands = []string{"ctrl+s", "ctrl+x", "ctrl+o", "ctrl+p", "ctrl+g", "ctrl+d", "ctrl+e"}

// EditCommands returns the keys that keep their meaning while a field or the
// text area is being edited, besides esc, which stops editing, and ctrl+c,
// which quits. One of them, ctrl+e, is a command only in the text area: in
// a one-line field it goes to the end of the line. Changing the result
// changes nothing.
func EditCommands() []string { return slices.Clone(editCommands) }

// editKey handles a key while a field or the text area is being edited. In
// a field enter stops editing and keeps the text, esc stops and puts back
// what the field held when editing began, and the keys of CellKeys go from
// cell to cell of a table and do nothing elsewhere. In the text area esc
// stops and keeps the text. The commands still work, but ctrl+e in a
// field, where it edits as every other key does.
func (m Model) editKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	e, _ := m.ed()
	k := msg.String()
	if e.edit.multi {
		return m.areaKey(msg, k)
	}
	step, steps := cellSteps[k]
	switch {
	case k == "esc":
		return m.cancelEdit(), nil
	case k == "enter":
		return m.finishEdit(), nil
	case steps:
		return m.stepCell(step)
	case k != lineEndKey && slices.Contains(editCommands, k):
		return m.bound(k)
	}
	return m.typeInto(msg)
}

// areaKey handles a key while the text area is being edited.
func (m Model) areaKey(msg tea.KeyPressMsg, k string) (Model, tea.Cmd) {
	switch {
	case k == "esc":
		return m.stopEdit(), nil
	case slices.Contains(editCommands, k):
		return m.bound(k)
	}
	return m.typeInto(msg)
}

// cancelEdit stops editing a field and puts back the value it had when
// editing began, so that the request is as changed as it was then.
func (m Model) cancelEdit() Model {
	e, _ := m.ed()
	e, _ = e.write(e.edit.initial)
	m.setEd(e.endEdit())
	return m
}

// unfilled reports whether the cell being edited is of a row that was just
// added and has nothing of the user's yet.
func (e editor) unfilled() bool {
	s := e.edit.at
	return e.edit.fresh && untouched(gridOf(&e.work, s.what), s.i)
}

// endEdit stops editing. A row that was just added and is still empty is
// removed, with nothing to undo: it was never a row of the request.
func (e editor) endEdit() editor {
	s, drop := e.edit.at, e.unfilled()
	e.edit = editing{}
	if !drop {
		return e
	}
	return e.change(func(r *core.Request) { gridOf(r, s.what).remove(s.i) }).fix()
}

// widgetValue is the text in the widget being edited.
func (e editor) widgetValue() string {
	if e.edit.multi {
		return e.edit.area.Value()
	}
	return e.edit.line.Value()
}

// typeInto gives a key or a paste to the widget being edited and keeps its
// text in the working copy. Text that does not fit yet, such as half a
// timeout, leaves the working copy as it was.
func (m Model) typeInto(msg tea.Msg) (Model, tea.Cmd) {
	e, _ := m.ed()
	var cmd tea.Cmd
	if e.edit.multi {
		e.edit.area, cmd = e.edit.area.Update(msg)
	} else {
		e.edit.line, cmd = e.edit.line.Update(msg)
	}
	e, _ = e.write(e.widgetValue())
	m.setEd(e)
	return m, cmd
}

// stopEdit stops editing, keeping the text, or saying why it was refused
// and putting back the value from before editing.
func (m Model) stopEdit() Model {
	e, _ := m.ed()
	e, err := e.write(e.widgetValue())
	if err != nil {
		e, _ = e.write(e.edit.initial)
	}
	m.fail(err)
	m.setEd(e.endEdit())
	return m
}

// finishEdit is enter in a field: it stops editing and keeps the text.
// Text the field cannot take, such as a timeout that is not a duration,
// stays in the field, still being edited, and the footer says why; until
// it is put right the request has the value from before the editing.
func (m Model) finishEdit() Model {
	e, _ := m.ed()
	if _, err := e.write(e.widgetValue()); err != nil {
		e, _ = e.write(e.edit.initial)
		m.setEd(e)
		m.fail(err)
		return m
	}
	if _, ok := e.table().(mixed); ok {
		e.edit.fresh = false // left as it is, to pick another subject
		m.setEd(e)
	}
	return m.stopEdit()
}

// textContext is the context of DialogHints for the text area: while a
// stream takes messages its keys are hinted, and while a call is running
// that cannot take one, only its cancel.
func (m Model) textContext() string {
	switch {
	case canWrite(m):
		return "stream-text"
	case canCancel(m):
		return "busy-text"
	}
	return "text"
}

// editHints is what the footer shows while editing: the text area's keys,
// those of a table cell, or those of any other field.
func (m Model) editHints() []string {
	e, _ := m.ed()
	switch {
	case e.edit.multi:
		return dialogHints(m.textContext())
	case e.edit.at.kind == stopRow:
		return dialogHints("cell")
	}
	return dialogHints("edit")
}
