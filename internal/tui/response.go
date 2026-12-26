package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// response is what the response pane shows: nothing yet, a send running,
// or what came back from the last one.
type response struct {
	sending bool
	doing   string // what is running: sending, or discovering a gRPC method
	gen     int    // the number of the last send
	cancel  context.CancelFunc
	elapsed time.Duration
	shown   bool // a result or an error is shown
	res     core.Result
	err     error  // nothing was sent
	env     string // the environment it was sent with, or none
	// spec is the request as it was sent, kept when it failed, and
	// cancelled is set once the user cancelled it: what a failure is
	// explained with.
	spec      core.Request
	cancelled bool
	view      respView
	tab       int  // the page shown
	onTabs    bool // the focus is on the tabs, where left and right change tab
	stream    streamState
	search    searchState
}

// respView is a response made ready to show, in the command that brought
// it: formatting a large body takes a while. It has a page for each tab:
// the body and the headers, or the gRPC message, headers and trailers; and
// one for the checks and captures, when there are any.
type respView struct {
	pages  []bodyView
	labels []string
	raw    string // the body, or the gRPC message, as y copies it
	text   bool   // the body is text
	failed bool   // the last page, Tests, holds a failure
}

// answered reports whether a REST response or a gRPC status is shown. A
// REST response that began before its call failed counts: it is shown with
// the failure.
func (r response) answered() bool {
	if !r.shown || r.err != nil {
		return false
	}
	return r.res.REST != nil || (r.res.GRPC != nil && r.res.Err == "")
}

// maxBodyLimit is the most of a body the engine keeps, as the notice says.
const maxBodyLimit = "10 MiB"

// present makes the result of f ready to show, with st: the body formatted
// for its content type and made safe to draw, and the headers. A failure
// after the response began is not part of it: the pane draws that above
// the body (see partialHead).
func present(st styles, f failure) respView { return presentAnswer(st, f).withTests(st, f.res) }

// presentAnswer is present without the checks and captures.
func presentAnswer(st styles, f failure) respView {
	res := f.res
	switch {
	case f.err != nil:
		return respView{}
	case res.GRPC != nil:
		return presentGRPC(st, res)
	case res.REST == nil:
		return respView{}
	}
	r := res.REST
	ct := contentType(r.Headers)
	text, ok := rest.Format(ct, r.Body)
	var lines []string
	if r.Truncated {
		lines = append(lines, st.dim.Render("showing the first "+maxBodyLimit+" of "+core.FormatSize(r.Size)))
	}
	switch {
	case !ok:
		lines = append(lines, st.dim.Render(fmt.Sprintf("binary body, %s, %s", describeType(ct), core.FormatSize(r.Size))))
	case text == "":
		lines = append(lines, st.dim.Render("Empty body."))
	case len(text) > maxColoured:
		lines = append(lines, bodyText(text)...)
	default:
		lines = append(lines, highlight(st, ct, bodyText(text))...)
	}
	return respView{pages: []bodyView{newBody(lines), pairsPage(st, "headers", r.Headers)},
		labels: []string{"Body", counted("Headers", len(r.Headers))}, raw: text, text: ok}
}

// partialHead is what stands above the body of a REST response whose call
// failed after it began: why, wrapped to w cells, as wide as the pane is
// now. There is nothing for any other response.
func (m Model) partialHead(w int) []string {
	r := m.resp
	if !r.shown || r.err != nil || r.res.REST == nil || r.res.Err == "" {
		return nil
	}
	x := explain(r.failure())
	if !strings.HasPrefix(x.text, x.label) {
		x.text = x.label + ": " + x.text
	}
	x.label = ""
	return append(x.lines(m.st, w), m.st.dim.Render("Received before the failure:"))
}

// counted is a tab's label: its name, with n when there are any.
func counted(name string, n int) string {
	if n == 0 {
		return name
	}
	return fmt.Sprintf("%s (%d)", name, n)
}

// contentType is the value of the Content-Type header, if any.
func contentType(headers []core.Pair) string {
	for _, h := range headers {
		if strings.EqualFold(h.Name, "Content-Type") {
			return h.Value
		}
	}
	return ""
}

