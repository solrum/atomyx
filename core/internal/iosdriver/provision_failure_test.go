package iosdriver_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
)

// TestProvisionFailure_CodesALaunchFailureBySetupOrReach drives a real
// launch against the fake xcodebuild runner and checks the code a
// caller reports: a failure to prepare the runner on the host is a
// setup failure, and a runner that built and launched but never
// answered is an unreachable agent.
func TestProvisionFailure_CodesALaunchFailureBySetupOrReach(t *testing.T) {
	const (
		profileMismatch = `/p/AtomyxDriver.xcodeproj: error: Provisioning profile "iOS Team Provisioning Profile: *" doesn't include signing certificate "Apple Development: Jane Doe (AB12CD34EF)".`
		compileError    = `/p/Tests/AtomyxDriverAgent.swift:42:9: error: cannot find 'missingHelper' in scope`
	)
	tests := []struct {
		name         string
		udid         string
		kind         iosdriver.Kind
		devTeam      string
		noProject    bool
		freshRunner  bool
		runner       *fakeXcodebuildRunner
		wantCode     string
		wantContains []string
	}{
		{
			name:    "signing mismatch",
			udid:    "DEV-1",
			kind:    iosdriver.KindDevice,
			devTeam: "TEAM123",
			runner: &fakeXcodebuildRunner{
				buildResult: process.Result{Stdout: profileMismatch + "\n** TEST BUILD FAILED **\n", ExitCode: 65},
				buildErr:    errors.New("exit status 65"),
			},
			wantCode: diag.CodeAgentSetupFailed,
			wantContains: []string{
				"doesn't include signing certificate",
				"ATOMYX_PROVISIONING_PROFILE_SPECIFIER",
				"`atomyx setup --platform ios --device DEV-1 --check`",
			},
		},
		{
			name:         "missing team",
			udid:         "DEV-1",
			kind:         iosdriver.KindDevice,
			runner:       &fakeXcodebuildRunner{},
			wantCode:     diag.CodeAgentSetupFailed,
			wantContains: []string{"Set ATOMYX_DEV_TEAM", "--device DEV-1 --check"},
		},
		{
			name:         "missing project",
			udid:         "SIM-1",
			kind:         iosdriver.KindSimulator,
			noProject:    true,
			runner:       &fakeXcodebuildRunner{},
			wantCode:     diag.CodeAgentSetupFailed,
			wantContains: []string{"not found at", "`atomyx setup --platform ios --device SIM-1`"},
		},
		{
			name: "compile error",
			udid: "SIM-1",
			kind: iosdriver.KindSimulator,
			runner: &fakeXcodebuildRunner{
				buildResult: process.Result{Stdout: compileError + "\n** TEST BUILD FAILED **\n", ExitCode: 65},
				buildErr:    errors.New("exit status 65"),
			},
			wantCode: diag.CodeAgentSetupFailed,
			wantContains: []string{
				"xcodebuild build-for-testing failed (exit code 65)",
				"cannot find 'missingHelper' in scope",
				"`atomyx setup --platform ios --device SIM-1 --check`",
			},
		},
		{
			name:         "runner built and launched but never answered",
			udid:         "SIM-1",
			kind:         iosdriver.KindSimulator,
			freshRunner:  true,
			runner:       &fakeXcodebuildRunner{spawnReady: false},
			wantCode:     diag.CodeAgentUnreachable,
			wantContains: []string{"did not start listening on port"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			projectDir := t.TempDir()
			if !tt.noProject {
				projectDir, _ = newTestProjectDir(t)
			}
			if tt.freshRunner {
				createFreshRunnerApp(t, projectDir, tt.kind, time.Now())
			}
			port := freeTCPPort(t)
			tt.runner.port = port
			l := iosdriver.NewXctestLauncher(tt.runner, tt.runner, &fakeClock{}, iosdriver.LaunchConfig{
				ProjectDir:      projectDir,
				Port:            port,
				Kind:            tt.kind,
				UDID:            tt.udid,
				DevTeam:         tt.devTeam,
				LaunchTimeoutMs: 1_500,
			})

			_, launchErr := l.EnsureRunning(context.Background())
			if launchErr == nil {
				t.Fatal("EnsureRunning() error = nil, want a launch failure")
			}
			code, message, _ := diag.Describe(iosdriver.ProvisionFailure(tt.udid, launchErr))
			if code != tt.wantCode {
				t.Fatalf("code = %s, want %s (message %q)", code, tt.wantCode, message)
			}
			for _, want := range tt.wantContains {
				if !strings.Contains(message, want) {
					t.Errorf("message = %q, want it to contain %q", message, want)
				}
			}
		})
	}
}

