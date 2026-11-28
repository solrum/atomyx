package drivertest

import (
	"testing"

	"dev.atomyx/internal/wire"
)

func TestFindPrefixedTextStopsAtFirstLineBreak(t *testing.T) {
	cases := []struct {
		name  string
		label string
		want  string
	}{
		{"merged semantics label", "Tap count: 3\nTap\nCount: 3", "3"},
		{"plain label", "Tap count: 3", "3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := wire.TreeNodeWire{
				Attributes: map[string]string{},
				Children: []wire.TreeNodeWire{
					{Attributes: map[string]string{"label": tc.label}},
				},
			}
			got, ok := findPrefixedText(root, tapCountPrefix)
			if !ok || got != tc.want {
				t.Fatalf("findPrefixedText = %q, %v, want %q, true", got, ok, tc.want)
			}
		})
	}
}

func tapScreen(root, target string) wire.TreeNodeWire {
	return wire.TreeNodeWire{
		Attributes: map[string]string{"bounds": root},
		Children: []wire.TreeNodeWire{
			{Attributes: map[string]string{"id": tapTargetID, "bounds": target}},
		},
	}
}

func TestLayoutSettleAcceptsAnOffCenterTargetOnceStable(t *testing.T) {
	var s layoutSettle
	screen := tapScreen("0,0,2400,1080", "300,400,900,600")
	for i := 1; i < layoutStableReads; i++ {
		if s.observe(screen) {
			t.Fatalf("settled after %d reads, want %d", i, layoutStableReads)
		}
	}
	if !s.observe(screen) {
		t.Fatalf("an off-center target with stable bounds did not settle after %d reads", layoutStableReads)
	}
}

func TestLayoutSettleRestartsWhenTheTargetMoves(t *testing.T) {
	var s layoutSettle
	stale := tapScreen("0,0,2400,1080", "100,400,700,600")
	turned := tapScreen("0,0,2400,1080", "900,400,1500,600")
	s.observe(stale)
	s.observe(stale)
	if s.observe(turned) {
		t.Fatal("settled on the read where the target moved")
	}
	s.observe(turned)
	if !s.observe(turned) {
		t.Fatal("did not settle after the moved target held still")
	}
}

func TestLayoutSettleRejectsATargetOutsideTheRoot(t *testing.T) {
	var s layoutSettle
	outside := tapScreen("0,0,1080,2400", "300,2300,900,2600")
	for i := 0; i < layoutStableReads+2; i++ {
		if s.observe(outside) {
			t.Fatal("settled with the target outside the root")
		}
	}
}

func TestLayoutSettleTrustsAnUnreadableHierarchy(t *testing.T) {
	var s layoutSettle
	if !s.observe(wire.TreeNodeWire{Attributes: map[string]string{}}) {
		t.Fatal("a hierarchy without bounds must not block the tap")
	}
}
