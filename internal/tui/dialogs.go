package tui

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
// body is cut and padded to fit inside. The title is made safe to draw
// here, whatever the caller did, so that no title can carry a sequence to
// the terminal; cleaning twice changes nothing.
func box(st styles, w, h int, title, right string, l look, body []string) []string {
	return boxBottom(st, w, h, title, right, "", l, body)
}

// boxBottom is box with bottom, already styled, at the right of the bottom
// border, cut to fit as the title is.
func boxBottom(st styles, w, h int, title, right, bottom string, l look, body []string) []string {
	border, heading := st.frameStyles(l)
	title = truncate(clean(title), w-6)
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
	return append(out, foot(border, w, bottom))
}

// foot is the bottom border of a box w cells wide, with label, already
// styled, at its right when there is one and the border has room for it.
func foot(border lipgloss.Style, w int, label string) string {
	if label == "" || w < 8 {
		return border.Render("└" + strings.Repeat("─", w-2) + "┘")
	}
	label = truncate(label, w-6)
	return border.Render("└"+strings.Repeat("─", w-4-displayWidth(label))+" ") + label + border.Render(" ┘")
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
		rows[y+i] = st.paint(st.window, firstCells(r, x)+b+fromCell(r, x+bw))
	}
	return strings.Join(rows, "\n")
}

