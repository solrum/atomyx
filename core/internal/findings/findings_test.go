package findings

import (
	"reflect"
	"testing"
)

func TestNormalizeTitle(t *testing.T) {
	cases := map[string]string{
		"Crash on Login!":                 "crash on login",
		"  Crash   on\tlogin ":            "crash on login",
		"Cart shows 3 items, expected 12": "cart shows # items expected #",
		"Cart shows 7 items, expected 90": "cart shows # items expected #",
		"":                                "",
	}
	for in, want := range cases {
		if got := NormalizeTitle(in); got != want {
			t.Errorf("NormalizeTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSignatureOf(t *testing.T) {
	f := Finding{
		Title:       "Checkout fails in com.example.shop",
		Description: "The call returns AGENT_NOT_READY",
	}
	want := Signature{Title: "checkout fails in com example shop", App: "com.example.shop", Code: "AGENT_NOT_READY"}
	if got := SignatureOf(f); got != want {
		t.Fatalf("SignatureOf = %+v, want %+v", got, want)
	}
}

func TestSignatureOfAppFromTitleOnly(t *testing.T) {
	f := Finding{Title: "Crash", Description: "opened com.android.chrome via www.example.com"}
	if got := SignatureOf(f).App; got != "" {
		t.Fatalf("App = %q, want empty", got)
	}
}

func TestSignatureOfSkipsWebHosts(t *testing.T) {
	cases := map[string]string{
		"Crash at www.example.com":                  "",
		"Crash at api.example.com":                  "",
		"Crash at www.example.com in com.example.x": "com.example.x",
		"Crash in com.example.app":                  "com.example.app",
		"Crash in dev.example.tools.dev":            "dev.example.tools.dev",
	}
	for title, want := range cases {
		if got := SignatureOf(Finding{Title: title}).App; got != want {
			t.Errorf("App(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestSignatureOfNoAppOrCode(t *testing.T) {
	got := SignatureOf(Finding{Title: "Plain", Description: "nothing special, version 1.2"})
	if got.App != "" || got.Code != "" {
		t.Fatalf("expected empty App and Code, got %+v", got)
	}
}

func TestGroupFindingsMergesAndOrders(t *testing.T) {
	all := []Finding{
		{RunName: "b", Title: "Cart shows 3 items", Timestamp: 200},
		{RunName: "a", Title: "Cart shows 9 items", Timestamp: 100},
		{RunName: "a", Title: "Cart shows 1 items", Timestamp: 300},
		{RunName: "c", Title: "Other bug", Timestamp: 900},
	}
	groups := GroupFindings(all)
	if len(groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(groups))
	}
	g := groups[0]
	if g.Count != 3 || g.FirstSeen != 100 || g.LastSeen != 300 {
		t.Fatalf("first group = %+v", g)
	}
	if !reflect.DeepEqual(g.RunNames, []string{"a", "b"}) {
		t.Fatalf("RunNames = %v", g.RunNames)
	}
	if groups[1].Signature.Title != "other bug" {
		t.Fatalf("second group = %+v", groups[1])
	}
}

func TestGroupFindingsSeparatesByAppAndCode(t *testing.T) {
	all := []Finding{
		{Title: "Crash com.example.one", Timestamp: 1},
		{Title: "Crash com.example.two", Timestamp: 2},
		{Title: "Crash", Description: "BAD_CODE", Timestamp: 3},
	}
	if got := len(GroupFindings(all)); got != 3 {
		t.Fatalf("groups = %d, want 3", got)
	}
}

func TestGroupFindingsTieBreaksByRecency(t *testing.T) {
	all := []Finding{
		{Title: "Old", Timestamp: 1},
		{Title: "New", Timestamp: 5},
	}
	groups := GroupFindings(all)
	if groups[0].Signature.Title != "new" {
		t.Fatalf("order = %+v", groups)
	}
}

func TestGroupFindingsEmpty(t *testing.T) {
	got := GroupFindings(nil)
	if got == nil || len(got) != 0 {
		t.Fatalf("got %#v, want empty non-nil slice", got)
	}
}
