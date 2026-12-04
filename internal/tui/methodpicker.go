package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// The picker is built on the dialog pattern, a field over a list as the
// move dialog is, rather than on the Bubbles list: the list filters in a
// command and ranks fuzzy matches, which would break the catalog's order,
// draws a title, status bar, pagination and help in colours of its own,
// and filters only after a key of its own is pressed.

// pickerRows is how many methods the picker shows at once.
const pickerRows = 10

// pickerWidth is how wide the picker's box is, room allowing: wide enough
// for long names and for its keys on one line.
const pickerWidth = 76

// kindWidth is how wide a method's kind is drawn: as wide as the widest,
// server stream.
const kindWidth = 13

// pickItem is one method the picker lists.
type pickItem struct {
	service, method string // as discovered: what the request is set to
	label           string // service/method, made safe to draw
	kind            string
	skeleton        string // the template of its input
}

// catalogMsg carries the methods discovered for picker number gen, or why
// they could not be.
type catalogMsg struct {
	gen   int
	items []pickItem
	err   error
	spec  core.Request // the request as it would be sent, when err is set
}

// kindName names a method's kind.
func kindName(k rpc.MethodKind) string {
	return [...]string{"unary", "server stream", "client stream", "bidi"}[k]
}

// pickItems lists the methods of cat in its order, each with the template
// of its input.
func pickItems(cat *rpc.Catalog) []pickItem {
	var out []pickItem
	for _, s := range cat.Services {
		for _, mt := range s.Methods {
			out = append(out, pickItem{service: mt.Service, method: mt.Name, label: clean(mt.Service + "/" + mt.Name),
				kind: kindName(mt.Kind), skeleton: rpc.Skeleton(mt.Input)})
		}
	}
	return out
}

// methodPicker picks a gRPC method of the request at ref from those
// discovered, by picker number gen. Typing filters the list.
type methodPicker struct {
	ref     store.Ref
	gen     int
	cancel  context.CancelFunc
	loading bool
	err     error
	spec    core.Request // what err is explained with
	// noTarget is set when the request names no server, so that there is
	// nothing to discover.
	noTarget bool
	items    []pickItem
	shown    []int // the items matching the filter
	cursor   int   // in shown
	filter   field
}

// pick saves the open gRPC request, stopping any editing first, then
// opens the picker. A request that cannot be saved says why instead.
func (m Model) pick() (Model, tea.Cmd) {
	e, ok := m.ed()
	if !ok || !e.grpc() || m.readOnly() {
		return m, nil
	}
	if e.edit.on {
		m = m.stopEdit()
	}
	return m.save(Model.openPicker)
}

// openPicker opens the picker and starts discovery, unless another dialog
// is open.
func (m Model) openPicker() (Model, tea.Cmd) {
	if m.dlg != nil {
		return m, nil
	}
	width := min(pickerWidth, m.width-4) - 4
	d := methodPicker{ref: m.open.ref, filter: newField(m.st, "/", "", width)}
	if m.open.ed.work.GRPC.Target == "" {
		d.noTarget = true
		m, _ = m.openDialog(d) // no dialog is open: see above
		return m, nil
	}
	return m.discover(d, false)
}

// discover shows d discovering, as picker number gen, with a context esc
// cancels, forgetting what was discovered before when again is set.
func (m Model) discover(d methodPicker, again bool) (Model, tea.Cmd) {
	d.release()
	ctx, cancel := context.WithCancel(context.Background())
	m.pickGen++
	d.gen, d.cancel, d.loading, d.err, d.items = m.pickGen, cancel, true, nil, nil
	if again {
		m = m.keepDialog(d.refilter())
	} else {
		m, _ = m.openDialog(d.refilter()) // openPicker checked that no dialog is open
	}
	b, ref, env, gen := m.backend, d.ref, m.env, d.gen
	return m, func() tea.Msg {
		var err error
		if again {
			err = b.ForgetCatalog(ref, env)
		}
		var cat *rpc.Catalog
		if err == nil {
			cat, err = b.Catalog(ctx, ref, env)
		}
		if err != nil {
			return catalogMsg{gen: gen, err: err, spec: b.Sent(ref, env)}
		}
		return catalogMsg{gen: gen, items: pickItems(cat)}
	}
}

// gotCatalog shows what was discovered, unless it is for a picker that
// has gone.
func (m Model) gotCatalog(msg catalogMsg) Model {
	d, ok := m.dlg.(methodPicker)
	if !ok || d.gen != msg.gen {
		return m
	}
	d.loading, d.items, d.err, d.spec = false, msg.items, msg.err, msg.spec
	m = m.keepDialog(d.refilter())
	return m
}

// refilter lists the items whose label holds the filter, ignoring case,
// keeping the selected one selected while it is listed.
func (d methodPicker) refilter() methodPicker {
	selected := -1
	if d.cursor < len(d.shown) {
		selected = d.shown[d.cursor]
	}
	want := strings.ToLower(d.filter.Value())
	d.shown, d.cursor = nil, 0
	for i, it := range d.items {
		if strings.Contains(strings.ToLower(it.label), want) {
			if i == selected {
				d.cursor = len(d.shown)
			}
			d.shown = append(d.shown, i)
		}
	}
	return d
}

