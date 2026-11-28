package device

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"dev.atomyx/internal/assets"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/version"
)

const (
	testSimUDID    = "SIM-0001"
	testXcodeBuild = "27A266a"
)

// sourcesRunner answers the commands IosSources runs and unpacks a
// stand-in runner archive when asked to, so no Xcode is needed.
type sourcesRunner struct {
	mu      sync.Mutex
	calls   []string
	xcode   string
	runtime string
	noPack  bool
	// failXcode makes the next xcodebuild call fail, as a probe that
	// timed out does.
	failXcode bool
	// extraUDID is a second simulator the listing reports.
	extraUDID string
	// dittoArgs holds the arguments of the last unpack.
	dittoArgs []string
	// xattrArgs holds the arguments of the last quarantine clear.
	xattrArgs []string
}

func (r *sourcesRunner) Run(_ context.Context, name string, args ...string) (process.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name)
	switch name {
	case "xcodebuild":
		if r.failXcode {
			r.failXcode = false
			return process.Result{}, context.DeadlineExceeded
		}
		return process.Result{Stdout: "Xcode 27.0\nBuild version " + r.xcode + "\n"}, nil
	case "xcrun":
		devices := `{"udid":"` + testSimUDID + `"}`
		if r.extraUDID != "" {
			devices += `,{"udid":"` + r.extraUDID + `"}`
		}
		return process.Result{Stdout: `{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-` + r.runtime + `":[` + devices + `]}}`}, nil
	case "ditto":
		r.dittoArgs = append([]string(nil), args...)
		if r.noPack {
			return process.Result{}, nil
		}
		dest := args[len(args)-1]
		return process.Result{}, os.MkdirAll(filepath.Join(dest, "Products", "Debug-iphonesimulator"), 0o755)
	case "xattr":
		r.xattrArgs = append([]string(nil), args...)
	}
	return process.Result{}, nil
}

func (r *sourcesRunner) count(name string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.calls {
		if c == name {
			n++
		}
	}
	return n
}

func writeTestFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testManifest(protocol int) string {
	return `{"schemaVersion":1,"archive":"runner.zip","xcodeBuild":"` + testXcodeBuild + `","deploymentTarget":"17.0","architectures":["arm64"],"agentProtocolVersion":` + strconv.Itoa(protocol) + `}`
}

// bundledShare builds a share directory holding a runner and agent
// sources, and returns it with an empty cache root.
func bundledShare(t *testing.T, manifest string) (assets.Share, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	share := filepath.Join(root, "share", "atomyx")
	writeTestFile(t, filepath.Join(share, "ios", "simulator-runner", "manifest.json"), manifest)
	writeTestFile(t, filepath.Join(share, "ios", "simulator-runner", "runner.zip"), "zip")
	writeTestFile(t, filepath.Join(share, "ios", "ios-agent", "project.yml"), "name: AtomyxDriver")
	writeTestFile(t, filepath.Join(share, "ios", "ios-agent", "Tests", "Agent.swift"), "// agent")
	exe := filepath.Join(root, "atomyx")
	writeTestFile(t, exe, "bin")
	return assets.Locate("", exe), t.TempDir()
}

// inEntry reports whether dir is a fingerprinted cache entry of the
// given kind under the test release's cache.
func inEntry(dir, cache, kind string) bool {
	return strings.HasPrefix(dir, filepath.Join(cache, "atomyx", "1.2.3", kind+"-"))
}

func newTestSources(t *testing.T, share assets.Share, cache string, runner process.Runner) *IosSources {
	t.Helper()
	// A source checkout above the test's working directory must not
	// win over the bundled files.
	t.Chdir(t.TempDir())
	t.Setenv("ATOMYX_IOS_DRIVER_DIR", "")
	return NewIosSources(IosSourcesDeps{Share: share, Runner: runner, CacheRoot: cache, Version: "1.2.3", Architecture: "arm64"})
}

func TestIosSourcesSourceCheckoutWins(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	sources := newTestSources(t, share, cache, runner)
	checkout := t.TempDir()

	got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, checkout, "")
	if got.ProjectDir != checkout || got.PrebuiltBuildDir != "" {
		t.Fatalf("Resolve = %+v, want the configured checkout", got)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("a source checkout ran commands: %v", runner.calls)
	}
}

func TestIosSourcesPrebuiltWhenTheManifestMatches(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	sources := newTestSources(t, share, cache, runner)

	got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	want := got.PrebuiltBuildDir
	if !inEntry(want, cache, "ios-runner") || got.ProjectDir != "" {
		t.Fatalf("Resolve = %+v, want the prebuilt runner in an ios-runner entry of %s", got, cache)
	}
	if _, err := os.Stat(filepath.Join(want, "Build", "Products")); err != nil {
		t.Fatalf("the runner was not unpacked: %v", err)
	}

	sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if n := runner.count("ditto"); n != 1 {
		t.Fatalf("ditto ran %d times for one target, want 1", n)
	}

	again := NewIosSources(IosSourcesDeps{Share: share, Runner: runner, CacheRoot: cache, Version: "1.2.3", Architecture: "arm64"})
	again.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if n := runner.count("ditto"); n != 1 {
		t.Fatalf("a second process unpacked the runner again: ditto ran %d times", n)
	}
}

