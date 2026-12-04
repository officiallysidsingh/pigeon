package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

// The help overlay lists, one key on each line, the keys that work
// anywhere, then those of the focused pane, then the editing keys of text
// fields, of table cells and of the body's text area. It scrolls when the
// window is too short for all of it.

// helpKeys is the keys column of a row of help.
func helpKeys(keys []string) string { return strings.Join(keys, " / ") }

// helpRow is one key of help: its keys and what they do.
type helpRow struct{ keys, action string }

// helpSection is a heading of help and the keys under it.
type helpSection struct {
	heading string
	rows    []helpRow
}

// helpSections are the sections of help for the focused pane: the keys
// that work anywhere, the pane's own, but those InHelp leaves out, and
// those of text fields, table cells and the body's text area.
func (m Model) helpSections() []helpSection {
	panes := []helpSection{{heading: "Anywhere"}, {heading: paneTitle(m.keyPane())}}
	for _, b := range Keys {
		for i, pane := range []string{paneAnywhere, paneName(m.keyPane())} {
			if b.Pane == pane && (b.InHelp == nil || b.InHelp(m)) {
				panes[i].rows = append(panes[i].rows, helpRow{helpKeys(b.Keys), b.Action})
			}
		}
	}
	return append(panes, fieldSection("In text fields", FieldKeys), fieldSection("In a table cell, also", CellKeys),
		fieldSection("In the body editor, also", AreaKeys))
}

// fieldSection is the section of help on keys, under heading.
func fieldSection(heading string, keys []FieldKey) helpSection {
	s := helpSection{heading: heading}
	for _, k := range keys {
		s.rows = append(s.rows, helpRow{helpKeys(k.Keys), k.Action})
	}
	return s
}

// helpText is the help overlay's content for the focused pane: each
// section's heading, then a line for each key, its action wrapped to the
// window, with a blank line between sections.
func (m Model) helpText() []string {
	sections := m.helpSections()
	w := 0
	for _, s := range sections {
		for _, r := range s.rows {
			w = max(w, displayWidth(r.keys))
		}
	}
	room := max(min(helpWidth, m.width-8)-w-4, 1)
	var out []string
	for i, s := range sections {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, m.st.title.Render(s.heading))
		for _, r := range s.rows {
			out = append(out, m.helpLines(r, w, room)...)
		}
	}
	return out
}

// helpLines are the lines of r: its keys, w cells wide, then its action,
// wrapped to room cells.
func (m Model) helpLines(r helpRow, w, room int) []string {
	var out []string
	keys := r.keys
	for _, l := range wrapWords(r.action, room) {
		out = append(out, "  "+m.st.key.Render(pad(keys, w))+"  "+l)
		keys = ""
	}
	return out
}

// helpWidth is the widest the help's lines get.
const helpWidth = 76

// openHelp shows the help overlay, at its top.
func (m Model) openHelp() (Model, tea.Cmd) {
	m.help = true
	m.helpView = newPager(m.helpText())
	m.fitHelp()
	return m, nil
}

// helpSize is how wide and high the help overlay's box is in the window:
// as wide as its widest line, and as high as its content and the line of
// keys under it, room allowing.
func (m Model) helpSize() (w, h int) {
	text := m.helpText()
	for _, l := range text {
		w = max(w, displayWidth(l))
	}
	return min(w+4, m.width-4), min(len(text)+3, m.height-2)
}

// fitHelp fits the help's view to its box: inside the border, a space
// before each line and a line of keys at the bottom. Help scrolled to its
// end stays at its end.
func (m *Model) fitHelp() {
	if !m.help {
		return
	}
	w, h := m.helpSize()
	end := m.helpView.vp.AtBottom()
	m.helpView = m.helpView.resize(w-3, h-3)
	if end {
		m.helpView = m.helpView.scroll("bottom")
	}
}

// helpKey scrolls help with the arrows, the page keys, home and end, and
// closes it with ?, esc or q: q quits only once help is closed.
func (m Model) helpKey(k string) (Model, tea.Cmd) {
	moves := map[string]string{"up": "up", "down": "down", "pgup": "pgup", "pgdown": "pgdown", "home": "top", "end": "bottom"}
	switch k {
	case "?", "esc", "q":
		m.help = false
	default:
		if how, ok := moves[k]; ok {
			m.helpView = m.helpView.scroll(how)
		}
	}
	return m, nil
}

// helpBox is the help overlay: the lines in view and, under them, ↓ more
// when the content goes on below, and the keys that work in it.
func (m Model) helpBox() []string {
	w, h := m.helpSize()
	var body []string
	for _, l := range m.helpView.View() {
		body = append(body, " "+l)
	}
	keys := " " + m.st.hints(dialogHints("help"), " · ")
	if !m.helpView.vp.AtBottom() {
		keys = " " + m.st.dim.Render("↓ more") + "   " + strings.TrimPrefix(keys, " ")
	}
	return dialogFrame(m.st, w, h, "Help · "+paneTitle(m.keyPane()), append(body, keys))
}
