package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/rest"
)

// response is what the response pane shows: nothing yet, a send running,
// or what came back from the last one.
type response struct {
	sending bool
	gen     int // the number of the last send
	cancel  context.CancelFunc
	elapsed time.Duration
	shown   bool // a result or an error is shown
	res     core.Result
	err     error // nothing was sent
	view    respView
	tab     int // the body or the headers
}

// The response pane's tabs.
const (
	respBody = iota
	respHeaders
	respTabs
)

// respView is a response made ready to show, in the command that brought
// it: formatting a large body takes a while.
type respView struct {
	body, headers pager
	raw           string // the body as y copies it
	text          bool   // the body is text
	headerCount   int
}

// rest is the REST response shown, if any.
func (r response) rest() (*core.RESTResult, bool) {
	ok := r.shown && r.err == nil && r.res.Err == "" && r.res.REST != nil
	return r.res.REST, ok
}

// maxBodyLimit is the most of a body the engine keeps, as the notice says.
const maxBodyLimit = "10 MB"

// present makes a result ready to show, with st: the body formatted for
// its content type and made safe to draw, and the headers.
func present(st styles, res core.Result, err error) respView {
	if err != nil || res.REST == nil {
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
	return respView{body: newPager(lines), headers: newPager(headerLines(r.Headers)), raw: text, text: ok,
		headerCount: len(r.Headers)}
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

// sideStep is how many columns left and right scroll a long line.
const sideStep = 8

// pager is a scrollable view of lines: the response body or headers. It
// wraps the Bubbles viewport, so that nothing else depends on the
// component. Lines are not wrapped; long ones scroll sideways.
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

// scroll moves p: by n lines down (up when negative), by a page, to the
// top or bottom, or sideways.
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
	case "left":
		p.vp.ScrollLeft(sideStep)
	case "right":
		p.vp.ScrollRight(sideStep)
	}
	return p
}

// scrollResponse scrolls the tab of the response shown.
func (m Model) scrollResponse(how string) Model {
	if _, ok := m.resp.rest(); !ok {
		return m
	}
	if m.resp.tab == respHeaders {
		m.resp.view.headers = m.resp.view.headers.scroll(how)
	} else {
		m.resp.view.body = m.resp.view.body.scroll(how)
	}
	return m
}

// turnResponse shows the response's tab n places away.
func (m Model) turnResponse(n int) Model {
	if _, ok := m.resp.rest(); ok {
		m.resp.tab = (m.resp.tab + n + respTabs) % respTabs
	}
	return m
}

// syncResponse fits the response's pagers to the pane.
func (m *Model) syncResponse() {
	w, h := m.layout.Response.W-3, m.layout.Response.H-3
	m.resp.view.body = m.resp.view.body.resize(w, h)
	m.resp.view.headers = m.resp.view.headers.resize(w, h)
}

// responseBody is what the response pane shows inside its border, w cells
// wide.
func (m Model) responseBody(w int) []string {
	r := m.resp
	switch {
	case r.sending:
		return []string{" " + m.sendingLine()}
	case !r.shown:
		return []string{" " + m.st.dim.Render("No response yet.")}
	case r.err != nil:
		return m.failure("Not sent:", friendly(r.err), w)
	case r.res.Err != "" || r.res.REST == nil:
		return m.failure("Failed:", clean(r.res.Err), w)
	}
	p := r.view.body
	if r.tab == respHeaders {
		p = r.view.headers
	}
	out := []string{m.responseTabs()}
	for _, l := range p.View() {
		out = append(out, " "+l)
	}
	return out
}

// sendingLine says a send is running and for how long, with a spinner
// when there is colour.
func (m Model) sendingLine() string {
	text := fmt.Sprintf("Sending… %.1fs", m.resp.elapsed.Seconds())
	if m.st.plain {
		return text
	}
	frame := spinnerFrames[int(m.resp.elapsed/tickEvery)%len(spinnerFrames)]
	return m.st.busy.Render(frame) + " " + text
}

// failure shows why nothing came back: what kind of failure, then the
// text, wrapped to w cells, in the error style.
func (m Model) failure(kind, text string, w int) []string {
	out := []string{" " + m.st.err.Render(kind)}
	for _, l := range wrapWords(text, w-1) {
		out = append(out, " "+m.st.err.Render(l))
	}
	return out
}

// responseTabs is the response's tab bar.
func (m Model) responseTabs() string {
	labels := []string{"Body", "Headers"}
	if n := m.resp.view.headerCount; n > 0 {
		labels[1] += fmt.Sprintf(" (%d)", n)
	}
	cells := make([]string, respTabs)
	for t, label := range labels {
		cells[t] = m.tabCell(label, t == m.resp.tab)
	}
	return strings.Join(cells, " ")
}

// tabCell draws a tab's label, marked when active.
func (m Model) tabCell(label string, active bool) string {
	if !active {
		return m.st.tabOff.Render(" " + label + " ")
	}
	open, shut := " ", " "
	if m.st.plain {
		open, shut = "[", "]"
	}
	return m.st.tabOn.Render(open + label + shut)
}

// status is the response pane's title on the right: the status, the time
// taken and the size, or nothing.
func (m Model) status() string {
	r, ok := m.resp.rest()
	if !ok {
		return ""
	}
	code := strings.TrimSpace(fmt.Sprintf("%d %s", r.Status, clean(r.StatusText)))
	rest := " · " + core.FormatDuration(m.resp.res.Duration) + " · " + core.FormatSize(r.Size)
	return m.st.statusStyle(r.Status).Render(code) + m.st.dim.Render(rest)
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
