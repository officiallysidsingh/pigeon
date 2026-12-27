package tui

import (
	"slices"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// This file says which rows of Keys the footer hints in each context, and
// in what words: the conditions the rows name in When and HintIn, and the
// footer's hints built from them. A condition only reads the model.

// paneHint is a row of Keys hinted now, and the hint as the footer shows it.
type paneHint struct {
	b    KeyBinding
	text string
}

// paneHints are the hints of the focused pane for the context the model is
// in, in the order of their ranks; rows of the same rank keep the order of
// Keys.
func (m Model) paneHints() []paneHint {
	var out []paneHint
	for _, b := range bindingsFor(m.keyPane()) {
		if b.Rank == 0 || (b.When != nil && !b.When(m)) {
			continue
		}
		keys, text := b.Keys[0], b.Hint
		if b.HintKeys != "" {
			keys = b.HintKeys
		}
		if b.HintIn != nil {
			text = b.HintIn(m)
		}
		out = append(out, paneHint{b: b, text: keys + " " + text})
	}
	slices.SortStableFunc(out, func(a, b paneHint) int { return a.b.Rank - b.b.Rank })
	return out
}

// hints is what the footer shows for the focused pane when there is room
// for all of it: the hints of the keys that do something in the context
// the model is in, the most useful first.
func (m Model) hints() []string {
	hs := m.paneHints()
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.text
	}
	return out
}

// fitted is the hints of hs that fit a footer width cells wide, in their
// order: while they do not fit, the last one is left out, passing over the
// first and those of the rows that are kept.
func fitted(hs []paneHint, width int) []string {
	out := make([]string, len(hs))
	for i, h := range hs {
		out[i] = h.text
	}
	for i := len(hs) - 1; i > 0 && 1+displayWidth(strings.Join(out, "  ")) > width; i-- {
		if !hs[i].b.Keep {
			out = slices.Delete(out, i, i+1)
		}
	}
	return out
}

// onItem reports whether the sidebar has a selected row.
func onItem(m Model) bool {
	_, ok := m.selected()
	return ok
}

// canOpen reports whether enter does something on the sidebar's selected
// row: it opens a request, and opens or closes a collection or folder,
// except one that the filter holds open.
func canOpen(m Model) bool {
	r, ok := m.selected()
	return ok && !r.forced
}

// openHint is what enter is hinted as in the sidebar.
func openHint(m Model) string {
	if onContainer(m) {
		return "open/close"
	}
	return "open"
}

// activateHint is what enter is hinted as in the request pane: it ticks a
// checkbox, changes a choice, and edits anything else.
func activateHint(m Model) string {
	s, _ := focusedStop(m)
	switch {
	case s.kind == stopTabs:
		return "open"
	case s.kind == stopMethod, s.kind == stopChoice:
		return "change"
	case s.kind == stopToggle:
		return "toggle"
	case onFilePath(m):
		return "browse"
	case onCell(m, cellPicked), onCell(m, cellMark):
		return "change"
	}
	return "edit"
}

// onRequest reports whether the sidebar's selected row is a request.
func onRequest(m Model) bool {
	r, ok := m.selected()
	return ok && !r.container()
}

// onContainer reports whether the sidebar's selected row is a collection or
// a folder.
func onContainer(m Model) bool {
	r, ok := m.selected()
	return ok && r.container()
}

// onMovable reports whether the sidebar's selected row can be moved: a
// request or a folder.
func onMovable(m Model) bool {
	r, ok := m.selected()
	return ok && r.typ != store.NodeCollection
}

// canReorder reports whether the sidebar's selected row can be moved among
// its neighbours, all of which are shown.
func canReorder(m Model) bool { return onMovable(m) && m.filter == "" }

// treeShown reports whether the sidebar has anything to show or a filter
// that hides it: an empty workspace has neither.
func treeShown(m Model) bool { return len(m.rows) > 0 || m.filter != "" }

// newFolderHint is what N is hinted as: it makes a folder beside or inside
// the selected row, and a collection when there is none.
func newFolderHint(m Model) string {
	if onItem(m) {
		return "new folder"
	}
	return "new collection"
}

// canLeavePane reports whether tab is hinted: in the history only once an
// entry is shown in the other panes, and not in the sidebar of an empty
// workspace, where making a collection comes first.
func canLeavePane(m Model) bool {
	switch m.keyPane() {
	case PaneHistory:
		return m.viewingHistory()
	case PaneSidebar:
		return treeShown(m)
	}
	return true
}

