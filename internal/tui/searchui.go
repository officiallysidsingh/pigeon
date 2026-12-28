package tui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// searchState is the search in the response pane: the prompt while its text
// is typed, then the search kept, whose matches n and N step through.
type searchState struct {
	prompt bool   // the text is being typed
	f      field  // where it is typed, in the bottom border
	query  string // what is looked for; empty when there is no search
	kept   bool   // enter kept the search
	busy   bool   // the matches are being found in a command
	gen    int    // numbers each search, so that a slow one cannot overwrite a newer
	// wrapped is set when the first match is before the top of the view,
	// to say so when the search jumps to it.
	wrapped bool
}

// asyncSearchLines is how many lines a search looks through in Update; with
// more it runs in a command, which the next search or the end of this one
// cancels by its number, as a send is.
const (
	asyncSearchLines = 50000
	asyncSearchBytes = 1 << 20
)

// The notes a search leaves in the footer.
const (
	wrappedTop    = "Search wrapped to the top"
	wrappedBottom = "Search wrapped to the bottom"
	searchingNote = "Still searching"
)

// searchedMsg carries the matches of a search of the tab shown when it was
// started, as send number send, search number gen.
type searchedMsg struct {
	send, gen, tab int
	matches        []match
}

// onStream reports whether the response tab shown is a stream's messages.
func (m Model) onStream() bool { return m.resp.stream.phase != streamNone && m.resp.tab == 0 }

// searchLines are the lines of the tab shown, which a search looks through.
func (m Model) searchLines() []string {
	switch {
	case m.onStream():
		return m.resp.stream.view.lines
	case m.resp.answered():
		return m.resp.view.pages[m.resp.tab].lines
	}
	return nil
}

// found is the matches of the search in the tab shown, and the one in hand.
func (m Model) found() ([]match, int) {
	if m.onStream() {
		v := m.resp.stream.view
		return v.matches, v.cur
	}
	if m.resp.answered() {
		b := m.resp.view.pages[m.resp.tab]
		return b.matches, b.cur
	}
	return nil, 0
}

// markFound gives the tab shown the matches of query, the one in hand cur,
// scrolling to it when jump is set. For a stream the matches stay up to date
// with its new messages.
func (m Model) markFound(query string, ms []match, cur int, jump bool) Model {
	switch {
	case m.onStream():
		v := m.resp.stream.view
		v.query, v.matches, v.cur = query, ms, cur
		if jump && len(ms) > 0 {
			v = v.reveal(ms[cur])
		}
		m.resp.stream.view = v
	case m.resp.answered():
		pages := slices.Clone(m.resp.view.pages)
		b := pages[m.resp.tab].withMatches(ms, cur)
		if jump && len(ms) > 0 {
			b = b.reveal(ms[cur])
		}
		pages[m.resp.tab] = b
		m.resp.view.pages = pages
	}
	return m
}

// topLine is the line at the top of the tab shown, in the numbering of its
// matches.
func (m Model) topLine() int {
	if m.onStream() {
		v := m.resp.stream.view
		return v.lineBase + v.lineAt(v.top)
	}
	return m.resp.view.pages[m.resp.tab].topLine()
}

// startSearch opens the prompt in the bottom border of the response pane.
// Whatever search there was is gone.
func (m Model) startSearch() (Model, tea.Cmd) {
	if !hasLines(m) {
		m.message = nothingToSearch
		return m, nil
	}
	m = m.clearSearch()
	m.resp.search.prompt = true
	m.resp.search.f = newField(m.st, "/", "", m.searchWidth())
	return m, nil
}

// nothingToSearch is what / says when there is nothing to look in.
const nothingToSearch = "Nothing to search"

// searchWidth is how wide the prompt is: half the pane, at least as wide as
// the border has room for.
func (m Model) searchWidth() int { return max(min(m.layout.Response.W/2, m.layout.Response.W-8), 4) }

// searchKey types into the prompt: enter keeps the search, esc clears it.
func (m Model) searchKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		return m.keepSearch()
	case "esc":
		return m.clearSearch(), nil
	}
	return m.typeSearch(msg)
}

// typeSearch gives msg to the prompt, and looks again when what it holds is
// not what it held.
func (m Model) typeSearch(msg tea.Msg) (Model, tea.Cmd) {
	before := m.resp.search.f.Value()
	var cmd tea.Cmd
	m.resp.search.f, cmd = m.resp.search.f.Update(msg)
	if m.resp.search.f.Value() == before {
		return m, cmd
	}
	m, find := m.runSearch(m.resp.search.f.Value())
	return m, tea.Batch(cmd, find)
}

// onPaste puts pasted text in the search prompt when it is open, and else
// where paste says.
func (m Model) onPaste(msg tea.PasteMsg) (Model, tea.Cmd) {
	if m.run.on && m.dlg == nil {
		return m, nil
	}
	if !m.resp.search.prompt {
		return m.paste(msg), nil
	}
	return m.typeSearch(msg)
}

