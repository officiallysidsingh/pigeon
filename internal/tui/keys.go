package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// KeyBinding is one row of the key table: the keys, the pane they work in
// (anywhere, sidebar, request or response), what they do, and the short
// hint the footer shows for them (empty to leave them out of the footer).
type KeyBinding struct {
	Keys   []string
	Pane   string
	Action string
	Hint   string
}

// The pane names a KeyBinding uses.
const (
	paneAnywhere = "anywhere"
	paneSidebar  = "sidebar"
	paneRequest  = "request"
	paneResponse = "response"
)

// The actions, as help shows them.
const (
	actNextPane   = "next pane"
	actPrevPane   = "previous pane"
	actQuit       = "quit"
	actHelp       = "toggle help"
	actUp         = "move the selection up"
	actDown       = "move the selection down"
	actCollapse   = "collapse, or go to the container"
	actExpand     = "expand"
	actEnter      = "open the request, or toggle a folder"
	actFilter     = "filter by name; esc clears"
	actNew        = "new request (asks REST or gRPC, then the name)"
	actFolder     = "new folder; with nothing selected, new collection"
	actRename     = "rename"
	actCopy       = "duplicate"
	actMove       = "move (pick a destination folder)"
	actDelete     = "delete, after a confirmation naming the item"
	actRowUp      = "move to the row above"
	actRowDown    = "move to the row below"
	actTabPrev    = "previous tab"
	actTabNext    = "next tab"
	actActivate   = "edit the field, or change the setting"
	actSpace      = "toggle the row or setting"
	actLeft       = "previous method or choice; the cell to the left"
	actRight      = "next method or choice; the cell to the right"
	actAddRow     = "add a row below"
	actDelRow     = "delete the row"
	actSend       = "send the request, saving it first; on a stream, the message"
	actCancel     = "cancel the request being sent, or the stream"
	actScrollUp   = "scroll up"
	actScrollDn   = "scroll down"
	actPageUp     = "scroll up a page"
	actPageDown   = "scroll down a page"
	actTop        = "go to the top"
	actBottom     = "go to the end"
	actScrollL    = "scroll left"
	actScrollR    = "scroll right"
	actRespPrev   = "previous response tab"
	actRespNext   = "next response tab"
	actZoom       = "expand the response to the whole window, or restore it"
	actYank       = "copy the body, or the gRPC message"
	actExternal   = "edit the body in $EDITOR"
	actPick       = "pick a gRPC method"
	actTemplate   = "replace the gRPC message with a template"
	actCloseSend  = "close the sending side of the stream"
	actStopLookup = "stop looking up the method"
	actEnvPicker  = "pick the environment"
)

