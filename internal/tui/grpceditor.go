package tui

import (
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// maxDisplayMessage is the largest gRPC message drawn coloured.
const maxDisplayMessage = 64 << 10

// grpcHeadSpare is what the first line of a gRPC request takes besides the
// target and the method: two gutters, the space after the target's, two
// spaces, the key that sends and the space after it.
var grpcHeadSpare = 1 + 1 + 1 + 1 + 1 + len(sendLabel) + 1

// grpcSettingsStops are the TLS mode and the discovery source, then the
// proto files and import paths when the source is proto files, then the
// timeout.
func grpcSettingsStops(r core.Request) []stop {
	out := []stop{{kind: stopChoice, what: wTLS}, {kind: stopChoice, what: wSource}}
	if r.GRPC.Discovery.Source == core.DiscoveryProto {
		out = append(out, tableOf(wProtoFiles)(r)...)
		out = append(out, tableOf(wImportPaths)(r)...)
	}
	return append(out, stop{kind: stopField, what: wGRPCTimeout})
}

// headings are the lines drawn above the lists of paths, which name them.
var headings = map[what]string{wProtoFiles: "Proto files", wImportPaths: "Import paths"}

// columns are the headings of the cells of the tables that have more than
// one: they are drawn, dimmed, on the line above the table.
var columns = map[what][]string{
	wParams:   {"Name", "Value"},
	wHeaders:  {"Name", "Value"},
	wForm:     {"Name", "Value"},
	wMetadata: {"Name", "Value"},
	wParts:    {"Name", "Value", "File"},
	wChecks:   {"Check", "Where", "Condition", "Value"},
	wCaptures: {"Capture", "From", "Where", "Secret"},
}

// headed reports whether s is the first row of a table, or the line of an
// empty one: its heading is drawn on the line above it, and is not a place
// the focus can be.
func headed(s stop) bool {
	_, named := headings[s.what]
	_, cols := columns[s.what]
	return (named || cols) && s.i == 0
}

// heading is the line above the table of s in a pane w cells wide: the
// name of a list of paths, or the heading of each column over its cells.
func (m Model) heading(e editor, s stop, w int) string {
	cols, ok := columns[s.what]
	if !ok {
		return " " + headings[s.what]
	}
	line := strings.Repeat(" ", rowX)
	for c, cw := range cellWidths(gridOf(&e.work, s.what), w) {
		line += " " + fit(cols[c], cw-1)
	}
	return m.st.dim.Render(strings.TrimRight(line, " "))
}

// rpcLabel is the gRPC method r calls as service/method, made safe to
// draw, and whether one is chosen.
func rpcLabel(r core.Request) (string, bool) {
	if r.GRPC.Service == "" || r.GRPC.Method == "" {
		return "pick a method", false
	}
	return clean(r.GRPC.Service + "/" + r.GRPC.Method), true
}

// grpcHead is how wide the target and the method are on the first line
// of a gRPC request, in a pane w cells wide: the method as wide as it
// needs, as long as the target keeps two fifths.
func grpcHead(r core.Request, w int) (target, method int) {
	avail := w - grpcHeadSpare
	label, _ := rpcLabel(r)
	target = max(avail-displayWidth(label), avail*2/5)
	return target, avail - target
}

// grpcHeadCells are the target and the method of the first line of a gRPC
// request, w cells wide. A method too long to fit loses its start, so that
// its own name stays.
func (m Model) grpcHeadCells(e editor, w int) (string, string) {
	tw, rw := grpcHead(e.work, w)
	target := m.cell(e, 0, fit(m.headText(e, wTarget, tw), tw))
	label, chosen := rpcLabel(e.work)
	style := m.st.dim
	if chosen {
		style = m.st.method("gRPC")
	}
	return target, m.cell(e, 1, fit(style.Render(truncateLeft(label, rw)), rw))
}

// truncateLeft cuts s to width cells from the left, starting it with …
// when anything was cut, and never splitting a character.
func truncateLeft(s string, width int) string {
	n := displayWidth(s)
	if n <= width {
		return s
	}
	return "…" + fromCell(s, n-width+1)
}