// inRequestPane reports whether the request pane has the focus.
func inRequestPane(m Model) bool { return m.keyPane() == PaneRequest }

// onEntry reports whether the history has a selected entry.
func onEntry(m Model) bool {
	_, ok := m.selectedEntry()
	return ok
}

// requestShown reports whether the request pane shows a request, or a
// history entry.
func requestShown(m Model) bool {
	_, ok := m.ed()
	return ok
}

// editable reports whether the request shown can be changed: it is not a
// history entry, and no stream is open on it.
func editable(m Model) bool { return requestShown(m) && !m.viewingHistory() && !m.streaming() }

// focusedStop is the stop with the focus in the request pane, if a request
// is shown.
func focusedStop(m Model) (stop, bool) {
	e, ok := m.ed()
	if !ok {
		return stop{}, false
	}
	return e.at(), true
}

// canActivate reports whether enter does something on the focused stop:
// nothing on an empty table or in a history entry, and while a stream is
// open only the message can be edited.
func canActivate(m Model) bool {
	s, ok := focusedStop(m)
	switch {
	case ok && s.kind == stopTabs:
		return true
	case !ok || m.viewingHistory() || s.kind == stopEmpty:
		return false
	case m.streaming():
		return s.kind == stopText
	}
	return true
}

// onTabBar reports whether the focus is on the request pane's tab bar, where
// left and right change tab.
func onTabBar(m Model) bool {
	s, ok := focusedStop(m)
	return ok && s.kind == stopTabs
}

// offTabBar reports whether a request is shown with the focus elsewhere
// than on its tab bar: where the tabs are hinted by their keys of anywhere.
func offTabBar(m Model) bool { return requestShown(m) && !onTabBar(m) }

// onHeadLine reports whether the focus is on the first line of the request
// pane, where left and right move between its two stops.
func onHeadLine(m Model) bool {
	e, ok := m.ed()
	return ok && e.focus < headStops
}

// onFilePath reports whether the focus is on the path of a file, of a
// request that can be changed: the file of a file body, or the File cell of
// a multipart part. There enter browses for the file and i types its path.
func onFilePath(m Model) bool {
	e, ok := m.ed()
	if !ok || !editable(m) {
		return false
	}
	s := e.at()
	return s.what == wBodyFile || (s.kind == stopRow && s.what == wParts && e.col == 2)
}

// onTable reports whether the focus is on a table that can be changed: on
// one of its rows, or on the line an empty one shows.
func onTable(m Model) bool {
	e, ok := m.ed()
	if !ok || !editable(m) {
		return false
	}
	_, shown := e.shownTable()
	return shown
}

// onTableRow reports whether the focus is on a row of a table that can be
// changed.
func onTableRow(m Model) bool {
	s, ok := focusedStop(m)
	return ok && editable(m) && s.kind == stopRow
}

// canUndoRow reports whether a row deleted from a table of the tab shown
// can be put back.
func canUndoRow(m Model) bool {
	e, _ := m.ed()
	return editable(m) && e.undo != nil
}

// onMarkedRow reports whether the focus is on a row that can be switched
// on and off: the proto files and import paths cannot.
func onMarkedRow(m Model) bool {
	if !onTableRow(m) {
		return false
	}
	e, _ := m.ed()
	_, ok := gridOf(&e.work, e.at().what).(marks)
	return ok
}

// onText reports whether the focus is on the body's text or the gRPC
// message, which the external editor edits.
func onText(m Model) bool {
	s, ok := focusedStop(m)
	return ok && s.kind == stopText && !m.viewingHistory()
}

// canPick reports whether a gRPC method can be picked for the request
// shown.
func canPick(m Model) bool {
	e, _ := m.ed()
	return editable(m) && e.grpc()
}

// canTemplate reports whether the gRPC message can be replaced with a
// template: a method is chosen and is not being looked up already.
func canTemplate(m Model) bool {
	if !canPick(m) || m.tmpl.on {
		return false
	}
	e, _ := m.ed()
	return e.work.GRPC.Service != "" && e.work.GRPC.Method != ""
}

// canWrite reports whether the open stream takes messages: its method
// streams from the client, and its sending side was not closed.
func canWrite(m Model) bool {
	st := m.resp.stream
	return requestShown(m) && st.phase == streamOpen && st.kind != rpc.ServerStream && !st.closeAsked
}

