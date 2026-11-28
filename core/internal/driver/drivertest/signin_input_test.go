package drivertest

import (
	"strings"
	"testing"

	"dev.atomyx/internal/wire"
)

func fieldNode(label, bounds string) wire.TreeNodeWire {
	return wire.TreeNodeWire{Attributes: map[string]string{"label": label, "bounds": bounds}}
}

func TestCheckFieldsFit(t *testing.T) {
	screen := wire.Size{Width: 852, Height: 393}
	tests := []struct {
		name    string
		email   wire.TreeNodeWire
		pass    *wire.TreeNodeWire
		wantErr string
	}{
		{name: "both fit", email: fieldNode("Email", "24,113,828,169"), pass: ptr(fieldNode("Password", "24,180,828,230"))},
		{name: "password pushed out reports an empty frame", email: fieldNode("Email", "24,113,828,169"), pass: ptr(fieldNode("Password", "0,0,0,0"))},
		{name: "password missing", email: fieldNode("Email", "24,113,828,169"), wantErr: "no Password field"},
		{name: "email empty frame", email: fieldNode("Email", "0,0,0,0"), pass: ptr(fieldNode("Password", "24,180,828,230")), wantErr: "no Email field"},
		{name: "password outside the screen", email: fieldNode("Email", "24,113,828,169"), pass: ptr(fieldNode("Password", "24,380,828,430")), wantErr: "Password bounds"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := wire.TreeNodeWire{Attributes: map[string]string{}, Children: []wire.TreeNodeWire{tc.email}}
			if tc.pass != nil {
				root.Children = append(root.Children, *tc.pass)
			}
			err := checkFieldsFit(root, screen)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func ptr(n wire.TreeNodeWire) *wire.TreeNodeWire { return &n }

func TestKeyboardAtScreenBottom(t *testing.T) {
	screen := wire.Size{Width: 926, Height: 428}
	tests := []struct {
		name   string
		bottom float64
		want   bool
	}{
		{"touches the edge", 428, true},
		{"home indicator gap seen on a phone", 425, true},
		{"at the inset limit", 407, true},
		{"floating above the edge", 400, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := keyboardAtScreenBottom(wire.Bounds{Top: 248, Bottom: tc.bottom}, screen); got != tc.want {
				t.Errorf("keyboardAtScreenBottom(bottom %v) = %v, want %v", tc.bottom, got, tc.want)
			}
		})
	}
}
