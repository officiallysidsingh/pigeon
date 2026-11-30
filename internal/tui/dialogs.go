package tui

import (
	"reflect"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// look is how a box is drawn: as a pane without focus, the pane with focus,
// or a dialog.
type look int

// The looks of a box.
const (
	lookPane look = iota
	lookFocused
	lookDialog
)

// frameStyles are the border and title styles of a box drawn with l.
func (st styles) frameStyles(l look) (border, heading lipgloss.Style) {
	switch l {
	case lookFocused:
		return st.focusBorder, st.focusTitle
	case lookDialog:
		return st.dialogBorder, st.dialogTitle
	}
	return st.border, st.title
}

// box draws a bordered box w by h cells with title in its top border, and
// right, already styled, at the right of it when it fits, as l says. The
// body is cut and padded to fit inside.
func box(st styles, w, h int, title, right string, l look, body []string) []string {
	border, heading := st.frameStyles(l)
	title = truncate(title, w-6)
	head := heading.Render(title)
	if before, after, ok := strings.Cut(title, modifiedMark+" "); ok {
		head = heading.Render(before) + st.modified.Render(modifiedMark) + heading.Render(" "+after)
	}
	tail := border.Render(" " + strings.Repeat("─", w-5-displayWidth(title)) + "┐")
	if room := w - 8 - displayWidth(title); right != "" && room >= 5 {
		right = truncate(right, room)
		tail = border.Render(" "+strings.Repeat("─", room+1-displayWidth(right))+" ") + right + border.Render(" ┐")
	}
	out := []string{border.Render("┌─ ") + head + tail}
	side := border.Render("│")
	for i := range h - 2 {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		out = append(out, side+fit(line, w-2)+side)
	}
	return append(out, border.Render("└"+strings.Repeat("─", w-2)+"┘"))
}

// dialogFrame draws a dialog's box, on the dialog's own background.
func dialogFrame(st styles, w, h int, title string, body []string) []string {
	out := box(st, w, h, title, "", lookDialog, body)
	for i, l := range out {
		out[i] = st.paint(st.dialog, l)
	}
	return out
}

// origin is where a box bw by bh cells goes to be centred in a window w by
// h cells.
func origin(w, h, bw, bh int) (x, y int) { return (w - bw) / 2, (h - bh) / 2 }

// overlay draws box centred on frame, a window width cells wide.
func overlay(st styles, frame string, width int, box []string) string {
	rows := strings.Split(frame, "\n")
	bw := displayWidth(box[0])
	x, y := origin(width, len(rows), bw, len(box))
	for i, b := range box {
		r := rows[y+i]
		rows[y+i] = st.paint(st.window, ansi.Truncate(r, x, "")+b+ansi.TruncateLeft(r, x+bw, ""))
	}
	return strings.Join(rows, "\n")
}

// helpBox is the help overlay for the focused pane. A window too short
// for every key on a line of its own gets the keys that work anywhere
// packed into a few lines, then loses the blank lines, then gets the
// pane's own keys packed too.
func (m Model) helpBox() []string {
	fits := func(body []string) bool { return len(body)+2 <= m.height-2 }
	noBlanks := func(body []string) []string { return slices.DeleteFunc(body, func(l string) bool { return l == "" }) }
	body := m.helpBody(helpFull)
	if !fits(body) {
		body = m.helpBody(helpPackAnywhere)
	}
	if !fits(body) {
		body = noBlanks(body)
	}
	if !fits(body) {
		body = noBlanks(m.helpBody(helpPackAll))
	}
	w := 0
	for _, l := range body {
		w = max(w, displayWidth(l))
	}
	w = min(w+4, m.width-4)
	h := min(len(body)+2, m.height-2)
	padded := make([]string, len(body))
	for i, l := range body {
		padded[i] = " " + l
	}
	return dialogFrame(m.st, w, h, "Help · "+paneTitle(m.focus), padded)
}

// How tightly help is packed: a key on each line, the keys that work
// anywhere packed, or every key packed.
const (
	helpFull = iota
	helpPackAnywhere
	helpPackAll
)

// helpBody is the help overlay's lines, packed as level says.
func (m Model) helpBody(level int) []string {
	width := min(m.width-8, helpWrap)
	keys := helpLines(m.st, m.focus)
	switch level {
	case helpPackAnywhere:
		keys = slices.Concat(helpLines(m.st, m.focus, paneName(m.focus)), []string{""},
			anywhereHelp(m.st, width))
	case helpPackAll:
		keys = slices.Concat(paneHelp(m.st, m.focus, width), anywhereHelp(m.st, width))
	}
	return slices.Concat(keys, []string{""}, fieldHelp(m.st, width), []string{"", m.st.hints(dialogHints("help"), " · ")})
}

// paneTitle is the title shown on p.
func paneTitle(p Pane) string {
	return [...]string{"Collections", "Request", "Response"}[p]
}

// dialog is a prompt drawn over the frame that takes every key until it
// closes.
type dialog interface {
	// key handles a key; the dialog stays open only if it puts itself back
	// in m.dlg.
	key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd)
	// view is the dialog's title and its content, w cells wide.
	view(st styles, w int) (string, []string)
	// typing reports whether keys are going into a text field.
	typing() bool
	// context names the dialog's entry in DialogHints.
	context() string
	// caret is where the terminal's cursor goes, relative to the first
	// cell inside the dialog's border, or nil for none.
	caret() *tea.Cursor
}