// Keys is every key the interface responds to outside a prompt. The footer
// and the help overlay are generated from it, and a key does something only
// if it is listed here.
var Keys = []KeyBinding{
	{Keys: []string{"tab"}, Pane: paneAnywhere, Action: actNextPane, Hint: "pane"},
	{Keys: []string{"shift+tab"}, Pane: paneAnywhere, Action: actPrevPane},
	{Keys: []string{"q", "ctrl+c"}, Pane: paneAnywhere, Action: actQuit, Hint: "quit"},
	{Keys: []string{"?"}, Pane: paneAnywhere, Action: actHelp, Hint: "help"},
	{Keys: []string{"ctrl+s"}, Pane: paneAnywhere, Action: actSend, Hint: "send"},
	{Keys: []string{"ctrl+x"}, Pane: paneAnywhere, Action: actCancel},
	{Keys: []string{"ctrl+d"}, Pane: paneAnywhere, Action: actCloseSend},
	{Keys: []string{"esc"}, Pane: paneAnywhere, Action: actStopLookup},
	{Keys: []string{"ctrl+e"}, Pane: paneAnywhere, Action: actEnvPicker},
	{Keys: []string{"up", "k"}, Pane: paneSidebar, Action: actUp},
	{Keys: []string{"down", "j"}, Pane: paneSidebar, Action: actDown},
	{Keys: []string{"left", "h"}, Pane: paneSidebar, Action: actCollapse},
	{Keys: []string{"right", "l"}, Pane: paneSidebar, Action: actExpand},
	{Keys: []string{"enter"}, Pane: paneSidebar, Action: actEnter, Hint: "open"},
	{Keys: []string{"/"}, Pane: paneSidebar, Action: actFilter, Hint: "filter"},
	{Keys: []string{"n"}, Pane: paneSidebar, Action: actNew, Hint: "new"},
	{Keys: []string{"N"}, Pane: paneSidebar, Action: actFolder, Hint: "folder"},
	{Keys: []string{"r"}, Pane: paneSidebar, Action: actRename, Hint: "rename"},
	{Keys: []string{"c"}, Pane: paneSidebar, Action: actCopy, Hint: "copy"},
	{Keys: []string{"m"}, Pane: paneSidebar, Action: actMove, Hint: "move"},
	{Keys: []string{"d"}, Pane: paneSidebar, Action: actDelete, Hint: "delete"},
	{Keys: []string{"up", "k"}, Pane: paneRequest, Action: actRowUp},
	{Keys: []string{"down", "j"}, Pane: paneRequest, Action: actRowDown},
	{Keys: []string{"["}, Pane: paneRequest, Action: actTabPrev},
	{Keys: []string{"]"}, Pane: paneRequest, Action: actTabNext, Hint: "tab"},
	{Keys: []string{"enter", "i"}, Pane: paneRequest, Action: actActivate, Hint: "edit"},
	{Keys: []string{"space"}, Pane: paneRequest, Action: actSpace},
	{Keys: []string{"left"}, Pane: paneRequest, Action: actLeft},
	{Keys: []string{"right"}, Pane: paneRequest, Action: actRight},
	{Keys: []string{"a"}, Pane: paneRequest, Action: actAddRow, Hint: "add"},
	{Keys: []string{"x"}, Pane: paneRequest, Action: actDelRow, Hint: "remove"},
	{Keys: []string{"ctrl+o"}, Pane: paneRequest, Action: actExternal, Hint: "editor"},
	{Keys: []string{"ctrl+p"}, Pane: paneRequest, Action: actPick, Hint: "method"},
	{Keys: []string{"ctrl+g"}, Pane: paneRequest, Action: actTemplate, Hint: "template"},
	{Keys: []string{"up", "k"}, Pane: paneResponse, Action: actScrollUp},
	{Keys: []string{"down", "j"}, Pane: paneResponse, Action: actScrollDn},
	{Keys: []string{"pgup"}, Pane: paneResponse, Action: actPageUp},
	{Keys: []string{"pgdown"}, Pane: paneResponse, Action: actPageDown},
	{Keys: []string{"home", "g"}, Pane: paneResponse, Action: actTop},
	{Keys: []string{"end", "G"}, Pane: paneResponse, Action: actBottom},
	{Keys: []string{"left"}, Pane: paneResponse, Action: actScrollL},
	{Keys: []string{"right"}, Pane: paneResponse, Action: actScrollR},
	{Keys: []string{"["}, Pane: paneResponse, Action: actRespPrev},
	{Keys: []string{"]"}, Pane: paneResponse, Action: actRespNext, Hint: "tab"},
	{Keys: []string{"z"}, Pane: paneResponse, Action: actZoom, Hint: "expand"},
	{Keys: []string{"y"}, Pane: paneResponse, Action: actYank, Hint: "copy"},
}

// handler carries out an action.
type handler func(Model) (Model, tea.Cmd)