// describeType names a content type in the binary body notice.
func describeType(ct string) string {
	if ct == "" {
		return "no content type"
	}
	return clean(ct)
}

// bodyText is a text body's lines, made safe to draw.
func bodyText(text string) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = displayLine(l)
	}
	return lines
}

// headerLines is one Name: value line for each header, made safe to draw.
func headerLines(headers []core.Pair) []string {
	out := make([]string, len(headers))
	for i, h := range headers {
		out[i] = clean(h.Name) + ": " + clean(h.Value)
	}
	return out
}

// pairsPage is the page of a Headers or Trailers tab: a line for each of
// pairs, or that there are none of what noun names.
func pairsPage(st styles, noun string, pairs []core.Pair) bodyView {
	if len(pairs) == 0 {
		return newBody([]string{st.dim.Render("No " + noun + ".")})
	}
	return newBody(headerLines(pairs))
}

// sideStep is how many columns left and right scroll a long line.
const sideStep = 8

// pager is a scrollable view of lines, for the help overlay and the
// description of a setting. It wraps the Bubbles viewport, so that nothing
// else depends on the component. Lines are cut, not wrapped. The response
// is shown by a bodyView.
type pager struct{ vp viewport.Model }

// newPager holds lines; it takes the keys of Keys only, through its
// methods.
func newPager(lines []string) pager {
	vp := viewport.New()
	vp.KeyMap = viewport.KeyMap{}
	vp.SoftWrap = false
	vp.SetContentLines(lines)
	return pager{vp: vp}
}

// resize makes p w by h cells.
func (p pager) resize(w, h int) pager {
	p.vp.SetWidth(w)
	p.vp.SetHeight(h)
	return p
}

// View draws the lines in view, each exactly the pager's width.
func (p pager) View() []string {
	rows := strings.Split(p.vp.View(), "\n")
	for i, r := range rows {
		rows[i] = fit(r, p.vp.Width())
	}
	return rows
}

// scroll moves p: a line up or down, a page, or to the top or bottom.
func (p pager) scroll(how string) pager {
	switch how {
	case "up":
		p.vp.ScrollUp(1)
	case "down":
		p.vp.ScrollDown(1)
	case "pgup":
		p.vp.PageUp()
	case "pgdown":
		p.vp.PageDown()
	case "top":
		p.vp.GotoTop()
	case "bottom":
		p.vp.GotoBottom()
	}
	return p
}

// scrollResponse scrolls the tab of the response shown: a stream's
// messages, or a page. The focus comes back from the tabs to what scrolls.
func (m Model) scrollResponse(how string) Model {
	m.resp.onTabs = false
	switch {
	case m.resp.stream.phase != streamNone && m.resp.tab == 0:
		m.resp.stream.view = m.resp.stream.view.scroll(how)
	case m.resp.answered():
		pages := slices.Clone(m.resp.view.pages)
		pages[m.resp.tab] = pages[m.resp.tab].scroll(how)
		m.resp.view.pages = pages
	}
	return m
}

// responseAtTop reports whether the tab shown is scrolled to its top.
func (m Model) responseAtTop() bool {
	if m.resp.stream.phase != streamNone && m.resp.tab == 0 {
		return m.resp.stream.view.top == 0
	}
	return m.resp.view.pages[m.resp.tab].top == 0
}

// respUp does what up does in the response pane: scroll up, or, from the
// top of a response that has tabs, go to them.
func (m Model) respUp() (Model, tea.Cmd) {
	switch {
	case onRespTabs(m):
	case hasTabs(m) && m.responseAtTop():
		m.resp.onTabs = true
	default:
		m = m.scrollResponse("up")
	}
	return m, nil
}

// respDown does what down does there: scroll down, or come back from the
// tabs to the body.
func (m Model) respDown() (Model, tea.Cmd) {
	if onRespTabs(m) {
		return m.respOpen()
	}
	return m.scrollResponse("down"), nil
}

// respOpen comes back from the tabs to the body.
func (m Model) respOpen() (Model, tea.Cmd) {
	m.resp.onTabs = false
	return m, nil
}

