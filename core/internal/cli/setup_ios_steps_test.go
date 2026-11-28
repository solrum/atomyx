package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
)

// The parenthesised id in an identity name is the member id. The team
// id lives only in the certificate subject, so the two differ here.
const (
	fakeIdentityName  = "Apple Development: Test Person (MMMMM11111)"
	otherIdentityName = "Apple Development: Other Person (NNNNN22222)"
	fakeTeam          = "TTTTT11111"
	otherTeam         = "UUUUU22222"
	fakeIdentityLine  = `  1) 0123456789ABCDEF0123456789ABCDEF01234567 "` + fakeIdentityName + `"` + "\n"
	otherIdentity     = `  2) 456789ABCDEF0123456789ABCDEF0123456789AB "` + otherIdentityName + `"` + "\n"
)

var iosDevices = fixedProbe{
	{ID: "SIM-1", Platform: device.PlatformIOS, Name: "Simulator", Kind: device.KindSimulator, State: device.StateOnline},
	{ID: "PHONE-1", Platform: device.PlatformIOS, Name: "Phone", Kind: device.KindDevice, State: device.StateOnline},
}

// hostTools answers the host commands the iOS steps run.
func hostTools(t *testing.T, developerDir string, identities string, identitiesErr error) HostCommand {
	t.Helper()
	certs := map[string]string{
		"security find-certificate -a -c " + fakeIdentityName + " -p":  testCertificate(t, fakeIdentityName, fakeTeam),
		"security find-certificate -a -c " + otherIdentityName + " -p": testCertificate(t, otherIdentityName, otherTeam),
	}
	return func(_ context.Context, name string, args ...string) (string, error) {
		command := name + " " + strings.Join(args, " ")
		if cert, ok := certs[command]; ok {
			return cert, nil
		}
		switch command {
		case "defaults read com.apple.dt.Xcode DVTDeveloperAccountManagerAppleIDLists":
			return "{\n    \"IDE.Identifiers.Prod\" =     (\n        \"account-1\"\n    );\n}\n", nil
		case "xcode-select -p":
			return developerDir + "\n", nil
		case "security find-identity -v -p codesigning":
			return identities, identitiesErr
		}
		return "", errors.New("unexpected host command " + name + " " + strings.Join(args, " "))
	}
}

// hostAppProject is a generated project file reduced to the host app
// configuration that carries the bundle id.
func hostAppProject(bundleID string) string {
	return "{\n\t\t\tbuildSettings = {\n\t\t\t\tPRODUCT_BUNDLE_IDENTIFIER = " + bundleID +
		";\n\t\t\t\tPRODUCT_NAME = AtomyxHostApp;\n\t\t\t};\n}\n"
}

// useIOSProject points the setup run at a driver directory of its own,
// generated for bundleID unless bundleID is empty, and clears every
// signing input so the developer's shell cannot leak into the run. It
// returns the directory.
func useIOSProject(t *testing.T, bundleID string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("ATOMYX_IOS_DRIVER_DIR", dir)
	t.Setenv("ATOMYX_BUNDLE_ID", "")
	t.Setenv("ATOMYX_CODE_SIGN_STYLE", "")
	t.Setenv("ATOMYX_PROVISIONING_PROFILE_SPECIFIER", "")
	if bundleID != "" {
		writeIOSProject(t, dir, bundleID)
	}
	return dir
}

func writeIOSProject(t *testing.T, dir, bundleID string) {
	t.Helper()
	project := filepath.Join(dir, "AtomyxDriver.xcodeproj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "project.pbxproj"), []byte(hostAppProject(bundleID)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runIOSSetup(t *testing.T, flags map[string]FlagValue, tools fakeTools, host HostCommand) (int, setupReport) {
	t.Helper()
	if os.Getenv("ATOMYX_IOS_DRIVER_DIR") == "" {
		useIOSProject(t, "dev.atomyx.driver.host")
	}
	var stdout, stderr bytes.Buffer
	deps := setupDeps(t, &stdout, &stderr)
	deps.Probe = iosDevices
	deps.Tools = tools
	deps.HostCommand = host
	flags["--platform"] = "ios"
	flags["--json"] = true
	code := Setup(context.Background(), deps, flags)
	return code, decodeSetupReport(t, stdout.Bytes(), stderr.String(), code)
}

func TestIOSSetupSimulatorNeedsNoIproxyOrSigning(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "SIM-1"}, fakeTools{"xcrun": "/usr/bin/xcrun"}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", "", errors.New("unused")))

	want := "ios-xcode=ok ios-project=ok ios-iproxy=ok ios-signing-team=ok ios-signing-style=ok ios-signing-profile=ok"
	if code != 0 || statuses(report) != want {
		t.Fatalf("code = %d, steps = %s, want 0 and %s", code, statuses(report), want)
	}
}