// hintLine is the keys a dialog takes, for showing inside it.
func hintLine(st styles, context, sep string) string {
	return " " + st.hints(dialogHints(context), sep)
}

// openDialog shows d and reports true. It never replaces a dialog already
// open: then it changes nothing and reports false. Opening a dialog
// cancels a running method look-up. Callers that a dialog cannot be open
// for (the keys of the panes, which an open dialog takes first, and
// callers that check) ignore the result; any other caller uses ask.
func (m Model) openDialog(d dialog) (Model, bool) {
	if m.dlg != nil {
		return m, false
	}
	m = m.cancelLookup()
	m.dlg = d
	return m, true
}

// refusedText is what the footer says when a question cannot be asked
// because another is open.
const refusedText = "answer the open question first"

// ask opens d, or, when another dialog is open, says to answer that one
// first.
func (m Model) ask(d dialog) Model {
	m, ok := m.openDialog(d)
	if !ok {
		m.message, m.failed = refusedText, true
	}
	return m
}

// keepDialog puts d in the open dialog's place when it is the same kind of
// dialog, changed, or a next step the open dialog declares. Anything else,
// or no dialog open, changes nothing.
func (m Model) keepDialog(d dialog) Model {
	if m.dlg == nil {
		return m
	}
	s, steps := m.dlg.(stepper)
	if reflect.TypeOf(m.dlg) == reflect.TypeOf(d) || (steps && s.leadsTo(d)) {
		m.dlg = d
	}
	return m
}

// stepper is a dialog that leads on to another kind of dialog.
type stepper interface{ leadsTo(next dialog) bool }

// leadsTo is the kind question's next step: the name of the request.
func (kindDialog) leadsTo(next dialog) bool {
	_, ok := next.(promptDialog)
	return ok
}

// owner is a dialog that owns something to release when it closes.
type owner interface{ release() }

// closeDialog closes the open dialog, releasing what it owns.
func (m Model) closeDialog() Model {
	if o, ok := m.dlg.(owner); ok {
		o.release()
	}
	m.dlg = nil
	return m
}

// dialogWidth is the width of a dialog box.
const dialogWidth = 56

// wideDialog is a dialog that asks for a box wider than dialogWidth.
type wideDialog interface{ boxWidth() int }

// dialogBoxWidth is how wide the dialog box is in the window.
func (m Model) dialogBoxWidth() int {
	w := dialogWidth
	if d, ok := m.dlg.(wideDialog); ok {
		w = d.boxWidth()
	}
	return min(w, m.width-4)
}

// promptWidth is how wide a prompt's field is: the dialog's inside, less a
// space on each side.
func (m Model) promptWidth() int { return m.dialogBoxWidth() - 4 }

