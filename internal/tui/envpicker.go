package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// noEnvironment is how the picker and the header name no environment.
const noEnvironment = "none"

// envListMsg carries the environments listed for picker number gen, or why
// they could not be.
type envListMsg struct {
	gen   int
	names []string
	err   error
}

// envChosenMsg reports choice number gen of the environment called name
// written to config.yaml, or why it was not.
type envChosenMsg struct {
	gen  int
	name string
	err  error
}

// envPicker picks the environment, as picker number gen: none, then the
// environments in the store's order, the active one marked. Typing filters
// the list. It is built on the dialog pattern as the method picker is.
type envPicker struct {
	gen     int
	loading bool
	err     error
	names   []string
	active  string
	shown   []int // the items matching the filter: 0 is none, i is names[i-1]
	cursor  int   // in shown
	filter  field
}

// pickEnv opens the environment picker and lists the environments in a
// command. It is a key of the panes, so no dialog is open.
func (m Model) pickEnv() (Model, tea.Cmd) {
	m.envGen++
	d := envPicker{gen: m.envGen, loading: true, active: m.env, filter: newField(m.st, "/", "", m.envFilterWidth())}
	m, _ = m.openDialog(d.refilter())
	b, gen := m.backend, d.gen
	return m, func() tea.Msg {
		names, err := b.Environments()
		return envListMsg{gen: gen, names: names, err: err}
	}
}

// envFilterWidth is how wide the picker's filter is: the box's inside,
// less a space on each side.
func (m Model) envFilterWidth() int { return min(dialogWidth, m.width-4) - 4 }

// gotEnvList shows the environments listed, unless they are for a picker
// that has gone.
func (m Model) gotEnvList(msg envListMsg) Model {
	d, ok := m.dlg.(envPicker)
	if !ok || d.gen != msg.gen {
		return m
	}
	d.loading, d.names, d.err = false, msg.names, msg.err
	return m.keepDialog(d.refilter())
}

// label is item i of the picker: none, or an environment's name.
func (d envPicker) label(i int) string {
	if i == 0 {
		return noEnvironment
	}
	return d.names[i-1]
}

// refilter lists the items whose label holds the filter, ignoring case,
// keeping the selected one selected while it is listed.
func (d envPicker) refilter() envPicker {
	selected := -1
	if d.cursor < len(d.shown) {
		selected = d.shown[d.cursor]
	}
	want := strings.ToLower(d.filter.Value())
	d.shown, d.cursor = nil, 0
	if d.loading || d.err != nil {
		return d
	}
	for i := range len(d.names) + 1 {
		if strings.Contains(strings.ToLower(d.label(i)), want) {
			if i == selected {
				d.cursor = len(d.shown)
			}
			d.shown = append(d.shown, i)
		}
	}
	return d
}

// highlighted is the item the cursor is on, and whether there is one.
func (d envPicker) highlighted() (int, bool) {
	if len(d.shown) == 0 {
		return 0, false
	}
	return d.shown[d.cursor], true
}

func (d envPicker) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m.closeDialog(), nil
	case "enter":
		return d.choose(m)
	case "up":
		d.cursor = max(d.cursor-1, 0)
	case "down":
		d.cursor = max(min(d.cursor+1, len(d.shown)-1), 0)
	default:
		var cmd tea.Cmd
		d.filter, cmd = d.filter.Update(msg)
		return m.keepDialog(d.refilter()), cmd
	}
	return m.keepDialog(d), nil
}

// choose writes the highlighted environment to config.yaml, in a command;
// the header shows it once it is written.
func (d envPicker) choose(m Model) (Model, tea.Cmd) {
	i, ok := d.highlighted()
	if !ok {
		return m, nil
	}
	name := ""
	if i > 0 {
		name = d.names[i-1]
	}
	m = m.closeDialog()
	m.chooseGen++
	b, gen := m.backend, m.chooseGen
	return m, func() tea.Msg {
		c, err := b.Config()
		if err == nil {
			c.Environment = name
			err = b.SaveConfig(c)
		}
		return envChosenMsg{gen: gen, name: name, err: err}
	}
}

// gotEnvChosen makes the environment written the active one, unless
// another was chosen since; a failure keeps the one there was.
func (m Model) gotEnvChosen(msg envChosenMsg) (Model, tea.Cmd) {
	switch {
	case msg.gen != m.chooseGen:
		return m, nil
	case msg.err != nil:
		m.fail(msg.err)
		return m, nil
	}
	m.env = msg.name
	return m, nil
}

// pickerRowsShown is how many environments the picker shows at once.
const pickerRowsShown = pickerRows

func (d envPicker) view(st styles, w int) (string, []string) {
	body := append([]string{"", " " + d.filter.View(), ""}, d.rows(st, w)...)
	return "Environment", append(body, "", hintLine(st, d.context(), " · "))
}

// rows are the environments listed, w cells wide, or what is happening
// instead.
func (d envPicker) rows(st styles, w int) []string {
	switch {
	case d.loading:
		return []string{" " + st.dim.Render("Loading…")}
	case d.err != nil:
		var out []string
		for _, l := range wrapWords(friendly(d.err), w-1) {
			out = append(out, " "+st.err.Render(l))
		}
		return out
	case len(d.shown) == 0:
		return []string{" " + st.dim.Render("No environments match.")}
	}
	var out []string
	start := scroll(0, d.cursor, len(d.shown), pickerRowsShown)
	for i := start; i < min(start+pickerRowsShown, len(d.shown)); i++ {
		out = append(out, d.line(st, d.shown[i], i == d.cursor, w))
	}
	return out
}

// line draws item it, w cells wide: the active environment is marked and
// in its own colour, and the highlighted one is on the choice's ground.
func (d envPicker) line(st styles, it int, selected bool, w int) string {
	mark := "   "
	if selected {
		mark = " > "
	}
	label := truncate(clean(d.label(it)), w-6)
	if it > 0 && d.names[it-1] == d.active {
		label = st.env.Render(label + " ✓")
	}
	if selected {
		return st.paint(st.choice, fit(mark+label, w))
	}
	return mark + label
}

func (envPicker) typing() bool { return true }

// context is the picker's entry in DialogHints: while loading, or with
// environments listed.
func (d envPicker) context() string {
	if d.loading {
		return "env-picker-busy"
	}
	return "env-picker"
}

// caret is on the filter, after the space before it.
func (d envPicker) caret() *tea.Cursor {
	c := d.filter.Cursor()
	c.X++
	c.Y += pickerFieldRow
	return c
}

// paste puts pasted text in the filter.
func (d envPicker) paste(m Model, msg tea.PasteMsg) Model {
	d.filter, _ = d.filter.Update(msg)
	return m.keepDialog(d.refilter())
}

// resized fits the filter to the window.
func (d envPicker) resized(m Model) dialog {
	d.filter = d.filter.resize(m.envFilterWidth())
	return d
}

// envExists reports whether names holds name.
func envExists(names []string, name string) bool { return slices.Contains(names, name) }