func (d methodPicker) key(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if d.noTarget {
		return d.noTargetKey(m, msg), nil
	}
	switch msg.String() {
	case "esc":
		return m.closeDialog(), nil
	case "enter":
		return d.choose(m)
	case "ctrl+r":
		return m.discover(d, true)
	case "up":
		d.cursor = max(d.cursor-1, 0)
	case "down":
		d.cursor = max(min(d.cursor+1, len(d.shown)-1), 0)
	default:
		var cmd tea.Cmd
		d.filter, cmd = d.filter.Update(msg)
		m = m.keepDialog(d.refilter())
		return m, cmd
	}
	m = m.keepDialog(d)
	return m, nil
}

// noTargetKey handles a key in the picker of a request that names no
// server: esc closes it and starts editing the target, so that the address
// can be typed at once; no other key does anything.
func (methodPicker) noTargetKey(m Model, msg tea.KeyPressMsg) Model {
	if msg.String() != "esc" {
		return m
	}
	m = m.closeDialog()
	e, _ := m.ed()
	e.focus = slices.IndexFunc(e.stops(), func(s stop) bool { return s.what == wTarget })
	m.focus = PaneRequest
	m.setEd(m.openField(e))
	return m
}

// keptMessage is what the footer says when a method is chosen and the
// message, which the user wrote, is kept.
const keptMessage = "Message kept. ctrl+g replaces it with the new method's template"

// choose sets the selected method on the request. A message that is empty,
// or still the template of the method chosen before, becomes the template
// of the new method's input; another one is kept, and the footer says how
// to replace it.
func (d methodPicker) choose(m Model) (Model, tea.Cmd) {
	if len(d.shown) == 0 {
		return m, nil
	}
	m = m.closeDialog()
	e, _ := m.ed()
	it := d.items[d.shown[d.cursor]]
	replace := d.untouched(*e.work.GRPC)
	m.setEd(e.change(func(r *core.Request) {
		r.GRPC.Service, r.GRPC.Method = it.service, it.method
		if replace {
			r.GRPC.Message = it.skeleton
		}
	}))
	if !replace {
		m.message = keptMessage
	}
	return m, nil
}

// untouched reports whether the message of g is nothing the user wrote: it
// is blank, or it is the template of the method g calls.
func (d methodPicker) untouched(g core.GRPCSpec) bool {
	if strings.TrimSpace(g.Message) == "" {
		return true
	}
	i := slices.IndexFunc(d.items, func(it pickItem) bool { return it.service == g.Service && it.method == g.Method })
	return i >= 0 && d.items[i].skeleton == g.Message
}

// pickerFieldRow is the row of the picker's body that holds its filter.
const pickerFieldRow = 1

func (d methodPicker) view(st styles, w int) (string, []string) {
	body := []string{""}
	if !d.noTarget {
		body = append(body, " "+d.filter.View(), "")
	}
	body = append(body, d.rows(st, w)...)
	return "Pick a method", append(body, "", hintLine(st, d.context(), " · "))
}

// rows are the methods listed, w cells wide, or what is happening instead.
func (d methodPicker) rows(st styles, w int) []string {
	note := ""
	switch {
	case d.noTarget:
		return []string{" " + st.text.Render(noTargetText)}
	case d.loading:
		note = "Discovering…"
	case d.err != nil:
		var out []string
		for _, l := range wrapWords(explain(failure{err: d.err, spec: d.spec}).text, w-1) {
			out = append(out, " "+st.err.Render(l))
		}
		return out
	case len(d.items) == 0:
		note = "The server has no methods."
	case len(d.shown) == 0:
		note = "No methods match."
	}
	if note != "" {
		return []string{" " + st.dim.Render(note)}
	}
	var out []string
	start := scroll(0, d.cursor, len(d.shown), pickerRows)
	for i := start; i < min(start+pickerRows, len(d.shown)); i++ {
		out = append(out, pickLine(st, d.items[d.shown[i]], i == d.cursor, w))
	}
	return out
}

// pickLine draws a method w cells wide: its name, cut at the start when
// long, and its kind, a cell from the edge; the selected one is marked and
// on the choice's ground.
func pickLine(st styles, it pickItem, selected bool, w int) string {
	lw := w - 3 - 2 - kindWidth - 1
	mark := "   "
	if selected {
		mark = " > "
	}
	line := mark + fit(truncateLeft(it.label, lw), lw) + "  " + st.kind.Render(it.kind)
	if selected {
		return st.paint(st.choice, fit(line, w))
	}
	return line
}

func (methodPicker) typing() bool { return true }

// release cancels discovery, when the picker closes or discovers again.
func (d methodPicker) release() {
	if d.cancel != nil {
		d.cancel()
	}
}

// request is the request the picker picks a method for.
func (d methodPicker) request() store.Ref { return d.ref }

func (methodPicker) boxWidth() int { return pickerWidth }

// noTargetText is what the picker says for a request that names no server.
const noTargetText = "Enter the server address (host:port) first."

// context is the picker's entry in DialogHints: with no server to ask,
// while discovering, after a failure, or with methods listed.
func (d methodPicker) context() string {
	switch {
	case d.noTarget:
		return "picker-no-target"
	case d.loading:
		return "picker-busy"
	case d.err != nil:
		return "picker-failed"
	}
	return "picker"
}

// caret is on the filter, after the space before it.
func (d methodPicker) caret() *tea.Cursor {
	if d.noTarget {
		return nil
	}
	c := d.filter.Cursor()
	c.X++
	c.Y += pickerFieldRow
	return c
}

// paste puts pasted text in the filter.
func (d methodPicker) paste(m Model, msg tea.PasteMsg) Model {
	if d.noTarget {
		return m
	}
	d.filter, _ = d.filter.Update(msg)
	return m.keepDialog(d.refilter())
}
