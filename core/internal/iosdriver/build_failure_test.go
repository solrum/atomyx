package iosdriver

import (
	"strings"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

// destinationNotFoundStderr is what xcodebuild 27 prints to stderr when
// the -destination id names no available device, as observed for both
// a physical device and a simulator destination. The listed
// destinations are shortened, and their ids and names are placeholders.
const destinationNotFoundStderr = `2026-11-25 17:14:51.068 xcodebuild[45712:16151839] Writing error result bundle to /var/folders/xx/T/ResultBundle.xcresult
xcodebuild: error: Unable to find a device matching the provided destination specifier:
		{ platform:iOS, id:00000000-0000000000000000 }

	The requested device could not be found because no available devices matched the request.

	Destinations compatible with the "AtomyxDriver" scheme:
		{ platform:iOS, id:dvtdevice-DVTiPhonePlaceholder-iphoneos:placeholder, name:Any iOS Device }
		{ platform:iOS Simulator, arch:arm64, id:SIM-PLACEHOLDER, OS:27.0, name:iPhone 17 }

	Destinations incompatible with the "AtomyxDriver" scheme:
		{ platform:macOS, arch:arm64e, id:MAC-PLACEHOLDER, name:My Mac, error:My Mac’s macOS platform doesn’t match AtomyxHostApp.app’s supported platforms. }
`

// ineligibleDestinationStderr is what xcodebuild 27 prints to stderr
// when the -destination id names a simulator whose OS is below the
// runner's deployment target, as observed with the deployment target
// raised to 27.0 against an iOS 18.3.1 simulator. The listed
// destinations are shortened, and their ids are placeholders.
const ineligibleDestinationStderr = `2026-11-25 17:33:29.499 xcodebuild[59851:16277598] Writing error result bundle to /var/folders/xx/T/ResultBundle.xcresult
xcodebuild: error: Unable to find a destination matching the provided destination specifier:
		{ id:DEV-1 }

	Destinations compatible with the "AtomyxDriver" scheme:
		{ platform:iOS, id:dvtdevice-DVTiPhonePlaceholder-iphoneos:placeholder, name:Any iOS Device }
		{ platform:iOS Simulator, arch:arm64, id:SIM-27, OS:27.0, name:iPhone 18 Pro }

	Destinations incompatible with the "AtomyxDriver" scheme:
		{ platform:macOS, arch:arm64e, id:MAC-PLACEHOLDER, name:My Mac, error:My Mac’s macOS platform doesn’t match AtomyxHostApp.app’s supported platforms. You can change AtomyxHostApp.app’s Base SDK or Supported Platforms to support My Mac. }
		{ platform:iOS Simulator, arch:arm64, id:OTHER-SIM, OS:18.3.1, name:iPhone 16 Plus, error:iPhone 16 Plus’s iOS Simulator 18.3.1 doesn’t match AtomyxHostApp.app’s iOS Simulator 27.0  deployment target. Upgrade iPhone 16 Plus’s iOS Simulator version or lower AtomyxHostApp.app’s deployment target. }
		{ platform:iOS Simulator, arch:arm64, id:DEV-1, OS:18.3.1, name:iPhone 16, error:iPhone 16’s iOS Simulator 18.3.1 doesn’t match AtomyxHostApp.app’s iOS Simulator 27.0  deployment target. Upgrade iPhone 16’s iOS Simulator version or lower AtomyxHostApp.app’s deployment target. }
`

func TestClassifyBuildFailure(t *testing.T) {
	device := buildSigning{Device: true, DevTeam: "TEAM123"}
	tests := []struct {
		name         string
		result       process.Result
		signing      buildSigning
		wantCode     XctestLauncherErrorCode
		wantContains []string
		wantAbsent   []string
	}{
		{
			name:     "profile and certificate mismatch",
			result:   process.Result{Stdout: profileMismatchStdout, Stderr: "** TEST BUILD FAILED **\n", ExitCode: 65},
			signing:  buildSigning{Device: true, DevTeam: "TEAM123", CodeSignStyle: "Automatic"},
			wantCode: XctestErrSigning,
			wantContains: []string{
				"Code signing failed for team ****M123 with the Automatic signing style: " +
					`Provisioning profile "iOS Team Provisioning Profile: *" doesn't include signing certificate "Apple Development: Jane Doe (AB12CD34EF)".`,
				"ATOMYX_CODE_SIGN_STYLE",
				"ATOMYX_PROVISIONING_PROFILE_SPECIFIER",
				"`atomyx setup --platform ios --device DEV-1 --check`",
				"xcodebuild errors:\n" + profileMismatchError,
			},
			wantAbsent: []string{"Set ATOMYX_DEV_TEAM", "TEST BUILD FAILED", "make setup"},
		},
		{
			name:     "missing team",
			result:   process.Result{Stdout: missingTeamStdout, ExitCode: 65},
			signing:  buildSigning{Device: true},
			wantCode: XctestErrSigning,
			wantContains: []string{
				"No Apple Development Team is set for the physical device build. Set ATOMYX_DEV_TEAM to your team ID",
				"`atomyx setup --platform ios --device DEV-1 --check`",
				"requires a development team",
			},
			wantAbsent: []string{"Code signing failed for team"},
		},
		{
			name:     "swift compile error",
			result:   process.Result{Stdout: swiftCompileStdout, ExitCode: 65},
			signing:  device,
			wantCode: XctestErrBuildFailed,
			wantContains: []string{
				"xcodebuild build-for-testing failed (exit code 65). Run `atomyx setup --platform ios --device DEV-1 --check` to diagnose.",
				"cannot find 'missingHelper' in scope",
				"expected '}' in struct",
			},
			wantAbsent: []string{"ATOMYX_DEV_TEAM", "make setup", "last 800 chars"},
		},
		{
			name:     "no error line falls back to the output tail",
			result:   process.Result{Stdout: "note: nothing useful\n", Stderr: "xcodebuild: unexpected failure\n** TEST BUILD FAILED **\n", ExitCode: 70},
			signing:  device,
			wantCode: XctestErrBuildFailed,
			wantContains: []string{
				"exit code 70",
				"xcodebuild output (last 800 chars):\nxcodebuild: unexpected failure\n** TEST BUILD FAILED **",
			},
			wantAbsent: []string{"xcodebuild errors:"},
		},
		{
			name:     "compile error with a signing warning is a compile failure",
			result:   process.Result{Stdout: profileExpiryWarning + "\n" + swiftCompileStdout, ExitCode: 65},
			signing:  device,
			wantCode: XctestErrBuildFailed,
			wantContains: []string{
				"xcodebuild build-for-testing failed (exit code 65)",
				"cannot find 'missingHelper' in scope",
			},
			wantAbsent: []string{"Code signing failed", "ATOMYX_CODE_SIGN_STYLE", "expires in"},
		},
		{
			name:     "signing named only outside error lines is a signing failure",
			result:   process.Result{Stdout: "note: Provisioning profile \"Team\" doesn't include signing certificate \"Apple Development\".\n** TEST BUILD FAILED **\n", ExitCode: 65},
			signing:  device,
			wantCode: XctestErrSigning,
			wantContains: []string{
				"Code signing failed for team ****M123",
				`note: Provisioning profile "Team" doesn't include signing certificate`,
			},
		},
		{
			name:       "a simulator signing mention is not blamed on the team",
			result:     process.Result{Stdout: missingTeamStdout, ExitCode: 65},
			signing:    buildSigning{},
			wantCode:   XctestErrBuildFailed,
			wantAbsent: []string{"ATOMYX_DEV_TEAM"},
		},
		{
			name:     "signing marker past the quoted length of a long error line",
			result:   process.Result{Stdout: "/Users/dev/" + strings.Repeat("deep/", 90) + "AtomyxDriver.xcodeproj: error: Signing for \"AtomyxHostApp\" requires a development team.\n", ExitCode: 65},
			signing:  device,
			wantCode: XctestErrSigning,
			wantContains: []string{
				"Code signing failed for team ****M123",
				"xcodebuild errors:\n/Users/dev/deep/",
				"...",
			},
		},
		{
			name: "signing marker in the sixth error line",
			result: process.Result{
				Stdout: "A.swift:1:1: error: one\nB.swift:1:1: error: two\nC.swift:1:1: error: three\n" +
					"D.swift:1:1: error: four\nE.swift:1:1: error: five\n" +
					"error: No profiles were found for 'dev.atomyx.driver.host'\n",
				ExitCode: 65,
			},
			signing:      device,
			wantCode:     XctestErrSigning,
			wantContains: []string{"Code signing failed for team ****M123", "E.swift:1:1: error: five"},
			wantAbsent:   []string{"F.swift"},
		},
		{
			name:     "device destination not found is an unavailable device",
			result:   process.Result{Stdout: "Build settings from command line:\n    DEVELOPMENT_TEAM = TEAM123\n", Stderr: destinationNotFoundStderr, ExitCode: 70},
			signing:  device,
			wantCode: XctestErrDeviceUnavailable,
			wantContains: []string{
				"Device DEV-1 is not available for the runner build: Unable to find a device matching the provided destination specifier:",
				"xcodebuild errors:\nxcodebuild: error: Unable to find a device matching",
			},
			wantAbsent: []string{"Code signing failed", "build-for-testing failed"},
		},
		{
			name:         "simulator destination not found is an unavailable simulator",
			result:       process.Result{Stderr: strings.Replace(destinationNotFoundStderr, "platform:iOS, id:00000000", "platform:iOS Simulator, id:11111111", 1), ExitCode: 70},
			signing:      buildSigning{},
			wantCode:     XctestErrSimUnavailable,
			wantContains: []string{"Device DEV-1 is not available for the runner build"},
		},
		{
			name:     "destination below the deployment target is a setup failure",
			result:   process.Result{Stderr: ineligibleDestinationStderr, ExitCode: 70},
			signing:  buildSigning{},
			wantCode: XctestErrBuildFailed,
			wantContains: []string{
				"Device DEV-1 cannot run the runner: iPhone 16’s iOS Simulator 18.3.1 doesn’t match AtomyxHostApp.app’s iOS Simulator 27.0  deployment target.",
				"Use a device whose OS version meets the runner's deployment target",
			},
			wantAbsent: []string{"is not available for the runner build", "cannot run the runner: iPhone 16 Plus", "cannot run the runner: My Mac"},
		},
		{
			name:         "destination not found with only other ineligible destinations is an unavailable device",
			result:       process.Result{Stderr: strings.Replace(ineligibleDestinationStderr, "id:DEV-1, OS:18.3.1", "id:GONE-SIM, OS:18.3.1", 1), ExitCode: 70},
			signing:      device,
			wantCode:     XctestErrDeviceUnavailable,
			wantContains: []string{"Device DEV-1 is not available for the runner build: Unable to find a destination matching"},
		},
		{
			name:         "plain destination not found is an unavailable device",
			result:       process.Result{Stderr: "xcodebuild: error: Unable to find a destination matching the provided destination specifier:\n", ExitCode: 70},
			signing:      device,
			wantCode:     XctestErrDeviceUnavailable,
			wantContains: []string{"Unable to find a destination matching"},
		},
		{
			name:         "a device found by platform mismatch alone is an unavailable device",
			result:       process.Result{Stderr: "xcodebuild: error: Unable to find a destination matching the provided destination specifier:\n\t\t{ platform:macOS, id:DEV-1, name:My Mac, error:My Mac’s macOS platform doesn’t match AtomyxHostApp.app’s supported platforms. }\n", ExitCode: 70},
			signing:      device,
			wantCode:     XctestErrDeviceUnavailable,
			wantContains: []string{"is not available for the runner build"},
		},
		{
			name:         "destination wording outside an error line keeps a compile failure",
			result:       process.Result{Stdout: "note: Unable to find a device matching the provided destination specifier\n" + swiftCompileStdout, ExitCode: 65},
			signing:      device,
			wantCode:     XctestErrBuildFailed,
			wantContains: []string{"cannot find 'missingHelper' in scope"},
			wantAbsent:   []string{"is not available for the runner build"},
		},
		{
			name:       "signing failure keeps the signing code",
			result:     process.Result{Stdout: profileMismatchStdout, Stderr: "** TEST BUILD FAILED **\n", ExitCode: 65},
			signing:    device,
			wantCode:   XctestErrSigning,
			wantAbsent: []string{"is not available for the runner build"},
		},
		{
			name:         "no output at all",
			result:       process.Result{ExitCode: 1},
			signing:      device,
			wantCode:     XctestErrBuildFailed,
			wantContains: []string{"(no output)"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyBuildFailure(tt.result, tt.signing, "DEV-1")
			if got.Code != tt.wantCode {
				t.Fatalf("Code = %q, want %q (message %q)", got.Code, tt.wantCode, got.Message)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(got.Message, want) {
					t.Errorf("Message = %q\nwant it to contain %q", got.Message, want)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(got.Message, absent) {
					t.Errorf("Message = %q\nwant it not to contain %q", got.Message, absent)
				}
			}
		})
	}
}

// physicalIneligibleDeviceID is a synthetic physical device UDID in the
// hardware format, whose hexadecimal tail differs from a simulator UUID.
const physicalIneligibleDeviceID = "00008110-000A1B2C3D4E5F60"

// physicalIneligibleDestinationStderr is what xcodebuild prints to
// stderr when the -destination id names a connected physical device
// whose iOS version is below the runner's deployment target. The
// listed destinations are shortened, and their ids and names are
// placeholders.
const physicalIneligibleDestinationStderr = `xcodebuild: error: Unable to find a destination matching the provided destination specifier:
		{ id:00008110-000A1B2C3D4E5F60 }

	Destinations compatible with the "AtomyxDriver" scheme:
		{ platform:iOS, id:dvtdevice-DVTiPhonePlaceholder-iphoneos:placeholder, name:Any iOS Device }

	Destinations incompatible with the "AtomyxDriver" scheme:
		{ platform:macOS, arch:arm64e, id:MAC-PLACEHOLDER, name:My Mac, error:My Mac’s macOS platform doesn’t match AtomyxHostApp.app’s supported platforms. }
		{ platform:iOS, arch:arm64e, id:00008110-000A1B2C3D4E5F60, name:Test iPhone, error:Test iPhone’s iOS 17.5 doesn’t match AtomyxHostApp.app’s iOS 27.0  deployment target. Upgrade Test iPhone’s iOS version or lower AtomyxHostApp.app’s deployment target. }
`

// TestClassifyBuildFailure_PhysicalDeviceBelowDeploymentTargetIsSetupFailure
// checks that a physical device whose iOS version is below the runner's
// deployment target is reported as a setup failure naming the mismatch,
// not as a device to reconnect.
func TestClassifyBuildFailure_PhysicalDeviceBelowDeploymentTargetIsSetupFailure(t *testing.T) {
	got := classifyBuildFailure(
		process.Result{Stderr: physicalIneligibleDestinationStderr, ExitCode: 70},
		buildSigning{Device: true, DevTeam: "TEAM123"},
		physicalIneligibleDeviceID,
	)
	if got.Code != XctestErrBuildFailed {
		t.Fatalf("Code = %q, want %q (message %q)", got.Code, XctestErrBuildFailed, got.Message)
	}
	wantMessage := "Device " + physicalIneligibleDeviceID + " cannot run the runner: Test iPhone’s iOS 17.5 doesn’t match AtomyxHostApp.app’s iOS 27.0  deployment target."
	if !strings.Contains(got.Message, wantMessage) {
		t.Errorf("Message = %q\nwant it to contain %q", got.Message, wantMessage)
	}
	if code, _, _ := diag.Describe(ProvisionFailure(physicalIneligibleDeviceID, got)); code != diag.CodeAgentSetupFailed {
		t.Errorf("diag code = %s, want %s", code, diag.CodeAgentSetupFailed)
	}
}