func TestIosSourcesFallsBackToBundledSourcesOnEachMismatch(t *testing.T) {
	tests := []struct {
		name     string
		manifest string
		xcode    string
		runtime  string
		arch     string
	}{
		{"other protocol", testManifest(version.AgentProtocolVersion + 1), testXcodeBuild, "18-2", "arm64"},
		{"other Xcode build", testManifest(version.AgentProtocolVersion), "26A1", "18-2", "arm64"},
		{"other architecture", testManifest(version.AgentProtocolVersion), testXcodeBuild, "18-2", "amd64"},
		{"runtime below the deployment target", testManifest(version.AgentProtocolVersion), testXcodeBuild, "16-4", "arm64"},
		{"unreadable manifest", "{", testXcodeBuild, "18-2", "arm64"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			share, cache := bundledShare(t, tc.manifest)
			runner := &sourcesRunner{xcode: tc.xcode, runtime: tc.runtime}
			sources := newTestSources(t, share, cache, runner)
			sources.deps.Architecture = tc.arch

			got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
			want := got.ProjectDir
			if !inEntry(want, cache, "ios-agent") || got.PrebuiltBuildDir != "" {
				t.Fatalf("Resolve = %+v, want the bundled sources in an ios-agent entry of %s", got, cache)
			}
			if _, err := os.Stat(filepath.Join(want, "project.yml")); err != nil {
				t.Fatalf("the sources were not copied: %v", err)
			}
			if runner.count("ditto") != 0 {
				t.Fatal("a mismatched runner was unpacked")
			}
		})
	}
}

func TestIosSourcesDeviceBuildsFromBundledSourcesWithoutProbing(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	sources := newTestSources(t, share, cache, runner)

	got := sources.Resolve(context.Background(), "DEVICE-1", IosAgentKindDevice, "", "")
	if got.ProjectDir == "" || got.PrebuiltBuildDir != "" {
		t.Fatalf("Resolve = %+v, want bundled sources for a device", got)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("a device target ran commands: %v", runner.calls)
	}
}

func TestIosSourcesCacheIsKeyedByVersionAndCopiedOnce(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion+1))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	sources := newTestSources(t, share, cache, runner)

	first := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	marker := filepath.Join(first.ProjectDir, "local-edit")
	writeTestFile(t, marker, "kept")

	again := NewIosSources(IosSourcesDeps{Share: share, Runner: runner, CacheRoot: cache, Version: "1.2.3", Architecture: "arm64"})
	second := again.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if second.ProjectDir != first.ProjectDir {
		t.Fatalf("same version moved the cache: %s then %s", first.ProjectDir, second.ProjectDir)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("a second resolve rewrote the cache: %v", err)
	}

	other := NewIosSources(IosSourcesDeps{Share: share, Runner: runner, CacheRoot: cache, Version: "1.2.4", Architecture: "arm64"})
	third := other.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if third.ProjectDir == first.ProjectDir || !strings.Contains(third.ProjectDir, "1.2.4") {
		t.Fatalf("another version shares the cache: %s", third.ProjectDir)
	}
}

func TestIosSourcesNothingBundledFindsNothing(t *testing.T) {
	sources := newTestSources(t, assets.Share{}, t.TempDir(), &sourcesRunner{})
	if got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", ""); got != (IosSource{}) {
		t.Fatalf("Resolve = %+v, want nothing", got)
	}
	var nilSources *IosSources
	if got := nilSources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", ""); got != (IosSource{}) {
		t.Fatalf("a nil IosSources resolved %+v", got)
	}
}

func TestIosSourcesBrokenUnpackFallsBackToSources(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2", noPack: true}
	sources := newTestSources(t, share, cache, runner)

	got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if got.ProjectDir == "" || got.PrebuiltBuildDir != "" {
		t.Fatalf("Resolve = %+v, want a fallback to the sources", got)
	}
	if entries, _ := filepath.Glob(filepath.Join(cache, "atomyx", "1.2.3", "ios-runner-*")); len(entries) != 0 {
		t.Fatalf("a partial runner was left in the cache: %v", entries)
	}
}

func TestIosSourcesUnpackDoesNotCarryTheQuarantineMark(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"}
	sources := newTestSources(t, share, cache, runner)

	got := sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	if got.PrebuiltBuildDir == "" {
		t.Fatalf("Resolve = %+v, want the prebuilt runner", got)
	}
	if !slices.Contains(runner.dittoArgs, "--noqtn") {
		t.Errorf("ditto arguments %v lack --noqtn", runner.dittoArgs)
	}
	want := []string{"-dr", "com.apple.quarantine"}
	if len(runner.xattrArgs) != 3 || !slices.Equal(runner.xattrArgs[:2], want) || !strings.HasPrefix(runner.xattrArgs[2], cache) {
		t.Errorf("xattr arguments = %v, want %v and the unpacked tree", runner.xattrArgs, want)
	}
}