// TestProvisionFailure_UnavailableDeviceIsUnreachable checks that a
// build which could not reach its device is reported as transient, with
// a remedy to connect and wait for the device, while a real build
// failure stays a setup failure.
func TestProvisionFailure_UnavailableDeviceIsUnreachable(t *testing.T) {
	tests := []struct {
		name          string
		code          iosdriver.XctestLauncherErrorCode
		wantCode      string
		wantTransient bool
		wantRemedy    string
	}{
		{
			name:          "device not available",
			code:          iosdriver.XctestErrDeviceUnavailable,
			wantCode:      diag.CodeAgentUnreachable,
			wantTransient: true,
			wantRemedy:    "Connect and unlock the device, wait until it finishes preparing, then try again.",
		},
		{
			name:          "simulator not available",
			code:          iosdriver.XctestErrSimUnavailable,
			wantCode:      diag.CodeAgentUnreachable,
			wantTransient: true,
			wantRemedy:    "Boot the simulator and wait until it finishes starting, and make sure the selected Xcode is the one that has this simulator, then try again.",
		},
		{
			name:       "simulator runtime not available",
			code:       iosdriver.XctestErrSimRuntimeUnavailable,
			wantCode:   diag.CodeAgentSetupFailed,
			wantRemedy: "Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again.",
		},
		{
			name:       "build timeout",
			code:       iosdriver.XctestErrBuildTimeout,
			wantCode:   diag.CodeRunnerBuildTimeout,
			wantRemedy: "Wait for any other Atomyx process that is building the runner to finish, check that Xcode is installed and responsive, then try again.",
		},
		{name: "build failed", code: iosdriver.XctestErrBuildFailed, wantCode: diag.CodeAgentSetupFailed},
		{name: "signing", code: iosdriver.XctestErrSigning, wantCode: diag.CodeAgentSetupFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := iosdriver.ProvisionFailure("DEV-1", &iosdriver.XctestLauncherError{Code: tt.code, Message: "build stopped"})
			code, message, remedy := diag.Describe(err)
			if code != tt.wantCode || message != "build stopped" || remedy != tt.wantRemedy {
				t.Errorf("got %s %q %q, want %s %q %q", code, message, remedy, tt.wantCode, "build stopped", tt.wantRemedy)
			}
			if got := diag.IsTransient(err); got != tt.wantTransient {
				t.Errorf("IsTransient = %v, want %v", got, tt.wantTransient)
			}
		})
	}
}

func TestProvisionFailure_CodesTunnelFailures(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantCode   string
		wantRemedy string
	}{
		{
			name:       "iproxy not installed",
			err:        &iosdriver.IproxyError{Code: iosdriver.IproxyErrNotInstalled, Message: "iproxy not found on PATH"},
			wantCode:   diag.CodeAgentSetupFailed,
			wantRemedy: "Install libimobiledevice",
		},
		{
			name:       "tunnel never reachable",
			err:        &iosdriver.IproxyError{Code: iosdriver.IproxyErrTunnelTimeout, Message: "tunnel timed out"},
			wantCode:   diag.CodeAgentUnreachable,
			wantRemedy: "Confirm the device is connected",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, remedy := diag.Describe(iosdriver.ProvisionFailure("DEV-1", tt.err))
			if code != tt.wantCode || !strings.Contains(remedy, tt.wantRemedy) {
				t.Errorf("got %s %q, want %s with a remedy containing %q", code, remedy, tt.wantCode, tt.wantRemedy)
			}
		})
	}
}