// dialogBox draws the open dialog.
func (m Model) dialogBox() []string {
	w := m.dialogBoxWidth()
	title, body := m.dlg.view(m.st, w-2)
	return dialogFrame(m.st, w, len(body)+2, title, body)
}

// changeSpec is a change to the workspace: run makes it and returns the
// reference to select afterwards, which is opened when open is set. A
// rename or move sets from to the reference it changes.
type changeSpec struct {
	run  func() (store.Ref, error)
	open bool
	from store.Ref
	// target is the request the change works on, saved first when it is
	// the open one.
	target store.Ref
	// removes is what the change deletes.
	removes store.Ref
	// copies marks a copy of target, which leaves target and its stream
	// alone.
	copies bool
}

// change runs c, then reads the tree again, as tree number gen. A failure
// changes nothing and is shown in the footer.
func change(b Backend, c changeSpec, gen int) tea.Cmd {
	return func() tea.Msg {
		ref, err := c.run()
		if err != nil {
			return errMsg{err: err, change: true}
		}
		t := reload(b, ref, c.open, gen)
		t.change, t.from = true, c.from
		return t
	}
}

// startChange issues c, after leaving an open stream and saving the open
// request when c works on it. Until its result arrives no other change
// starts.
func (m Model) startChange(c changeSpec) (Model, tea.Cmd) {
	if m.streamBusy() && m.affects(c) {
		return m.leave(pendingAction{run: func(m Model) (Model, tea.Cmd) { return m.startChange(c) }, needsOpen: true})
	}
	if c.target != "" && m.isOpen(c.target) && m.modified() {
		return m.save(func(m Model) (Model, tea.Cmd) { return m.startChange(c) })
	}
	m.busy = true
	m.gen++
	return m, change(m.backend, c, m.gen)
}

// containerOf is the collection or folder r is, or is in.
func containerOf(r row) store.Ref {
	if r.container() {
		return r.ref
	}
	return r.parent
}

// isOpen reports whether ref is the open request.
func (m Model) isOpen(ref store.Ref) bool { return m.open != nil && m.open.ref == ref }

// kindDialog asks whether a new request is REST or gRPC.
type kindDialog struct {
	parent store.Ref
	grpc   bool
}

func (d kindDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.keepDialog(d)
	switch msg.String() {
	case "left", "r":
		d.grpc = false
		m = m.keepDialog(d)
	case "right", "g":
		d.grpc = true
		m = m.keepDialog(d)
	case "enter":
		m = m.keepDialog(m.newRequestPrompt(d.parent, d.grpc))
	case "esc":
		m = m.closeDialog()
	}
	return m, nil
}

func (d kindDialog) view(st styles, _ int) (string, []string) {
	rest, grpc := st.paint(st.choice, "[ REST ]"), "  gRPC  "
	if d.grpc {
		rest, grpc = "  REST  ", st.paint(st.choice, "[ gRPC ]")
	}
	return "New request", []string{"", "   " + rest + "   " + grpc, "", hintLine(st, "kind", " · ")}
}

func (kindDialog) typing() bool { return false }

func (kindDialog) context() string { return "kind" }

func (kindDialog) caret() *tea.Cursor { return nil }

// newRequestPrompt asks for the name of a new request under parent.
func (m Model) newRequestPrompt(parent store.Ref, grpc bool) promptDialog {
	b, kind, newReq := m.backend, "REST", core.NewREST
	if grpc {
		kind, newReq = "gRPC", core.NewGRPC
	}
	return m.newPrompt("New "+kind+" request", "", "", func(name string) changeSpec {
		return changeSpec{run: func() (store.Ref, error) { return b.CreateRequest(parent, newReq(name)) }, open: true}
	})
}

// promptDialog asks for a name. Confirming the text it started with, as
// drawn in the field, changes nothing.
type promptDialog struct {
	title, hint string
	field       field
	initial     string
	submit      func(text string) changeSpec
}

