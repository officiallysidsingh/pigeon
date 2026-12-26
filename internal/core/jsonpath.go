package core

import (
	"errors"
	"strings"

	"github.com/theory/jsonpath"
)

// jsonPath is a path to values in a JSON document, as RFC 9535 defines it.
// This file is the only one that knows the library behind it.
type jsonPath struct{ path *jsonpath.Path }

func parsePath(s string) (jsonPath, error) {
	p, err := jsonpath.Parse(s)
	if err != nil {
		return jsonPath{}, errors.New(strings.TrimPrefix(err.Error(), "jsonpath: "))
	}
	return jsonPath{p}, nil
}

// find is what the path leads to in doc, as decodeJSON read it: the value,
// for a path that can lead to one only, and otherwise the list of them, in
// the order of their places, since an object gives its own in any order. ok
// is false when there is none; null is one.
func (p jsonPath) find(doc any) (v any, ok bool) {
	nodes := p.path.SelectLocated(doc)
	if len(nodes) == 0 {
		return nil, false
	}
	if p.path.Query().Singular() != nil {
		return nodes[0].Node, true
	}
	nodes.Sort()
	list := make([]any, len(nodes))
	for i, n := range nodes {
		list[i] = n.Node
	}
	return list, true
}
