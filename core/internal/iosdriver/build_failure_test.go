package iosdriver

import (
	"strings"
	"testing"

	"dev.atomyx/internal/process"
)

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
				"Code signing failed for team TEAM123 with the Automatic signing style: " +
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
				"Code signing failed for team TEAM123",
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
				"Code signing failed for team TEAM123",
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
			wantContains: []string{"Code signing failed for team TEAM123", "E.swift:1:1: error: five"},
			wantAbsent:   []string{"F.swift"},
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
