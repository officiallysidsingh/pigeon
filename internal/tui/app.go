package tui

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// Options configures the interface.
type Options struct {
	Backend Backend
	// NoColor draws without any colour; only search matches keep an attribute.
	NoColor bool
	// Clipboard copies text to the clipboard; nil uses the terminal's
	// OSC 52 escape and the system clipboard.
	Clipboard func(text string) error
	// Editor is the command that edits the file at path; nil uses the
	// command in $VISUAL or $EDITOR, or vi.
	Editor func(path string) *exec.Cmd
	// Getenv reads the environment; nil means an empty one.
	Getenv func(string) string
}

// Model is the interface's state. It implements tea.Model.
type Model struct {
	backend Backend
	noColor bool
	st      styles

	width, height int
	layout        Layout
	focus         Pane
	help          bool
	helpView      pager // the help overlay's content, while it is shown
	env           string

	nodes       []store.Node
	rows        []row
	collapsed   map[store.Ref]bool // kept across reloads
	sel         store.Ref
	cursor      int // index of sel in rows
	offset      int // first row shown
	filter      string
	filtering   bool         // the filter is being typed
	filterField field        // where it is typed
	open        *opened      // the request shown in the request pane
	opening     store.Ref    // the request last asked to be opened
	openGen     int          // the load of opening
	gen         int          // the number given to the last load or change issued
	pickGen     int          // the number of the last method picker
	tmpl        methodLookup // the method looked up for a template
	lookupGen   int          // the number of the last look-up
	treeGen     int          // the number of the tree shown
	browseGen   int          // the number of the last listing of the file browser
	envGen      int          // the number of the last environment picker
	known       knownVars    // the variables the open request can see
	settingsGen int          // the number of the last settings dialog
	hist        historyState // the history, when the sidebar shows it
	runForms    int          // the number of the last choices of a run
	run         runState     // the run whose results are kept
	counting    store.Ref    // the collection whose history is counted, to ask before deleting it
	busy        bool         // a change is in flight
	quitting    bool         // a quit waits for a dialog's save
	quitAsked   bool         // and a question about it was answered already
	dlg         dialog

	message string    // shown in the footer until the next key
	failed  bool      // message is an error
	passing string    // what the last key did, shown in the footer until the next key
	fresh   store.Ref // the request just created, edited as soon as it opens

	resp     response
	noWrap   bool                                                 // long lines of a response are cut, not wrapped, for the session
	expanded bool                                                 // the response fills the window
	copy     func(copyable) tea.Cmd                               // copies to the clipboard
	every    func(time.Duration, func(time.Time) tea.Msg) tea.Cmd // the clock: tea.Tick
	editor   func(string) *exec.Cmd                               // edits a file
	exec     func(*exec.Cmd, tea.ExecCallback) tea.Cmd            // runs the editor: tea.ExecProcess
	tempDir  string                                               // where the file to edit goes; empty for the system's
	zone     *time.Location                                       // the zone times are shown in
}

// New returns the interface for o, before it has a window.
func New(o Options) Model {
	return Model{
		backend:   o.Backend,
		noColor:   o.NoColor,
		st:        newStyles(o.NoColor),
		layout:    ComputeLayout(0, 0, false),
		collapsed: map[store.Ref]bool{},
		every:     tea.Tick,
		copy:      clipboardOf(o.Clipboard),
		editor:    editorOf(o),
		exec:      tea.ExecProcess,
		zone:      time.Local,
	}
}

// Init reads the tree and the configuration.
func (m Model) Init() tea.Cmd {
	return tea.Batch(loadTree(m.backend), loadConfig(m.backend))
}

// Update handles one message.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	m.sync()
	if known := m.refreshKnown(); known != nil {
		cmd = tea.Batch(cmd, known)
	}
	return m, cmd
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m = m.resize(msg.Width, msg.Height)
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		return m.onPaste(msg)
	case treeMsg:
		return m.gotTree(msg)
	case openedMsg:
		return m.gotOpened(msg)
	case configMsg:
		m.gotConfig(msg)
	case errMsg:
		return m.gotErr(msg), nil
	default:
		return m.more(msg)
	}
	return m, nil
}

