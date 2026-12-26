package tui

import (
	"github.com/officiallysidsingh/pigeon/internal/core"
)

// tab is one of the request pane's tabs, by its place in the row.
type tab int

// tabSpec is one tab of the request pane: its name, its stops, and the
// number its label shows, if any: of the rows that are enabled.
type tabSpec struct {
	name  string
	stops func(core.Request) []stop
	count func(core.Request) int
}

// restTabs and grpcTabs are the tabs of each kind of request, in order;
// testsTab is the last of both.
var (
	restTabs = []tabSpec{
		{name: "Body", stops: bodyStops},
		{name: "Params", stops: tableOf(wParams), count: countOf(wParams)},
		{name: "Headers", stops: tableOf(wHeaders), count: countOf(wHeaders)},
		{name: "Auth", stops: authStops},
		{name: "Settings", stops: func(core.Request) []stop {
			return []stop{{kind: stopField, what: wTimeout}, {kind: stopToggle, what: wFollow},
				{kind: stopToggle, what: wVerify}}
		}},
		testsTab,
	}
	grpcTabs = []tabSpec{
		{name: "Message", stops: func(core.Request) []stop { return []stop{{kind: stopText, what: wMessage}} }},
		{name: "Metadata", stops: tableOf(wMetadata), count: countOf(wMetadata)},
		{name: "Auth", stops: authStops},
		{name: "Settings", stops: grpcSettingsStops},
		testsTab,
	}
	testsTab = tabSpec{name: "Tests", stops: testStops, count: enabledTests}
)

// stopKind is what kind of thing a focus stop is.
type stopKind int

// The kinds of focus stop.
const (
	stopField  stopKind = iota // a one-line text, edited in a field
	stopChoice                 // a setting picked from a list
	stopToggle                 // a yes or no setting
	stopRow                    // a row of a table
	stopEmpty                  // an empty table, where a adds the first row
	stopText                   // the body's text, edited in a text area
	stopPick                   // the gRPC method, picked from those discovered
	stopTabs                   // the tab bar, where left and right change tab
	stopMethod                 // the REST method, picked from a list
)

// stop is one place the focus can be in the request pane.
type stop struct {
	kind stopKind
	what what
	i    int // the row, in a table
}

// headStops are the stops of the first line: the method and the URL, or
// the target and the gRPC method.
const headStops = 2

// tabsStop is the stop of the tab bar, after those of the first line, and
// rowStops the first stop of the active tab, after it.
const (
	tabsStop = headStops
	rowStops = tabsStop + 1
)

// editor is the state of the request pane for an open request: the
// request as last loaded or saved, the working copy being edited, and
// where the focus is.
type editor struct {
	saved, work core.Request
	tab         tab
	focus       int // index into stops
	head        int // the stop of the first line that last had the focus
	col         int // the cell, in a table
	offset      int // the first content line shown
	edit        editing
	source      source
	revealed    bool     // the focused secret field is shown
	roomy       bool     // drawn with blank lines, as the pane last was
	undo        *removed // the row last deleted from a table of this tab
}

// urlStop is where the URL is among the stops of a REST request: after
// the method. The target of a gRPC request is its first stop.
const urlStop = 1

// newEditor is the editor for r, just loaded, the focus on what is changed
// most: the URL of a REST request, right of its method, or the target of a
// gRPC request.
func newEditor(r core.Request) editor {
	e := editor{saved: cloneRequest(r), work: cloneRequest(r)}
	if !e.grpc() {
		e.focus = urlStop
	}
	return e
}

// grpc reports whether the request being edited is a gRPC request.
func (e editor) grpc() bool { return e.work.Kind == core.KindGRPC }

// tabs are the tabs of the request being edited.
func (e editor) tabs() []tabSpec {
	if e.grpc() {
		return grpcTabs
	}
	return restTabs
}

// stops lists every place the focus can go, in order: the two stops of the
// first line, the tab bar, then the rows of the active tab.
func (e editor) stops() []stop {
	out := []stop{{kind: stopMethod, what: wMethod}, {kind: stopField, what: wURL}}
	if e.grpc() {
		out = []stop{{kind: stopField, what: wTarget}, {kind: stopPick, what: wRPC}}
	}
	out = append(out, stop{kind: stopTabs, what: wTabs})
	return append(out, e.tabs()[e.tab].stops(e.work)...)
}

// tableOf is the stops of the table w.
func tableOf(w what) func(core.Request) []stop {
	return func(r core.Request) []stop { return tableStops(w, gridOf(&r, w).rows()) }
}

// countOf counts the enabled rows of the table w.
func countOf(w what) func(core.Request) int {
	return func(r core.Request) int { return enabledRows(&r, w) }
}

