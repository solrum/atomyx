package device

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dev.atomyx/internal/assets"
	"dev.atomyx/internal/version"
)

func TestIosSourcesDoesNotRememberAFallbackCausedByAFailedProbe(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2", failXcode: true}
	sources := newTestSources(t, share, cache, runner)

	first := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if first.ProjectDir == "" || first.PrebuiltBuildDir != "" {
		t.Fatalf("a failed probe resolved to %+v, want the bundled sources", first)
	}
	second := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if second.PrebuiltBuildDir == "" {
		t.Fatalf("the next call resolved to %+v, want the prebuilt runner once the probe works", second)
	}
	third := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if third != second || runner.count("xcodebuild") != 2 {
		t.Fatalf("a definite choice was not remembered: %+v, xcodebuild ran %d times", third, runner.count("xcodebuild"))
	}
}

func TestIosSourcesRemembersAFallbackForAFactAboutTheBundle(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion+1))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	sources := newTestSources(t, share, cache, runner)

	sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if n := runner.count("xcodebuild"); n != 1 {
		t.Fatalf("a protocol mismatch was probed %d times, want 1", n)
	}
}

func TestIosSourcesChangedContentGetsANewDirectoryAndUnchangedReusesIt(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion+1))
	agentDir, _ := share.IosAgentDir()
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	resolve := func() IosSource {
		return newTestSources(t, share, cache, runner).Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	}

	first := resolve()
	if again := resolve(); again.ProjectDir != first.ProjectDir {
		t.Fatalf("unchanged sources moved the directory: %s then %s", first.ProjectDir, again.ProjectDir)
	}
	writeTestFile(t, filepath.Join(agentDir, "Tests", "Agent.swift"), "// agent changed")
	changed := resolve()
	if changed.ProjectDir == first.ProjectDir {
		t.Fatal("changed sources reused the stale directory")
	}
	if body, _ := os.ReadFile(filepath.Join(changed.ProjectDir, "Tests", "Agent.swift")); string(body) != "// agent changed" {
		t.Fatalf("the new directory holds %q", body)
	}
}

func TestIosSourcesChangedRunnerArchiveGetsANewDirectory(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runnerDir, _ := share.SimulatorRunnerDir()
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	resolve := func() IosSource {
		return newTestSources(t, share, cache, runner).Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	}

	first := resolve()
	if again := resolve(); again.PrebuiltBuildDir != first.PrebuiltBuildDir || runner.count("ditto") != 1 {
		t.Fatalf("an unchanged archive was unpacked again: %s then %s", first.PrebuiltBuildDir, again.PrebuiltBuildDir)
	}
	writeTestFile(t, filepath.Join(runnerDir, "runner.zip"), "another zip")
	changed := resolve()
	if changed.PrebuiltBuildDir == first.PrebuiltBuildDir || runner.count("ditto") != 2 {
		t.Fatalf("a changed archive reused %s", first.PrebuiltBuildDir)
	}
}

func TestIosSourcesRemovesAbandonedStagingButNotAFreshOne(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	versionDir := filepath.Join(cache, "atomyx", "1.2.3")
	stale := filepath.Join(versionDir, "ios-runner-dead.partial-1")
	fresh := filepath.Join(versionDir, "ios-runner-live.partial-2")
	for _, dir := range []string{stale, fresh} {
		writeTestFile(t, filepath.Join(dir, "f"), "x")
	}
	old := time.Now().Add(-2 * assets.StalePartialAge)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	sources := newTestSources(t, share, cache, runner)

	if got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", ""); got.PrebuiltBuildDir == "" {
		t.Fatalf("Resolve = %+v", got)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("an abandoned staging directory was kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("a fresh staging directory was removed: %v", err)
	}
}

func TestIosSourcesPeekWritesNothing(t *testing.T) {
	for _, manifest := range []string{testManifest(version.AgentProtocolVersion), testManifest(version.AgentProtocolVersion + 1)} {
		share, cache := bundledShare(t, manifest)
		runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
		sources := newTestSources(t, share, cache, runner)

		peeked := sources.Peek(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
		if peeked == (IosSource{}) {
			t.Fatal("Peek named no source")
		}
		if entries, _ := os.ReadDir(cache); len(entries) != 0 {
			t.Fatalf("Peek wrote into the cache: %v", entries)
		}
		if runner.count("ditto") != 0 {
			t.Fatal("Peek unpacked the runner")
		}
		if resolved := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", ""); resolved != peeked {
			t.Fatalf("Peek named %+v but Resolve chose %+v", peeked, resolved)
		}
	}
}

func TestIosSourcesPeekOnANilValueAndACheckoutNamesTheCheckout(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ATOMYX_IOS_DRIVER_DIR", "")
	var none *IosSources
	if got := none.Peek(context.Background(), testSimUDID, IosAgentKindSimulator, "", ""); got != (IosSource{}) {
		t.Fatalf("a nil Peek = %+v", got)
	}
	checkout := t.TempDir()
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	sources := newTestSources(t, share, cache, &sourcesRunner{})
	if got := sources.Peek(context.Background(), testSimUDID, IosAgentKindSimulator, checkout, ""); got.ProjectDir != checkout {
		t.Fatalf("Peek = %+v, want the checkout", got)
	}
}
