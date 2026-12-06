package tui

// Pane names one of the three panes of the interface.
type Pane int

// The panes, in tab order.
const (
	PaneSidebar Pane = iota
	PaneRequest
	PaneResponse
)

// paneCount is the number of panes focus cycles through.
const paneCount = 3

// The smallest window the interface draws in, and the sidebar's width range.
const (
	minWidth   = 80
	minHeight  = 24
	minSidebar = 24
	maxSidebar = 40
)

// roomyHeight is the window height from which the panes are drawn roomy:
// with blank lines around their parts. A shorter window keeps every line
// for content.
const roomyHeight = 30

// Rect is a rectangle of terminal cells.
type Rect struct{ X, Y, W, H int }

// Layout is where every part of the interface goes in a window.
type Layout struct {
	TooSmall                                   bool
	Roomy                                      bool // the window is high enough for blank lines around the parts of a pane
	Sidebar, Request, Response, Header, Footer Rect
}

// ComputeLayout places the panes in a window of the given size. The header
// and footer take one row each; the sidebar takes a quarter of the width,
// between 24 and 40 columns; the request sits above the response, taking
// half the height between them rounded down. When expanded, the response
// takes everything between the header and the footer.
func ComputeLayout(width, height int, expanded bool) Layout {
	if width < minWidth || height < minHeight {
		return Layout{TooSmall: true}
	}
	body := height - 2
	l := Layout{
		Roomy:  height >= roomyHeight,
		Header: Rect{X: 0, Y: 0, W: width, H: 1},
		Footer: Rect{X: 0, Y: height - 1, W: width, H: 1},
	}
	if expanded {
		l.Response = Rect{X: 0, Y: 1, W: width, H: body}
		return l
	}
	side := min(max(width/4, minSidebar), maxSidebar)
	top := body / 2
	l.Sidebar = Rect{X: 0, Y: 1, W: side, H: body}
	l.Request = Rect{X: side, Y: 1, W: width - side, H: top}
	l.Response = Rect{X: side, Y: 1 + top, W: width - side, H: body - top}
	return l
}
