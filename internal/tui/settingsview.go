package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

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
	n := setDescRow + 1 + authLines + 2 + len(hintLines(styles{plain: true}, d.context(), d.cw))
	if !d.folder {
		n += 2 // the blank line and heading before the variables
	}
	return n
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
	title := "Settings · " + d.name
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
	body := []string{" " + pad("Name", labelW) + " " + st.dim.Render(d.name), "", " " + st.title.Render("Description")}
	body = append(body, d.descLines(st)...)
	body = append(append(body, ""), d.authView(st, w)...)
	if !d.folder {
		body = append(body, "", " "+st.title.Render("Variables"))
		body = append(body, d.tableLines(st, w)...)
	}
	note := ""
	switch {
	case d.saving:
		note = st.busy.Render("Saving…")
	case d.problem != "":
		note = st.err.Render(truncate(d.problem, w-1))
	}
	return title, append(append(body, "", " "+note), hintLines(st, d.context(), w)...)
}

// ending is lines, padded to the dialog's height, with the keys at the
// bottom.
func (d settingsDialog) ending(st styles, w int, lines []string) []string {
	keys := hintLines(st, d.context(), w)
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

// authView is the auth, in three lines: its type, then its fields or, when
// it inherits, where it comes from.
func (d settingsDialog) authView(st styles, w int) []string {
	at := d.at()
	typ := strings.ReplaceAll(clean(string(d.auth.Type)), "_", " ")
	out := []string{d.labelled(st, "Auth", typ, at.kind == setType, false)}
	if inherits := d.auth.Type == "inherit"; inherits && d.folder {
		out = append(out, sourceText(st, d.src))
	} else if inherits {
		out = append(out, pad("", valueX)+st.dim.Render("a collection that inherits has no auth"))
	}
	for _, f := range authFields[d.auth.Type] {
		focused := at.kind == setField && at.what == f
		v := authText(d.auth, f)
		text := fit(clean(v), w-valueX)
		if secretFields[f] {
			text = fit(masked(st, v, d.shown && focused, clean), w-valueX)
		}
		out = append(out, d.labelled(st, labels[f], text, focused, focused && d.edit.on))
	}
	for len(out) < authLines {
		out = append(out, "")
	}
	return out
}

// labelled is a line of the auth: label, then text, marked when focused,
// or the field being edited.
func (d settingsDialog) labelled(st styles, label, text string, focused, editing bool) string {
	if editing {
		text = d.edit.f.View()
	} else {
		text = st.element(text, focused)
	}
	return gutter(focused) + pad(label, labelW) + " " + text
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
// description or a field, or moving about a collection's or a folder's
// settings.
func (d settingsDialog) context() string {
	switch {
	case d.loading || d.err != nil:
		return "settings-busy"
	case d.text.on:
		return "settings-text"
	case d.edit.on:
		return "settings-edit"
	case d.folder:
		return "folder-settings"
	}
	return "settings"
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
