package assets

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFingerprintTreeFollowsContentAndNothingElse(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, dir := range []string{a, b} {
		writeFile(t, filepath.Join(dir, "project.yml"), "name: x")
		writeFile(t, filepath.Join(dir, "Tests", "Agent.swift"), "// agent")
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(b, "project.yml"), old, old); err != nil {
		t.Fatal(err)
	}
	first, err := FingerprintTree(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != fingerprintLength {
		t.Fatalf("fingerprint %q has %d digits, want %d", first, len(first), fingerprintLength)
	}
	if same, _ := FingerprintTree(b); same != first {
		t.Errorf("a different mtime changed the fingerprint: %s then %s", first, same)
	}

	writeFile(t, filepath.Join(b, "Tests", "Agent.swift"), "// changed")
	if changed, _ := FingerprintTree(b); changed == first {
		t.Error("changed content kept the fingerprint")
	}
	writeFile(t, filepath.Join(b, "Tests", "Agent.swift"), "// agent")
	if err := os.Rename(filepath.Join(b, "Tests", "Agent.swift"), filepath.Join(b, "Tests", "Other.swift")); err != nil {
		t.Fatal(err)
	}
	if renamed, _ := FingerprintTree(b); renamed == first {
		t.Error("a renamed file kept the fingerprint")
	}
}

func TestFingerprintTreeSeesAPermissionChange(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	writeFile(t, script, "#!/bin/sh")
	before, _ := FingerprintTree(dir)
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	if after, _ := FingerprintTree(dir); after == before {
		t.Error("a mode change kept the fingerprint")
	}
}

func TestFingerprintTreeOfAMissingDirectoryFails(t *testing.T) {
	if _, err := FingerprintTree(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("a missing directory was fingerprinted")
	}
}

func TestFingerprintFilesCoversEveryFile(t *testing.T) {
	dir := t.TempDir()
	manifest, archive := filepath.Join(dir, "manifest.json"), filepath.Join(dir, "runner.zip")
	writeFile(t, manifest, "{}")
	writeFile(t, archive, "zip")
	first, err := FingerprintFiles(manifest, archive)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := FingerprintFiles(manifest, archive); again != first {
		t.Error("the same files gave two fingerprints")
	}
	writeFile(t, archive, "zip2")
	if changed, _ := FingerprintFiles(manifest, archive); changed == first {
		t.Error("a changed archive kept the fingerprint")
	}
	writeFile(t, archive, "zip")
	writeFile(t, manifest, `{"a":1}`)
	if changed, _ := FingerprintFiles(manifest, archive); changed == first {
		t.Error("a changed manifest kept the fingerprint")
	}
	if _, err := FingerprintFiles(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing file was fingerprinted")
	}
}

func TestEntryDirNamesTheKindAndTheFingerprint(t *testing.T) {
	root := t.TempDir()
	got := EntryDir(root, "1.0.0", "ios-agent", "abc123")
	if want := filepath.Join(root, "atomyx", "1.0.0", "ios-agent-abc123"); got != want {
		t.Errorf("EntryDir = %q, want %q", got, want)
	}
	if EntryDir(root, "1.0.0", "ios-agent", "abc124") == got {
		t.Error("two fingerprints share a directory")
	}
}
