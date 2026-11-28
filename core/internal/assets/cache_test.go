package assets

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCacheDirIsKeyedByVersion(t *testing.T) {
	root := t.TempDir()
	a := CacheDir(root, "1.0.0")
	b := CacheDir(root, "1.1.0")
	if a == b {
		t.Fatalf("two versions share %q", a)
	}
	if want := filepath.Join(root, "atomyx", "1.0.0"); a != want {
		t.Errorf("CacheDir = %q, want %q", a, want)
	}
}

func TestCacheDirKeepsAHostileVersionInsideTheRoot(t *testing.T) {
	root := t.TempDir()
	for _, version := range []string{"", ".", "..", "../escape", "a/b"} {
		got := CacheDir(root, version)
		rel, err := filepath.Rel(filepath.Join(root, "atomyx"), got)
		if err != nil || rel == ".." || filepath.Dir(rel) != "." {
			t.Errorf("version %q: CacheDir = %q escapes the cache root", version, got)
		}
	}
}

func TestCopyOnceCopiesOnceAndKeepsPermissions(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "a", "file.txt"), "hello")
	script := filepath.Join(src, "run.sh")
	writeFile(t, script, "#!/bin/sh")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "cache", "ios-agent")

	copied, err := CopyOnce(src, dst)
	if err != nil || !copied {
		t.Fatalf("first CopyOnce = %v, %v, want a copy", copied, err)
	}
	if body, err := os.ReadFile(filepath.Join(dst, "a", "file.txt")); err != nil || string(body) != "hello" {
		t.Fatalf("copied file = %q, %v", body, err)
	}
	if info, err := os.Stat(filepath.Join(dst, "run.sh")); err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("script mode = %v, %v", info, err)
	}

	writeFile(t, filepath.Join(src, "a", "file.txt"), "changed")
	copied, err = CopyOnce(src, dst)
	if err != nil || copied {
		t.Fatalf("second CopyOnce = %v, %v, want no copy", copied, err)
	}
	if body, _ := os.ReadFile(filepath.Join(dst, "a", "file.txt")); string(body) != "hello" {
		t.Fatalf("second call rewrote the cache: %q", body)
	}
}

func TestCopyOnceLeavesNoPartialDirectoryOnFailure(t *testing.T) {
	parent := t.TempDir()
	dst := filepath.Join(parent, "ios-agent")

	if _, err := CopyOnce(filepath.Join(parent, "missing"), dst); err == nil {
		t.Fatal("CopyOnce of a missing source succeeded")
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("leftover entries after a failed copy: %v", entries)
	}
}

func TestCopyOnceSkipsSymlinks(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "real.txt"), "x")
	if err := os.Symlink(filepath.Join(src, "real.txt"), filepath.Join(src, "link.txt")); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "out")
	if _, err := CopyOnce(src, dst); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "link.txt")); err == nil {
		t.Error("symlink was copied")
	}
}

func TestCopyOnceKeepsSeparateDirectoriesForSeparateContent(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "one")
	root := t.TempDir()
	first, _ := FingerprintTree(src)
	dirOne := EntryDir(root, "dev", "ios-agent", first)
	if _, err := CopyOnce(src, dirOne); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(src, "a.txt"), "two")
	second, _ := FingerprintTree(src)
	dirTwo := EntryDir(root, "dev", "ios-agent", second)
	if dirTwo == dirOne {
		t.Fatal("changed content maps to the same directory")
	}
	copied, err := CopyOnce(src, dirTwo)
	if err != nil || !copied {
		t.Fatalf("CopyOnce into the new directory = %v, %v", copied, err)
	}
	if body, _ := os.ReadFile(filepath.Join(dirOne, "a.txt")); string(body) != "one" {
		t.Errorf("the first directory was rewritten: %q", body)
	}
	if body, _ := os.ReadFile(filepath.Join(dirTwo, "a.txt")); string(body) != "two" {
		t.Errorf("the new directory holds %q", body)
	}
	if again, _ := FingerprintTree(src); EntryDir(root, "dev", "ios-agent", again) != dirTwo {
		t.Error("unchanged content moved the directory")
	}
}

func TestPrunePartialsRemovesOnlyStaleStagingDirectories(t *testing.T) {
	parent := t.TempDir()
	stale := filepath.Join(parent, "ios-agent-abc.partial-111")
	fresh := filepath.Join(parent, "ios-agent-abc.partial-222")
	real := filepath.Join(parent, "ios-agent-abc")
	for _, dir := range []string{stale, fresh, real} {
		writeFile(t, filepath.Join(dir, "f"), "x")
	}
	old := time.Now().Add(-2 * StalePartialAge)
	for _, dir := range []string{stale, real} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}

	PrunePartials(parent, StalePartialAge)

	if _, err := os.Stat(stale); err == nil {
		t.Error("a stale staging directory was kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("a fresh staging directory was removed: %v", err)
	}
	if _, err := os.Stat(real); err != nil {
		t.Errorf("a finished directory was removed: %v", err)
	}
}

func TestCopyOncePrunesAbandonedStagingBeforeCopying(t *testing.T) {
	parent := t.TempDir()
	stale := filepath.Join(parent, "ios-agent-abc.partial-111")
	writeFile(t, filepath.Join(stale, "f"), "x")
	old := time.Now().Add(-2 * StalePartialAge)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	writeFile(t, filepath.Join(src, "a.txt"), "x")

	if _, err := CopyOnce(src, filepath.Join(parent, "ios-agent-abc")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("CopyOnce left the abandoned staging directory")
	}
}
