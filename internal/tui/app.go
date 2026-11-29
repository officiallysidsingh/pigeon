package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Options configures the interface.
type Options struct {
	Backend Backend
	// NoColor draws without any colour or text attribute.
	NoColor bool
	// DarkBackground picks the palette used until the terminal says what its
	// background is.
	DarkBackground bool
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
	env           string

	message string // shown in the footer until the next key
	failed  bool   // message is an error
}

// New returns the interface for o, before it has a window.
func New(o Options) Model {
	return Model{
		backend: o.Backend,
		noColor: o.NoColor,
		st:      newStyles(o.NoColor, o.DarkBackground),
		layout:  ComputeLayout(0, 0, false),
	}
}

// Init reads the configuration and asks the terminal for its background.
func (m Model) Init() tea.Cmd {
	return tea.Batch(loadConfig(m.backend), tea.RequestBackgroundColor)
}

// Update handles one message.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout = ComputeLayout(msg.Width, msg.Height, false)
	case tea.BackgroundColorMsg:
		m.st = newStyles(m.noColor, msg.IsDark())
	case tea.KeyPressMsg:
		return m.key(msg)
	case configMsg:
		m.gotConfig(msg)
	case errMsg:
		m.fail(msg.err)
	}
	return m, nil
}

// gotConfig shows the environment config.yaml names.
func (m *Model) gotConfig(msg configMsg) {
	if msg.err != nil {
		m.fail(msg.err)
		return
	}
	m.env = msg.cfg.Environment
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
	m.message, m.failed = "", false
	k := msg.String()
	switch {
	case k == "ctrl+c":
		return m, tea.Quit
	case m.layout.TooSmall:
		return m.tooSmallKey(k)
	case m.help:
		return m.helpKey(k)
	}
	if h, ok := lookup(m.focus, k); ok {
		return h(m)
	}
	return m, nil
}

// tooSmallKey ignores every key but quit.
func (m Model) tooSmallKey(k string) (Model, tea.Cmd) {
	if k == "q" {
		return m, tea.Quit
	}
	return m, nil
}

// helpKey closes help with ? or esc, and quits with q.
func (m Model) helpKey(k string) (Model, tea.Cmd) {
	switch k {
	case "?", "esc":
		m.help = false
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

// cycle moves focus by n panes.
func (m Model) cycle(n int) Model {
	m.focus = (m.focus + Pane(n)) % paneCount
	return m
}

// View draws the interface in the alternate screen.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	if m.layout.TooSmall {
		return fmt.Sprintf("pigeon needs a window of at least %d×%d (now %d×%d)", minWidth, minHeight, m.width, m.height)
	}
	frame := m.frame()
	if m.help {
		frame = overlay(frame, m.width, m.helpBox())
	}
	return frame
}

// frame is the header, the three panes and the footer.
func (m Model) frame() string {
	l := m.layout
	side := m.pane(l.Sidebar, PaneSidebar, "Collections", nil)
	req := m.pane(l.Request, PaneRequest, "Request", nil)
	resp := m.pane(l.Response, PaneResponse, "Response", nil)
	right := slices.Concat(req, resp)
	rows := []string{headerLine(m.st, m.width, m.env)}
	for i := range side {
		rows = append(rows, side[i]+right[i])
	}
	rows = append(rows, footerLine(m.st, m.width, m.message, m.failed, hintsFor(m.focus)))
	return strings.Join(rows, "\n")
}

// pane draws one pane, marking it when it has focus.
func (m Model) pane(r Rect, p Pane, title string, body []string) []string {
	return box(m.st, r.W, r.H, title, m.focus == p, body)
}
