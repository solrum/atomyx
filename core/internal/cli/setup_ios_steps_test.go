package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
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
		case "xcode-select -p":
			return developerDir + "\n", nil
		case "security find-identity -v -p codesigning":
			return identities, identitiesErr
		}
		return "", errors.New("unexpected host command " + name + " " + strings.Join(args, " "))
	}
}

func runIOSSetup(t *testing.T, flags map[string]FlagValue, tools fakeTools, host HostCommand) (int, setupReport) {
	t.Helper()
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

	want := "ios-xcode=ok ios-iproxy=ok ios-signing-team=ok ios-signing-style=ok"
	if code != 0 || statuses(report) != want {
		t.Fatalf("code = %d, steps = %s, want 0 and %s", code, statuses(report), want)
	}
}

func TestIOSSetupPhysicalDeviceWithoutIproxyAndTeamIsManual(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, fakeTools{"xcrun": "/usr/bin/xcrun"}, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil))

	want := "ios-xcode=ok ios-iproxy=manual ios-signing-team=manual ios-signing-style=ok"
	if code != 1 || statuses(report) != want {
		t.Fatalf("code = %d, steps = %s, want 1 and %s", code, statuses(report), want)
	}
	if !strings.Contains(report.Steps[2].Remedy, "export ATOMYX_DEV_TEAM="+fakeTeam) {
		t.Errorf("remedy = %q", report.Steps[2].Remedy)
	}
}

func TestIOSSetupPhysicalDeviceIsOkWhenEverythingIsPresent(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", otherTeam)
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine+otherIdentity, nil))

	if code != 0 || statuses(report) != "ios-xcode=ok ios-iproxy=ok ios-signing-team=ok ios-signing-style=ok" {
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

	if code != 1 || report.Steps[1].Status != "manual" || report.Steps[2].Status != "manual" {
		t.Errorf("code = %d, steps = %s", code, statuses(report))
	}
}

func TestIOSSetupWithoutAHostCommandRunnerFailsTheSigningStep(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", "")
	_, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/x"}, nil)

	if report.Steps[0].Status != "manual" || report.Steps[2].Status != "failed" {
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

	if code != 1 || report.Steps[2].Status != "manual" || !strings.Contains(report.Steps[2].Remedy, "export ATOMYX_DEV_TEAM="+fakeTeam) {
		t.Errorf("code = %d, signing step = %+v", code, report.Steps[2])
	}
}

func TestIOSSetupManualSigningWithoutAProfileIsManual(t *testing.T) {
	t.Setenv("ATOMYX_DEV_TEAM", fakeTeam)
	t.Setenv("ATOMYX_CODE_SIGN_STYLE", "Manual")
	t.Setenv("ATOMYX_PROVISIONING_PROFILE_SPECIFIER", "")
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy"}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil))

	if code != 1 || report.Steps[3].Status != "manual" || !strings.Contains(report.Steps[3].Message, "ATOMYX_PROVISIONING_PROFILE_SPECIFIER") {
		t.Errorf("code = %d, signing style step = %+v", code, report.Steps[3])
	}
}