// newPrompt is a prompt titled title, with hint under its field when set,
// and value in the field to start with.
func (m Model) newPrompt(title, hint, value string, submit func(string) changeSpec) promptDialog {
	f := newField(m.st, "> ", value, m.promptWidth())
	return promptDialog{title: title, hint: hint, field: f, initial: f.Value(), submit: submit}
}

func (d promptDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m = m.closeDialog()
	case "enter":
		v := d.field.Value()
		if strings.TrimSpace(v) == "" {
			return m, nil
		}
		m = m.closeDialog()
		if v == d.initial {
			return m, nil
		}
		return m.startChange(d.submit(d.field.Value()))
	default:
		var cmd tea.Cmd
		d.field, cmd = d.field.Update(msg)
		m = m.keepDialog(d)
		return m, cmd
	}
	return m, nil
}

// promptFieldRow is the row of a prompt's body that holds its field.
const promptFieldRow = 1

func (d promptDialog) view(st styles, _ int) (string, []string) {
	body := []string{"", " " + d.field.View(), ""}
	if d.hint != "" {
		body = append(body, st.dim.Render(" "+d.hint))
	}
	return d.title, append(body, hintLine(st, "name", " · "))
}

func (promptDialog) typing() bool { return true }

func (promptDialog) context() string { return "name" }

// caret is on the field, after the space before it.
func (d promptDialog) caret() *tea.Cursor {
	c := d.field.Cursor()
	c.X++
	c.Y += promptFieldRow
	return c
}

// confirmDialog asks before deleting.
type confirmDialog struct {
	ref       store.Ref
	name      string // cleaned
	container bool
}

func (d confirmDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.closeDialog()
	if msg.String() != "y" {
		return m, nil
	}
	b, ref := m.backend, d.ref
	return m.startChange(changeSpec{run: func() (store.Ref, error) { return "", b.Delete(ref) }, removes: ref})
}

// view asks the question on one line, cutting the name to make it fit,
// and gives the choice on a line of its own.
func (d confirmDialog) view(st styles, w int) (string, []string) {
	before, after := ` Delete "`, `"? y/n`
	if d.container {
		after = `" and everything in it? y/n`
	}
	name := truncate(d.name, w-displayWidth(before)-displayWidth(after))
	return "Delete", []string{"", before + name + after, "", hintLine(st, "delete", "   ")}
}

func (confirmDialog) typing() bool { return false }

func (confirmDialog) context() string { return "delete" }

func (confirmDialog) caret() *tea.Cursor { return nil }

// dest is a collection or folder something can be moved into.
type dest struct {
	ref   store.Ref
	label string
}

// destinations lists every collection and folder in nodes, leaving out skip
// and everything inside it. Each is labelled with its path.
func destinations(nodes []store.Node, skip store.Ref, prefix string) []dest {
	var out []dest
	for _, n := range nodes {
		if n.Type == store.NodeRequest || n.Ref == skip {
			continue
		}
		label := prefix + clean(n.Name)
		out = append(out, dest{ref: n.Ref, label: label})
		out = append(out, destinations(n.Children, skip, label+" / ")...)
	}
	return out
}

// moveDialogRows is how many destinations the move dialog shows at once.
const moveDialogRows = 10

// moveDialog picks where to move a request or folder.
type moveDialog struct {
	ref    store.Ref
	name   string
	dests  []dest
	cursor int
	reopen bool
}

func (d moveDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m = m.keepDialog(d)
	switch msg.String() {
	case "up", "k":
		d.cursor = max(d.cursor-1, 0)
		m = m.keepDialog(d)
	case "down", "j":
		d.cursor = min(d.cursor+1, len(d.dests)-1)
		m = m.keepDialog(d)
	case "esc":
		m = m.closeDialog()
	case "enter":
		m = m.closeDialog()
		b, ref, to := m.backend, d.ref, d.dests[d.cursor].ref
		return m.startChange(changeSpec{run: func() (store.Ref, error) { return b.Move(ref, to) }, open: d.reopen, from: ref,
			target: ref})
	}
	return m, nil
}

