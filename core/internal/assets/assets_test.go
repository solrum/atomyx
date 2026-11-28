package assets

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func installShare(t *testing.T, root string) string {
	t.Helper()
	share := filepath.Join(root, "share", "atomyx")
	writeFile(t, filepath.Join(share, "android", "atomyx-agent.apk"), "apk")
	writeFile(t, filepath.Join(share, "ios", "simulator-runner", "manifest.json"), "{}")
	writeFile(t, filepath.Join(share, "ios", "ios-agent", "project.yml"), "name: x")
	return share
}

func TestLocateNextToTheExecutable(t *testing.T) {
	root := realTempDir(t)
	share := installShare(t, root)
	exe := filepath.Join(root, "atomyx")
	writeFile(t, exe, "bin")

	got := Locate("", exe)
	if got.Dir() != share {
		t.Fatalf("Dir = %q, want %q", got.Dir(), share)
	}
}

func TestLocateOneLevelAboveABinDirectory(t *testing.T) {
	root := realTempDir(t)
	share := installShare(t, root)
	exe := filepath.Join(root, "bin", "atomyx")
	writeFile(t, exe, "bin")

	if got := Locate("", exe); got.Dir() != share {
		t.Fatalf("Dir = %q, want %q", got.Dir(), share)
	}
}

func TestLocateFollowsASymlinkedExecutable(t *testing.T) {
	root := realTempDir(t)
	share := installShare(t, root)
	real := filepath.Join(root, "atomyx")
	writeFile(t, real, "bin")
	linkDir := t.TempDir()
	link := filepath.Join(linkDir, "atomyx")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	if got := Locate("", link); got.Dir() != share {
		t.Fatalf("Dir = %q, want %q", got.Dir(), share)
	}
}

func TestLocateOverrideWins(t *testing.T) {
	root := t.TempDir()
	installShare(t, root)
	exe := filepath.Join(root, "atomyx")
	writeFile(t, exe, "bin")
	other := t.TempDir()

	if got := Locate(other, exe); got.Dir() != other {
		t.Fatalf("Dir = %q, want the override %q", got.Dir(), other)
	}
}

func TestLocateMissingOverrideDoesNotFallBack(t *testing.T) {
	root := t.TempDir()
	installShare(t, root)
	exe := filepath.Join(root, "atomyx")
	writeFile(t, exe, "bin")

	if got := Locate(filepath.Join(root, "absent"), exe); got.Dir() != "" {
		t.Fatalf("Dir = %q, want empty", got.Dir())
	}
}

func TestLocateFindsNothingWithoutAShareDirectory(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "atomyx")
	writeFile(t, exe, "bin")

	if got := Locate("", exe); got.Dir() != "" {
		t.Fatalf("Dir = %q, want empty", got.Dir())
	}
	if got := Locate("", ""); got.Dir() != "" {
		t.Fatalf("empty executable: Dir = %q, want empty", got.Dir())
	}
	if got := Locate("", filepath.Join(root, "missing")); got.Dir() != "" {
		t.Fatalf("missing executable: Dir = %q, want empty", got.Dir())
	}
}

func TestAccessors(t *testing.T) {
	root := t.TempDir()
	share := installShare(t, root)
	s := Share{dir: share}

	if path, ok := s.AndroidAPK(); !ok || path != filepath.Join(share, "android", "atomyx-agent.apk") {
		t.Errorf("AndroidAPK = %q, %v", path, ok)
	}
	if dir, ok := s.SimulatorRunnerDir(); !ok || dir != filepath.Join(share, "ios", "simulator-runner") {
		t.Errorf("SimulatorRunnerDir = %q, %v", dir, ok)
	}
	if dir, ok := s.IosAgentDir(); !ok || dir != filepath.Join(share, "ios", "ios-agent") {
		t.Errorf("IosAgentDir = %q, %v", dir, ok)
	}
}

func TestAccessorsReportMissingParts(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "ios", "simulator-runner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "ios", "ios-agent"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := Share{dir: root}

	if _, ok := s.AndroidAPK(); ok {
		t.Error("AndroidAPK found without a file")
	}
	if _, ok := s.SimulatorRunnerDir(); ok {
		t.Error("SimulatorRunnerDir found without a manifest")
	}
	if _, ok := s.IosAgentDir(); ok {
		t.Error("IosAgentDir found without project.yml")
	}
	var zero Share
	if _, ok := zero.AndroidAPK(); ok {
		t.Error("zero Share reports an APK")
	}
}

func TestFromEnvironmentHonorsTheOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvShareDir, dir)
	if got := FromEnvironment(); got.Dir() != dir {
		t.Fatalf("Dir = %q, want %q", got.Dir(), dir)
	}
}
