package store

import (
	"fmt"
	"path/filepath"
	"slices"
)

// OrderKeptError is the error of a change that was made while the running
// order of the collection or folder it was made in could not be saved after
// it. The order is then as it was, which does no harm: a name in it that is
// not there is passed over.
type OrderKeptError struct {
	Ref Ref // where the item is now; empty when it was deleted
	Err error
}

// Error says that the order was not saved, and why.
func (e *OrderKeptError) Error() string { return "the order could not be saved: " + e.Err.Error() }

// Unwrap returns the reason.
func (e *OrderKeptError) Unwrap() error { return e.Err }

// readMeta reads the metadata file of a collection or folder into v, whose
// running order is order.
func readMeta(dir, file string, v versioned, order *[]string) error {
	path := filepath.Join(dir, file)
	if err := readYAML(path, v); err != nil {
		return err
	}
	for i, name := range *order {
		if slices.Contains((*order)[:i], name) {
			return &FileError{Path: path, Err: fmt.Errorf("order names %q twice", name)}
		}
	}
	return nil
}

// sortByOrder puts the nodes that order names first, as it has them, and
// leaves the others as they are after those. A request goes before a folder
// of the same file name. It returns the names that no node has.
func sortByOrder(nodes []Node, order []string) (absent []string) {
	place := func(n Node) int {
		if i := slices.Index(order, n.Ref.base()); i >= 0 {
			return i
		}
		return len(order)
	}
	slices.SortStableFunc(nodes, func(a, b Node) int {
		pa, pb := place(a), place(b)
		if pa == pb && pa < len(order) {
			return int(b.Type) - int(a.Type)
		}
		return pa - pb
	})
	for _, name := range order {
		if !slices.ContainsFunc(nodes, func(n Node) bool { return n.Ref.base() == name }) {
			absent = append(absent, name)
		}
	}
	return absent
}

// ordered is the running order of a collection or folder, and how to write
// another in its place.
type ordered struct {
	names []string
	save  func(names []string) error
}

// orderOf reads the running order of the collection or folder at ref.
func (s *Store) orderOf(ref Ref) (ordered, error) {
	if ref.depth() == 1 {
		c, err := s.LoadCollection(ref)
		return ordered{c.Order, func(names []string) error {
			c.Order = names
			return s.SaveCollection(ref, c)
		}}, err
	}
	f, err := s.LoadFolder(ref)
	return ordered{f.Order, func(names []string) error {
		f.Order = names
		return s.SaveFolder(ref, f)
	}}, err
}

// Shift moves the request or folder at ref one place up (by is -1) or down
// (1) in the running order of the collection or folder it is in, and writes
// the whole order there. It reports false, and writes nothing, when ref is
// at that end already. Collections have no order.
func (s *Store) Shift(ref Ref, by int) (bool, error) {
	if _, _, err := s.locate(ref); err != nil {
		return false, err
	}
	if ref.depth() == 1 {
		return false, ErrInvalidRef
	}
	o, err := s.orderOf(ref.parent())
	if err != nil {
		return false, err
	}
	nodes, _, err := s.children(ref.parent(), o.names)
	if err != nil {
		return false, err
	}
	names := fileNames(nodes)
	from := slices.Index(names, ref.base())
	to := from + by
	if to < 0 || to >= len(names) {
		return false, nil
	}
	names[from], names[to] = names[to], names[from]
	err = o.save(names)
	return err == nil, err
}

// fileNames lists the file names of nodes, once each.
func fileNames(nodes []Node) []string {
	var out []string
	for _, n := range nodes {
		if name := n.Ref.base(); !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// follow edits the running order of the collection or folder at parent after
// a change to something in it, which is at ref now. An order that stays as it
// was is not written, and one that cannot be read is left alone: its file
// shows as broken. Its error is an *OrderKeptError.
func (s *Store) follow(parent, ref Ref, edit func(names []string) []string) error {
	if parent == "" {
		return nil // collections have no order
	}
	o, err := s.orderOf(parent)
	if err != nil {
		return nil
	}
	names := edit(slices.Clone(o.names))
	if slices.Equal(names, o.names) {
		return nil
	}
	if err := o.save(names); err != nil {
		return &OrderKeptError{Ref: ref, Err: err}
	}
	return nil
}

// removed is an edit that takes name out of an order.
func removed(name string) func([]string) []string {
	return func(names []string) []string {
		return slices.DeleteFunc(names, func(n string) bool { return n == name })
	}
}

// swapped is an edit that puts others in the place of name. One of them that
// was left in the order by something now gone is taken out of its old place.
// An order without name stays as it is.
func swapped(name string, others ...string) func([]string) []string {
	return func(names []string) []string {
		if !slices.Contains(names, name) {
			return names
		}
		names = slices.DeleteFunc(names, func(n string) bool { return n != name && slices.Contains(others, n) })
		i := slices.Index(names, name)
		return slices.Replace(names, i, i+1, others...)
	}
}
