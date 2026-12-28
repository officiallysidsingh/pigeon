package engine

import (
	"errors"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/store"
)

// Plan is what a run sends, in order.
type Plan struct {
	Ref      store.Ref // the collection, the folder or the one request
	Requests []store.Ref
	Absent   []Absent
}

// Absent is a name in the running order of the collection or folder at Ref
// that nothing in it has.
type Absent struct {
	Ref  store.Ref
	Type store.NodeType
	Name string
}

// BrokenFilesError lists the problem of every file that has to be read for a
// run and cannot be.
type BrokenFilesError struct{ Errs []error }

// Error is every problem, one a line.
func (e *BrokenFilesError) Error() string { return errors.Join(e.Errs...).Error() }

// Plan lists the requests a run of ref sends: those of a collection or
// folder and of every folder in it, in their running order, or the one
// request. A request goes before a folder of the same name, unless folder is
// set, which leaves requests out. Nothing there is store.ErrNotFound. When a
// file of what is run, or of a folder or collection above it, cannot be read
// the error is a *BrokenFilesError.
func (e *Engine) Plan(ref store.Ref, folder bool) (Plan, error) {
	nodes, err := e.Store.Tree()
	if err != nil {
		return Plan{}, err
	}
	path := pathTo(nodes, ref, folder)
	if path == nil {
		return Plan{}, store.ErrNotFound
	}
	p, last := Plan{Ref: ref}, len(path)-1
	var broken []error
	for _, n := range path[:last] {
		if n.Err != nil {
			broken = append(broken, n.Err)
		}
	}
	broken = append(broken, p.add(path[last])...)
	if broken != nil {
		return Plan{}, &BrokenFilesError{Errs: broken}
	}
	return p, nil
}

// pathTo is the nodes from one of nodes down to the one at ref, or nil when
// there is none. With folder set that one is not a request.
func pathTo(nodes []store.Node, ref store.Ref, folder bool) []store.Node {
	var container []store.Node
	for _, n := range nodes {
		isRequest := n.Type == store.NodeRequest
		switch {
		case n.Ref == ref && isRequest && !folder:
			return []store.Node{n}
		case n.Ref == ref && !isRequest:
			container = []store.Node{n}
		case !isRequest && strings.HasPrefix(string(ref), string(n.Ref)+"/"):
			if below := pathTo(n.Children, ref, folder); below != nil {
				return append([]store.Node{n}, below...)
			}
		}
	}
	return container
}

// add adds n and everything below it to p, and returns the problems of the
// files that cannot be read.
func (p *Plan) add(n store.Node) []error {
	var broken []error
	if n.Err != nil {
		broken = append(broken, n.Err)
	}
	if n.Type == store.NodeRequest {
		p.Requests = append(p.Requests, n.Ref)
	}
	for _, name := range n.Absent {
		p.Absent = append(p.Absent, Absent{Ref: n.Ref, Type: n.Type, Name: name})
	}
	for _, c := range n.Children {
		broken = append(broken, p.add(c)...)
	}
	return broken
}
