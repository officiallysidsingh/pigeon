package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// KeyBinding is one row of the key table: the keys, the pane they work in
// (anywhere, sidebar, request, response, or history: the sidebar while it
// shows the history), what they do, and how the footer hints them.
//
// A row with a Rank is hinted: the footer shows the row's first key, or
// HintKeys when the hint stands for more keys than that (as "[ ]" does for
// both tab keys), then Hint, or what HintIn returns when the wording depends
// on the context. Hints are shown in the order of their ranks, lowest
// first. When says in which contexts the row is hinted; nil means all of
// the pane's. It only filters the footer: help lists every row, but one
// with InHelp set, which it lists only where InHelp says, and a key works
// whatever When says. When the window is too narrow for every hint the
// highest ranks are left out first, except a row with Keep set.
type KeyBinding struct {
	Keys     []string
	Pane     string
	Action   string
	Hint     string
	HintKeys string
	Rank     int
	When     func(Model) bool
	HintIn   func(Model) string
	Keep     bool
	InHelp   func(Model) bool
}

// The pane names a KeyBinding uses.
const (
	paneAnywhere = "anywhere"
	paneSidebar  = "sidebar"
	paneRequest  = "request"
	paneResponse = "response"
	paneHistory  = "history"
	paneRunner   = "runner"
)

// The actions, as help shows them.
const (
	actNextPane    = "next pane"
	actPrevPane    = "previous pane"
	actQuit        = "quit"
	actHelp        = "toggle help"
	actUp          = "move the selection up"
	actDown        = "move the selection down"
	actCollapse    = "collapse, or go to the container"
	actExpand      = "expand"
	actEnter       = "open the request, or toggle a folder"
	actFilter      = "filter by name; esc clears"
	actClearFilter = "clear the filter kept with enter; the selection stays on the same item"
	actNew         = "new request (asks REST or gRPC, then the name)"
	actFolder      = "new folder; with nothing selected, new collection"
	actRename      = "rename"
	actCopy        = "duplicate"
	actMove        = "move (pick a destination folder)"
	actShiftDown   = "move the item down in the running order"
	actShiftUp     = "move the item up in the running order"
	actDelete      = "delete, after a confirmation naming the item"
	actRowUp       = "move to the row above; to the tab bar from the first row, and on to the first line"
	actRowDown     = "move to the row below; to the tab bar from the first line"
	actTabPrev     = "previous tab"
	actTabNext     = "next tab"
	actActivate    = "edit the field, pick the method, browse for a file, or change the setting"
	actType        = "type into the field, also where enter browses for a file; elsewhere as enter"
	actSpace       = "toggle the row or setting; pick the method"
	actLeft        = "left on the first line; previous tab on the tab bar; previous choice or cell"
	actRight       = "right on the first line; next tab on the tab bar; next choice or cell"
	actAddRow      = "add a row below and edit its name"
	actDelRow      = "delete the row"
	actUndoRow     = "put back the row just deleted"
	actSend        = "send the request, saving it first; on a stream, the message"
	actCancel      = "cancel the request being sent, or the stream"
	actScrollUp    = "scroll up; from the top, go to the tabs"
	actScrollDn    = "scroll down; from the tabs, back to the response"
	actPageUp      = "scroll up a page"
	actPageDown    = "scroll down a page"
	actTop         = "go to the top"
	actBottom      = "go to the end"
	actScrollL     = "scroll left; previous tab on the tabs"
	actScrollR     = "scroll right; next tab on the tabs"
	actRespPrev    = "previous response tab"
	actRespNext    = "next response tab"
	actRespOpen    = "back to the response from its tabs"
	actZoom        = "expand the response to the whole window, or restore it"
	actWrap        = "wrap long lines of the response, or cut them, for this session"
	actSearch      = "search the tab for text; enter keeps the search, esc clears it"
	actSearchNext  = "go to the next match of the search kept"
	actSearchPrev  = "go to the previous match of the search kept"
	actClearSearch = "clear the search kept; with none, stop looking up the method"
	actYank        = "copy what the tab shows"
	actSaveValue   = "save a captured value to the environment it was sent with (Tests tab)"
	actExternal    = "edit the body in your editor"
	actPick        = "pick a gRPC method"
	actTemplate    = "replace the gRPC message with a template"
	actCloseSend   = "close the sending side of the stream"
	actStopLookup  = "stop looking up the method"
	actEnvPicker   = "pick the environment"
	actReveal      = "reveal or hide the focused secret"
	actSettings    = "edit the settings of the collection or folder"
	actRun         = "run the collection or folder, or go back to the run going on"
	actHistory     = "show the history"
	actHistUp      = "select the newer entry"
	actHistDown    = "select the older entry"
	actHistFilter  = "filter by time, status, address or request name; esc clears"
	actHistBack    = "go back to the collections"
	actHistEsc     = "clear the filter kept with enter; with none, back to the collections"
	actFirst       = "select the first row"
	actLast        = "select the last row"
	actRowPageUp   = "move the selection up a page"
	actRowPageDown = "move the selection down a page"
	actHistFirst   = "select the first entry, the newest"
	actHistLast    = "select the last entry, the oldest"
	actHistPageUp  = "select the entry a page up"
	actHistPageDn  = "select the entry a page down"
	actHistView    = "view the entry: the request sent and what came back"
	actHistDelete  = "delete the entry, after a confirmation"
	actHistClear   = "delete all the history, after a confirmation"
	actHistReopen  = "reopen the entry: the request it was sent from when that is unchanged, or else a copy"
	actEntryReopen = "reopen the history entry shown, as o does in the history"
	actEntryBack   = "go back to the history from the entry shown"
	actRespReopen  = "reopen the history entry whose response is shown, as o does in the history"
	actRespBack    = "go back to the history from the response of an entry"
	actRunUp       = "select the result above"
	actRunDown     = "select the result below"
	actRunPageUp   = "select the result a page up"
	actRunPageDown = "select the result a page down"
	actRunFirst    = "select the first result"
	actRunLast     = "select the newest result, and follow the run again"
	actRunOpen     = "open the result: the request sent and what came back; H comes back here"
	actRunFailures = "show only what failed, or everything"
	actRunStop     = "stop the run; its results stay"
	actRunAgain    = "run again with the same choices, once the run has ended"
	actRunClose    = "close the results; while the run goes on, stop it, after a confirmation"
)

