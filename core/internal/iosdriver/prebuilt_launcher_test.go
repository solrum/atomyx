package iosdriver_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dev.atomyx/internal/iosdriver"
)

func prebuiltLauncher(t *testing.T, buildDir string, kind iosdriver.Kind) *iosdriver.XctestLauncher {
	t.Helper()
	runner := &fakeXcodebuildRunner{}
	return iosdriver.NewXctestLauncher(runner, runner, &fakeClock{}, iosdriver.LaunchConfig{
		PrebuiltBuildDir: buildDir, Kind: kind, UDID: "SIM-1",
	})
}

func TestXctestLauncher_Prebuilt_NeedsNoProject(t *testing.T) {
	buildDir := t.TempDir()
	app := filepath.Join(buildDir, "Build", "Products", "Debug-iphonesimulator", "AtomyxDriverAgent-Runner.app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	l := prebuiltLauncher(t, buildDir, iosdriver.KindSimulator)

	if err := l.EnsureBuilt(context.Background()); err != nil {
		t.Fatalf("EnsureBuilt = %v, want no build and no project needed", err)
	}
	product, reason := l.InspectBuildProduct(context.Background())
	if reason != "" || product.Path != app {
		t.Fatalf("InspectBuildProduct = %+v, %q, want the prebuilt product as current", product, reason)
	}
}

func TestXctestLauncher_Prebuilt_MissingProductFailsWithAnError(t *testing.T) {
	l := prebuiltLauncher(t, t.TempDir(), iosdriver.KindSimulator)

	err := l.EnsureBuilt(context.Background())
	var launchErr *iosdriver.XctestLauncherError
	if !errors.As(err, &launchErr) || !strings.Contains(launchErr.Message, "prebuilt runner product is missing") {
		t.Fatalf("EnsureBuilt = %v, want a prebuilt-missing launcher error", err)
	}
}

func TestXctestLauncher_Prebuilt_IsIgnoredForADevice(t *testing.T) {
	l := prebuiltLauncher(t, t.TempDir(), iosdriver.KindDevice)

	err := l.EnsureBuilt(context.Background())
	var launchErr *iosdriver.XctestLauncherError
	if !errors.As(err, &launchErr) || launchErr.Code != iosdriver.XctestErrNoProject {
		t.Fatalf("EnsureBuilt = %v, want the missing-project error a device launch reports", err)
	}
}