// runSearch looks for query in the tab shown: here when it is short, else
// in a command. The matches are marked as they come.
func (m Model) runSearch(query string) (Model, tea.Cmd) {
	m.resp.search.gen++
	m.resp.search.query, m.resp.search.busy = query, false
	lines, base := m.searchLines(), 0
	if m.onStream() { // the line numbers of its matches count from the first line ever kept
		base = m.resp.stream.view.lineBase
	}
	if !long(lines) {
		return m.gotMatches(offsetMatches(findMatches(plainLines(lines), query), base)), nil
	}
	m.resp.search.busy = true
	m = m.markFound(query, nil, 0, false)
	send, gen, tab := m.resp.gen, m.resp.search.gen, m.resp.tab
	return m, func() tea.Msg {
		return searchedMsg{send: send, gen: gen, tab: tab, matches: offsetMatches(findMatches(plainLines(lines), query), base)}
	}
}

// long reports whether lines are too many, or too long, to look through in
// Update.
func long(lines []string) bool {
	if len(lines) > asyncSearchLines {
		return true
	}
	size := 0
	for _, l := range lines {
		if size += len(l); size > asyncSearchBytes {
			return true
		}
	}
	return false
}

// gotSearched marks the matches a command found, unless the search has
// been replaced, cleared or moved to another tab since.
func (m Model) gotSearched(msg searchedMsg) Model {
	s := m.resp.search
	if msg.send != m.resp.gen || msg.gen != s.gen || msg.tab != m.resp.tab {
		return m
	}
	m.resp.search.busy = false
	if m.onStream() {
		// messages came while the command ran: those it found of lines since
		// forgotten are dropped, and those of the lines that came are already
		// found, as they came
		v := m.resp.stream.view
		msg.matches = append(slices.Clone(msg.matches[firstFrom(msg.matches, v.lineBase):]), v.matches...)
	}
	return m.gotMatches(msg.matches)
}

// gotMatches marks matches in the tab shown. The one in hand is the first
// at or after the top line, or the first of all; once the search is kept the
// view goes to it, as it does when its matches come late.
func (m Model) gotMatches(ms []match) Model {
	cur := firstFrom(ms, m.topLine())
	m.resp.search.wrapped = cur == len(ms)
	if m.resp.search.wrapped {
		cur = 0
	}
	return m.markFound(m.resp.search.query, ms, cur, m.resp.search.kept).sayFound()
}

// keepSearch ends the prompt, keeping the search when it has text, and goes
// to the first match at or after the top line.
func (m Model) keepSearch() (Model, tea.Cmd) {
	s := &m.resp.search
	s.prompt = false
	if s.query == "" {
		return m.clearSearch(), nil
	}
	s.kept = true
	if s.busy {
		return m, nil
	}
	ms, cur := m.found()
	return m.markFound(s.query, ms, cur, true).sayFound(), nil
}

// sayFound leaves a note in the footer for a kept search: that nothing was
// found, or that the first match is before where the view was.
func (m Model) sayFound() Model {
	s := &m.resp.search
	ms, _ := m.found()
	switch {
	case !s.kept || s.busy:
	case len(ms) == 0:
		m.passing = noMatch(s.query)
	case s.wrapped:
		m.passing, s.wrapped = wrappedTop, false
	}
	return m
}

// noMatch is what is said of a search that found nothing.
func noMatch(query string) string { return "No match for " + strconv.Quote(clean(query)) }

// stepSearch goes to the next match, or the previous one for -1, wrapping
// at either end and saying so.
func (m Model) stepSearch(dir int) (Model, tea.Cmd) {
	ms, cur := m.found()
	switch {
	case !m.resp.search.kept:
		return m, nil
	case m.resp.search.busy:
		m.passing = searchingNote
		return m, nil
	case len(ms) == 0:
		m.passing = noMatch(m.resp.search.query)
		return m, nil
	}
	next := cur + dir
	switch {
	case next >= len(ms):
		next, m.passing = 0, wrappedTop
	case next < 0:
		next, m.passing = len(ms)-1, wrappedBottom
	}
	return m.markFound(m.resp.search.query, ms, next, true), nil
}

// clearSearch drops the search and its marks, from every tab.
func (m Model) clearSearch() Model {
	m.resp.search = searchState{gen: m.resp.search.gen + 1}
	pages := slices.Clone(m.resp.view.pages)
	for i := range pages {
		pages[i] = pages[i].withMatches(nil, 0)
	}
	m.resp.view.pages = pages
	m.resp.stream.view.query, m.resp.stream.view.matches, m.resp.stream.view.cur = "", nil, 0
	return m
}

// escResponse is esc in the response pane: it clears a kept search, and else
// does what esc does in every pane.
func (m Model) escResponse() (Model, tea.Cmd) {
	if m.resp.search.kept {
		return m.clearSearch(), nil
	}
	return m.stopLookup()
}

// turnTab shows the response's tab n places away, with the search, if
// there is one, made again in it.
func (m Model) turnTab(n int) (Model, tea.Cmd) {
	m = m.turnResponse(n)
	if q := m.resp.search.query; q != "" {
		return m.runSearch(q)
	}
	return m, nil
}

// searchLabel is what the bottom border says of a kept search: which match
// is in hand of how many, that nothing matches, or that the search runs.
func (m Model) searchLabel() string {
	s := m.resp.search
	ms, cur := m.found()
	switch {
	case s.busy:
		return "searching…"
	case len(ms) == 0:
		return noMatch(s.query)
	}
	return "match " + thousands(cur+1) + " of " + thousands(len(ms))
}

// searchCursorAt is where the prompt's first cell is in the window: in the
// bottom border of the response pane, at the right.
func (m Model) searchCursorAt() (x, y int) {
	r := m.layout.Response
	return r.X + r.W - 2 - m.resp.search.f.width, r.Y + r.H - 1
}
