package iosdriver_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
)

// simulatorNotFoundStderr is xcodebuild's report for a simulator
// destination it could not find.
const simulatorNotFoundStderr = "xcodebuild: error: Unable to find a device matching the provided destination specifier:\n" +
	"\t\t{ platform:iOS Simulator, id:SIM-1 }\n"

// TestXctestLauncher_EnsureRunning_SimulatorNotFound checks that a
// simulator build which could not find its destination is split by the
// simulator list: a simulator the list lacks or marks unusable is a
// setup failure about its runtime, while a usable or unreadable entry
// stays a transient unreachable agent.
func TestXctestLauncher_EnsureRunning_SimulatorNotFound(t *testing.T) {
	tests := []struct {
		name       string
		simctlList string
		wantCode   iosdriver.XctestLauncherErrorCode
		wantDiag   string
		wantRemedy string
	}{
		{
			name:       "absent from the list",
			simctlList: `{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-18-2":[{"udid":"OTHER","isAvailable":true,"state":"Shutdown"}]}}`,
			wantCode:   iosdriver.XctestErrSimRuntimeUnavailable,
			wantDiag:   diag.CodeAgentSetupFailed,
			wantRemedy: "Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again.",
		},
		{
			name:       "listed with an unavailable runtime",
			simctlList: `{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-17-0":[{"udid":"SIM-1","isAvailable":false,"state":"Shutdown","availabilityError":"runtime profile not found"}]}}`,
			wantCode:   iosdriver.XctestErrSimRuntimeUnavailable,
			wantDiag:   diag.CodeAgentSetupFailed,
			wantRemedy: "Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again.",
		},
		{
			name:       "listed as available",
			simctlList: `{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-18-2":[{"udid":"SIM-1","isAvailable":true,"state":"Booting"}]}}`,
			wantCode:   iosdriver.XctestErrSimUnavailable,
			wantDiag:   diag.CodeAgentUnreachable,
			wantRemedy: "Boot the simulator and wait until it finishes starting, and make sure the selected Xcode is the one that has this simulator, then try again.",
		},
		{
			name:       "unreadable list",
			simctlList: "not json",
			wantCode:   iosdriver.XctestErrSimUnavailable,
			wantDiag:   diag.CodeAgentUnreachable,
			wantRemedy: "Boot the simulator and wait until it finishes starting, and make sure the selected Xcode is the one that has this simulator, then try again.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projectDir, _ := newTestProjectDir(t)
			port := freeTCPPort(t)
			runner := &fakeXcodebuildRunner{
				port:        port,
				buildResult: process.Result{Stderr: simulatorNotFoundStderr, ExitCode: 70},
				buildErr:    errors.New("exit status 70"),
				simctlList:  tt.simctlList,
			}
			l := iosdriver.NewXctestLauncher(runner, runner, &fakeClock{}, iosdriver.LaunchConfig{
				ProjectDir: projectDir,
				Port:       port,
				Kind:       iosdriver.KindSimulator,
				UDID:       "SIM-1",
			})

			_, err := l.EnsureRunning(context.Background())
			var launchErr *iosdriver.XctestLauncherError
			if !errors.As(err, &launchErr) || launchErr.Code != tt.wantCode {
				t.Fatalf("EnsureRunning() error = %v, want code %q", err, tt.wantCode)
			}
			if !strings.Contains(launchErr.Message, "Device SIM-1 is not available for the runner build") {
				t.Errorf("Message = %q, want the build finding kept", launchErr.Message)
			}
			code, _, remedy := diag.Describe(iosdriver.ProvisionFailure("SIM-1", err))
			if code != tt.wantDiag || remedy != tt.wantRemedy {
				t.Errorf("diag = %s %q, want %s %q", code, remedy, tt.wantDiag, tt.wantRemedy)
			}
		})
	}
}
