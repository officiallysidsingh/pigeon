package tui

import tea "charm.land/bubbletea/v2"

// The settings dialog's content, from the top: the name, a blank line, the
// description's heading and its lines, a blank line, three lines of auth, a
// blank line and, for a collection, the variables' heading and table; then
// a blank line, the line for problems and the keys.
const (
	setDescRow = 3 // the description's first line
	authLines  = 3
)

// fixedLines is how many lines of the content are not the description or
// the table.
func (d settingsDialog) fixedLines() int {
	n := setDescRow + 1 + authLines + 2 + d.keyLines()
	if !d.folder {
		n += 2 // the blank line and heading before the variables
	}
	return n
}

// settingsContexts are the dialog's entries in DialogHints.
var settingsContexts = []string{"settings-description", "settings-type", "settings-field", "settings-secret",
	"settings-variable", "settings-no-variables", "settings-edit", "settings-cell", "settings-text", "settings-busy"}

// keyLines is how many lines the keys get: as many as the longest list of
// them takes, so that the rows stay where they are as the focus moves.
func (d settingsDialog) keyLines() int {
	n := 0
	for _, c := range settingsContexts {
		n = max(n, len(hintLines(styles{plain: true}, c, d.cw)))
	}
	return n
}

// keys are the keys of the focused stop, on the last of their lines.
func (d settingsDialog) keys(st styles, w int) []string {
	keys := hintLines(st, d.context(), w)
	return append(make([]string, max(d.keyLines()-len(keys), 0)), keys...)
}

// descHeight is how many lines the description gets: all the room there
// is in a folder's settings, two fifths of it in a collection's, the rest
// going to its variables.
func (d settingsDialog) descHeight() int {
	room := d.height - d.fixedLines()
	if d.folder {
		return max(room, 2)
	}
	return max(room*2/5, 2)
}

// tableHeight is how many lines the variables get: their heading and rows.
func (d settingsDialog) tableHeight() int { return max(d.height-d.fixedLines()-d.descHeight(), 2) }

// authRow is the first line of the auth.
func (d settingsDialog) authRow() int { return setDescRow + d.descHeight() + 1 }

// place is where the widget of the focused stop goes: its x, its row, its
// width and its height.
func (d settingsDialog) place() (x, y, w, h int) {
	switch s := d.at(); s.kind {
	case setDesc:
		return 1, setDescRow, d.cw - 1, d.descHeight()
	case setField:
		i := 1
		for j, f := range authFields[d.auth.Type] {
			if f == s.what {
				i += j
			}
		}
		return valueX, d.authRow() + i, d.cw - valueX, 1
	}
	name, value := varCells(d.cw)
	top := d.authRow() + authLines + 3 // a blank line, the heading and the table's heading
	y = top + d.table.row - d.table.tableStart(d.tableHeight()-1, true)
	return varCellX(d.table.col, d.cw), y, [...]int{name, value}[d.table.col], 1
}

func (d settingsDialog) view(st styles, w int) (string, []string) {
	title := "Settings · " + clean(d.name)
	switch {
	case d.loading:
		return title, d.ending(st, w, []string{"", " " + st.busy.Render("Loading…")})
	case d.err != nil:
		var out []string
		for _, l := range wrapWords(friendly(d.err), w-1) {
			out = append(out, " "+st.err.Render(l))
		}
		return title, d.ending(st, w, append([]string{""}, out...))
	}
	body := []string{" " + pad("Name", labelW) + " " + st.dim.Render(clean(d.name)), "", " " + st.heading.Render("Description")}
	body = append(body, d.descLines(st)...)
	body = append(append(body, ""), d.authView(st, w)...)
	if !d.folder {
		body = append(body, "", " "+st.heading.Render("Variables"))
		body = append(body, d.tableLines(st, w)...)
	}
	note := ""
	switch {
	case d.saving:
		note = st.busy.Render("Saving…")
	case d.problem != "":
		note = st.err.Render(truncate(d.problem, w-1))
	}
	return title, append(append(body, "", " "+note), d.keys(st, w)...)
}

// ending is lines, padded to the dialog's height, with the keys at the
// bottom.
func (d settingsDialog) ending(st styles, w int, lines []string) []string {
	keys := d.keys(st, w)
	for len(lines)+len(keys) < d.height {
		lines = append(lines, "")
	}
	return append(lines, keys...)
}

// descLines are the description's lines: the text area while it is being
// edited, otherwise as rendered, or how to write one.
func (d settingsDialog) descLines(st styles) []string {
	h := d.descHeight()
	var out []string
	focused := d.at().kind == setDesc
	switch {
	case d.text.on:
		out = d.text.a.View()
	case d.desc == "":
		out = []string{st.dim.Render("No description. Press enter to write one.")}
	default:
		out = d.descV.View()
	}
	out = out[:min(len(out), h)]
	for len(out) < h {
		out = append(out, "")
	}
	for i, l := range out {
		out[i] = gutter(focused && i == 0) + l
	}
	return out
}

// tableLines are the variables' table, as tall as it gets.
func (d settingsDialog) tableLines(st styles, w int) []string {
	edit := lineEdit{}
	if d.at().kind == setRow {
		edit = d.edit
	}
	focused := d.at().kind == setRow || d.at().kind == setEmpty
	out := d.table.lines(st, w, d.tableHeight(), focused, edit, func(s string) string { return s })
	for len(out) < d.tableHeight() {
		out = append(out, "")
	}
	return out
}

func (d settingsDialog) typing() bool { return d.edit.on || d.text.on }

// context is the dialog's entry in DialogHints: loading, editing the
// description or a field, or else the kind of stop the focus is on, since
// the keys that do something differ from one to the next.
func (d settingsDialog) context() string {
	switch {
	case d.loading || d.err != nil:
		return "settings-busy"
	case d.text.on:
		return "settings-text"
	case d.edit.on && d.at().kind == setRow:
		return "settings-cell"
	case d.edit.on:
		return "settings-edit"
	}
	return d.at().context()
}

// context is the entry in DialogHints of the settings with the focus on s.
func (s setStop) context() string {
	switch s.kind {
	case setDesc:
		return "settings-description"
	case setType:
		return "settings-type"
	case setField:
		if secretFields[s.what] {
			return "settings-secret"
		}
		return "settings-field"
	case setRow:
		return "settings-variable"
	}
	return "settings-no-variables"
}

// caret is in the field or the area being edited.
func (d settingsDialog) caret() *tea.Cursor {
	var c *tea.Cursor
	switch {
	case d.text.on:
		c = d.text.a.Cursor()
	case d.edit.on:
		c = d.edit.f.Cursor()
	default:
		return nil
	}
	x, y, _, _ := d.place()
	c.X += x
	c.Y += y
	return c
}
