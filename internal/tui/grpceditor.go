package tui

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// maxDisplayMessage is the largest gRPC message drawn coloured.
const maxDisplayMessage = 64 << 10

// grpcHeadSpare is what the first line of a gRPC request takes besides the
// target and the method: two gutters, two spaces, the send button and the
// space after it.
const grpcHeadSpare = 1 + 1 + 1 + 1 + len(sendButton) + 1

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

// headings are the lines drawn above the tables that have one.
var headings = map[what]string{wProtoFiles: "Proto files", wImportPaths: "Import paths"}

// headed reports whether s is the first row of a table with a heading,
// which is drawn on the line above it.
func headed(s stop) bool {
	_, ok := headings[s.what]
	return ok && s.i == 0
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
	target := m.cell(e, 0, fit(m.st.vars(clean(e.work.GRPC.Target)), tw))
	label, chosen := rpcLabel(e.work)
	style := m.st.dim
	if chosen {
		style = m.st.method("gRPC")
	}
	return target, m.cell(e, 1, fit(style.Render(truncateLeft(label, rw)), rw))
}

// truncateLeft cuts s to width cells from the left, starting it with …
// when anything was cut.
func truncateLeft(s string, width int) string {
	n := displayWidth(s)
	if n <= width {
		return s
	}
	return "…" + ansi.TruncateLeft(s, n-width+1, "")
}