// paneTitle is the title shown on p.
func paneTitle(p Pane) string {
	return [...]string{"Collections", "Request", "Response", "History", "Runner"}[p]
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

// hintLines is the keys a dialog w cells wide takes, for showing inside
// it: on as many lines as they need.
func hintLines(st styles, context string, w int) []string {
	var out []string
	var line []string
	for _, h := range dialogHints(context) {
		if len(line) > 0 && 1+displayWidth(strings.Join(append(line, h), " · ")) > w {
			out, line = append(out, " "+st.hints(line, " · ")), nil
		}
		line = append(line, h)
	}
	return append(out, " "+st.hints(line, " · "))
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

// dialogWidth is the width of a dialog box, and fullWidth what a dialog
// asks for to have the whole window.
const (
	dialogWidth = 56
	fullWidth   = 1 << 16
)

// wideDialog is a dialog that asks for a box of its own width, not
// dialogWidth.
type wideDialog interface{ boxWidth() int }

// dialogBoxWidth is how wide the dialog box is in the window: what it asks
// for, with two cells of the window left on each side, or every cell of
// the window's width for a dialog that asks for the whole window.
func (m Model) dialogBoxWidth() int { return m.boxWidthOf(m.dlg) }

// boxWidthOf is how wide the dialog d is drawn.
func (m Model) boxWidthOf(d dialog) int {
	w := dialogWidth
	if d, ok := d.(wideDialog); ok {
		w = d.boxWidth()
	}
	if w >= fullWidth {
		return m.width
	}
	return min(w, m.width-4)
}

// fullContent is how wide and high the content of a dialog that has the
// whole window is: everything between the header and the footer, inside
// its border.
func (m Model) fullContent() (w, h int) { return m.width - 2, m.height - 4 }

// promptWidth is how wide a prompt's field is: the dialog's inside, less a
// space on each side.
func (m Model) promptWidth() int { return m.dialogBoxWidth() - 4 }

// dialogBox draws the open dialog.
func (m Model) dialogBox() []string { return m.boxOf(m.dlg) }

// boxOf draws the dialog d.
func (m Model) boxOf(d dialog) []string {
	w := m.boxWidthOf(d)
	title, body := d.view(m.st, w-2)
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
	// did says in one word what the change does, for when it was made but
	// the running order could not follow it.
	did string
	// copies marks a copy of target, which leaves target and its stream
	// alone.
	copies bool
	// fresh marks a request made new, whose URL or target is edited as
	// soon as it opens.
	fresh bool
	// note, when set, is what the footer says once run has been done; it
	// is asked after run, in the same command.
	note func() string
	// retry is the prompt that asked for the change, opened again when a
	// name it took is refused as taken.
	retry dialog
	// hides puts the history away once the change starts: not before the
	// open request has been saved, so that a save refused leaves it shown.
	hides bool
}

// change runs c, then reads the tree again, as tree number gen. A failure
// changes nothing and is shown in the footer, but for one of the running
// order alone: the change was made, and the footer says what was not.
func change(b Backend, c changeSpec, gen int) tea.Cmd {
	return func() tea.Msg {
		ref, err := c.run()
		var kept *store.OrderKeptError
		if errors.As(err, &kept) {
			ref = kept.Ref
		} else if err != nil {
			return errMsg{err: err, change: true, retry: c.retry}
		}
		t := reload(b, ref, c.open, gen)
		t.change, t.from, t.fresh = true, c.from, c.fresh
		if c.note != nil {
			t.note = c.note()
		}
		if kept != nil {
			t.note = c.did + ", but " + clean(kept.Error())
		}
		return t
	}
}

// startChange issues c, after leaving an open stream and saving the open
// request when c works on it. A copy leaves the stream open, and the edits
// made while it is cannot be saved yet: the copy is then of the request as
// it was last saved. Until the result of c arrives no other change starts.
func (m Model) startChange(c changeSpec) (Model, tea.Cmd) {
	if m.streamBusy() && m.affects(c) {
		return m.leave(pendingAction{run: func(m Model) (Model, tea.Cmd) { return m.startChange(c) }, needsOpen: true})
	}
	if c.target != "" && m.isOpen(c.target) && m.modified() && !m.streaming() {
		return m.save(func(m Model) (Model, tea.Cmd) { return m.startChange(c) })
	}
	if c.hides {
		m, _ = m.hideHistory()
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
		return changeSpec{run: func() (store.Ref, error) { return b.CreateRequest(parent, newReq(name)) }, open: true,
			fresh: true}
	}).creating()
}

// promptDialog asks for a name. Confirming the text it started with, as
// drawn in the field, changes nothing. creates marks a prompt that makes
// something new, whose keys say so.
type promptDialog struct {
	title, hint string
	field       field
	initial     string
	submit      func(text string) changeSpec
	creates     bool
	named       func(text string) string // the name in the text typed, when that is not all of it
}

// newPrompt is a prompt titled title, with hint under its field when set,
// and value in the field to start with.
func (m Model) newPrompt(title, hint, value string, submit func(string) changeSpec) promptDialog {
	f := newField(m.st, "> ", value, m.promptWidth())
	return promptDialog{title: title, hint: hint, field: f, initial: f.Value(), submit: submit}
}

// name is the name typed in text.
func (d promptDialog) name(text string) string {
	if d.named != nil {
		return d.named(text)
	}
	return text
}

// collectionName is the name of the collection that text, typed for a new
// folder, asks for instead: what follows the slash it starts with.
func collectionName(text string) (string, bool) {
	col, ok := strings.CutPrefix(strings.TrimLeft(text, " "), "/")
	return strings.TrimSpace(col), ok
}

// creating is p as a prompt that makes something new.
func (d promptDialog) creating() promptDialog {
	d.creates = true
	return d
}

func (d promptDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m = m.closeDialog()
	case "enter":
		v := strings.TrimSpace(d.field.Value())
		if strings.TrimSpace(d.name(v)) == "" {
			m.message = typeAName
			return m, nil
		}
		m = m.closeDialog()
		if v == strings.TrimSpace(d.initial) {
			return m, nil
		}
		c := d.submit(v)
		c.retry = d
		return m.startChange(c)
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
	return d.title, append(body, hintLine(st, d.context(), " · "))
}

func (promptDialog) typing() bool { return true }

// context is the prompt's entry in DialogHints: for a new name, or for
// the name of something there is.
func (d promptDialog) context() string {
	if d.creates {
		return "new-name"
	}
	return "name"
}

// caret is on the field, after the space before it.
func (d promptDialog) caret() *tea.Cursor {
	c := d.field.Cursor()
	c.X++
	c.Y += promptFieldRow
	return c
}

// confirmDialog asks before deleting, saying what goes with it: the
// folders and requests inside a collection or folder, counted in the tree
// the sidebar shows.
type confirmDialog struct {
	ref      store.Ref
	name     string // cleaned
	typ      store.NodeType
	folders  int
	requests int
	// history is set for a collection whose history goes with it.
	history bool
	// nudged is set once y was pressed where only Y deletes.
	nudged bool
}

// full reports whether deleting removes more than the item itself.
func (d confirmDialog) full() bool { return d.folders+d.requests > 0 || d.history }

// key deletes on y, or on Y alone when there is something inside; y then
// only makes the dialog say so, and any other key cancels.
func (d confirmDialog) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	yes := "y"
	if d.full() {
		yes = "Y"
	}
	switch msg.String() {
	case yes:
	case "y":
		d.nudged = true
		return m.keepDialog(d), nil
	default:
		return m.closeDialog(), nil
	}
	m = m.closeDialog()
	b, ref, name := m.backend, d.ref, d.name
	var kept *store.HistoryKeptError
	run := func() (store.Ref, error) {
		if err := b.Delete(ref); !errors.As(err, &kept) {
			return "", err
		}
		return "", nil
	}
	note := func() string {
		if kept == nil {
			return ""
		}
		return `Collection "` + name + `" was deleted, but its history could not be: ` + friendly(kept.Err)
	}
	return m.startChange(changeSpec{run: run, note: note, removes: ref, did: "Deleted"})
}

