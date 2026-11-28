package orchestra

import (
	"reflect"
	"testing"

	"dev.atomyx/internal/wire"
)

func attrNode(attrs map[string]string, children ...wire.TreeNodeWire) wire.TreeNodeWire {
	return wire.TreeNodeWire{Attributes: attrs, Children: children}
}

func TestIsInteractive(t *testing.T) {
	tests := []struct {
		name string
		node wire.TreeNodeWire
		want bool
	}{
		{"clickable", wire.TreeNodeWire{Attributes: map[string]string{}, Clickable: boolPtr(true)}, true},
		{"clickable-false", wire.TreeNodeWire{Attributes: map[string]string{}, Clickable: boolPtr(false)}, false},
		{"focused", wire.TreeNodeWire{Attributes: map[string]string{}, Focused: boolPtr(true)}, true},
		{"text-field", attrNode(map[string]string{AttrRole: "text-field"}), true},
		{"secure-text-field", attrNode(map[string]string{AttrRole: "secure-text-field"}), true},
		{"search-field", attrNode(map[string]string{AttrRole: "search-field"}), true},
		{"checkbox", attrNode(map[string]string{AttrRole: "checkbox"}), true},
		{"switch", attrNode(map[string]string{AttrRole: "switch"}), true},
		{"slider", attrNode(map[string]string{AttrRole: "slider"}), true},
		{"radio-button", attrNode(map[string]string{AttrRole: "radio-button"}), true},
		{"plain-text", attrNode(map[string]string{AttrRole: "text", AttrText: "hi"}), false},
		{"no-state", attrNode(map[string]string{}), false},
		{"hidden-clickable", wire.TreeNodeWire{Attributes: map[string]string{}, Clickable: boolPtr(true), Visible: boolPtr(false)}, false},
		{"visible-clickable", wire.TreeNodeWire{Attributes: map[string]string{}, Clickable: boolPtr(true), Visible: boolPtr(true)}, true},
		{"disabled-clickable", wire.TreeNodeWire{Attributes: map[string]string{}, Clickable: boolPtr(true), Enabled: boolPtr(false)}, true},
		{"hidden-input", wire.TreeNodeWire{Attributes: map[string]string{AttrRole: "switch"}, Visible: boolPtr(false)}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isInteractive(tc.node); got != tc.want {
				t.Fatalf("isInteractive = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIsStructural(t *testing.T) {
	tests := []struct {
		name string
		node wire.TreeNodeWire
		want bool
	}{
		{"bare-container", attrNode(map[string]string{AttrRole: "container", "bounds": "0,0,1,1"}), true},
		{"bare-other", attrNode(map[string]string{AttrRole: "other"}), true},
		{"unlabeled-image", attrNode(map[string]string{AttrRole: "image"}), false},
		{"no-role", attrNode(map[string]string{}), false},
		{"id", attrNode(map[string]string{AttrRole: "container", AttrID: "x"}), false},
		{"text", attrNode(map[string]string{AttrRole: "container", AttrText: "x"}), false},
		{"label", attrNode(map[string]string{AttrRole: "container", AttrLabel: "x"}), false},
		{"hint", attrNode(map[string]string{AttrRole: "container", AttrHint: "x"}), false},
		{"value", attrNode(map[string]string{AttrRole: "container", AttrValue: "x"}), false},
		{"ios-title", attrNode(map[string]string{AttrRole: "container", "ext:ios-title": "x"}), false},
		{"empty-content-strings", attrNode(map[string]string{AttrRole: "container", AttrText: "", AttrValue: ""}), true},
		{"clickable", wire.TreeNodeWire{Attributes: map[string]string{AttrRole: "container"}, Clickable: boolPtr(true)}, false},
		{"focused", wire.TreeNodeWire{Attributes: map[string]string{AttrRole: "container"}, Focused: boolPtr(true)}, false},
		{"selected", wire.TreeNodeWire{Attributes: map[string]string{AttrRole: "container"}, Selected: boolPtr(true)}, false},
		{"checked", wire.TreeNodeWire{Attributes: map[string]string{AttrRole: "container"}, Checked: boolPtr(true)}, false},
		{"selected-false", wire.TreeNodeWire{Attributes: map[string]string{AttrRole: "container"}, Selected: boolPtr(false)}, true},
		{"input-role-without-content", attrNode(map[string]string{AttrRole: "text-field"}), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isStructural(tc.node); got != tc.want {
				t.Fatalf("isStructural = %v, want %v", got, tc.want)
			}
		})
	}
}

func selectionTree() wire.TreeNodeWire {
	hiddenButton := wire.TreeNodeWire{
		Attributes: map[string]string{AttrRole: "button", AttrID: "ghost"},
		Clickable:  boolPtr(true),
		Visible:    boolPtr(false),
	}
	disabled := wire.TreeNodeWire{
		Attributes: map[string]string{AttrRole: "button", AttrID: "off"},
		Clickable:  boolPtr(true),
		Enabled:    boolPtr(false),
	}
	label := attrNode(map[string]string{AttrRole: "text", AttrText: "Title"})
	field := attrNode(map[string]string{AttrRole: "text-field", AttrID: "email"})
	inner := attrNode(map[string]string{AttrRole: "container"}, field)
	outer := attrNode(map[string]string{AttrRole: "container"}, label, inner, hiddenButton, disabled)
	return attrNode(map[string]string{AttrRole: "container"}, outer)
}

func entryIDs(entries []TreeEntry) []string {
	var out []string
	for _, e := range entries {
		key := e.Node.Attributes[AttrID]
		if key == "" {
			key = e.Node.Attributes[AttrText]
		}
		if key == "" {
			key = "-"
		}
		out = append(out, key)
	}
	return out
}

func entryDepths(entries []TreeEntry) []int {
	var out []int
	for _, e := range entries {
		out = append(out, e.Depth)
	}
	return out
}

func TestSelectNodes(t *testing.T) {
	tests := []struct {
		name       string
		selection  TreeSelection
		wantKeys   []string
		wantDepths []int
	}{
		{
			name:       "no-selection-keeps-everything",
			selection:  TreeSelection{},
			wantKeys:   []string{"-", "-", "Title", "-", "email", "ghost", "off"},
			wantDepths: []int{0, 1, 2, 2, 3, 2, 2},
		},
		{
			name:       "interactive-keeps-original-depth-and-descendants-of-dropped",
			selection:  TreeSelection{InteractiveOnly: true},
			wantKeys:   []string{"email", "off"},
			wantDepths: []int{3, 2},
		},
		{
			name:       "compact-drops-bare-containers-only",
			selection:  TreeSelection{Compact: true},
			wantKeys:   []string{"Title", "email", "ghost", "off"},
			wantDepths: []int{2, 3, 2, 2},
		},
		{
			name:       "both-combine",
			selection:  TreeSelection{InteractiveOnly: true, Compact: true},
			wantKeys:   []string{"email", "off"},
			wantDepths: []int{3, 2},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SelectNodes(selectionTree(), tc.selection)
			if keys := entryIDs(got); !reflect.DeepEqual(keys, tc.wantKeys) {
				t.Fatalf("keys = %v, want %v", keys, tc.wantKeys)
			}
			if depths := entryDepths(got); !reflect.DeepEqual(depths, tc.wantDepths) {
				t.Fatalf("depths = %v, want %v", depths, tc.wantDepths)
			}
		})
	}
}