// gotErr shows why a backend call failed. A name that is taken opens the
// prompt it was typed in again, with what was typed.
func (m Model) gotErr(msg errMsg) Model {
	m.busy = m.busy && !msg.change
	m.fail(msg.err)
	if msg.retry != nil && errors.Is(msg.err, store.ErrExists) {
		m, _ = m.openDialog(msg.retry)
	}
	return m
}

// more handles the messages of the request editor and the response.
func (m Model) more(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case authSourceMsg:
		m = m.gotSource(msg)
	case savedMsg:
		return m.gotSaved(msg)
	case sentMsg:
		m = m.gotSent(msg)
	case tickMsg:
		return m.gotTick(msg)
	case copiedMsg:
		m = m.gotCopied(msg)
	case editorFileMsg:
		return m.runEditor(msg)
	case editorExitMsg:
		return m, readBack(msg)
	case editedMsg:
		return m.gotEditedText(msg)
	default:
		return m.grpcMsg(msg)
	}
	return m, nil
}

// grpcMsg handles the messages of gRPC discovery and calls.
func (m Model) grpcMsg(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case catalogMsg:
		m = m.gotCatalog(msg)
	case dirMsg:
		m = m.gotDir(msg)
	case templateMsg:
		m = m.gotTemplate(msg)
	case methodMsg:
		return m.gotMethod(msg)
	case streamOpenedMsg:
		return m.gotStream(msg)
	case streamEventMsg:
		return m.gotEvent(msg)
	case streamRecordedMsg:
		return m.gotRecorded(msg)
	case writtenMsg:
		return m.gotWritten(msg)
	default:
		return m.histMsg(msg)
	}
	return m, nil
}

// histMsg handles the messages of the history and of its removal.
func (m Model) histMsg(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case historyMsg:
		m = m.gotHistory(msg)
	case collectionCountedMsg:
		m = m.gotCollectionCount(msg)
	case histRemovedMsg:
		m = m.gotHistRemoved(msg)
	case histCountedMsg:
		m = m.gotHistCount(msg)
	default:
		return m.envMsg(msg)
	}
	return m, nil
}

// envMsg handles the messages of environments.
func (m Model) envMsg(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case envListMsg:
		m = m.gotEnvList(msg)
	case envChosenMsg:
		return m.gotEnvChosen(msg)
	case envLoadedMsg:
		m = m.gotEnvLoaded(msg)
	case envSavedMsg:
		return m.gotEnvSaved(msg)
	case envDeletedMsg:
		return m.gotEnvDeleted(msg)
	case valueFoundMsg:
		return m.gotValueFound(msg)
	case valueKeptMsg:
		m = m.gotValueKept(msg)
	case knownMsg:
		m = m.gotKnown(msg)
	default:
		return m.settingsMsg(msg)
	}
	return m, nil
}

// settingsMsg handles the messages of the settings of collections and
// folders.
func (m Model) settingsMsg(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case settingsLoadedMsg:
		m = m.gotSettingsLoaded(msg)
	case settingsSavedMsg:
		return m.gotSettingsSaved(msg)
	case descRenderedMsg:
		m = m.gotDescRendered(msg)
	case entryShownMsg:
		m = m.gotEntryShown(msg)
	case searchedMsg:
		m = m.gotSearched(msg)
	default:
		return m.runMsg(msg)
	}
	return m, nil
}

// runMsg handles the messages of runs.
func (m Model) runMsg(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case runFormMsg:
		m = m.gotRunForm(msg)
	case runRowsMsg:
		m = m.gotRunRows(msg)
	case runReadyMsg:
		return m.gotRunReady(msg)
	case runMoreMsg:
		return m.gotRunMore(msg)
	case runEntryMsg:
		return m.gotRunEntry(msg)
	}
	return m, nil
}