// sentences are the question in parts: what is deleted, with name for its
// name; what goes with it, if anything; and that it cannot be undone. The
// history of a collection that has nothing else inside is said in the
// first part.
func (d confirmDialog) sentences(name string) []string {
	what := "Delete " + [...]string{"collection", "folder", "request"}[d.typ] + ` "` + name + `"`
	var inside []string
	if d.folders > 0 {
		inside = append(inside, plural(d.folders, "folder"))
	}
	if d.requests > 0 {
		inside = append(inside, plural(d.requests, "request"))
	}
	switch {
	case len(inside) == 0 && d.history:
		return []string{what + " and its history?", cannotUndo}
	case len(inside) == 0:
		return []string{what + "?", cannotUndo}
	case d.history:
		inside = append(inside, "its history")
	}
	list := inside[0]
	if last := len(inside) - 1; last > 0 {
		list = strings.Join(inside[:last], ", ") + " and " + inside[last]
	}
	return []string{what, "with its " + list + "?", cannotUndo}
}

// cannotUndo ends the delete question.
const cannotUndo = "This cannot be undone."

// plural is n things, as "1 folder" or "2 folders".
func plural(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

// view asks the question on one line when the box has room, and otherwise
// on as many as it takes, breaking between its parts and cutting the name
// so that the first fits; the choice is on a line of its own.
func (d confirmDialog) view(st styles, w int) (string, []string) {
	spare := w - 2 - displayWidth(d.sentences("")[0])
	parts := d.sentences(truncate(d.name, spare))
	body, line := []string{""}, ""
	for _, p := range parts {
		switch {
		case line == "":
			line = p
		case displayWidth(line+" "+p) <= w-2:
			line += " " + p
		default:
			body, line = append(body, " "+line), p
		}
	}
	body = append(body, " "+line, "")
	if d.nudged {
		body = append(body, " "+st.busy.Render(needCapital), "")
	}
	return "Delete", append(body, hintLine(st, d.context(), "   "))
}

// needCapital is what the delete question says after y, where only Y
// deletes.
const needCapital = "Press Y (shift+y) to delete everything."

// boxWidth is as wide as the whole question, so that it is on one line
// when the window has room.
func (d confirmDialog) boxWidth() int {
	return max(dialogWidth, displayWidth(strings.Join(d.sentences(d.name), " "))+4)
}

func (confirmDialog) typing() bool { return false }

// context is the dialog's entry in DialogHints: the plain question, or the
// one for a collection or folder with something in it.
func (d confirmDialog) context() string {
	if d.full() {
		return "delete-all"
	}
	return "delete"
}

func (confirmDialog) caret() *tea.Cursor { return nil }

// dest is a collection or folder something can be moved into; current
// marks the one it is in already.
type dest struct {
	ref     store.Ref
	label   string
	current bool
}

// currentMark follows the label of the destination the item is in.
const currentMark = " (current)"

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

// currentFirst is dests with the one at ref, where the item is now, first
// and marked, the others in their order.
func currentFirst(dests []dest, ref store.Ref) []dest {
	i := slices.IndexFunc(dests, func(d dest) bool { return d.ref == ref })
	if i < 0 {
		return dests
	}
	here := dests[i]
	here.current = true
	return append([]dest{here}, slices.Delete(slices.Clone(dests), i, i+1)...)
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
		if d.dests[d.cursor].current {
			return m, nil
		}
		b, ref, to := m.backend, d.ref, d.dests[d.cursor].ref
		return m.startChange(changeSpec{run: func() (store.Ref, error) { return b.Move(ref, to) }, open: d.reopen, from: ref,
			target: ref, did: "Moved"})
	}
	return m, nil
}