// canSend reports whether ctrl+s would send the request shown: nothing is
// being sent, no stream is open or finishing, and it is not a history
// entry.
func canSend(m Model) bool {
	return editable(m) && !m.resp.sending && !m.resp.stream.recording
}

// sendHinted reports whether ctrl+s is hinted: in the request pane when it
// would send the request, and in every pane while a stream takes messages.
func sendHinted(m Model) bool { return canWrite(m) || (inRequestPane(m) && canSend(m)) }

// sendHint is what ctrl+s is hinted as.
func sendHint(m Model) string {
	if canWrite(m) {
		return "send message"
	}
	return "send"
}

// canCancel reports whether there is a send or an open stream to cancel.
func canCancel(m Model) bool { return m.resp.sending || m.resp.stream.phase == streamOpen }

// hasTabs reports whether the response has more than one tab to turn to.
func hasTabs(m Model) bool { return m.resp.answered() && len(m.resp.view.pages) > 1 }

// onRespTabs reports whether the focus is on the response's tabs. It is not
// once they are gone, whatever was left behind.
func onRespTabs(m Model) bool { return m.resp.onTabs && hasTabs(m) }

// offRespTabs reports whether the response has tabs with the focus
// elsewhere: where they are hinted by their keys of anywhere.
func offRespTabs(m Model) bool { return hasTabs(m) && !onRespTabs(m) }

// canPanOrTurn reports whether left and right do something in the response
// pane: change tab on the tabs, or scroll a cut line sideways.
func canPanOrTurn(m Model) bool { return onRespTabs(m) || canPan(m) }

// scrollsNow reports whether up and down scroll the response: it has more
// lines than the pane shows and the focus is not on its tabs.
func scrollsNow(m Model) bool { return canScroll(m) && !onRespTabs(m) }

// sideHint is what left and right are hinted as there.
func sideHint(m Model) string {
	if onRespTabs(m) {
		return "tabs"
	}
	return "sideways"
}

// canScroll reports whether the response's tab has more lines than the
// pane shows.
func canScroll(m Model) bool {
	r := m.resp
	switch {
	case r.stream.phase != streamNone && r.tab == 0:
		return r.stream.view.size() > r.stream.view.h
	case r.answered():
		return r.view.pages[r.tab].tall()
	}
	return false
}

// canCopy reports whether y has something to copy: the tab shown has text.
// It builds none of it. The keys that wrap and search the text are hinted
// by it too, and not on a tab that only says there is nothing to show.
func canCopy(m Model) bool {
	c := m.resp.onTab()
	return c.any && c.refused == ""
}

// canZoom reports whether z is hinted: there is a response, a failure or a
// stream to give the whole window to, or the pane has it already.
func canZoom(m Model) bool { return m.expanded || m.resp.shown || m.resp.stream.phase != streamNone }

// zoomHint is what z is hinted as.
func zoomHint(m Model) string {
	if m.expanded {
		return "restore"
	}
	return "expand"
}

// canPan reports whether the lines of the response's tab are cut and one
// of them is wider than the pane, so that left and right scroll it.
func canPan(m Model) bool {
	r := m.resp
	if !m.noWrap {
		return false
	}
	switch {
	case r.stream.phase != streamNone && r.tab == 0:
		return r.stream.view.pager.maxW > r.stream.view.pager.w
	case r.answered():
		return r.view.pages[r.tab].maxW > r.view.pages[r.tab].w
	}
	return false
}

// onSecret reports whether the focus is on a field that holds a secret,
// which v reveals and hides.
func onSecret(m Model) bool {
	s, ok := focusedStop(m)
	return ok && s.kind == stopField && secretFields[s.what]
}

// revealHint is what v is hinted as.
func revealHint(m Model) string {
	if e, _ := m.ed(); e.revealed {
		return "hide"
	}
	return "reveal"
}

// searchKept reports whether a search is kept, for n and N to step through.
func searchKept(m Model) bool { return m.resp.search.kept }

// hasLines reports whether the response has lines of text to wrap: a
// response, or a stream.
func hasLines(m Model) bool { return m.resp.answered() || m.resp.stream.phase != streamNone }

// wrapHint is what w is hinted as: it unwraps while lines are wrapped, and
// wraps them while they are cut.
func wrapHint(m Model) string {
	if m.noWrap {
		return "wrap"
	}
	return "unwrap"
}