func TestIOSSetupPhysicalDeviceWithoutIproxyAndTeamIsManual(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, fakeTools{"xcrun": "/usr/bin/xcrun"}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil))

	want := "ios-xcode=ok ios-project=ok ios-iproxy=manual ios-signing-team=manual ios-signing-style=ok ios-signing-profile=skipped"
	if code != 1 || statuses(report) != want {
		t.Fatalf("code = %d, steps = %s, want 1 and %s", code, statuses(report), want)
	}
	remedy := report.Steps[3].Remedy
	if !strings.Contains(remedy, "export ATOMYX_DEV_TEAM=<id>") || !strings.Contains(remedy, "ending in "+fakeTeam[len(fakeTeam)-4:]) {
		t.Errorf("remedy = %q", remedy)
	}
	if strings.Contains(remedy, fakeTeam) {
		t.Errorf("remedy shows the full team id: %q", remedy)
	}
}

func TestIOSSetupPhysicalDeviceIsOkWhenEverythingIsPresent(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", otherTeam)
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine+otherIdentity, nil))

	if code != 0 || statuses(report) != "ios-xcode=ok ios-project=ok ios-iproxy=ok ios-signing-team=ok ios-signing-style=ok ios-signing-profile=ok" {
		t.Fatalf("code = %d, steps = %s", code, statuses(report))
	}
}

func TestIOSSetupCheckModeNeverWritesAnything(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	var commands []string
	host := func(ctx context.Context, name string, args ...string) (string, error) {
		commands = append(commands, name)
		return hostTools(t, "/dev", fakeIdentityLine, nil)(ctx, name, args...)
	}
	runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1", "--check": true}, fakeTools{"xcrun": "/usr/bin/xcrun"}, host)

	if got := strings.Join(commands, ","); got != "xcode-select,security,security" {
		t.Errorf("host commands = %s, want only the read-only queries", got)
	}
}

func TestIOSSetupWithoutADeviceChecksWhatAPhysicalOneNeeds(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	code, report := runIOSSetup(t, map[string]FlagValue{}, fakeTools{"xcrun": "/usr/bin/xcrun"}, hostTools(t, "/dev", fakeIdentityLine, nil))

	if code != 1 || report.Steps[2].Status != "manual" || report.Steps[3].Status != "manual" {
		t.Errorf("code = %d, steps = %s", code, statuses(report))
	}
}

func TestIOSSetupWithoutAHostCommandRunnerFailsTheSigningStep(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	_, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/x"}, nil)

	if report.Steps[0].Status != "manual" || report.Steps[3].Status != "failed" {
		t.Errorf("steps = %s", statuses(report))
	}
}

func TestIOSTargetClassifiesLikeTheRunnerProvisioner(t *testing.T) {
	cases := map[device.Kind]string{"": "unknown", device.KindSimulator: "simulator", device.KindDevice: "physical", device.KindEmulator: "physical"}
	for kind, want := range cases {
		got := map[int]string{0: "unknown", 1: "simulator", 2: "physical"}[int(iosTarget(setupTarget{Kind: kind}))]
		if got != want {
			t.Errorf("kind %q: %s, want %s", kind, got, want)
		}
	}
}

func TestIOSSetupTreatsTheMemberIdInTheIdentityNameAsNoTeam(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "MMMMM11111")
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil))

	if code != 1 || report.Steps[3].Status != "manual" || !strings.Contains(report.Steps[3].Message, "which has no signing identity") {
		t.Errorf("code = %d, signing step = %+v", code, report.Steps[3])
	}
}

// generatingHost answers the iOS host commands and, for the generate
// target, writes the project for the BUNDLE_ID argument into dir, as
// the real target does. It records every generate invocation.
func generatingHost(t *testing.T, dir string, invocations *[]string) HostCommand {
	t.Helper()
	base := hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil)
	return func(ctx context.Context, name string, args ...string) (string, error) {
		if name != "make" {
			return base(ctx, name, args...)
		}
		*invocations = append(*invocations, strings.Join(args, " "))
		for _, arg := range args {
			if id, ok := strings.CutPrefix(arg, "BUNDLE_ID="); ok {
				writeIOSProject(t, dir, id)
			}
		}
		return "", nil
	}
}

