package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// customLabel is the last entry of the method's list: it opens the
// method's field, for a method the list does not have.
const customLabel = "Custom…"

// methodListWidth is the width of the method's list: its hints on one
// line, and no wider.
const methodListWidth = 40

// methodList picks the method of the REST request shown: the usual
// methods, the request's own when it is not one of them, then Custom….
type methodList struct {
	items  []string
	cursor int
}

// openMethodList lists the methods, the request's own chosen, when the
// focus is on the method of a request that can be changed.
func (m Model) openMethodList() (Model, tea.Cmd) {
	s, _ := focusedStop(m)
	if s.kind != stopMethod || !m.methodChanges() {
		return m, nil
	}
	current := m.open.ed.work.REST.Method
	items := slices.Clone(methods)
	if current != "" && !slices.Contains(items, current) {
		items = append(items, current)
	}
	// a request with no method yet starts on the first
	m, _ = m.openDialog(methodList{items: append(items, customLabel), cursor: max(slices.Index(items, current), 0)})
	return m, nil
}

// space does what space does in the request pane: list the methods on the
// method, change a choice or a toggle elsewhere.
func (m Model) space() (Model, tea.Cmd) {
	if s, _ := focusedStop(m); s.kind == stopMethod {
		return m.openMethodList()
	}
	return m.withEditor(editor.space)
}

func (d methodList) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		d.cursor = max(d.cursor-1, 0)
		m = m.keepDialog(d)
	case "down", "j":
		d.cursor = min(d.cursor+1, len(d.items)-1)
		m = m.keepDialog(d)
	case "esc":
		m = m.closeDialog()
	case "enter":
		return d.choose(m.closeDialog())
	}
	return m, nil
}

// choose sets the method chosen, or opens the method's field for Custom….
func (d methodList) choose(m Model) (Model, tea.Cmd) {
	if d.cursor == len(d.items)-1 {
		m.setEd(m.openField(m.open.ed))
		return m, nil
	}
	method := d.items[d.cursor]
	return m.withEditor(func(e editor) editor {
		return e.change(func(r *core.Request) { r.REST.Method = method })
	})
}

// view lists the methods, each in its colour, the one chosen marked; a
// method too long for the box is cut.
func (d methodList) view(st styles, w int) (string, []string) {
	body := []string{""}
	for i, item := range d.items {
		label := truncate(clean(item), w-3)
		if i < len(d.items)-1 {
			label = st.method(item).Render(label)
		}
		if i == d.cursor {
			body = append(body, st.paint(st.choice, " > "+label))
		} else {
			body = append(body, "   "+label)
		}
	}
	return "Method", append(body, "", hintLine(st, "method", " · "))
}

func (methodList) boxWidth() int { return methodListWidth }

func (methodList) typing() bool { return false }

func (methodList) context() string { return "method" }

func (methodList) caret() *tea.Cursor { return nil }
