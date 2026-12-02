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

// envChosenMsg reports the environment called name written to
// config.yaml, or why it was not.
type envChosenMsg struct {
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
	opening bool  // the highlighted environment is being loaded to edit
	problem error // why it could not be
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

// gotEnvList shows the environments listed, the cursor on the active one,
// unless they are for a picker that has gone.
func (m Model) gotEnvList(msg envListMsg) Model {
	d, ok := m.dlg.(envPicker)
	if !ok || d.gen != msg.gen {
		return m
	}
	d.loading, d.names, d.err = false, msg.names, msg.err
	d = d.refilter()
	for at, i := range d.shown {
		if d.isActive(i) {
			d.cursor = at
		}
	}
	return m.keepDialog(d)
}

// isActive reports whether item i is the active environment: none when
// none is.
func (d envPicker) isActive(i int) bool {
	if i == 0 {
		return d.active == ""
	}
	return d.names[i-1] == d.active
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
	k := msg.String()
	switch {
	case k == "esc":
		return m.closeDialog(), nil
	case d.opening:
		return m, nil
	case k == "enter":
		return d.choose(m)
	case slices.Contains(envCommands, k):
		return d.command(m, k)
	case k == "up":
		d.cursor = max(d.cursor-1, 0)
	case k == "down":
		d.cursor = max(min(d.cursor+1, len(d.shown)-1), 0)
	default:
		var cmd tea.Cmd
		d.filter, cmd = d.filter.Update(msg)
		return m.keepDialog(d.refilter()), cmd
	}
	return m.keepDialog(d), nil
}

// envCommands are the keys of the picker that are not typed into its
// filter.
var envCommands = []string{"ctrl+n", "ctrl+t", "ctrl+d"}

// command does what a ctrl key does in the picker: create an environment,
// edit the highlighted one or delete it, after a question. None can be
// neither edited nor deleted.
func (d envPicker) command(m Model, k string) (Model, tea.Cmd) {
	i, ok := d.highlighted()
	switch {
	case k == "ctrl+n":
		return m.keepDialog(envNamePrompt{gen: d.gen, field: newField(m.st, "> ", "", m.promptWidth())}), nil
	case !ok || i == 0:
	case k == "ctrl+t":
		return d.edit(m, d.names[i-1])
	case k == "ctrl+d":
		return m.keepDialog(envDeleteDialog{name: d.names[i-1]}), nil
	}
	return m, nil
}

// edit loads the environment called name, in a command, to edit it.
func (d envPicker) edit(m Model, name string) (Model, tea.Cmd) {
	d.opening, d.problem = true, nil
	b, gen := m.backend, d.gen
	return m.keepDialog(d), func() tea.Msg {
		env, err := b.LoadEnvironment(name)
		return envLoadedMsg{gen: gen, env: env, err: err}
	}
}

// gotEnvLoaded edits the environment loaded, in place of the picker that
// asked for it; one that could not be loaded says why there.
func (m Model) gotEnvLoaded(msg envLoadedMsg) Model {
	d, ok := m.dlg.(envPicker)
	switch {
	case !ok || d.gen != msg.gen:
		return m
	case msg.err != nil:
		d.opening, d.problem = false, msg.err
		return m.keepDialog(d)
	}
	return m.keepDialog(m.newEnvEditor(d.gen, msg.env.Name, msg.env))
}

// leadsTo are the picker's next steps: naming a new environment, editing
// one, and the question before deleting one.
func (envPicker) leadsTo(next dialog) bool {
	switch next.(type) {
	case envNamePrompt, envEditor, envDeleteDialog:
		return true
	}
	return false
}

// choose writes the highlighted environment to config.yaml, in a command,
// as a change: while another runs it does nothing. The header shows it
// once it is written.
func (d envPicker) choose(m Model) (Model, tea.Cmd) {
	i, ok := d.highlighted()
	if !ok || m.busy {
		return m, nil
	}
	name := ""
	if i > 0 {
		name = d.names[i-1]
	}
	m = m.closeDialog()
	m.busy = true
	b := m.backend
	return m, func() tea.Msg { return envChosenMsg{name: name, err: chooseEnv(b, name)} }
}

// chooseEnv writes the environment called name, or none when name is
// empty, to config.yaml as the active one. It is called from commands.
func chooseEnv(b Backend, name string) error {
	c, err := b.Config()
	if err != nil {
		return err
	}
	c.Environment = name
	return b.SaveConfig(c)
}

// gotEnvChosen makes the environment written the active one; a failure
// keeps the one there was. Choices are changes, one at a time, so no
// other can have been made since.
func (m Model) gotEnvChosen(msg envChosenMsg) (Model, tea.Cmd) {
	m.busy = false
	if msg.err != nil {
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
	switch {
	case d.opening:
		body = append(body, "", " "+st.busy.Render("Loading…"))
	case d.problem != nil:
		body = append(body, "")
		for _, l := range wrapWords(friendly(d.problem), w-1) {
			body = append(body, " "+st.err.Render(l))
		}
	}
	return "Environment", append(append(body, ""), hintLines(st, d.context(), w)...)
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
	if d.isActive(it) {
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