// actions maps every action in Keys to its handler.
var actions = map[string]handler{
	actNextPane:   func(m Model) (Model, tea.Cmd) { return m.cycle(1), nil },
	actPrevPane:   func(m Model) (Model, tea.Cmd) { return m.cycle(paneCount - 1), nil },
	actQuit:       Model.quit,
	actHelp:       func(m Model) (Model, tea.Cmd) { m.help = true; return m, nil },
	actUp:         func(m Model) (Model, tea.Cmd) { return m.moveBy(-1), nil },
	actDown:       func(m Model) (Model, tea.Cmd) { return m.moveBy(1), nil },
	actCollapse:   func(m Model) (Model, tea.Cmd) { return m.collapse(), nil },
	actExpand:     func(m Model) (Model, tea.Cmd) { return m.expand(), nil },
	actEnter:      Model.enter,
	actFilter:     Model.startFilter,
	actNew:        Model.newRequest,
	actFolder:     Model.newFolder,
	actRename:     Model.rename,
	actCopy:       Model.duplicate,
	actMove:       Model.move,
	actDelete:     Model.remove,
	actRowUp:      func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.move(-1) }) },
	actRowDown:    func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.move(1) }) },
	actTabPrev:    func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.turn(-1) }) },
	actTabNext:    func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.turn(1) }) },
	actActivate:   Model.activate,
	actSpace:      func(m Model) (Model, tea.Cmd) { return m.withEditor(editor.space) },
	actLeft:       func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.side(-1) }) },
	actRight:      func(m Model) (Model, tea.Cmd) { return m.withEditor(func(e editor) editor { return e.side(1) }) },
	actAddRow:     func(m Model) (Model, tea.Cmd) { return m.withEditor(editor.addRow) },
	actDelRow:     func(m Model) (Model, tea.Cmd) { return m.withEditor(editor.deleteRow) },
	actSend:       Model.send,
	actCancel:     Model.cancelSend,
	actScrollUp:   scrolling("up"),
	actScrollDn:   scrolling("down"),
	actPageUp:     scrolling("pgup"),
	actPageDown:   scrolling("pgdown"),
	actTop:        scrolling("top"),
	actBottom:     scrolling("bottom"),
	actScrollL:    scrolling("left"),
	actScrollR:    scrolling("right"),
	actRespPrev:   func(m Model) (Model, tea.Cmd) { return m.turnResponse(-1), nil },
	actRespNext:   func(m Model) (Model, tea.Cmd) { return m.turnResponse(1), nil },
	actZoom:       func(m Model) (Model, tea.Cmd) { return m.toggleExpanded(), nil },
	actYank:       Model.copyBody,
	actExternal:   Model.openEditor,
	actPick:       Model.pick,
	actTemplate:   Model.template,
	actCloseSend:  Model.closeSend,
	actStopLookup: Model.stopLookup,
	actEnvPicker:  Model.pickEnv,
}

// scrolling is the handler that scrolls the response as how says.
func scrolling(how string) handler {
	return func(m Model) (Model, tea.Cmd) { return m.scrollResponse(how), nil }
}

// paneName is the name Keys uses for p.
func paneName(p Pane) string {
	return [...]string{paneSidebar, paneRequest, paneResponse}[p]
}

// applies reports whether b works while p has focus.
func applies(b KeyBinding, p Pane) bool {
	return b.Pane == paneAnywhere || b.Pane == paneName(p)
}

// bindingsFor lists the rows of Keys that work in p: the pane's own first,
// then those that work anywhere.
func bindingsFor(p Pane) []KeyBinding {
	var own, common []KeyBinding
	for _, b := range Keys {
		switch {
		case b.Pane == paneName(p):
			own = append(own, b)
		case b.Pane == paneAnywhere:
			common = append(common, b)
		}
	}
	return append(own, common...)
}

// changes are the actions that change the workspace, or open a dialog
// that does. Only one change runs at a time.
var changes = map[string]bool{actNew: true, actFolder: true, actRename: true, actCopy: true, actMove: true, actDelete: true,
	actSend: true}

// lookup finds the action key k does while p has focus.
func lookup(p Pane, k string) (string, bool) {
	for _, b := range Keys {
		if applies(b, p) && slices.Contains(b.Keys, k) {
			return b.Action, true
		}
	}
	return "", false
}

// hintsFor is what the footer shows for p.
func hintsFor(p Pane) []string {
	var hints []string
	for _, b := range bindingsFor(p) {
		if b.Hint != "" {
			hints = append(hints, b.Keys[0]+" "+b.Hint)
		}
	}
	return hints
}

// keyColumn is the width of the keys column in p's help.
func keyColumn(p Pane) int {
	w := 0
	for _, b := range bindingsFor(p) {
		w = max(w, displayWidth(strings.Join(b.Keys, " / ")))
	}
	return w
}

// helpLine is b's row in the help overlay, with the keys in the key style.
func helpLine(st styles, b KeyBinding, width int) string {
	return st.key.Render(pad(strings.Join(b.Keys, " / "), width)) + "  " + b.Action
}