func (d moveDialog) view(st styles, _ int) (string, []string) {
	body := []string{""}
	start := scroll(0, d.cursor, len(d.dests), moveDialogRows)
	for i := start; i < min(start+moveDialogRows, len(d.dests)); i++ {
		if i == d.cursor {
			body = append(body, st.paint(st.choice, " > "+d.dests[i].label))
		} else {
			body = append(body, "   "+d.dests[i].label)
		}
	}
	return `Move "` + d.name + `" to`, append(body, "", hintLine(st, "move", " · "))
}

func (moveDialog) typing() bool { return false }

func (moveDialog) context() string { return "move" }

func (moveDialog) caret() *tea.Cursor { return nil }

// newRequest asks for the kind and name of a request to create in the
// selected container.
func (m Model) newRequest() (Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok {
		m.message = "create a collection first (N)"
		return m, nil
	}
	m, _ = m.openDialog(kindDialog{parent: containerOf(r)})
	return m, nil
}

// newFolder asks for the name of a folder to create in the selected
// container, or of a collection when the name starts with / or nothing is
// selected.
func (m Model) newFolder() (Model, tea.Cmd) {
	b := m.backend
	r, ok := m.selected()
	parent := containerOf(r)
	title, hint := "New collection", ""
	if ok {
		title, hint = "New folder", "start with / for a collection"
	}
	m, _ = m.openDialog(m.newPrompt(title, hint, "", func(name string) changeSpec {
		if col, slash := strings.CutPrefix(name, "/"); slash || !ok {
			return changeSpec{run: func() (store.Ref, error) { return b.CreateCollection(col) }}
		}
		return changeSpec{run: func() (store.Ref, error) { return b.CreateFolder(parent, name) }}
	}))
	return m, nil
}

// rename asks for a new name for the selected item.
func (m Model) rename() (Model, tea.Cmd) {
	if r, ok := m.selected(); ok {
		b, reopen := m.backend, m.isOpen(r.ref)
		m, _ = m.openDialog(m.newPrompt("Rename", "", r.raw, func(name string) changeSpec {
			return changeSpec{run: func() (store.Ref, error) { return b.Rename(r.ref, name) }, open: reopen, from: r.ref,
				target: r.ref}
		}))
	}
	return m, nil
}

// duplicate copies the selected request.
func (m Model) duplicate() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		return m, nil
	case r.container():
		m.message = "only requests can be duplicated"
		return m, nil
	}
	b := m.backend
	return m.startChange(changeSpec{run: func() (store.Ref, error) { return b.Duplicate(r.ref) }, target: r.ref,
		copies: true})
}

// move asks where to move the selected request or folder.
func (m Model) move() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
	case r.typ == store.NodeCollection:
		m.message = "collections cannot be moved"
	default:
		m, _ = m.openDialog(moveDialog{ref: r.ref, name: r.name, dests: destinations(m.nodes, r.ref, ""), reopen: m.isOpen(r.ref)})
	}
	return m, nil
}

// remove asks before deleting the selected item.
func (m Model) remove() (Model, tea.Cmd) {
	if r, ok := m.selected(); ok {
		m, _ = m.openDialog(confirmDialog{ref: r.ref, name: r.name, container: r.container()})
	}
	return m, nil
}

// paste puts pasted text into the text field being edited, if any, at its
// cursor.
func (m Model) paste(msg tea.PasteMsg) Model {
	if d, ok := m.dlg.(paster); ok {
		return d.paste(m, msg)
	}
	if d, ok := m.dlg.(promptDialog); ok {
		d.field, _ = d.field.Update(msg)
		m = m.keepDialog(d)
	} else if d, ok := m.dlg.(methodPicker); ok {
		d.filter, _ = d.filter.Update(msg)
		m = m.keepDialog(d.refilter())
	} else if m.filtering {
		m.filterField, _ = m.filterField.Update(msg)
		m.filter = m.filterField.Value()
	} else if m.editing() {
		m, _ = m.typeInto(msg)
	}
	return m
}

// paster is a dialog that takes pasted text itself.
type paster interface {
	paste(m Model, msg tea.PasteMsg) Model
}

// pasted makes pasted text fit a one-line field: line breaks and tabs
// become single spaces and other control characters are dropped.
func pasted(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