// respSide does what left (n = -1) or right (n = 1) does there: change tab
// on the tabs, scroll sideways elsewhere.
func (m Model) respSide(n int) (Model, tea.Cmd) {
	if onRespTabs(m) {
		return m.turnTab(n)
	}
	return m.scrollResponse(map[int]string{-1: "left", 1: "right"}[n]), nil
}

// turnResponse shows the response's tab n places away.
func (m Model) turnResponse(n int) Model {
	if m.resp.answered() {
		count := len(m.resp.view.pages)
		m.resp.tab = (m.resp.tab + n + count) % count
	}
	return m
}

// syncResponse fits the response's pagers to the pane.
func (m *Model) syncResponse() {
	w, h := m.layout.Response.W-3, m.layout.Response.H-3
	if m.layout.Roomy {
		h-- // the blank line under the tabs
	}
	head := len(m.partialHead(w))
	pages := make([]bodyView, len(m.resp.view.pages))
	for i, p := range m.resp.view.pages {
		p = p.reflow(m.st, w, !m.noWrap)
		pages[i] = p.resize(w, h)
		if i == 0 {
			pages[i] = p.resize(w, max(h-head, 0)) // the body shares its page with the failure
		}
	}
	m.resp.view.pages = pages
	if m.resp.stream.phase != streamNone {
		m.resp.stream.view = m.resp.stream.view.fit(m.st, w, h, !m.noWrap)
	}
}

// responseBody is what the response pane shows inside its border, w cells
// wide.
func (m Model) responseBody(w int) []string {
	r := m.resp
	switch {
	case r.sending:
		return []string{" " + m.sendingLine()}
	case r.stream.phase != streamNone:
		return m.streamBody()
	case !r.shown:
		return []string{" " + m.st.dim.Render("No response yet.")}
	case !r.answered():
		var out []string
		for _, l := range append(explain(r.failure()).lines(m.st, w-1), notChecked(m.st, r.res, w-1)...) {
			out = append(out, " "+l)
		}
		return out
	}
	var rows []string
	if r.tab == 0 {
		rows = m.partialHead(w - 1)
	}
	return m.tabsUnder(append(rows, r.view.pages[r.tab].View(m.st)...))
}

// position says which part of a long response is in view, for the bottom
// border of the pane: the lines of a page, or the messages of a stream. It
// is empty when everything is in view.
func (m Model) position() string {
	s := m.resp.search
	if s.prompt {
		return s.f.View()
	}
	label := ""
	if s.kept {
		label = m.searchLabel()
	}
	if where := m.viewPosition(); where != "" {
		label = strings.TrimPrefix(label+" · "+where, " · ")
	}
	if label == "" {
		return ""
	}
	return m.st.dim.Render(label)
}

// viewPosition says which part of the tab shown is in view, or nothing when
// all of it is.
func (m Model) viewPosition() string {
	r := m.resp
	switch {
	case r.stream.phase != streamNone && r.tab == 0:
		return m.streamPosition()
	case r.answered() && r.view.pages[r.tab].tall():
		first, last, total := r.view.pages[r.tab].position()
		return fmt.Sprintf("%s-%s of %s", thousands(first), thousands(last), thousands(total))
	}
	return ""
}

// streamPosition is the messages in view out of all that came, or nothing
// when all of them are.
func (m Model) streamPosition() string {
	v := m.resp.stream.view
	if !v.tall() {
		return ""
	}
	base := m.resp.stream.win.Total() - len(v.counts) // the messages forgotten
	first, last := base+v.messageAt(v.top)+1, base+v.messageAt(v.top+v.h-1)+1
	return messagesLabel(first, last, m.resp.stream.win.Total())
}

// messagesLabel says which messages of total are in view: first to last,
// or the one there is.
func messagesLabel(first, last, total int) string {
	if first == last {
		return fmt.Sprintf("message %s of %s", thousands(first), thousands(total))
	}
	return fmt.Sprintf("messages %s-%s of %s", thousands(first), thousands(last), thousands(total))
}

