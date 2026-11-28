package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
)

const sourcesTestSimulator = "SIM-1"

// recordingSources answers the runner choice with a fixed source and
// counts how it was asked, so a test can tell a read-only look from a
// request to prepare files.
type recordingSources struct {
	source  device.IosSource
	peeks   int
	resolve int
	udid    string
}

func (r *recordingSources) Peek(_ context.Context, udid string, _ device.IosAgentKind, _, _ string) device.IosSource {
	r.peeks++
	r.udid = udid
	return r.source
}

func (r *recordingSources) Resolve(_ context.Context, udid string, _ device.IosAgentKind, _, _ string) device.IosSource {
	r.resolve++
	r.udid = udid
	return r.source
}

func runSourcesSetup(t *testing.T, sources IosRunnerSources, flags map[string]FlagValue, host HostCommand) setupReport {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("ATOMYX_IOS_DRIVER_DIR", "")
	t.Setenv("ATOMYX_BUNDLE_ID", "")
	t.Setenv("ATOMYX_DEV_TEAM", "")
	t.Setenv("ATOMYX_CODE_SIGN_STYLE", "")
	t.Setenv("ATOMYX_PROVISIONING_PROFILE_SPECIFIER", "")

	var stdout, stderr bytes.Buffer
	deps := setupDeps(t, &stdout, &stderr)
	deps.Probe = fixedProbe{{ID: sourcesTestSimulator, Platform: device.PlatformIOS, Name: "Simulator", Kind: device.KindSimulator, State: device.StateOnline}}
	deps.Tools = fakeTools{"xcrun": "/usr/bin/xcrun", "xcodegen": "/opt/bin/xcodegen"}
	deps.HostCommand = host
	deps.IosSources = sources
	flags["--platform"] = "ios"
	flags["--json"] = true
	flags["--device"] = sourcesTestSimulator
	code := Setup(context.Background(), deps, flags)
	return decodeSetupReport(t, stdout.Bytes(), stderr.String(), code)
}

func TestIOSSetupCheckOnlyPeeksAtTheRunnerSource(t *testing.T) {
	cases := map[string]device.IosSource{
		"prebuilt runner": {PrebuiltBuildDir: "/cache/ios-runner-0123456789abcdef"},
		"bundled sources": {ProjectDir: "/cache/ios-agent-0123456789abcdef"},
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			sources := &recordingSources{source: source}
			report := runSourcesSetup(t, sources, map[string]FlagValue{"--check": true}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", "", nil))

			if sources.resolve != 0 || sources.peeks != 1 || sources.udid != sourcesTestSimulator {
				t.Errorf("--check peeked %d times and resolved %d times for %q, want one peek and no resolve", sources.peeks, sources.resolve, sources.udid)
			}
			project := report.Steps[1]
			if source.PrebuiltBuildDir != "" && (project.Status != "ok" || !strings.Contains(project.Message, "prebuilt")) {
				t.Errorf("project step = %+v, want the prebuilt runner accepted", project)
			}
			if source.ProjectDir != "" && (project.Status != "manual" || !strings.Contains(project.Remedy, "without --check")) {
				t.Errorf("project step = %+v, want a manual step that names the fix", project)
			}
		})
	}
}

func TestIOSSetupDoesNotChooseASourceBeforeTheXcodeStepPasses(t *testing.T) {
	sources := &recordingSources{source: device.IosSource{ProjectDir: "/cache/ios-agent-0123456789abcdef"}}
	report := runSourcesSetup(t, sources, map[string]FlagValue{}, hostTools(t, "", "", nil))

	if report.Steps[0].Status == "ok" {
		t.Fatalf("the Xcode step passed: %+v", report.Steps[0])
	}
	if sources.peeks != 0 || sources.resolve != 0 {
		t.Errorf("a source was chosen %d and %d times although its prerequisite failed", sources.peeks, sources.resolve)
	}
}

func TestIOSSetupFixResolvesTheSourceAndGeneratesInIt(t *testing.T) {
	dir := t.TempDir()
	sources := &recordingSources{source: device.IosSource{ProjectDir: dir}}
	var invocations []string
	report := runSourcesSetup(t, sources, map[string]FlagValue{}, generatingHost(t, dir, &invocations))

	if project := report.Steps[1]; project.Status != "fixed" {
		t.Fatalf("project step = %+v", project)
	}
	if sources.peeks != 1 || sources.resolve != 1 {
		t.Errorf("peeked %d times and resolved %d times, want one each", sources.peeks, sources.resolve)
	}
	if len(invocations) != 1 || !strings.HasPrefix(invocations[0], "-C "+dir+" generate") {
		t.Errorf("make invocations = %v, want one generate in %s", invocations, dir)
	}
}

func TestIOSSetupWithoutAChooserServesNoBundledRunner(t *testing.T) {
	report := runSourcesSetup(t, nil, map[string]FlagValue{"--check": true}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", "", nil))

	if project := report.Steps[1]; project.Status != "manual" || !strings.Contains(project.Message, "was not found") {
		t.Errorf("project step = %+v, want the missing directory reported", project)
	}
}
