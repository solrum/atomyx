package device

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"testing"

	"dev.atomyx/internal/androiddriver"
	"dev.atomyx/internal/diag"
)

func TestAdbFailureCodes(t *testing.T) {
	deviceNotFound := diag.New(diag.CodeDeviceNotFound, "device S1 was not found", "Connect the device.", nil)
	cases := []struct {
		name          string
		err           error
		wantCode      string
		wantTransient bool
	}{
		{
			name:     "adb missing from PATH",
			err:      fmt.Errorf("androiddriver: adb forward: %w", exec.ErrNotFound),
			wantCode: diag.CodeAgentSetupFailed,
		},
		{
			name:     "launcher reports adb missing",
			err:      &androiddriver.AgentLauncherError{Code: androiddriver.ErrCodeNoAdb, Message: "adb not found on PATH"},
			wantCode: diag.CodeAgentSetupFailed,
		},
		{
			name:     "launcher reports the agent APK missing",
			err:      &androiddriver.AgentLauncherError{Code: androiddriver.ErrCodeNoAPK, Message: "agent APK not found"},
			wantCode: diag.CodeAgentSetupFailed,
		},
		{
			name:     "install rejected by the device",
			err:      &androiddriver.AgentLauncherError{Code: androiddriver.ErrCodeInstallFailed, Message: "INSTALL_FAILED_USER_RESTRICTED"},
			wantCode: diag.CodeAppInstallFailed,
		},
		{
			name:     "install refused because the signatures differ",
			err:      &androiddriver.AgentLauncherError{Code: androiddriver.ErrCodeSignatureMismatch, Message: "the installed agent was signed with a different key"},
			wantCode: diag.CodeAppInstallFailed,
		},
		{
			name:          "device offline",
			err:           errors.New("androiddriver: adb: error: device offline"),
			wantCode:      diag.CodeAgentUnreachable,
			wantTransient: true,
		},
		{
			name:          "device unauthorized",
			err:           errors.New("adb: error: device unauthorized"),
			wantCode:      diag.CodeAgentUnreachable,
			wantTransient: true,
		},
		{
			name:     "device not found keeps its code",
			err:      deviceNotFound,
			wantCode: diag.CodeDeviceNotFound,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := adbFailure(tc.err)
			code, _, remedy := diag.Describe(got)
			if code != tc.wantCode {
				t.Errorf("code = %q, want %q", code, tc.wantCode)
			}
			if remedy == "" {
				t.Errorf("remedy is empty, want an actionable next step")
			}
			if transient := diag.IsTransient(got); transient != tc.wantTransient {
				t.Errorf("IsTransient = %v, want %v", transient, tc.wantTransient)
			}
			if !errors.Is(got, tc.err) {
				t.Errorf("the mapped error does not wrap its cause %v", tc.err)
			}
		})
	}
}

func TestAdbFailureMissingAdbKeepsItsRemedy(t *testing.T) {
	_, message, remedy := diag.Describe(adbFailure(exec.ErrNotFound))
	if message != "adb was not found on PATH" || remedy != noAdbRemedy {
		t.Errorf("message = %q, remedy = %q", message, remedy)
	}
}

func TestAdbFailurePassesThroughContextErrors(t *testing.T) {
	if got := adbFailure(context.Canceled); !errors.Is(got, context.Canceled) {
		t.Errorf("adbFailure(context.Canceled) = %v, want it unchanged", got)
	}
}

func TestAdbFailureSignatureMismatchSaysHowToRecover(t *testing.T) {
	err := &androiddriver.AgentLauncherError{Code: androiddriver.ErrCodeSignatureMismatch, Message: "different key"}
	_, _, remedy := diag.Describe(adbFailure(err))
	if remedy != signatureRemedy {
		t.Errorf("remedy = %q, want %q", remedy, signatureRemedy)
	}
}