// sendingLine says what is running and for how long, with a spinner when
// there is colour.
func (m Model) sendingLine() string {
	text := m.resp.doing + " " + core.FormatDuration(m.resp.elapsed)
	if m.st.plain {
		return text
	}
	frame := spinnerFrames[int(m.resp.elapsed/tickEvery)%len(spinnerFrames)]
	return m.st.busy.Render(frame) + " " + text
}

// failure is what the failure shown is explained with.
func (r response) failure() failure {
	return failure{res: r.res, err: r.err, spec: r.spec, cancelled: r.cancelled, elapsed: r.elapsed}
}

// responseTabs is the response's tab bar.
func (m Model) responseTabs() string {
	return m.tabLineWith(m.resp.view.failedTab(), m.resp.view.labels, m.resp.tab, m.focus == PaneResponse && onRespTabs(m), m.layout.Response.W-2)
}

// tabsUnder is the tabs of the response and what is drawn under them: the
// rows, each after a blank cell, below a blank line when the pane is roomy.
func (m Model) tabsUnder(rows []string) []string {
	out := []string{m.responseTabs()}
	if m.layout.Roomy {
		out = append(out, "")
	}
	for _, l := range rows {
		out = append(out, " "+l)
	}
	return out
}

// tabLine is a row of tabs, w cells wide: a gutter, which shows > when the
// row has the focus, then the labels three cells apart, the first right
// after the gutter as a row's label is. The active tab is bold and
// underlined, on the selection's ground when the row has the focus.
// Without colour it is in brackets instead, and every label has a cell
// either side for them. Tabs too wide for w are drawn two cells apart
// before anything is cut.
func (m Model) tabLine(labels []string, active int, focused bool, w int) string {
	return m.tabLineWith(-1, labels, active, focused, w)
}

// tabLineWith is tabLine with the tab failed, if it is one, in the colour
// of a failure.
func (m Model) tabLineWith(failed int, labels []string, active int, focused bool, w int) string {
	cells := make([]string, len(labels))
	for t, label := range labels {
		before := " "
		if t == 0 && !m.st.plain {
			before = ""
		}
		on, off := m.st.tabStyles(t == failed)
		switch {
		case t != active:
			cells[t] = off.Render(before + label + " ")
		case m.st.plain:
			cells[t] = "[" + label + "]"
		default:
			cells[t] = before + m.st.element(on.Render(label), focused) + " "
		}
	}
	line := gutter(focused) + strings.Join(cells, " ")
	if displayWidth(line) > w {
		line = gutter(focused) + strings.Join(cells, "")
	}
	return fit(line, w)
}

// status is the response pane's title on the right: how many checks failed,
// the status, the time taken and, for REST, the size; or nothing.
func (m Model) status() string {
	switch {
	case m.resp.sending && m.resp.doing == openingText:
		return m.st.busy.Render("opening…")
	case m.resp.stream.phase != streamNone:
		return m.streamStatus()
	case !m.resp.answered():
		return ""
	}
	if g := m.resp.res.GRPC; g != nil {
		return m.st.failedFirst(m.resp.res, m.st.resultStyle(m.resp.res).Render(clean(g.Code))+
			m.st.dim.Render(" · "+core.FormatDuration(m.resp.res.Duration)))
	}
	r := m.resp.res.REST
	code := strings.TrimSpace(fmt.Sprintf("%d %s", r.Status, clean(r.StatusText)))
	rest := " · " + core.FormatDuration(m.resp.res.Duration) + " · " + core.FormatSize(r.Size)
	switch {
	case m.resp.res.Err == "":
	case explain(m.resp.failure()).note:
		return m.st.busy.Render("cancelled after "+code) + m.st.dim.Render(rest)
	default:
		return m.st.err.Render("failed after "+code) + m.st.dim.Render(rest)
	}
	return m.st.failedFirst(m.resp.res, m.st.resultStyle(m.resp.res).Render(code)+m.st.dim.Render(rest))
}

// statusStyle is the style of a status: by its class.
func (st styles) statusStyle(code int) lipgloss.Style {
	switch code / 100 {
	case 2:
		return st.ok
	case 3:
		return st.redirect
	case 4:
		return st.clientErr
	case 5:
		return st.serverErr
	}
	return st.text
}
