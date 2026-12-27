package store

import (
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/officiallysidsingh/pigeon/internal/core"
)

// NodeType says what a tree node is.
type NodeType int

// The node types.
const (
	NodeCollection NodeType = iota
	NodeFolder
	NodeRequest
)

// Node is one entry of the workspace tree. A request that cannot be loaded
// still appears, with Err set to a *FileError.
type Node struct {
	Ref      Ref
	Name     string
	Type     NodeType
	Kind     core.Kind // requests only
	Label    string    // requests only: the HTTP method, or "gRPC"
	Err      error
	Children []Node
	// Absent lists the names in the running order of a collection or folder
	// that nothing in it has.
	Absent []string
}

// Tree returns every collection with its folders and requests. Broken files
// show up as nodes with Err set; they never fail the whole tree.
func (s *Store) Tree() ([]Node, error) {
	dir := s.dirPath("")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &FileError{Path: dir, Err: err}
	}
	var nodes []Node
	for _, e := range entries {
		if e.IsDir() {
			nodes = append(nodes, s.dirNode(Ref(e.Name()), NodeCollection))
		}
	}
	sortNodes(nodes)
	return nodes, nil
}

// dirNode builds the node for a collection or folder and everything below it.
func (s *Store) dirNode(ref Ref, typ NodeType) Node {
	n := Node{Ref: ref, Type: typ}
	var order []string
	if typ == NodeCollection {
		c, err := s.LoadCollection(ref)
		n.Name, n.Err, order = c.Name, err, c.Order
	} else {
		f, err := s.LoadFolder(ref)
		n.Name, n.Err, order = f.Name, err, f.Order
	}
	if n.Err != nil {
		n.Name = ref.base()
	}
	var err error
	if n.Children, n.Absent, err = s.children(ref, order); err != nil && n.Err == nil {
		n.Err = err
	}
	return n
}

// children lists the folders and requests directly inside a directory:
// those in order first, as it has them, then folders, then requests, each
// sorted by name. It also returns the names in order that are not there.
func (s *Store) children(ref Ref, order []string) (nodes []Node, absent []string, err error) {
	dir := s.dirPath(ref)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, &FileError{Path: dir, Err: err}
	}
	var folders, requests []Node
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.IsDir():
			folders = append(folders, s.dirNode(ref.join(name), NodeFolder))
		case e.Type().IsRegular() && isRequestFile(name):
			stem := strings.TrimSuffix(name, ext)
			requests = append(requests, s.requestNode(ref.join(stem), stem))
		}
	}
	sortNodes(folders)
	sortNodes(requests)
	nodes = slices.Concat(folders, requests)
	return nodes, sortByOrder(nodes, order), nil
}

func isRequestFile(name string) bool {
	stem, ok := strings.CutSuffix(name, ext)
	return ok && stem != "" && !reserved(stem)
}

func (s *Store) requestNode(ref Ref, stem string) Node {
	n := Node{Ref: ref, Type: NodeRequest, Name: stem}
	r, err := loadRequestFile(s.filePath(ref))
	if err != nil {
		n.Err = err
		return n
	}
	n.Name, n.Kind, n.Label = r.Name, r.Kind, label(r)
	return n
}

func label(r core.Request) string {
	if r.Kind == core.KindGRPC {
		return "gRPC"
	}
	return r.REST.Method
}

func sortNodes(nodes []Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := strings.ToLower(nodes[i].Name), strings.ToLower(nodes[j].Name)
		if a != b {
			return a < b
		}
		return nodes[i].Ref < nodes[j].Ref
	})
}