// Keys is every key the interface responds to outside a prompt. The footer
// and the help overlay are generated from it, and a key does something only
// if it is listed here. The ranks put the keys of a call that is running
// first (10 to 12), then clearing a kept filter (15), then what the pane is
// for (20 to 54), then the keys that work in every pane (60 to 63), then
// what is used least (70 and over).
var Keys = []KeyBinding{
	{Keys: []string{"tab"}, Pane: paneAnywhere, Action: actNextPane, Hint: "pane", Rank: 60, When: canLeavePane},
	{Keys: []string{"shift+tab"}, Pane: paneAnywhere, Action: actPrevPane},
	{Keys: []string{"q", "ctrl+c"}, Pane: paneAnywhere, Action: actQuit, Hint: "quit", Rank: 63, Keep: true},
	{Keys: []string{"?"}, Pane: paneAnywhere, Action: actHelp, Hint: "help", Rank: 62, Keep: true},
	{Keys: []string{"ctrl+s"}, Pane: paneAnywhere, Action: actSend, Hint: "send", Rank: 10, When: sendHinted, HintIn: sendHint},
	{Keys: []string{"ctrl+x"}, Pane: paneAnywhere, Action: actCancel, Hint: "cancel", Rank: 12, When: canCancel},
	{Keys: []string{"ctrl+d"}, Pane: paneAnywhere, Action: actCloseSend, Hint: "done sending", Rank: 11, When: canWrite},
	{Keys: []string{"esc"}, Pane: paneAnywhere, Action: actStopLookup},
	{Keys: []string{"ctrl+e"}, Pane: paneAnywhere, Action: actEnvPicker, Hint: "env", Rank: 61, When: inRequestPane},
	{Keys: []string{"up", "k"}, Pane: paneSidebar, Action: actUp},
	{Keys: []string{"down", "j"}, Pane: paneSidebar, Action: actDown},
	{Keys: []string{"g", "home"}, Pane: paneSidebar, Action: actFirst},
	{Keys: []string{"G", "end"}, Pane: paneSidebar, Action: actLast},
	{Keys: []string{"pgup"}, Pane: paneSidebar, Action: actRowPageUp},
	{Keys: []string{"pgdown"}, Pane: paneSidebar, Action: actRowPageDown},
	{Keys: []string{"left", "h"}, Pane: paneSidebar, Action: actCollapse},
	{Keys: []string{"right", "l"}, Pane: paneSidebar, Action: actExpand},
	{Keys: []string{"enter"}, Pane: paneSidebar, Action: actEnter, Hint: "open", Rank: 20, When: canOpen, HintIn: openHint},
	{Keys: []string{"/"}, Pane: paneSidebar, Action: actFilter, Hint: "filter", Rank: 23, When: treeShown},
	{Keys: []string{"esc"}, Pane: paneSidebar, Action: actClearFilter, Hint: "clear filter", Rank: 15, When: filterKept},
	{Keys: []string{"n"}, Pane: paneSidebar, Action: actNew, Hint: "new", Rank: 21, When: onItem},
	{Keys: []string{"N"}, Pane: paneSidebar, Action: actFolder, Hint: "new folder", Rank: 22, HintIn: newFolderHint},
	{Keys: []string{"r"}, Pane: paneSidebar, Action: actRename, Hint: "rename", Rank: 70, When: onItem},
	{Keys: []string{"c"}, Pane: paneSidebar, Action: actCopy, Hint: "duplicate", Rank: 71, When: onRequest},
	{Keys: []string{"m"}, Pane: paneSidebar, Action: actMove, Hint: "move", Rank: 72, When: onMovable},
	{Keys: []string{"J", "shift+down"}, Pane: paneSidebar, Action: actShiftDown, Hint: "reorder", HintKeys: "J/K", Rank: 74, When: canReorder},
	{Keys: []string{"K", "shift+up"}, Pane: paneSidebar, Action: actShiftUp},
	{Keys: []string{"d"}, Pane: paneSidebar, Action: actDelete, Hint: "delete", Rank: 73, When: onItem},
	{Keys: []string{"e"}, Pane: paneSidebar, Action: actSettings, Hint: "settings", Rank: 25, When: onContainer},
	{Keys: []string{"R"}, Pane: paneSidebar, Action: actRun, Hint: "run", Rank: 26, When: onContainer},
	{Keys: []string{"H"}, Pane: paneSidebar, Action: actHistory, Hint: "history", Rank: 24, When: treeShown},
	{Keys: []string{"up", "k"}, Pane: paneHistory, Action: actHistUp},
	{Keys: []string{"down", "j"}, Pane: paneHistory, Action: actHistDown},
	{Keys: []string{"g", "home"}, Pane: paneHistory, Action: actHistFirst},
	{Keys: []string{"G", "end"}, Pane: paneHistory, Action: actHistLast},
	{Keys: []string{"pgup"}, Pane: paneHistory, Action: actHistPageUp},
	{Keys: []string{"pgdown"}, Pane: paneHistory, Action: actHistPageDn},
	{Keys: []string{"enter"}, Pane: paneHistory, Action: actHistView, Hint: "view", Rank: 20, When: onEntry},
	{Keys: []string{"o"}, Pane: paneHistory, Action: actHistReopen, Hint: "reopen", Rank: 21, When: onEntry},
	{Keys: []string{"d"}, Pane: paneHistory, Action: actHistDelete, Hint: "delete", Rank: 73, When: onEntry},
	{Keys: []string{"D"}, Pane: paneHistory, Action: actHistClear, Hint: "clear", Rank: 74},
	{Keys: []string{"/"}, Pane: paneHistory, Action: actHistFilter, Hint: "filter", Rank: 23},
	{Keys: []string{"H"}, Pane: paneHistory, Action: actHistBack, Hint: "back", Rank: 24},
	{Keys: []string{"esc"}, Pane: paneHistory, Action: actHistEsc, Hint: "clear filter", Rank: 15, When: histFilterKept},
	{Keys: []string{"up", "k"}, Pane: paneRequest, Action: actRowUp},
	{Keys: []string{"down", "j"}, Pane: paneRequest, Action: actRowDown},
	{Keys: []string{"["}, Pane: paneRequest, Action: actTabPrev},
	{Keys: []string{"]"}, Pane: paneRequest, Action: actTabNext, Hint: "tabs", HintKeys: "[ ]", Rank: 50, When: offTabBar},
	{Keys: []string{"enter"}, Pane: paneRequest, Action: actActivate, Hint: "edit", Rank: 20, When: canActivate, HintIn: activateHint},
	{Keys: []string{"i"}, Pane: paneRequest, Action: actType, Hint: "type", Rank: 21, When: onFilePath},
	{Keys: []string{"space"}, Pane: paneRequest, Action: actSpace, Hint: "on/off", Rank: 32, When: onMarkedRow},
	{Keys: []string{"left"}, Pane: paneRequest, Action: actLeft, Hint: "move", HintKeys: "←/→", Rank: 50, When: onHeadLine},
	{Keys: []string{"right"}, Pane: paneRequest, Action: actRight, Hint: "tabs", HintKeys: "←/→", Rank: 50, When: onTabBar},
	{Keys: []string{"a"}, Pane: paneRequest, Action: actAddRow, Hint: "add", Rank: 30, When: onTable},
	{Keys: []string{"x"}, Pane: paneRequest, Action: actDelRow, Hint: "remove", Rank: 31, When: onTableRow},
	{Keys: []string{"u"}, Pane: paneRequest, Action: actUndoRow, Hint: "undo", Rank: 33, When: canUndoRow},
	{Keys: []string{"ctrl+o"}, Pane: paneRequest, Action: actExternal, Hint: "editor", Rank: 70, When: onText},
	{Keys: []string{"ctrl+p"}, Pane: paneRequest, Action: actPick, Hint: "method", Rank: 40, When: canPick},
	{Keys: []string{"ctrl+g"}, Pane: paneRequest, Action: actTemplate, Hint: "template", Rank: 41, When: canTemplate},
	{Keys: []string{"v"}, Pane: paneRequest, Action: actReveal, Hint: "reveal", Rank: 34, When: onSecret, HintIn: revealHint},
	{Keys: []string{"o"}, Pane: paneRequest, Action: actEntryReopen, Hint: "reopen", Rank: 21,
		When: Model.viewingHistory, InHelp: Model.viewingHistory},
	{Keys: []string{"H"}, Pane: paneRequest, Action: actEntryBack, Hint: "back", Rank: 24,
		When: Model.viewingHistory, InHelp: Model.viewingHistory},
	{Keys: []string{"up", "k"}, Pane: paneResponse, Action: actScrollUp},
	{Keys: []string{"down", "j"}, Pane: paneResponse, Action: actScrollDn, Hint: "scroll", HintKeys: "↑/↓", Rank: 51, When: scrollsNow},
	{Keys: []string{"pgup"}, Pane: paneResponse, Action: actPageUp},
	{Keys: []string{"pgdown"}, Pane: paneResponse, Action: actPageDown},
	{Keys: []string{"home", "g"}, Pane: paneResponse, Action: actTop},
	{Keys: []string{"end", "G"}, Pane: paneResponse, Action: actBottom, Hint: "top/end", HintKeys: "g/G", Rank: 52, When: canScroll},
	{Keys: []string{"left"}, Pane: paneResponse, Action: actScrollL},
	{Keys: []string{"right"}, Pane: paneResponse, Action: actScrollR, Hint: "sideways", HintKeys: "←/→", Rank: 52, When: canPanOrTurn, HintIn: sideHint},
	{Keys: []string{"["}, Pane: paneResponse, Action: actRespPrev},
	{Keys: []string{"]"}, Pane: paneResponse, Action: actRespNext, Hint: "tabs", HintKeys: "[ ]", Rank: 50, When: offRespTabs},
	{Keys: []string{"enter"}, Pane: paneResponse, Action: actRespOpen, Hint: "open", Rank: 20, When: onRespTabs},
	{Keys: []string{"z"}, Pane: paneResponse, Action: actZoom, Hint: "expand", Rank: 53, When: canZoom, HintIn: zoomHint},
	{Keys: []string{"esc"}, Pane: paneResponse, Action: actClearSearch, Hint: "clear search", Rank: 15, When: searchKept},
	{Keys: []string{"n"}, Pane: paneResponse, Action: actSearchNext, Hint: "next/prev", HintKeys: "n/N", Rank: 16, When: searchKept},
	{Keys: []string{"N"}, Pane: paneResponse, Action: actSearchPrev},
	{Keys: []string{"/"}, Pane: paneResponse, Action: actSearch, Hint: "search", Rank: 54, When: canCopy},
	{Keys: []string{"w"}, Pane: paneResponse, Action: actWrap, Hint: "wrap", Rank: 53, When: canCopy, HintIn: wrapHint},
	{Keys: []string{"y"}, Pane: paneResponse, Action: actYank, Hint: "copy", Rank: 54, When: canCopy},
	{Keys: []string{"s"}, Pane: paneResponse, Action: actSaveValue, Hint: "save", Rank: 22, When: canSaveValue},
	{Keys: []string{"o"}, Pane: paneResponse, Action: actRespReopen, Hint: "reopen", Rank: 21,
		When: Model.viewingHistory, InHelp: Model.viewingHistory},
	{Keys: []string{"H"}, Pane: paneResponse, Action: actRespBack, Hint: "back", Rank: 24,
		When: Model.viewingHistory, InHelp: Model.viewingHistory},
	{Keys: []string{"up", "k"}, Pane: paneRunner, Action: actRunUp},
	{Keys: []string{"down", "j"}, Pane: paneRunner, Action: actRunDown},
	{Keys: []string{"pgup"}, Pane: paneRunner, Action: actRunPageUp},
	{Keys: []string{"pgdown"}, Pane: paneRunner, Action: actRunPageDown},
	{Keys: []string{"g", "home"}, Pane: paneRunner, Action: actRunFirst},
	{Keys: []string{"G", "end"}, Pane: paneRunner, Action: actRunLast},
	{Keys: []string{"enter"}, Pane: paneRunner, Action: actRunOpen, Hint: "open", Rank: 20, When: runShows},
	{Keys: []string{"f"}, Pane: paneRunner, Action: actRunFailures, Hint: "failures", Rank: 30, HintIn: failuresHint},
	{Keys: []string{"ctrl+x"}, Pane: paneRunner, Action: actRunStop, Hint: "stop", Rank: 10, When: canStop},
	{Keys: []string{"r"}, Pane: paneRunner, Action: actRunAgain, Hint: "again", Rank: 31, When: canRunAgain},
	{Keys: []string{"esc", "q"}, Pane: paneRunner, Action: actRunClose, Hint: "close", Rank: 40, Keep: true},
}