// resize lays the interface out in a window w by h cells, and fits the
// field being edited to it.
func (m Model) resize(w, h int) Model {
	m.width, m.height = w, h
	m.layout = ComputeLayout(w, h, m.expanded)
	if m.filtering {
		m.filterField = m.filterField.resize(m.filterWidth())
	}
	if m.hist.filtering {
		m.hist.field = m.hist.field.resize(m.filterWidth())
	}
	if m.resp.search.prompt {
		m.resp.search.f = m.resp.search.f.resize(m.searchWidth())
	}
	if d, ok := m.dlg.(promptDialog); ok {
		d.field = d.field.resize(m.promptWidth())
		m = m.keepDialog(d)
	}
	if d, ok := m.dlg.(resizer); ok {
		m = m.keepDialog(d.resized(m))
	}
	return m
}

// resizer is a dialog that fits itself to the window.
type resizer interface{ resized(m Model) dialog }

// gotConfig shows the environment config.yaml names, under its own name,
// when it still exists; otherwise none is used. Either way config.yaml is
// left as it is until one is picked.
func (m *Model) gotConfig(msg configMsg) {
	switch {
	case msg.err != nil:
		m.fail(msg.err)
	case msg.namesErr != nil:
		m.fail(msg.namesErr)
	default:
		m.env = msg.active
	}
}

// fail shows err in the footer, when there is one.
func (m *Model) fail(err error) {
	if err != nil {
		m.message, m.failed = friendly(err), true
	}
}

// key handles a key press: the message goes, then whatever is open gets
// the key.
func (m Model) key(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	m.message, m.failed, m.passing = "", false, ""
	k := msg.String()
	switch {
	case k == "ctrl+c":
		return m.interrupt()
	case m.layout.TooSmall:
		return m.tooSmallKey(msg)
	case m.dlg != nil:
		return m.dlg.key(m, msg)
	case m.help:
		return m.helpKey(k)
	case m.run.on:
		return m.bound(k)
	case m.filtering:
		return m.filterKey(msg)
	case m.hist.filtering:
		return m.histFilterKey(msg)
	case m.resp.search.prompt:
		return m.searchKey(msg)
	case m.editing():
		return m.editKey(msg)
	}
	return m.bound(k)
}

// bound does what Keys says k does in the focused pane. While a change is
// in flight, keys that would start another do nothing; the footer says
// the change is still working.
func (m Model) bound(k string) (Model, tea.Cmd) {
	a, ok := lookup(m.keyPane(), k)
	if !ok || (m.busy && changes[a]) {
		return m, nil
	}
	return actions[a](m)
}

// working is what the footer says while a change is in flight.
const working = "working…"

// asker is a dialog that asks a question with a few keys for answers,
// which a window too small for dialogs still shows.
type asker interface {
	dialog
	question() string
	// answers are the keys that answer the question.
	answers() []string
}

// yesNo are the keys that answer a yes or no question.
var yesNo = []string{"y", "n"}

// tooSmallKey ignores every key but quit, and the keys that answer the
// question while one is asked.
func (m Model) tooSmallKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	if d, ok := m.dlg.(asker); ok {
		if slices.Contains(d.answers(), msg.String()) {
			return d.key(m, msg)
		}
		return m, nil
	}
	if msg.String() == "q" && m.quitsWhenSmall() {
		return m.quit()
	}
	return m, nil
}

// quitsWhenSmall reports whether q quits in a window too small: it does
// unless it is typed into a field.
func (m Model) quitsWhenSmall() bool { return !m.typing() }