func TestIOSSetupGeneratesAMissingProjectWithTheRequestedBundleID(t *testing.T) {
	dir := useIOSProject(t, "")
	t.Setenv("ATOMYX_BUNDLE_ID", "com.example.driver")
	t.Setenv("ATOMYX_DEV_TEAM", fakeTeam)
	var invocations []string
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy", "xcodegen": "/opt/bin/xcodegen"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, generatingHost(t, dir, &invocations))

	want := "ios-xcode=ok ios-project=fixed ios-iproxy=ok ios-signing-team=ok ios-signing-style=ok ios-signing-profile=ok"
	if code != 0 || statuses(report) != want {
		t.Fatalf("code = %d, steps = %s, want 0 and %s", code, statuses(report), want)
	}
	wantArgs := "-C " + dir + " generate BUNDLE_ID=com.example.driver DEV_TEAM=" + fakeTeam
	if len(invocations) != 1 || invocations[0] != wantArgs {
		t.Errorf("make invocations = %v, want [%s]", invocations, wantArgs)
	}
}

func TestIOSSetupCheckReportsAProjectGeneratedForAnotherBundleID(t *testing.T) {
	dir := useIOSProject(t, "dev.atomyx.driver.host")
	t.Setenv("ATOMYX_BUNDLE_ID", "com.example.driver")
	t.Setenv("ATOMYX_DEV_TEAM", "")
	var invocations []string
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "SIM-1", "--check": true}, fakeTools{"xcrun": "/usr/bin/xcrun"}, generatingHost(t, dir, &invocations))

	if code != 1 || report.Steps[1].Status != "manual" || !strings.Contains(report.Steps[1].Remedy, "brew install xcodegen") {
		t.Errorf("code = %d, project step = %+v", code, report.Steps[1])
	}
	if len(invocations) != 0 {
		t.Errorf("check mode ran make %v", invocations)
	}
}

func TestIOSSetupKeepsAProjectGeneratedForAnotherBundleIDWhenNoneIsRequested(t *testing.T) {
	dir := useIOSProject(t, "com.example.team")
	t.Setenv("ATOMYX_DEV_TEAM", "")
	var invocations []string
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "xcodegen": "/opt/bin/xcodegen"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "SIM-1"}, tools, generatingHost(t, dir, &invocations))

	project := report.Steps[1]
	if code != 0 || project.Status != "ok" || !strings.Contains(project.Message, "com.example.team") || !strings.Contains(project.Remedy, "export ATOMYX_BUNDLE_ID=") {
		t.Errorf("code = %d, project step = %+v", code, project)
	}
	if len(invocations) != 0 {
		t.Errorf("setup regenerated the project with %v", invocations)
	}
}

func TestIOSSetupManualSigningWithoutAProfileIsManual(t *testing.T) {
	useIOSProject(t, "dev.atomyx.driver.host")
	t.Setenv("ATOMYX_DEV_TEAM", fakeTeam)
	t.Setenv("ATOMYX_CODE_SIGN_STYLE", "Manual")
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil))

	if code != 1 || report.Steps[4].Status != "manual" || !strings.Contains(report.Steps[4].Message, "ATOMYX_PROVISIONING_PROFILE_SPECIFIER") {
		t.Errorf("code = %d, signing style step = %+v", code, report.Steps[4])
	}
}

func TestIOSSetupWithNoReadyIOSTargetFailsBeforeAnyStep(t *testing.T) {
	var stdout, stderr bytes.Buffer
	deps := setupDeps(t, &stdout, &stderr)
	deps.Probe = fakeProbe{}
	deps.HostCommand = func(context.Context, string, ...string) (string, error) {
		t.Error("a step ran a host command although no iOS target is ready")
		return "", errors.New("unused")
	}
	code := Setup(context.Background(), deps, map[string]FlagValue{"--platform": "ios"})
	if code != 1 {
		t.Fatalf("code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), diag.CodeDeviceNotFound) {
		t.Errorf("stderr = %q, want %s", stderr.String(), diag.CodeDeviceNotFound)
	}
	if strings.Contains(stdout.String(), "ios-signing-team") || strings.Contains(stdout.String(), "Atomyx: setup") {
		t.Errorf("stdout = %q, want no step output", stdout.String())
	}
}
