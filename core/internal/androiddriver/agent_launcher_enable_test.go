package androiddriver_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"dev.atomyx/internal/androiddriver"
	"dev.atomyx/internal/process"
)

func TestAgentLauncher_EnableAccessibility_ReplacesTheServiceListWithoutInstalling(t *testing.T) {
	runner := process.NewFake()
	l := androiddriver.NewAgentLauncher(runner, newFakeClock(0), newFakeHealthProber(), androiddriver.AgentLauncherOptions{Serial: "S1"})

	if err := l.EnableAccessibility(context.Background()); err != nil {
		t.Fatalf("EnableAccessibility() error = %v", err)
	}

	wantArgs := [][]string{
		{"-s", "S1", "shell", "settings", "delete", "secure", "enabled_accessibility_services"},
		{"-s", "S1", "shell", "settings", "put", "secure", "enabled_accessibility_services", "dev.atomyx.agent/dev.atomyx.agent.service.AtomyxAccessibilityService"},
	}
	invocations := runner.Invocations()
	if len(invocations) != len(wantArgs) {
		t.Fatalf("adb invocations = %+v, want %d calls", invocations, len(wantArgs))
	}
	for i, want := range wantArgs {
		if !equalArgs(invocations[i].Args, want) {
			t.Fatalf("invocation[%d] args = %v, want %v", i, invocations[i].Args, want)
		}
	}
}

func TestAgentLauncher_EnableAccessibility_WriteFailureIsARebindError(t *testing.T) {
	runner := process.NewFake()
	runner.Default = process.Result{}
	runner.DefaultErr = errors.New("settings refused")
	l := androiddriver.NewAgentLauncher(runner, newFakeClock(0), newFakeHealthProber(), androiddriver.AgentLauncherOptions{Serial: "S1"})

	var launcherErr *androiddriver.AgentLauncherError
	if err := l.EnableAccessibility(context.Background()); !errors.As(err, &launcherErr) || launcherErr.Code != androiddriver.ErrCodeRebindFailed {
		t.Fatalf("EnableAccessibility() error = %v, want a rebind-failed launcher error", err)
	}
}

func TestResolveAgentAPK(t *testing.T) {
	existing := newTestAPK(t)
	if path, found := androiddriver.ResolveAgentAPK(existing, ""); path != existing || !found {
		t.Errorf("explicit existing file: %q, %v", path, found)
	}
	missing := filepath.Join(t.TempDir(), "missing.apk")
	if path, found := androiddriver.ResolveAgentAPK(missing, ""); path != missing || found {
		t.Errorf("explicit missing file: %q, %v", path, found)
	}
	t.Setenv("ATOMYX_ANDROID_APK", existing)
	if path, found := androiddriver.ResolveAgentAPK("", ""); path != existing || !found {
		t.Errorf("environment fallback: %q, %v", path, found)
	}
}

func TestResolveAgentAPKOrder(t *testing.T) {
	t.Setenv("ATOMYX_ANDROID_APK", "")
	elsewhere := t.TempDir()
	t.Chdir(elsewhere)
	bundled := newTestAPK(t)

	if path, found := androiddriver.ResolveAgentAPK("", bundled); path != bundled || !found {
		t.Errorf("bundled APK with no source tree: %q, %v", path, found)
	}

	sourceTree := t.TempDir()
	built := filepath.Join(sourceTree, "platforms", "android-agent", "app", "build", "outputs", "apk", "debug", "app-debug.apk")
	if err := os.MkdirAll(filepath.Dir(built), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(built, []byte("apk"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sourceTree)
	if path, found := androiddriver.ResolveAgentAPK("", bundled); path != built || !found {
		t.Errorf("source tree build must win over the bundled APK: %q, %v", path, found)
	}

	envAPK := newTestAPK(t)
	t.Setenv("ATOMYX_ANDROID_APK", envAPK)
	if path, found := androiddriver.ResolveAgentAPK("", bundled); path != envAPK || !found {
		t.Errorf("environment must win over the source tree: %q, %v", path, found)
	}
}

func TestResolveAgentAPKIgnoresAMissingBundledAPK(t *testing.T) {
	t.Setenv("ATOMYX_ANDROID_APK", "")
	t.Chdir(t.TempDir())
	missing := filepath.Join(t.TempDir(), "absent.apk")

	if path, found := androiddriver.ResolveAgentAPK("", missing); path == missing || found {
		t.Errorf("a missing bundled APK was selected: %q, %v", path, found)
	}
}