// tooSmall is what a window below the smallest size shows: a message
// asking for a larger one and, when a question is pending, the question
// and its keys, each line cut to the window. With a size known,
// every cell is painted.
func (m Model) tooSmall() string {
	rows := []string{fmt.Sprintf("pigeon needs a window of at least %d×%d (now %d×%d)", minWidth, minHeight, m.width, m.height)}
	d, asked := m.dlg.(asker)
	if !asked && m.quitsWhenSmall() {
		rows = append(rows, "Press "+keyFor(actQuit)+" to quit.")
	}
	if m.width <= 0 || m.height <= 0 {
		return strings.Join(rows, "\n")
	}
	if asked {
		rows = append(rows, d.question(), m.st.hints(dialogHints(d.context()), "   "))
	}
	out := make([]string, m.height)
	for i := range out {
		line := ""
		if i < len(rows) {
			line = rows[i]
		}
		out[i] = m.st.paint(m.st.window, fit(line, m.width))
	}
	return strings.Join(out, "\n")
}

// typing reports whether keys are going into a text field.
func (m Model) typing() bool {
	if m.run.on {
		return m.dlg != nil && m.dlg.typing()
	}
	return m.filtering || m.hist.filtering || m.resp.search.prompt || (m.dlg != nil && m.dlg.typing()) || m.editing()
}

// cycle moves focus by n panes, restoring the response first when it
// fills the window.
func (m Model) cycle(n int) Model {
	if m.expanded {
		m = m.toggleExpanded()
	}
	m.hideSecret()
	m.focus = (m.focus + Pane(n)) % paneCount
	return m
}

// View draws the interface in the alternate screen. Every cell carries its
// own colours; the terminal's settings are left alone. While a field is
// being edited the terminal's cursor is shown in it.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.Cursor = m.terminalCursor()
	return v
}

// terminalCursor is where the terminal's cursor goes in the window: in the field
// being edited, or nowhere.
func (m Model) terminalCursor() *tea.Cursor {
	var c *tea.Cursor
	var x, y int
	switch {
	case m.layout.TooSmall:
	case m.dlg != nil:
		c = m.dlg.caret()
		box := m.dialogBox()
		x, y = origin(m.width, m.height, displayWidth(box[0]), len(box))
		x, y = x+1, y+1 // the border
	case m.run.on:
	case m.filtering:
		c = m.filterField.Cursor()
		x, y = m.filterRow()
	case m.hist.filtering:
		c = m.hist.field.Cursor()
		x, y = m.filterRow()
	case m.resp.search.prompt:
		c = m.resp.search.f.Cursor()
		x, y = m.searchCursorAt()
	case m.editing():
		c, x, y = m.editCursor()
	}
	if c == nil {
		return nil
	}
	c.X += x
	c.Y += y
	return c
}

func (m Model) render() string {
	if m.layout.TooSmall {
		return m.tooSmall()
	}
	frame := m.frame()
	switch {
	case m.dlg != nil:
		// a question about a dialog's changes is drawn over that dialog
		if q, ok := m.dlg.(editsQuestion); ok {
			frame = overlay(m.st, frame, m.width, m.boxOf(q.back))
		}
		frame = overlay(m.st, frame, m.width, m.dialogBox())
	case m.help:
		frame = overlay(m.st, frame, m.width, m.helpBox())
	}
	return frame
}

// frame is the header, the panes and the footer.
func (m Model) frame() string {
	run := ""
	if m.run.going() && !m.run.on {
		run = "run " + m.run.progress()
	}
	rows := []string{headerLine(m.st, m.width, m.env, run)}
	for _, r := range m.panes() {
		rows = append(rows, m.st.paint(m.st.window, r))
	}
	message, failed := m.message, m.failed
	if message == "" {
		message = m.note()
	}
	if message == "" {
		message = m.rowProblem()
		failed = message != ""
	}
	rows = append(rows, footerLine(m.st, m.width, message, failed, m.footerHints()))
	return strings.Join(rows, "\n")
}

// panes are the three panes, the response alone when it is expanded, or the
// results of a run while they are shown.
func (m Model) panes() []string {
	if m.run.on {
		return m.runPane()
	}
	l := m.layout
	resp := m.pane(l.Response, PaneResponse, m.responseBody(l.Response.W-2))
	if m.expanded {
		return resp
	}
	side := m.pane(l.Sidebar, PaneSidebar, m.sidebarBody(l.Sidebar.W-2))
	right := slices.Concat(m.pane(l.Request, PaneRequest, m.requestBody(l.Request.W-2, l.Request.H-2)), resp)
	for i := range side {
		side[i] += right[i]
	}
	return side
}

