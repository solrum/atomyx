package orchestra

import "dev.atomyx/internal/wire"

// actionableRoles lists the canonical roles that take user input or a
// toggle, so a node holding one is actionable even when the platform
// does not mark it clickable.
var actionableRoles = map[string]bool{
	"text-field":        true,
	"secure-text-field": true,
	"search-field":      true,
	"checkbox":          true,
	"switch":            true,
	"slider":            true,
	"radio-button":      true,
}

// layoutRoles lists the canonical roles that carry no meaning of their
// own: the roles both drivers emit for a pure layout container, and for
// a class they cannot classify.
var layoutRoles = map[string]bool{
	"container": true,
	"other":     true,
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

// isActionableRole reports whether role is a canonical input or toggle role.
func isActionableRole(role string) bool { return actionableRoles[role] }

// isInteractive reports whether node is worth acting on: it is not
// known to be hidden, and it is clickable, focused, or has an input
// role. A disabled node still counts, so a caller sees that it exists.
// A node whose visibility is unreported is treated as visible.
func isInteractive(node wire.TreeNodeWire) bool {
	if isFalse(node.Visible) {
		return false
	}
	return isTrue(node.Clickable) || isTrue(node.Focused) || isActionableRole(node.Attributes[AttrRole])
}

// isStructural reports whether node only groups other nodes: its role
// is a layout role, it has no id, text, label, hint, value or iOS
// title, and it is not in an active state. A node of any other role,
// such as an unlabeled image, is kept.
func isStructural(node wire.TreeNodeWire) bool {
	if !layoutRoles[node.Attributes[AttrRole]] {
		return false
	}
	for _, key := range []string{AttrID, AttrText, AttrLabel, AttrHint, AttrValue, "ext:ios-title"} {
		if node.Attributes[key] != "" {
			return false
		}
	}
	return !isTrue(node.Clickable) && !isTrue(node.Focused) && !isTrue(node.Selected) && !isTrue(node.Checked)
}

// SelectNodes walks root in pre-order and returns the nodes that pass
// selection, each with its depth in root. A node that is dropped does
// not hide its descendants: they are still considered at their own
// depth.
func SelectNodes(root wire.TreeNodeWire, selection TreeSelection) []TreeEntry {
	var out []TreeEntry
	var walk func(node wire.TreeNodeWire, depth int)
	walk = func(node wire.TreeNodeWire, depth int) {
		keep := (!selection.InteractiveOnly || isInteractive(node)) &&
			(!selection.Compact || !isStructural(node))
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
