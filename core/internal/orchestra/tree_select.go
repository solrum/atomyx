package orchestra

import "dev.atomyx/internal/wire"

// inputRoles lists the canonical roles that take user input or a
// toggle, so a node holding one is actionable even when the platform
// does not mark it clickable.
var inputRoles = map[string]bool{
	"text-field":        true,
	"secure-text-field": true,
	"search-field":      true,
	"checkbox":          true,
	"switch":            true,
	"slider":            true,
	"radio-button":      true,
}

// TreeSelection chooses which nodes SelectNodes keeps. The zero value
// keeps every node.
type TreeSelection struct {
	// InteractiveOnly keeps only actionable, visible nodes.
	InteractiveOnly bool
	// Compact drops structural nodes that carry no content and no
	// active state.
	Compact bool
}

// TreeEntry is one node of a selected, flattened tree together with its
// nesting depth in the original tree. Node still holds its children.
type TreeEntry struct {
	Node  wire.TreeNodeWire
	Depth int
}

// IsInputRole reports whether role is a canonical input or toggle role.
func IsInputRole(role string) bool { return inputRoles[role] }

// IsInteractive reports whether node is worth acting on: it is not
// known to be hidden, and it is clickable, focused, or has an input
// role. A disabled node still counts, so a caller sees that it exists.
// A node whose visibility is unreported is treated as visible.
func IsInteractive(node wire.TreeNodeWire) bool {
	if isFalse(node.Visible) {
		return false
	}
	return isTrue(node.Clickable) || isTrue(node.Focused) || IsInputRole(node.Attributes[AttrRole])
}

// IsStructural reports whether node only groups other nodes: it has no
// id, text, label, hint or value, is not in an active state, and has no
// input role.
func IsStructural(node wire.TreeNodeWire) bool {
	for _, key := range []string{AttrID, AttrText, AttrLabel, AttrHint, AttrValue} {
		if node.Attributes[key] != "" {
			return false
		}
	}
	if isTrue(node.Clickable) || isTrue(node.Focused) || isTrue(node.Selected) || isTrue(node.Checked) {
		return false
	}
	return !IsInputRole(node.Attributes[AttrRole])
}

// SelectNodes walks root in pre-order and returns the nodes that pass
// selection, each with its depth in root. A node that is dropped does
// not hide its descendants: they are still considered at their own
// depth.
func SelectNodes(root wire.TreeNodeWire, selection TreeSelection) []TreeEntry {
	var out []TreeEntry
	var walk func(node wire.TreeNodeWire, depth int)
	walk = func(node wire.TreeNodeWire, depth int) {
		keep := (!selection.InteractiveOnly || IsInteractive(node)) &&
			(!selection.Compact || !IsStructural(node))
		if keep {
			out = append(out, TreeEntry{Node: node, Depth: depth})
		}
		for _, child := range node.Children {
			walk(child, depth+1)
		}
	}
	walk(root, 0)
	return out
}

func isFalse(flag *bool) bool { return flag != nil && !*flag }