// note is what the footer says when it has no message: what the last key
// did, that a change is working, or the method is being looked up.
func (m Model) note() string {
	switch {
	case m.passing != "":
		return m.passing
	case m.quitting:
		return savingText
	case m.busy:
		return working
	case m.tmpl.on:
		return lookingUpText
	case m.finishing():
		return finishingText
	case m.run.starting:
		return readingRun
	case m.run.going() && m.run.stopping:
		return "stopping the run…"
	}
	return ""
}

// footerHints is the keys that work now: those of the open prompt or
// overlay, or else those of the focused pane that fit the window.
func (m Model) footerHints() []string {
	switch {
	case m.dlg != nil:
		return dialogHints(m.dlg.context())
	case m.help:
		return dialogHints("help")
	case m.run.on:
	case m.filtering, m.hist.filtering:
		return dialogHints("filter")
	case m.resp.search.prompt:
		return dialogHints("search")
	case m.editing():
		return m.editHints()
	}
	return fitted(m.paneHints(), m.width)
}

// pane draws one pane, marking it when it has focus: a ▶ before the title,
// with colour and without, and with colour the border's colour too.
func (m Model) pane(r Rect, p Pane, body []string) []string {
	title, focused := m.title(p), m.focus == p
	if focused {
		title = "▶ " + title
	}
	l := lookPane
	if focused {
		l = lookFocused
	}
	right, bottom := "", ""
	switch p {
	case PaneRequest:
		right = m.unresolvedCount()
	case PaneResponse:
		right, bottom = m.status(), m.position()
	}
	return boxBottom(m.st, r.W, r.H, title, right, bottom, l, body)
}

// opened is a request loaded for the request pane.
type opened struct {
	ref  store.Ref
	req  core.Request
	err  error
	ed   editor
	hist *core.HistoryEntry // the history entry shown, read-only, instead of a request
	run  int                // the run whose result it is, if it was opened from there
}

// title is the title of pane p: its name, and for the request pane the
// name of the open request.
func (m Model) title(p Pane) string {
	if p == PaneSidebar {
		return paneTitle(m.keyPaneOf(p))
	}
	if p != PaneRequest || m.open == nil || m.open.err != nil {
		return paneTitle(p)
	}
	if m.viewingHistory() {
		return m.historyTitle(m.open.hist)
	}
	mark := ""
	if m.modified() {
		mark = modifiedMark + " "
	}
	return paneTitle(p) + " · " + mark + clean(m.open.req.Name)
}

// requestBody is what the request pane shows, w cells wide and h high: the
// problem with a broken selected file, the open request, or how to open
// one.
func (m Model) requestBody(w, h int) []string {
	if r, ok := m.selected(); ok && r.err != nil {
		return m.errorLines(r.err, w)
	}
	switch {
	case m.open == nil:
		return []string{" " + m.st.dim.Render("Press enter on a request to open it.")}
	case m.open.err != nil:
		return m.errorLines(m.open.err, w)
	}
	e, _ := m.ed()
	return m.editorBody(e, w, h)
}

// errorLines shows err wrapped to w cells in the error style.
func (m Model) errorLines(err error, w int) []string {
	var out []string
	for _, l := range wrapWords(friendly(err), w-1) {
		out = append(out, " "+m.st.err.Render(l))
	}
	return out
}

// editCursor is where the terminal's cursor goes in the widget being
// edited, and where in the window that widget's first cell is.
func (m Model) editCursor() (c *tea.Cursor, x, y int) {
	e, _ := m.ed()
	ex, ey, _ := m.place(e, e.edit.at, e.edit.col)
	c = e.edit.line.Cursor()
	if e.edit.multi {
		c = e.edit.area.Cursor()
	}
	return c, m.layout.Request.X + 1 + ex, m.layout.Request.Y + 1 + ey
}