// handler carries out an action.
type handler func(Model) (Model, tea.Cmd)

// actions maps every action in Keys to its handler.
var actions = map[string]handler{
	actNextPane:    func(m Model) (Model, tea.Cmd) { return m.cycle(1), nil },
	actPrevPane:    func(m Model) (Model, tea.Cmd) { return m.cycle(paneCount - 1), nil },
	actQuit:        Model.quit,
	actHelp:        Model.openHelp,
	actUp:          func(m Model) (Model, tea.Cmd) { return m.moveBy(-1), nil },
	actDown:        func(m Model) (Model, tea.Cmd) { return m.moveBy(1), nil },
	actCollapse:    func(m Model) (Model, tea.Cmd) { return m.collapse(), nil },
	actExpand:      func(m Model) (Model, tea.Cmd) { return m.expand(), nil },
	actEnter:       Model.enter,
	actFilter:      Model.startFilter,
	actClearFilter: Model.clearFilter,
	actNew:         Model.newRequest,
	actFolder:      Model.newFolder,
	actRename:      Model.rename,
	actCopy:        Model.duplicate,
	actMove:        Model.move,
	actDelete:      Model.remove,
	actShiftDown:   func(m Model) (Model, tea.Cmd) { return m.reorder(1) },
	actShiftUp:     func(m Model) (Model, tea.Cmd) { return m.reorder(-1) },
	actRowUp:       func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.move(-1) }) },
	actRowDown:     func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.move(1) }) },
	actTabPrev:     func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.turn(-1) }) },
	actTabNext:     func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.turn(1) }) },
	actActivate:    Model.activate,
	actType:        Model.typePath,
	actSpace:       Model.space,
	actLeft:        func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.side(-1) }) },
	actRight:       func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.side(1) }) },
	actAddRow:      Model.addRow,
	actDelRow:      Model.removeRow,
	actUndoRow:     Model.undoRow,
	actSend:        Model.send,
	actCancel:      Model.cancelSend,
	actScrollUp:    Model.respUp,
	actScrollDn:    Model.respDown,
	actRespOpen:    Model.respOpen,
	actPageUp:      scrolling("pgup"),
	actPageDown:    scrolling("pgdown"),
	actTop:         scrolling("top"),
	actBottom:      scrolling("bottom"),
	actScrollL:     func(m Model) (Model, tea.Cmd) { return m.respSide(-1) },
	actScrollR:     func(m Model) (Model, tea.Cmd) { return m.respSide(1) },
	actRespPrev:    func(m Model) (Model, tea.Cmd) { return m.turnTab(-1) },
	actRespNext:    func(m Model) (Model, tea.Cmd) { return m.turnTab(1) },
	actZoom:        func(m Model) (Model, tea.Cmd) { return m.toggleExpanded(), nil },
	actSearch:      Model.startSearch,
	actSearchNext:  func(m Model) (Model, tea.Cmd) { return m.stepSearch(1) },
	actSearchPrev:  func(m Model) (Model, tea.Cmd) { return m.stepSearch(-1) },
	actClearSearch: Model.escResponse,
	actWrap:        func(m Model) (Model, tea.Cmd) { m.noWrap = !m.noWrap; return m, nil },
	actYank:        Model.copyTab,
	actSaveValue:   Model.saveValue,
	actExternal:    Model.openEditor,
	actPick:        Model.pick,
	actTemplate:    Model.template,
	actCloseSend:   Model.closeSend,
	actStopLookup:  Model.stopLookup,
	actEnvPicker:   Model.pickEnv,
	actReveal:      Model.revealSecret,
	actSettings:    Model.openSettings,
	actRun:         Model.openRun,
	actHistory:     Model.showHistory,
	actHistUp:      func(m Model) (Model, tea.Cmd) { return m.histMove(-1) },
	actHistDown:    func(m Model) (Model, tea.Cmd) { return m.histMove(1) },
	actHistFilter:  Model.startHistFilter,
	actHistBack:    Model.hideHistory,
	actHistEsc:     Model.clearHistFilter,
	actFirst:       func(m Model) (Model, tea.Cmd) { return m.moveTo(0), nil },
	actLast:        func(m Model) (Model, tea.Cmd) { return m.moveTo(len(m.rows) - 1), nil },
	actRowPageUp:   func(m Model) (Model, tea.Cmd) { return m.moveTo(m.cursor - m.listHeight()), nil },
	actRowPageDown: func(m Model) (Model, tea.Cmd) { return m.moveTo(m.cursor + m.listHeight()), nil },
	actHistFirst:   func(m Model) (Model, tea.Cmd) { return m.histMove(-len(m.hist.entries)) },
	actHistLast:    func(m Model) (Model, tea.Cmd) { return m.histMove(len(m.hist.entries)) },
	actHistPageUp:  func(m Model) (Model, tea.Cmd) { return m.histMove(-m.historyHeight()) },
	actHistPageDn:  func(m Model) (Model, tea.Cmd) { return m.histMove(m.historyHeight()) },
	actHistView:    Model.viewEntry,
	actHistReopen:  Model.reopen,
	actHistDelete:  Model.askHistDelete,
	actHistClear:   Model.askHistClear,
	actEntryReopen: Model.reopenShown,
	actEntryBack:   Model.backToHistory,
	actRespReopen:  Model.reopenShown,
	actRespBack:    Model.backToHistory,
	actRunUp:       runMove(func(Model) int { return -1 }),
	actRunDown:     runMove(func(Model) int { return 1 }),
	actRunPageUp:   runMove(func(m Model) int { return -m.runHeight() }),
	actRunPageDown: runMove(Model.runHeight),
	actRunFirst:    runMove(func(m Model) int { return -len(m.run.shown) }),
	actRunLast:     Model.followRun,
	actRunOpen:     Model.openResult,
	actRunFailures: Model.toggleRunFailures,
	actRunStop:     Model.stopRun,
	actRunAgain:    Model.runAgain,
	actRunClose:    Model.closeRun,
}