// view lists the destinations, the one chosen marked, and the one the
// item is in said to be so; a label too long for the box is cut.
func (d moveDialog) view(st styles, w int) (string, []string) {
	body := []string{""}
	start := scroll(0, d.cursor, len(d.dests), moveDialogRows)
	for i := start; i < min(start+moveDialogRows, len(d.dests)); i++ {
		mark, label := "", d.dests[i].label
		if d.dests[i].current {
			mark = currentMark
		}
		label = truncate(label, w-3-len(mark)) + st.dim.Render(mark)
		if i == d.cursor {
			body = append(body, st.paint(st.choice, " > "+label))
		} else {
			body = append(body, "   "+label)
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
		return m.nothingSelected(), nil
	}
	m, _ = m.openDialog(kindDialog{parent: containerOf(r)})
	return m, nil
}

// folderHint is what the prompt for a new folder says under its field.
const folderHint = "start the name with / to make a collection instead"

// newFolder asks for the name of a folder to create in the selected
// container, which its title names, or of a collection when the name
// starts with / or nothing is selected.
func (m Model) newFolder() (Model, tea.Cmd) {
	b := m.backend
	r, ok := m.selected()
	parent := containerOf(r)
	title, hint := "New collection", ""
	if n := findNode(m.nodes, parent); ok && n != nil {
		title, hint = `New folder in "`+clean(n.Name)+`"`, folderHint
	}
	p := m.newPrompt(title, hint, "", func(name string) changeSpec {
		col, slash := collectionName(name)
		switch {
		case slash:
			return changeSpec{run: func() (store.Ref, error) { return b.CreateCollection(col) }}
		case !ok:
			return changeSpec{run: func() (store.Ref, error) { return b.CreateCollection(name) }}
		}
		return changeSpec{run: func() (store.Ref, error) { return b.CreateFolder(parent, name) }}
	}).creating()
	p.named = func(text string) string {
		if col, slash := collectionName(text); slash {
			return col
		}
		return text
	}
	m, _ = m.openDialog(p)
	return m, nil
}

// rename asks for a new name for the selected item.
func (m Model) rename() (Model, tea.Cmd) {
	r, ok := m.selected()
	if !ok {
		return m.nothingSelected(), nil
	}
	b, reopen := m.backend, m.isOpen(r.ref)
	m, _ = m.openDialog(m.newPrompt("Rename", "", r.raw, func(name string) changeSpec {
		return changeSpec{run: func() (store.Ref, error) { return b.Rename(r.ref, name) }, open: reopen, from: r.ref,
			target: r.ref, did: "Renamed"}
	}))
	return m, nil
}

// typeAName is what enter says in a prompt whose name is blank.
const typeAName = "Type a name first"

// nothingSelected says why a key of the tree did nothing: there is no row
// to act on, and with no collections at all, how to make one.
func (m Model) nothingSelected() Model {
	m.message = "Nothing is selected."
	if len(m.nodes) == 0 {
		m.message += " Press N to create a collection."
	}
	return m
}

// copiedStaleText is what the footer says of a copy made of a request
// whose edits could not be saved first, because its stream is open.
const copiedStaleText = "Copied as last saved; the edits here are not saved while the stream is open."

// duplicate copies the selected request: as it was last saved when it is
// open with edits and its stream is open, which the footer then says.
func (m Model) duplicate() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		return m.nothingSelected(), nil
	case r.container():
		m.message = "only requests can be duplicated"
		return m, nil
	}
	b, note := m.backend, ""
	if m.isOpen(r.ref) && m.modified() && m.streaming() {
		note = copiedStaleText
	}
	return m.startChange(changeSpec{run: func() (store.Ref, error) { return b.Duplicate(r.ref) }, target: r.ref,
		copies: true, did: "Duplicated", note: func() string { return note }})
}

