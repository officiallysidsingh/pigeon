package cli

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/officiallysidsingh/pigeon/internal/core"
	"github.com/officiallysidsingh/pigeon/internal/engine"
	"github.com/officiallysidsingh/pigeon/internal/rest"
	"github.com/officiallysidsingh/pigeon/internal/rpc"
	"github.com/officiallysidsingh/pigeon/internal/store"
)

// The most names a message lists, variables it spells out, and characters
// of one name it shows.
const (
	maxListed = 5
	maxVars   = 3
	maxShown  = 40
)

// seeList ends a message about a reference: where the references are.
const seeList = " (see: pigeon list)"

// clean makes text that comes from a file or from the network safe to
// print on one line of a terminal: control characters are shown escaped.
func clean(s string) string {
	return strings.NewReplacer("\n", `\n`, "\t", `\t`).Replace(rest.Sanitize(s))
}

// shown is a name from the workspace as a message prints it: cut to
// maxShown characters, made safe to print, and in quotes when it holds
// white space or a quote, so that where it ends can be seen.
func shown(name string) string {
	if r := []rune(name); len(r) > maxShown {
		name = string(r[:maxShown]) + "…"
	}
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '"' || r == '\'' }) {
		return strconv.Quote(name)
	}
	return clean(name)
}

// listed is names as a message lists them: at most maxListed, then "…".
func listed(names []string) string {
	out := make([]string, 0, maxListed+1)
	for i, n := range names {
		if i == maxListed {
			out = append(out, "…")
			break
		}
		out = append(out, shown(n))
	}
	return strings.Join(out, ", ")
}

// attempt is a run that sent nothing: what was asked for and what of it
// was found.
type attempt struct {
	st    *store.Store
	arg   string       // the request as typed
	ref   store.Ref    // the reference it was looked up by last
	env   string       // the environment asked for; "" is none
	saved core.Request // the request as saved, when it loaded
}

// notSent says why nothing was sent, and what to do about it where there
// is something to do. Of all that sending reads, only the request's own
// file is "not found" when it is missing: an environment has its own
// error, and a collection or folder needs no file.
func (t attempt) notSent(err error) string {
	var (
		missing *core.MissingVariablesError
		env     *engine.UnknownEnvironmentError
		invalid *core.ValidationError
	)
	switch {
	case errors.Is(err, store.ErrInvalidRef), errors.Is(err, store.ErrReservedName):
		return noRequest(survey(t.st), t.arg, false)
	case errors.Is(err, store.ErrNotFound):
		return noRequest(survey(t.st), t.arg, true)
	case errors.As(err, &missing):
		return t.unresolved(missing)
	case errors.As(err, &env):
		return fmt.Sprintf("no environment %q", env.Name) + available(environments(t.st), " (available: ", ")", "; this workspace has none")
	case errors.As(err, &invalid):
		return t.unsendable(invalid)
	}
	return describe(t.st, err)
}

// unresolved says which variables have no value and how to give them one:
// with --var, spelled out for up to maxVars of them, or from an
// environment, another one when one was asked for.
func (t attempt) unresolved(missing *core.MissingVariablesError) string {
	var vars []string
	for i, n := range missing.Names {
		if i == maxVars {
			vars = append(vars, "…")
			break
		}
		vars = append(vars, "--var "+clean(n)+"=…")
	}
	flags := strings.Join(vars, " ")
	envs := environments(t.st)
	if t.env == "" {
		return clean(missing.Error()) + "; pass --env <name> " + available(envs, "(available: ", ") ", "") + "or " + flags
	}
	msg := clean(missing.Error()) + fmt.Sprintf(" in environment %q; pass %s", t.env, flags)
	if len(envs) > 1 {
		msg += available(envs, " or another --env (available: ", ")", "")
	}
	return msg
}

// unsendable says why the request cannot be sent as it is saved, in the
// words of someone looking at the request, not at the engine: what a draft
// still lacks and where to add it, or every problem there is.
func (t attempt) unsendable(invalid *core.ValidationError) string {
	problems := invalid.Plain()
	where := "; add one in " + clean("collections/"+string(t.ref)+".yaml") + " or in the interface"
	switch {
	case len(problems) > 1:
	case t.saved.REST != nil && t.saved.REST.URL == "":
		return shown(string(t.ref)) + " has no URL" + where
	case t.saved.GRPC != nil && t.saved.GRPC.Target == "":
		return shown(string(t.ref)) + " has no target (host:port)" + where
	}
	return shown(string(t.ref)) + ": " + clean(strings.Join(problems, "; "))
}

// describe is the text of err. A file that could not be loaded is named by
// its path below the workspace and, when the problem has one, its line.
func describe(st *store.Store, err error) string {
	var file *store.FileError
	if !errors.As(err, &file) {
		return err.Error()
	}
	return clean(st.Where(file))
}