// scrolling is the handler that scrolls the response as how says.
func scrolling(how string) handler {
	return func(m Model) (Model, tea.Cmd) { return m.scrollResponse(how), nil }
}

// paneName is the name Keys uses for p.
func paneName(p Pane) string {
	return [...]string{paneSidebar, paneRequest, paneResponse, paneHistory, paneRunner}[p]
}

// applies reports whether b works while p has focus. The results of a run
// fill the window: of the keys that work anywhere only help's does there,
// since the others work on the panes below.
func applies(b KeyBinding, p Pane) bool {
	return b.Pane == paneName(p) || (b.Pane == paneAnywhere && (p != PaneRunner || b.Action == actHelp))
}

// bindingsFor lists the rows of Keys that work in p: the pane's own first,
// then those that work anywhere.
func bindingsFor(p Pane) []KeyBinding {
	var own, common []KeyBinding
	for _, b := range Keys {
		switch {
		case b.Pane == paneName(p):
			own = append(own, b)
		case applies(b, p):
			common = append(common, b)
		}
	}
	return append(own, common...)
}

// changes are the actions that change the workspace, or open a dialog
// that does. Only one change runs at a time.
var changes = map[string]bool{actNew: true, actFolder: true, actRename: true, actCopy: true, actMove: true, actDelete: true,
	actShiftDown: true, actShiftUp: true, actSend: true, actHistReopen: true, actEntryReopen: true, actRespReopen: true, actSaveValue: true,
	actRunAgain: true}

