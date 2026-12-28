package tui

import (
	"errors"
	"fmt"
	"path"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// historyReadOnlyText is what the footer says when a history entry shown
// is asked to change or to be sent.
var historyReadOnlyText = "A history entry cannot be edited; " + keyFor(actHistReopen) + " reopens it"

// scratchName is the collection an entry is reopened in when its own has
// gone.
const scratchName = "Scratch"

// maxReopenTries is how many names reopening an entry tries.
const maxReopenTries = 20

// entryShownMsg carries the stored result of the history entry shown as
// response number gen, made ready to show.
type entryShownMsg struct {
	gen  int
	view respView
}

// selectedEntry is the history entry selected, if any.
func (m Model) selectedEntry() (core.HistoryEntry, bool) {
	if len(m.historyLines()) == 0 {
		return core.HistoryEntry{}, false
	}
	return m.hist.entries[m.hist.cursor], true
}

// viewingHistory reports whether a history entry is shown instead of a
// request.
func (m Model) viewingHistory() bool { return m.open != nil && m.open.hist != nil }

// viewEntry shows the selected entry read-only: the request as it was sent
// in the request pane and its stored result in the response pane. An open
// stream is left, and the open request saved, first.
func (m Model) viewEntry() (Model, tea.Cmd) {
	e, ok := m.selectedEntry()
	switch {
	case !ok:
		return m, nil
	case m.streamBusy():
		return m.leave(pendingAction{run: func(m Model) (Model, tea.Cmd) { return m.showEntry(e) }})
	}
	return m.save(func(m Model) (Model, tea.Cmd) { return m.showEntry(e) })
}

// showEntry shows e, making its result ready to show in a command.
func (m Model) showEntry(e core.HistoryEntry) (Model, tea.Cmd) {
	m = m.cancelLookup()
	drop := m.dropResponse()
	m.opening = ""
	m.open = &opened{req: e.Sent, ed: newEditor(e.Sent), hist: &e}
	m.known = knownVars{gen: m.known.gen + 1}
	gen := m.resp.gen + 1
	m, _ = m.setResponse(response{gen: gen}) // dropped above: nothing is finishing
	st, zone := m.st, m.zone
	f := failure{res: e.Result, spec: e.Sent}
	return m, tea.Batch(drop, func() tea.Msg { return entryShownMsg{gen: gen, view: presentEntry(st, zone, f)} })
}

// gotEntryShown shows the stored result, unless something else is shown
// since.
func (m Model) gotEntryShown(msg entryShownMsg) Model {
	if !m.viewingHistory() || msg.gen != m.resp.gen {
		return m
	}
	m.resp.shown, m.resp.res, m.resp.spec, m.resp.view = true, m.open.hist.Result, m.open.hist.Sent, msg.view
	return m
}

// presentEntry makes a stored result ready to show as a live one is: a
// stream with its recorded messages and then its status, when that is an
// error, and anything else as it came. Nothing here depends on how wide
// the pane is: a stream that failed with no status is not shown from these
// pages but as its explanation, which the pane wraps when it draws it.
func presentEntry(st styles, zone timeZone, f failure) respView {
	g := f.res.GRPC
	if g == nil || !streamed(g) {
		return present(st, f)
	}
	var lines []string
	for i, msg := range g.Messages {
		lines = append(lines, entryLines(st, zone, i+1, msg)...)
	}
	if f.res.Outcome() == core.OutcomeErrorStatus {
		end, _ := statusLines(st, g)
		lines = append(append(lines, ""), end...)
	}
	return respView{pages: []bodyView{newBody(lines[1:]), pairsPage(st, "headers", g.Headers), pairsPage(st, "trailers", g.Trailers)},
		labels: []string{"Messages", counted("Headers", len(g.Headers)), counted("Trailers", len(g.Trailers))}}.withTests(st, f.res)
}

// streamed reports whether g is a stream's: more than one message sent or
// received.
func streamed(g *core.GRPCResult) bool {
	sent, got := 0, 0
	for _, msg := range g.Messages {
		if msg.Direction == core.DirectionSent {
			sent++
		} else {
			got++
		}
	}
	return sent > 1 || got > 1
}

// historyTitle is the request pane's title while e is shown: the request's
// name and when it was sent.
func (m Model) historyTitle(e *core.HistoryEntry) string {
	return "History · " + clean(e.Saved.Name) + " · " + e.At.In(m.zone).Format("2006-01-02 15:04:05")
}

// reopen reopens the selected entry; the sidebar shows the collections
// again.
func (m Model) reopen() (Model, tea.Cmd) {
	e, ok := m.selectedEntry()
	if !ok {
		return m, nil
	}
	return m.reopenAs(e)
}

// reopenShown reopens the entry shown in the request and response panes.
// With a request shown there instead it does nothing.
func (m Model) reopenShown() (Model, tea.Cmd) {
	if !m.viewingHistory() {
		return m, nil
	}
	return m.reopenAs(*m.open.hist)
}

// backToHistory gives the focus back to the history from the entry shown
// in the request and response panes, showing the list again when it was
// put away; or to the results of the run it is one of. With a request shown there instead it does nothing.
func (m Model) backToHistory() (Model, tea.Cmd) {
	if !m.viewingHistory() {
		return m, nil
	}
	if m.fromRun() {
		m.run.on = true
		return m, nil
	}
	if m.expanded {
		m = m.toggleExpanded()
	}
	m.focus = PaneSidebar
	if m.hist.on {
		return m, nil
	}
	return m.showHistory()
}

// reopenAs opens the request e was sent from, when it is still what it
// was then, or else a request made from e as it was saved, its variables
// unresolved; the sidebar shows the collections again once that starts.
// The open request is saved first when it is the one e was sent from, so
// that edits to it count; it and its stream are otherwise left alone. With
// a stream open its edits cannot be saved: it is then not known to be what
// was sent, and the copy is made.
func (m Model) reopenAs(e core.HistoryEntry) (Model, tea.Cmd) {
	b, original := m.backend, false
	edited := m.isOpen(store.Ref(e.Ref)) && m.modified() && m.streaming()
	return m.startChange(changeSpec{open: true, target: store.Ref(e.Ref), copies: true, hides: true,
		run: func() (ref store.Ref, err error) {
			ref, original, err = reopenEntry(b, e, !edited)
			return ref, err
		},
		note: func() string {
			if !original {
				return ""
			}
			return `Opened "` + clean(e.Saved.Name) + `": it has not changed since this call`
		}})
}

// unchanged reports whether the request at ref is still saved as saved, a
// history entry's copy of it. A secret typed into the request is *** in
// the copy, so such a request never is.
func unchanged(b Backend, ref store.Ref, saved core.Request) bool {
	r, err := b.LoadRequest(ref)
	return err == nil && sameRequest(r, saved)
}

// reopenEntry finds the request to open for e: the one it was sent from,
// when it may be that one, as known says, and it is unchanged, which
// original then reports; or else a new one,
// e's saved request named "<name> (from history)", or "(from history 2)"
// and so on when the name is taken, in the container it was in, or in the
// collection Scratch, made when needed, when that has gone.
func reopenEntry(b Backend, e core.HistoryEntry, known bool) (_ store.Ref, original bool, _ error) {
	if ref := store.Ref(e.Ref); known && unchanged(b, ref, e.Saved) {
		return ref, true, nil
	}
	nodes, err := b.Tree()
	if err != nil {
		return "", false, err
	}
	parent := store.Ref(path.Dir(e.Ref))
	if !isContainer(nodes, parent) {
		if parent, err = scratch(b, nodes); err != nil {
			return "", false, err
		}
	}
	r := cloneRequest(e.Saved)
	for i := 1; ; i++ {
		r.Name = e.Saved.Name + " (from history)"
		if i > 1 {
			r.Name = fmt.Sprintf("%s (from history %d)", e.Saved.Name, i)
		}
		ref, err := b.CreateRequest(parent, r)
		if !errors.Is(err, store.ErrExists) || i == maxReopenTries {
			return ref, false, err
		}
	}
}

// isContainer reports whether ref is a collection or a folder in nodes.
func isContainer(nodes []store.Node, ref store.Ref) bool {
	for _, n := range nodes {
		if n.Ref == ref && n.Type != store.NodeRequest || isContainer(n.Children, ref) {
			return true
		}
	}
	return false
}

// scratch is the collection called Scratch, created when there is none.
func scratch(b Backend, nodes []store.Node) (store.Ref, error) {
	for _, n := range nodes {
		if n.Type == store.NodeCollection && n.Name == scratchName {
			return n.Ref, nil
		}
	}
	return b.CreateCollection(scratchName)
}