// helpLines is the help overlay's content for p: a line for each key that
// works there or, when only is given, for each key of that pane only.
func helpLines(st styles, p Pane, only ...string) []string {
	w := keyColumn(p)
	var out []string
	for _, b := range bindingsFor(p) {
		if len(only) == 0 || b.Pane == only[0] {
			out = append(out, helpLine(st, b, w))
		}
	}
	return out
}

// anywhereItem is how a key reads when packed.
func anywhereItem(b KeyBinding) string { return strings.Join(b.Keys, " / ") + " " + b.Action }

// anywhereHelp is the keys that work anywhere, packed into lines at most
// width cells wide.
func anywhereHelp(st styles, width int) []string {
	return pack("Anywhere:", packedKeys(st, paneAnywhere), width)
}

// paneHelp is the keys of p's own, packed into lines at most width cells
// wide.
func paneHelp(st styles, p Pane, width int) []string {
	return pack(paneTitle(p)+":", packedKeys(st, paneName(p)), width)
}

// packedKeys is each key of pane as packed help shows it: its keys in the
// key style, then its action.
func packedKeys(st styles, pane string) []string {
	var items []string
	for _, b := range Keys {
		if b.Pane == pane {
			items = append(items, st.key.Render(strings.Join(b.Keys, " / "))+" "+b.Action)
		}
	}
	return items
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
	{Context: "name", Hints: []string{"enter confirm", "esc cancel"}},
	{Context: "kind", Hints: []string{"←/→ or r/g choose", "enter confirm", "esc cancel"}},
	{Context: "move", Hints: []string{"↑/↓ choose", "enter move", "esc cancel"}},
	{Context: "delete", Hints: []string{"y delete", "n cancel"}},
	{Context: "help", Hints: []string{"esc or ? close"}},
	{Context: "edit", Hints: []string{"esc done", "enter done", "ctrl+s send"}},
	{Context: "text", Hints: []string{"esc done", "ctrl+s send", "ctrl+o editor"}},
	{Context: "discard", Hints: []string{"y discard", "n cancel"}},
	{Context: "picker", Hints: []string{"type to filter", "↑/↓ choose", "enter pick", "ctrl+r rediscover", "esc close"}},
	{Context: "picker-busy", Hints: []string{"esc close"}},
	{Context: "picker-failed", Hints: []string{"ctrl+r retry", "esc close"}},
	{Context: "template", Hints: []string{"y replace", "n keep"}},
	{Context: "leave", Hints: []string{"y cancel", "n stay"}},
	{Context: "env-picker", Hints: []string{"type to filter", "↑/↓ choose", "enter select", "esc close"}},
	{Context: "env-picker-busy", Hints: []string{"esc close"}},
}

// dialogHints is the hints DialogHints lists for context.
func dialogHints(context string) []string {
	for _, h := range DialogHints {
		if h.Context == context {
			return h.Hints
		}
	}
	return nil
}

// helpWrap is the widest the help overlay's lines on text fields get.
const helpWrap = 72

// fieldHint is k as help shows it: its keys, then its hint.
func fieldHint(k FieldKey) string { return strings.Join(k.Keys, "/") + " " + k.Hint }

// fieldHelp is the help overlay's lines on the keys of text fields and
// of the body's text area: each row of FieldKeys, then of AreaKeys, as its
// keys and hint, packed into lines at most width cells wide after a
// heading.
func fieldHelp(st styles, width int) []string {
	return append(packHelp(st, "In text fields:", FieldKeys, width), packHelp(st, "In the body editor, also:", AreaKeys, width)...)
}

// packHelp is keys as their keys and hints, packed into lines at most
// width cells wide after heading.
func packHelp(st styles, heading string, keys []FieldKey, width int) []string {
	var items []string
	for _, k := range keys {
		items = append(items, st.hint(fieldHint(k)))
	}
	return pack(heading, items, width)
}

// pack puts heading and items on lines at most width cells wide, two
// spaces apart.
func pack(heading string, items []string, width int) []string {
	items = append([]string{heading}, items...)
	var out []string
	line := ""
	for _, it := range items {
		switch {
		case line == "":
			line = it
		case displayWidth(line)+2+displayWidth(it) <= width:
			line += "  " + it
		default:
			out, line = append(out, line), it
		}
	}
	return append(out, line)
}