// lookup finds the action key k does while p has focus: the pane's own
// row for it, or else the row that works anywhere.
func lookup(p Pane, k string) (string, bool) {
	for _, b := range bindingsFor(p) {
		if slices.Contains(b.Keys, k) {
			return b.Action, true
		}
	}
	return "", false
}

// HintSet is what the footer shows while a prompt or overlay has the keys.
type HintSet struct {
	Context string
	Hints   []string
}

// DialogHints lists, for the filter, each prompt and the help overlay, the
// keys that work there. The footer shows them instead of the pane's keys.
// The filter and the name prompts also take the editing keys of FieldKeys.
var DialogHints = []HintSet{
	{Context: "filter", Hints: []string{"type to filter", "enter keep", "esc clear"}},
	{Context: "search", Hints: []string{"type to search", "enter keep", "esc clear"}},
	{Context: "name", Hints: []string{"enter confirm", "esc cancel"}},
	{Context: "new-name", Hints: []string{"enter create", "esc cancel"}},
	{Context: "kind", Hints: []string{"←/→ or r/g choose", "enter confirm", "esc cancel"}},
	{Context: "move", Hints: []string{"↑/↓ choose", "enter move", "esc cancel"}},
	{Context: "delete", Hints: []string{"y delete", "n cancel"}},
	{Context: "save-value", Hints: []string{"y save", "n cancel"}},
	{Context: "delete-all", Hints: []string{"Y delete everything", "n cancel"}},
	{Context: "clear-history", Hints: []string{"Y delete everything", "n cancel"}},
	{Context: "help", Hints: []string{"↑/↓ scroll", "esc, q or ? close"}},
	{Context: "edit", Hints: []string{"enter done", "esc cancel", "ctrl+s send"}},
	{Context: "cell", Hints: []string{"enter done", "tab next", "esc cancel", "ctrl+s send"}},
	{Context: "text", Hints: []string{"esc done", "ctrl+s send", "ctrl+o editor"}},
	{Context: "stream-text", Hints: []string{"esc done", "ctrl+s send message", "ctrl+d done sending", "ctrl+x cancel",
		"ctrl+o editor"}},
	{Context: "busy-text", Hints: []string{"esc done", "ctrl+x cancel", "ctrl+o editor"}},
	{Context: "quit", Hints: []string{"y quit", "n stay"}},
	{Context: "discard", Hints: []string{"y discard", "n cancel"}},
	{Context: "unsaved", Hints: []string{"s save", "d discard", "esc cancel"}},
	{Context: "picker", Hints: []string{"type to filter", "↑/↓ choose", "enter pick", "ctrl+r rediscover", "esc close"}},
	{Context: "picker-busy", Hints: []string{"esc close"}},
	{Context: "picker-failed", Hints: []string{"ctrl+r retry", "esc close"}},
	{Context: "picker-no-target", Hints: []string{"esc close"}},
	{Context: "method", Hints: []string{"↑/↓ choose", "enter pick", "esc close"}},
	{Context: "cell-list", Hints: []string{"↑/↓ choose", "enter pick", "esc close"}},
	{Context: "value-list", Hints: []string{"↑/↓ choose", "enter save", "esc close"}},
	{Context: "browser", Hints: []string{"↑/↓ move", "enter open", "← parent", "H hidden", "esc close"}},
	{Context: "browser-busy", Hints: []string{"esc close"}},
	{Context: "browser-failed", Hints: []string{"← parent", "esc close"}},
	{Context: "browser-empty", Hints: []string{"H hidden", "← parent", "esc close"}},
	{Context: "template", Hints: []string{"y replace", "n keep"}},
	{Context: "stop-run", Hints: []string{"y stop", "n go on"}},
	{Context: "leave", Hints: []string{"y cancel", "n stay"}},
	{Context: "env-picker", Hints: []string{"type to filter", "↑/↓ choose", "enter select", "ctrl+n new", "ctrl+t edit",
		"ctrl+d delete", "esc close"}},
	{Context: "env-picker-busy", Hints: []string{"esc close"}},
	{Context: "env-editor", Hints: []string{"↑/↓ move", "enter edit", "a add", "x remove", "s secret", "v reveal",
		"ctrl+s save", "esc close"}},
	{Context: "env-edit", Hints: []string{"enter done", "esc cancel", "ctrl+s save"}},
	{Context: "env-cell", Hints: []string{"enter done", "tab next", "esc cancel", "ctrl+s save"}},
	{Context: "settings-description", Hints: []string{"↑/↓ move", "enter edit", "ctrl+o editor", "ctrl+s save", "esc close"}},
	{Context: "settings-type", Hints: []string{"↑/↓ move", "←/→ choose", "ctrl+s save", "esc close"}},
	{Context: "settings-field", Hints: []string{"↑/↓ move", "enter edit", "ctrl+s save", "esc close"}},
	{Context: "settings-secret", Hints: []string{"↑/↓ move", "enter edit", "v reveal", "ctrl+s save", "esc close"}},
	{Context: "settings-variable", Hints: []string{"↑/↓ move", "enter edit", "a add", "x remove", "s secret", "v reveal",
		"ctrl+s save", "esc close"}},
	{Context: "settings-no-variables", Hints: []string{"↑/↓ move", "a add", "ctrl+s save", "esc close"}},
	{Context: "settings-edit", Hints: []string{"enter done", "esc cancel", "ctrl+s save"}},
	{Context: "settings-cell", Hints: []string{"enter done", "tab next", "esc cancel", "ctrl+s save"}},
	{Context: "settings-text", Hints: []string{"esc done", "ctrl+o editor", "ctrl+s save"}},
	{Context: "run", Hints: []string{"↑/↓ move", "←/→ change", "ctrl+s run", "esc cancel"}},
	{Context: "run-field", Hints: []string{"↑/↓ move", "enter edit", "ctrl+s run", "esc cancel"}},
	{Context: "run-file", Hints: []string{"↑/↓ move", "enter browse", "x clear", "ctrl+s run", "esc cancel"}},
	{Context: "run-no-file", Hints: []string{"↑/↓ move", "enter browse", "ctrl+s run", "esc cancel"}},
	{Context: "run-edit", Hints: []string{"enter done", "esc undo", "ctrl+s run"}},
	{Context: "run-busy", Hints: []string{"esc cancel"}},
	{Context: "settings-busy", Hints: []string{"esc close"}},
}

