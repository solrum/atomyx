package setup

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeAccessibility struct {
	agent    bool
	others   []string
	readErr  error
	enableEr error
	enables  int
}

func (f *fakeAccessibility) AccessibilityServices(context.Context, string) (bool, []string, error) {
	return f.agent, f.others, f.readErr
}

func (f *fakeAccessibility) EnableAgentAccessibility(context.Context, string) error {
	f.enables++
	return f.enableEr
}

func TestAndroidAccessibilityCheck(t *testing.T) {
	ctx := context.Background()
	on := &fakeAccessibility{agent: true}
	if got := NewAndroidAccessibilityStep("s1", on).Check(ctx); got.Status != StatusOK {
		t.Errorf("enabled: %+v", got)
	}
	off := &fakeAccessibility{others: []string{"com.a/.One", "com.b/.Two"}}
	got := NewAndroidAccessibilityStep("s1", off).Check(ctx)
	if got.Status != StatusManual || !strings.Contains(got.Message, "disables the other enabled accessibility services: com.a/.One, com.b/.Two") {
		t.Errorf("not enabled lists the others: %+v", got)
	}
	if off.enables != 0 {
		t.Error("Check must never enable the service")
	}
	none := NewAndroidAccessibilityStep("s1", &fakeAccessibility{}).Check(ctx)
	if !strings.Contains(none.Message, "disables any other enabled accessibility service") {
		t.Errorf("no others still warns: %+v", none)
	}
	failed := NewAndroidAccessibilityStep("s1", &fakeAccessibility{readErr: errors.New("no shell")}).Check(ctx)
	if failed.Status != StatusFailed {
		t.Errorf("read error: %+v", failed)
	}
}

func TestAndroidAccessibilityFix(t *testing.T) {
	ctx := context.Background()
	control := &fakeAccessibility{others: []string{"com.a/.One"}}
	got := NewAndroidAccessibilityStep("s1", control).Fix(ctx)
	if got.Status != StatusFixed || control.enables != 1 || !strings.Contains(got.Message, "now disabled: com.a/.One") {
		t.Errorf("fix: %+v enables=%d", got, control.enables)
	}
	quiet := NewAndroidAccessibilityStep("s1", &fakeAccessibility{}).Fix(ctx)
	if strings.Contains(quiet.Message, "disabled") {
		t.Errorf("no previous services means no disabled list: %+v", quiet)
	}
	failed := NewAndroidAccessibilityStep("s1", &fakeAccessibility{enableEr: errors.New("denied")}).Fix(ctx)
	if failed.Status != StatusFailed || failed.Remedy == "" {
		t.Errorf("enable error: %+v", failed)
	}
}