// move asks where to move the selected request or folder.
func (m Model) move() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		m = m.nothingSelected()
	case r.typ == store.NodeCollection:
		m.message = "collections cannot be moved"
	default:
		dests := currentFirst(destinations(m.nodes, r.ref, ""), r.parent)
		m, _ = m.openDialog(moveDialog{ref: r.ref, name: r.name, dests: dests, reopen: m.isOpen(r.ref)})
	}
	return m, nil
}

// remove asks before deleting the selected item. A collection takes its
// history with it, so that is counted first, in a command, and the
// question is asked when the count arrives.
func (m Model) remove() (Model, tea.Cmd) {
	r, ok := m.selected()
	switch {
	case !ok:
		return m.nothingSelected(), nil
	case m.counting != "":
		return m, nil
	case r.typ != store.NodeCollection:
		return m.askRemove(r, false), nil
	}
	m.counting = r.ref
	b, ref := m.backend, r.ref
	return m, func() tea.Msg {
		n, err := b.CollectionHistoryCount(ref)
		return collectionCountedMsg{ref: ref, history: n > 0 || err != nil}
	}
}

// collectionCountedMsg says whether the collection at ref has history
// that deleting it deletes, or may have: it could not be counted.
type collectionCountedMsg struct {
	ref     store.Ref
	history bool
}

// gotCollectionCount asks before deleting the collection that was counted,
// unless the selection has left it or another question is open.
func (m Model) gotCollectionCount(msg collectionCountedMsg) Model {
	m.counting = ""
	if r, ok := m.selected(); ok && r.ref == msg.ref {
		m = m.askRemove(r, msg.history)
	}
	return m
}

// askRemove asks before deleting r, with its history when history is set.
func (m Model) askRemove(r row, history bool) Model {
	d := confirmDialog{ref: r.ref, name: r.name, typ: r.typ, history: history}
	if n := findNode(m.nodes, r.ref); n != nil {
		d.folders, d.requests = contents(n.Children)
	}
	m, _ = m.openDialog(d)
	return m
}

// findNode is the node at ref in nodes or below them, or nil.
func findNode(nodes []store.Node, ref store.Ref) *store.Node {
	for i := range nodes {
		if nodes[i].Ref == ref {
			return &nodes[i]
		}
		if n := findNode(nodes[i].Children, ref); n != nil {
			return n
		}
	}
	return nil
}

// contents counts the folders and the requests in nodes and below them.
func contents(nodes []store.Node) (folders, requests int) {
	for _, n := range nodes {
		if n.Type == store.NodeRequest {
			requests++
			continue
		}
		f, r := contents(n.Children)
		folders, requests = folders+1+f, requests+r
	}
	return folders, requests
}

// paste puts pasted text into the text field being edited, if any, at its
// cursor. On a one-line text of the request that is not being edited it
// starts editing, with the text after what is there. Nothing else takes a
// paste, so that pasted text never runs a command.
func (m Model) paste(msg tea.PasteMsg) Model {
	if d, ok := m.dlg.(paster); ok {
		return d.paste(m, msg)
	}
	switch {
	case m.pasteStartsEdit():
		e, _ := m.ed()
		m.setEd(m.openField(e))
		m, _ = m.typeInto(msg)
	case m.filtering:
		m.filterField, _ = m.filterField.Update(msg)
		m = m.setFilter(m.filterField.Value())
	case m.hist.filtering:
		m.hist.field, _ = m.hist.field.Update(msg)
		m.hist.filter = m.hist.field.Value()
	case m.editing():
		m, _ = m.typeInto(msg)
	}
	return m
}

// pasteStartsEdit reports whether the keys go to the request pane, with
// the focus on a one-line text that can be changed and is not being edited.
func (m Model) pasteStartsEdit() bool {
	if m.dlg != nil || m.help || m.layout.TooSmall || m.typing() || m.keyPane() != PaneRequest {
		return false
	}
	s, ok := focusedStop(m)
	return ok && editable(m) && (s.kind == stopField || onCell(m, cellTyped))
}

// paste puts pasted text in the prompt's field.
func (d promptDialog) paste(m Model, msg tea.PasteMsg) Model {
	d.field, _ = d.field.Update(msg)
	return m.keepDialog(d)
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
