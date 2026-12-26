package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// options are the items of a list to pick one from, and the one chosen.
type options struct {
	items  []string
	cursor int
}

// moved is o after the key k: up or down an item, stopping at the ends; ok
// is false for any other key.
func (o options) moved(k string) (_ options, ok bool) {
	switch k {
	case "up", "k":
		o.cursor = max(o.cursor-1, 0)
	case "down", "j":
		o.cursor = min(o.cursor+1, len(o.items)-1)
	default:
		return o, false
	}
	return o, true
}

// lines draws the items w cells wide, each as draw makes it, the chosen one
// marked, then the keys of the context. An item too long for the box is cut.
func (o options) lines(st styles, w int, context string, draw func(i int, label string) string) []string {
	out := []string{""}
	for i, item := range o.items {
		label := draw(i, truncate(clean(item), w-3))
		if i == o.cursor {
			out = append(out, st.paint(st.choice, " > "+label))
		} else {
			out = append(out, "   "+label)
		}
	}
	return append(out, "", hintLine(st, context, " · "))
}

// pickList picks the value of a cell of a table that takes one of a list:
// the subject or the condition of a check, or the source of a capture.
type pickList struct {
	options
	title string
	pick  func(r *core.Request, i int) // puts item i in the cell
}

// openPickList lists what the focused cell can hold, what it holds chosen.
func (m Model) openPickList() Model {
	e, _ := m.ed()
	s := e.at()
	d := sourceList(e.work, s.i)
	if s.what == wChecks {
		d = subjectList(e.work, s.i)
		if e.col == checkCondition {
			d = conditionList(e.work, s.i)
		}
	}
	current := e.value(s, e.col)
	d.cursor = slices.Index(d.items, current)
	if d.cursor < 0 { // what the file has works on no request of this kind
		d.items, d.cursor = append(d.items, current), len(d.items)
	}
	m, _ = m.openDialog(d)
	return m
}

// lookWords are looks in words.
func lookWords(looks []core.Look) []string {
	out := make([]string, len(looks))
	for i, l := range looks {
		out[i] = l.String()
	}
	return out
}

func subjectList(r core.Request, row int) pickList {
	looks := core.Subjects(r.Kind)
	return pickList{title: "Subject", options: options{items: lookWords(looks)},
		pick: func(r *core.Request, i int) { r.Expect[row] = withSubject(r.Expect[row], looks[i]) }}
}

func conditionList(r core.Request, row int) pickList {
	conditions := core.Conditions(r.Expect[row].Subject)
	items := make([]string, len(conditions))
	for i, c := range conditions {
		items[i] = c.Words()
	}
	return pickList{title: "Condition", options: options{items: items}, pick: func(r *core.Request, i int) {
		c := &r.Expect[row]
		c.Condition = conditions[i]
		if !c.Condition.TakesValue() {
			c.Value = ""
		}
	}}
}

func sourceList(r core.Request, row int) pickList {
	looks := core.Sources(r.Kind)
	return pickList{title: "From", options: options{items: lookWords(looks)}, pick: func(r *core.Request, i int) {
		c := &r.Capture[row]
		c.From, c.Which, c.Where = looks[i].Subject, whichOf(looks[i]), placeFor(c.From, looks[i].Subject, c.Where)
	}}
}

// withSubject is c looking at l instead: its place, condition and value
// stay as far as they apply to l.
func withSubject(c core.Check, l core.Look) core.Check {
	c.Where = placeFor(c.Subject, l.Subject, c.Where)
	c.Subject, c.Which = l.Subject, whichOf(l)
	if !slices.Contains(core.Conditions(c.Subject), c.Condition) {
		c.Condition = core.CondEquals
	}
	return c
}

// placeFor is the place where of the subject from, kept for the subject to
// when it is of the same kind there: a path stays a path.
func placeFor(from, to core.Subject, where string) string {
	if from.Place() != to.Place() {
		return ""
	}
	return where
}

// whichOf is the message l is about as a request holds it: nothing for the
// first.
func whichOf(l core.Look) core.Which {
	if l.Which == core.WhichFirst {
		return ""
	}
	return l.Which
}

func (d pickList) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if o, ok := d.moved(msg.String()); ok {
		d.options = o
		return m.keepDialog(d), nil
	}
	switch msg.String() {
	case "esc":
		return m.closeDialog(), nil
	case "enter":
		return d.choose(m.closeDialog())
	}
	return m, nil
}

// choose puts the item chosen in the cell; the one that was there changes
// nothing.
func (d pickList) choose(m Model) (Model, tea.Cmd) {
	if e, _ := m.ed(); d.items[d.cursor] == e.value(e.at(), e.col) {
		return m, nil
	}
	return m.withEditor(func(e editor) editor {
		return e.change(func(r *core.Request) { d.pick(r, d.cursor) })
	})
}

func (d pickList) view(st styles, w int) (string, []string) {
	return d.title, d.lines(st, w, d.context(), func(_ int, label string) string { return label })
}

func (pickList) boxWidth() int { return methodListWidth }

func (pickList) typing() bool { return false }

func (pickList) context() string { return "cell-list" }

func (pickList) caret() *tea.Cursor { return nil }