// environments is the names of the workspace's environments; none when
// they cannot be listed.
func environments(st *store.Store) []string {
	names, _ := st.Environments()
	return names
}

// available lists the environments called names between before and after,
// and is none when there are none.
func available(names []string, before, after, none string) string {
	if len(names) == 0 {
		return none
	}
	return before + listed(names) + after
}

// saved is a request of the workspace: its reference and its display name.
type saved struct {
	ref  store.Ref
	name string
}

// contents is what a workspace holds: its requests that load, in the order
// pigeon list prints them, and what kind of thing each collection and
// folder is.
type contents struct {
	requests   []saved
	containers map[string]string
}

// survey lists what the workspace holds; nothing when it cannot be read.
func survey(st *store.Store) contents {
	c := contents{containers: map[string]string{}}
	tree, _ := st.Tree()
	c.add(tree)
	return c
}

// add notes nodes and everything below them.
func (c *contents) add(nodes []store.Node) {
	for _, n := range nodes {
		switch {
		case n.Type == store.NodeCollection:
			c.containers[string(n.Ref)] = "collection"
			c.add(n.Children)
		case n.Type == store.NodeFolder:
			c.containers[string(n.Ref)] = "folder"
			c.add(n.Children)
		case n.Err == nil:
			c.requests = append(c.requests, saved{ref: n.Ref, name: n.Name})
		}
	}
}

// refs is the references of the requests match accepts.
func (c contents) refs(match func(saved) bool) []string {
	var out []string
	for _, r := range c.requests {
		if match(r) {
			out = append(out, string(r.ref))
		}
	}
	return out
}

// asReference is arg as the reference it most likely stands for: in
// Unicode's composed form, without the ./ or collections/ of a path in
// front, and without a / or the file's extension at the end.
func asReference(arg string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(norm.NFC.String(arg), "./"), "collections/")
	s = strings.TrimSuffix(s, "/")
	return strings.TrimSuffix(strings.TrimSuffix(s, ".yaml"), ".yml")
}

// noRequest says that arg names no request of the workspace c. shaped says
// whether arg could be a reference at all. What arg most likely stands for
// is offered: the request whose path, name or near miss it is.
func noRequest(c contents, arg string, shaped bool) string {
	typed := asReference(arg)
	named := c.refs(func(r saved) bool { return strings.EqualFold(norm.NFC.String(r.name), norm.NFC.String(arg)) })
	switch {
	case len(c.refs(func(r saved) bool { return string(r.ref) == typed })) == 1:
		return fmt.Sprintf("no request %q; did you mean %s?", arg, shown(typed)) + seeList
	case c.containers[typed] != "":
		return fmt.Sprintf("no request %q; did you mean the %s %s?", arg, c.containers[typed], shown(typed)) + seeList
	case len(named) == 1:
		return fmt.Sprintf("%q is not a reference; did you mean %s?", arg, shown(named[0])) + seeList
	case len(named) > 1:
		return fmt.Sprintf("%q is a name, not a reference; did you mean one of: %s?", arg, listed(named)) + seeList
	}
	return unknown(c, arg, typed, shaped)
}

// unknown says that arg, which stands for the reference typed, names
// nothing in the workspace c: with the one thing a typing mistake away,
// when there is exactly one, or what a reference looks like when arg is
// not one.
func unknown(c contents, arg, typed string, shaped bool) string {
	var near []string
	for _, ref := range c.refs(func(r saved) bool { return mistyped(typed, string(r.ref)) }) {
		near = append(near, shown(ref))
	}
	for ref, kind := range c.containers {
		if mistyped(typed, ref) {
			near = append(near, "the "+kind+" "+shown(ref))
		}
	}
	switch {
	case len(near) == 1:
		return fmt.Sprintf("no request %q; did you mean %s?", arg, near[0]) + seeList
	case shaped:
		return fmt.Sprintf("no request %q", arg) + seeList
	}
	example := "demo/hello"
	if len(c.requests) > 0 {
		example = shown(string(c.requests[0].ref))
	}
	return fmt.Sprintf("%q is not a reference; references look like %s", arg, example) + seeList
}

// shortName is the longest last part of a reference in which one typing
// mistake is all that is forgiven; a longer one is forgiven two. In a
// short name two changes make another word, as put-ok is to get-ok.
const shortName = 6

// mistyped reports whether typed is ref with a typing mistake or two in
// its last part: both are in the same collection or folder.
func mistyped(typed, ref string) bool {
	in, last := path.Split(typed)
	parent, name := path.Split(ref)
	allowed := 2
	if utf8.RuneCountInString(last) <= shortName {
		allowed = 1
	}
	return in == parent && distance(last, name) <= allowed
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