// CellKeys are the keys of a table cell being edited beyond those of
// FieldKeys: of a request's tables, and of the variables of an environment
// or a collection. They move the editing from cell to cell.
var CellKeys = []FieldKey{
	{Keys: []string{"tab"}, Action: "keep the text and edit the next cell that holds text; after the last cell of the last row, " +
		"add a row and edit it, unless nothing was typed in that row", Hint: "next"},
	{Keys: []string{"shift+tab"}, Action: "keep the text and edit the cell before that holds text", Hint: "back"},
}

// cellSteps is which way each key of CellKeys goes: on a cell, or back one.
var cellSteps = map[string]int{"tab": 1, "shift+tab": -1}

// dialogHints is the hints DialogHints lists for context.
func dialogHints(context string) []string {
	for _, h := range DialogHints {
		if h.Context == context {
			return h.Hints
		}
	}
	return nil
}

// fieldHint is k as help shows it: its keys, then its hint.
func fieldHint(k FieldKey) string { return strings.Join(k.Keys, "/") + " " + k.Hint }

// keyFor is the key that does action, as Keys writes it: the first key of
// the action's row. Text that names a key outside the footer is built from
// it, so that it follows the table.
func keyFor(action string) string {
	for _, b := range Keys {
		if b.Action == action {
			return b.Keys[0]
		}
	}
	return ""
}