// bodyStops are the type, then what the type takes.
func bodyStops(r core.Request) []stop {
	out := []stop{{kind: stopChoice, what: wBodyType}}
	switch r.REST.Body.Type {
	case core.BodyJSON, core.BodyText:
		out = append(out, stop{kind: stopText, what: wBodyText})
	case core.BodyForm, core.BodyMultipart:
		out = append(out, tableOf(tables[r.REST.Body.Type])(r)...)
	case core.BodyFile:
		out = append(out, stop{kind: stopField, what: wBodyFile})
	}
	return out
}

// tables are the tables of the body types that have one.
var tables = map[core.BodyType]what{core.BodyForm: wForm, core.BodyMultipart: wParts}

// authFields are the fields each kind of auth takes.
var authFields = map[core.AuthType][]what{
	core.AuthBearer: {wToken},
	core.AuthBasic:  {wUsername, wPassword},
	core.AuthAPIKey: {wKeyName, wKeyValue},
}

// authStops are the type, then its fields.
func authStops(r core.Request) []stop {
	out := []stop{{kind: stopChoice, what: wAuthType}}
	for _, w := range authFields[r.Auth.Type] {
		out = append(out, stop{kind: stopField, what: w})
	}
	return out
}

// tableStops are a table's rows, or the empty table.
func tableStops(w what, n int) []stop {
	if n == 0 {
		return []stop{{kind: stopEmpty, what: w}}
	}
	out := make([]stop, n)
	for i := range out {
		out[i] = stop{kind: stopRow, what: w, i: i}
	}
	return out
}

// at is the stop with the focus.
func (e editor) at() stop { return e.stops()[e.focus] }

// change applies f to a copy of the working copy, so that earlier models
// keep theirs.
func (e editor) change(f func(r *core.Request)) editor {
	r := cloneRequest(e.work)
	f(&r)
	e.work = r
	return e
}

// fix keeps the focus on a stop that exists, and in a table on a cell that
// applies, after the stops changed.
func (e editor) fix() editor {
	e.focus = max(min(e.focus, len(e.stops())-1), 0)
	if e.at().kind == stopRow {
		return e.moveCell(0)
	}
	return e
}

// move does what up (n = -1) or down (n = 1) does: it moves the focus a
// stop, staying inside the pane. The two stops of the first line are side
// by side, so down from either goes to the tab bar and up from the tab bar
// comes back to the one left. In a table the cell stays the same.
func (e editor) move(n int) editor {
	to := e.focus + n
	switch {
	case e.focus < headStops && n > 0:
		e.head, to = e.focus, tabsStop
	case e.focus < headStops:
		to = e.focus
	case to < tabsStop:
		to = e.head
	}
	if to < len(e.stops()) && to != e.focus {
		e.focus, e.revealed = to, false
	}
	if s := e.at(); s.kind == stopRow {
		return e.moveCell(0)
	}
	return e
}

// across moves the focus between the two stops of the first line.
func (e editor) across(n int) editor {
	e.focus = max(min(e.focus+n, headStops-1), 0)
	return e
}

// turn shows the tab n places away. Focus in a tab goes to the first row
// of the new one; on the first line and on the tab bar it stays. A row
// deleted in the tab left can no longer be put back.
func (e editor) turn(n int) editor {
	count := tab(len(e.tabs()))
	e.tab = (e.tab + tab(n) + count) % count
	if e.focus >= rowStops {
		e.focus, e.col, e.revealed = rowStops, 0, false
	}
	e.offset, e.undo = 0, nil
	return e
}

// cycle changes the focused choice by n values. The
// tables shown may change with it, so a deleted row can no longer be put
// back.
func (e editor) cycle(n int) editor {
	c, ok := choices[e.at().what]
	if !ok {
		return e
	}
	e.undo = nil
	return e.change(func(r *core.Request) { c.set(r, next(c.values, c.get(*r), n)) })
}

// flip changes the focused yes or no setting.
func (e editor) flip() editor {
	t, ok := toggles[e.at().what]
	if !ok {
		return e
	}
	return e.change(func(r *core.Request) { *t(r) = !*t(r) })
}

// space does what space does on the focused stop: change a choice or a
// toggle.
func (e editor) space() editor {
	switch e.at().kind {
	case stopChoice:
		return e.cycle(1)
	case stopRow:
		return e.toggleRow()
	}
	return e.flip()
}

// side does what left (n = -1) or right (n = 1) does: move along the first
// line, change tab on the tab bar, move between the cells of a table, or
// change a choice.
func (e editor) side(n int) editor {
	switch {
	case e.focus < headStops:
		return e.across(n)
	case e.focus == tabsStop:
		return e.turn(n)
	case e.at().kind == stopRow:
		return e.moveCell(n)
	}
	return e.cycle(n)
}
