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

// single reports whether the path can lead to one value only.
func (p jsonPath) single() bool { return p.path.Query().Singular() != nil }

// maxPlaces bounds placesOf for a document searched with a path that can
// lead to several values. A large ordinary response stays well below it.
const maxPlaces = 20_000_000

// placesOf is how many steps the places of all the values in v take
// together, v being depth steps down. The library keeps them all for a path
// such as $..*, so a small response of deeply nested lists would take
// gigabytes.
func placesOf(v any, depth int) int {
	n := depth
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			n += placesOf(item, depth+1)
		}
	case map[string]any:
		for _, item := range v {
			n += placesOf(item, depth+1)
		}
	}
	return n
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
	if p.single() {
		return nodes[0].Node, true
	}
	nodes.Sort()
	list := make([]any, len(nodes))
	for i, n := range nodes {
		list[i] = n.Node
	}
	return list, true
}
