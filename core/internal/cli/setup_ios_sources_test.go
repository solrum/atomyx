package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"dev.atomyx/internal/assets"
	"dev.atomyx/internal/device"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/version"
)

const (
	bundledSimulator = "SIM-1"
	bundledXcode     = "27A266a"
)

// toolchainRunner answers the read-only toolchain probes and records
// every command, so a test can tell whether anything was unpacked.
type toolchainRunner struct {
	mu    sync.Mutex
	names []string
}

func (r *toolchainRunner) Run(_ context.Context, name string, _ ...string) (process.Result, error) {
	r.mu.Lock()
	r.names = append(r.names, name)
	r.mu.Unlock()
	switch name {
	case "xcodebuild":
		return process.Result{Stdout: "Xcode 27.0\nBuild version " + bundledXcode + "\n"}, nil
	case "xcrun":
		return process.Result{Stdout: `{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-18-2":[{"udid":"` + bundledSimulator + `"}]}}`}, nil
	}
	return process.Result{}, nil
}

func (r *toolchainRunner) ran(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range r.names {
		if n == name {
			return true
		}
	}
	return false
}

// bundledInstall builds a release install that ships the runner and
// the iOS agent sources, and returns its share with an empty cache root.
func bundledInstall(t *testing.T, protocol int) (assets.Share, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	share := filepath.Join(root, "share", "atomyx")
	manifest := `{"schemaVersion":1,"archive":"runner.zip","xcodeBuild":"` + bundledXcode + `","deploymentTarget":"17.0","architectures":["arm64"],"agentProtocolVersion":` + strconv.Itoa(protocol) + `}`
	for path, body := range map[string]string{
		filepath.Join(share, "ios", "simulator-runner", "manifest.json"): manifest,
		filepath.Join(share, "ios", "simulator-runner", "runner.zip"):    "zip",
		filepath.Join(share, "ios", "ios-agent", "project.yml"):          "name: AtomyxDriver",
		filepath.Join(root, "atomyx"):                                    "bin",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return assets.Locate("", filepath.Join(root, "atomyx")), t.TempDir()
}

func runBundledIOSSetup(t *testing.T, protocol int, flags map[string]FlagValue, host HostCommand) (setupReport, *toolchainRunner, string) {
	t.Helper()
	share, cache := bundledInstall(t, protocol)
	runner := &toolchainRunner{}
	t.Chdir(t.TempDir())
	t.Setenv("ATOMYX_IOS_DRIVER_DIR", "")
	t.Setenv("ATOMYX_BUNDLE_ID", "")
	t.Setenv("ATOMYX_DEV_TEAM", "")
	t.Setenv("ATOMYX_CODE_SIGN_STYLE", "")
	t.Setenv("ATOMYX_PROVISIONING_PROFILE_SPECIFIER", "")

	var stdout, stderr bytes.Buffer
	deps := setupDeps(t, &stdout, &stderr)
	deps.Probe = fixedProbe{{ID: bundledSimulator, Platform: device.PlatformIOS, Name: "Simulator", Kind: device.KindSimulator, State: device.StateOnline}}
	deps.Tools = fakeTools{"xcrun": "/usr/bin/xcrun", "xcodegen": "/opt/bin/xcodegen"}
	deps.HostCommand = host
	deps.IosSources = device.NewIosSources(device.IosSourcesDeps{Share: share, Runner: runner, CacheRoot: cache, Version: "1.2.3", Architecture: "arm64"})
	flags["--platform"] = "ios"
	flags["--json"] = true
	code := Setup(context.Background(), deps, flags)
	return decodeSetupReport(t, stdout.Bytes(), stderr.String(), code), runner, cache
}

func TestIOSSetupCheckLeavesTheCacheUntouchedWhenThePrebuiltRunnerFits(t *testing.T) {
	report, runner, cache := runBundledIOSSetup(t, version.AgentProtocolVersion, map[string]FlagValue{"--device": bundledSimulator, "--check": true}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", "", nil))

	if project := report.Steps[1]; project.Status != "ok" || !strings.Contains(project.Message, "prebuilt") {
		t.Errorf("project step = %+v, want the prebuilt runner accepted", project)
	}
	if entries, _ := os.ReadDir(cache); len(entries) != 0 {
		t.Errorf("--check wrote into the cache: %v", entries)
	}
	if runner.ran("ditto") {
		t.Error("--check unpacked the runner")
	}
}

func TestIOSSetupCheckLeavesTheCacheUntouchedWhenItWouldBuildFromSources(t *testing.T) {
	report, runner, cache := runBundledIOSSetup(t, version.AgentProtocolVersion+1, map[string]FlagValue{"--device": bundledSimulator, "--check": true}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", "", nil))

	if project := report.Steps[1]; project.Status != "manual" || !strings.Contains(project.Remedy, "without --check") {
		t.Errorf("project step = %+v, want a manual step that names the fix", project)
	}
	if entries, _ := os.ReadDir(cache); len(entries) != 0 {
		t.Errorf("--check copied the sources into the cache: %v", entries)
	}
	if runner.ran("ditto") {
		t.Error("--check unpacked the runner")
	}
}

func TestIOSSetupFixCopiesTheSourcesIntoTheCacheAndGeneratesThereOnly(t *testing.T) {
	var generated string
	host := func(ctx context.Context, name string, args ...string) (string, error) {
		if name != "make" {
			return hostTools(t, "/Applications/Xcode.app/Contents/Developer", "", nil)(ctx, name, args...)
		}
		generated = args[1]
		writeIOSProject(t, generated, "dev.atomyx.driver.host")
		return "", nil
	}
	report, _, cache := runBundledIOSSetup(t, version.AgentProtocolVersion+1, map[string]FlagValue{"--device": bundledSimulator}, host)

	if project := report.Steps[1]; project.Status != "fixed" {
		t.Fatalf("project step = %+v", project)
	}
	if !strings.HasPrefix(generated, filepath.Join(cache, "atomyx", "1.2.3", "ios-agent-")) {
		t.Errorf("the project was generated in %s, want an ios-agent entry of the cache", generated)
	}
	if _, err := os.Stat(filepath.Join(generated, "project.yml")); err != nil {
		t.Errorf("the bundled sources were not copied: %v", err)
	}
}
