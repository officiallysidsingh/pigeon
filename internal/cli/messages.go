package cli

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rest"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// maxListed is the most environments a message lists by name.
const maxListed = 5

// seeList ends a message about a reference: where the references are.
const seeList = " (see: pigeon list)"

// clean makes text that comes from a file or from the network safe to
// print on one line of a terminal: control characters are shown escaped.
func clean(s string) string {
	return strings.NewReplacer("\n", `\n`, "\t", `\t`).Replace(rest.Sanitize(s))
}

// notSent says why the request typed as arg was not sent, and what to do
// about it where there is something to do. Of all that sending reads, only
// the request's own file is "not found" when it is missing: an environment
// has its own error, and a collection or folder needs no file.
func notSent(st *store.Store, arg string, err error) string {
	var (
		missing *core.MissingVariablesError
		env     *engine.UnknownEnvironmentError
	)
	switch {
	case errors.Is(err, store.ErrInvalidRef), errors.Is(err, store.ErrReservedName):
		return noRequest(st, arg, false)
	case errors.Is(err, store.ErrNotFound):
		return noRequest(st, arg, true)
	case errors.As(err, &missing):
		return clean(missing.Error()) + "; pass --env <name> " + available(st, "(available: ", ") ") +
			"or --var " + clean(missing.Names[0]) + "=…"
	case errors.As(err, &env):
		return fmt.Sprintf("no environment %q", env.Name) + available(st, " (available: ", ")")
	}
	return describe(st, err)
}

// describe is the text of err. A file that could not be loaded is named by
// its path below the workspace and, when the problem has one, its line.
func describe(st *store.Store, err error) string {
	var file *store.FileError
	if !errors.As(err, &file) {
		return err.Error()
	}
	where := clean(st.Rel(file.Path))
	line, text := file.Problem()
	if line > 0 {
		where += fmt.Sprintf(", line %d", line)
	}
	return where + ": " + clean(text)
}

// available lists the workspace's environments between before and after:
// at most maxListed of them, then "…". With none to list it is empty, or
// says so when after closes the message.
func available(st *store.Store, before, after string) string {
	names, _ := st.Environments() // none can be listed: none are offered
	if len(names) == 0 {
		if after == ")" {
			return "; this workspace has none"
		}
		return ""
	}
	if len(names) > maxListed {
		names = append(names[:maxListed:maxListed], "…")
	}
	for i, n := range names {
		names[i] = clean(n)
	}
	return before + strings.Join(names, ", ") + after
}

// saved is a request of the workspace: its reference and its display name.
type saved struct {
	ref  store.Ref
	name string
}

// requests lists every request below nodes that loads, in the order
// pigeon list prints them.
func requests(nodes []store.Node) []saved {
	var out []saved
	for _, n := range nodes {
		switch {
		case n.Type != store.NodeRequest:
			out = append(out, requests(n.Children)...)
		case n.Err == nil:
			out = append(out, saved{ref: n.Ref, name: n.Name})
		}
	}
	return out
}

// noRequest says that arg names no request. When arg is the display name
// of exactly one request, or, having the shape of a reference, is within
// two edits of exactly one, that request's reference is offered.
func noRequest(st *store.Store, arg string, shaped bool) string {
	tree, _ := st.Tree() // a workspace that cannot be listed offers nothing
	all := requests(tree)
	typed := norm.NFC.String(arg)
	if ref, ok := only(all, func(r saved) bool { return strings.EqualFold(norm.NFC.String(r.name), typed) }); ok {
		return fmt.Sprintf("%q is not a reference; did you mean %s?", arg, clean(string(ref))) + seeList
	}
	if !shaped {
		example := "demo/hello"
		if len(all) > 0 {
			example = clean(string(all[0].ref))
		}
		return fmt.Sprintf("%q is not a reference; references look like %s", arg, example) + seeList
	}
	if ref, ok := only(all, func(r saved) bool { return distance(string(r.ref), typed) <= 2 }); ok {
		return fmt.Sprintf("no request %q; did you mean %s?", arg, clean(string(ref))) + seeList
	}
	return fmt.Sprintf("no request %q", arg) + seeList
}

// only is the reference of the one request match accepts; ok is false when
// it accepts none or several.
func only(all []saved, match func(saved) bool) (ref store.Ref, ok bool) {
	for _, r := range all {
		if !match(r) {
			continue
		}
		if ok {
			return "", false
		}
		ref, ok = r.ref, true
	}
	return ref, ok
}

// distance is how many characters must be added, removed or replaced to
// turn a into b; 3 stands for any number above 2 when their lengths alone
// show it.
func distance(a, b string) int {
	x, y := []rune(a), []rune(b)
	if len(x)-len(y) > 2 || len(y)-len(x) > 2 {
		return 3
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(x); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(y); j++ {
			replaced := diagonal + 1
			if x[i-1] == y[j-1] {
				replaced = diagonal
			}
			diagonal, row[j] = row[j], min(row[j]+1, row[j-1]+1, replaced)
		}
	}
	return row[len(y)]
}

// explained is res with the error of a call that could not connect worded
// for the command line: "could not connect to <host>: <cause>". The host
// is the one p's request names, with its secrets replaced, never one read
// from the transport's text. Every other result is returned as it is.
func explained(res core.Result, p engine.Prepared) core.Result {
	if !res.Reason.Unreachable() {
		return res
	}
	spec := core.NewRedactor(p.Resolved.Secrets).Request(p.Resolved.Request)
	text := "could not connect"
	if h := core.Host(spec); h != "" {
		text += " to " + clean(h)
	}
	res.Err = text + ": " + cause(res, spec)
	return res
}

// cause is why the call of spec that ended as res could not connect.
func cause(res core.Result, spec core.Request) string {
	switch {
	case res.Reason == core.ReasonRefused:
		return "connection refused"
	case res.Reason == core.ReasonNoHost:
		return "no such host"
	case spec.GRPC != nil:
		return clean(rpc.ConnectCause(res.Err, spec.GRPC.Target))
	}
	return clean(res.Err)
}
