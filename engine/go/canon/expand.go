package canon

import (
	"errors"

	"gopkg.in/yaml.v3"
)

// The most a YAML document may hold once its aliases are expanded: each alias
// is read again where it is used, so a few hundred bytes of nested aliases
// stand for gigabytes (actionstate#3139's review).
const (
	maxExpandedNodes = 200_000
	maxExpandedBytes = 16 << 20
)

var (
	// ErrExpansion is a document that is too large once its aliases are expanded.
	ErrExpansion = errors.New("the YAML is too large once its aliases are expanded (at most 200000 values and 16 MiB of text)")
	// ErrRecursiveAlias is a document an alias makes part of itself.
	ErrRecursiveAlias = errors.New("a recursive YAML alias is not supported")
)

// CheckExpansion refuses a document that code walking it alias by alias cannot
// safely read. It costs no more than the limits it enforces.
func CheckExpansion(n *yaml.Node) error {
	nodes, size, recursive := 0, 0, false
	open := map[*yaml.Node]bool{}
	var walk func(*yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		if n.Kind == yaml.AliasNode {
			n = n.Alias
		}
		if open[n] {
			recursive = true
			return false // a reader stops here too: nothing past it is expanded
		}
		nodes, size = nodes+1, size+len(n.Value)
		if nodes > maxExpandedNodes || size > maxExpandedBytes {
			return false
		}
		open[n] = true
		defer delete(open, n)
		for _, c := range n.Content {
			if !walk(c) {
				return false
			}
		}
		return true
	}
	switch {
	case walk(n):
		return nil
	case recursive:
		return ErrRecursiveAlias
	}
	return ErrExpansion
}

// CheckFile is CheckExpansion over a file's text, before it is decoded field by
// field: the limits hold for the whole file, not for each field. Text that is
// not YAML passes, for the decoder that reads it to report.
func CheckFile(data []byte) error {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil {
		return nil
	}
	return CheckExpansion(&doc)
}
