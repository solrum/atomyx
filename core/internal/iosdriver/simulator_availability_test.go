package iosdriver

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/process"
)

// simctlDeviceListJSON is the shape "xcrun simctl list devices --json"
// prints: simulators keyed by runtime identifier, one usable and one
// whose runtime is gone.
const simctlDeviceListJSON = `{
  "devices" : {
    "com.apple.CoreSimulator.SimRuntime.iOS-18-2" : [
      {
        "lastBootedAt" : "2026-11-20T09:12:44Z",
        "dataPath" : "/Users/dev/Library/Developer/CoreSimulator/Devices/AVAILABLE-SIM/data",
        "udid" : "AVAILABLE-SIM",
        "isAvailable" : true,
        "deviceTypeIdentifier" : "com.apple.CoreSimulator.SimDeviceType.iPhone-16",
        "state" : "Shutdown",
        "name" : "iPhone 16"
      }
    ],
    "com.apple.CoreSimulator.SimRuntime.iOS-17-0" : [
      {
        "dataPath" : "/Users/dev/Library/Developer/CoreSimulator/Devices/NO-RUNTIME-SIM/data",
        "udid" : "NO-RUNTIME-SIM",
        "isAvailable" : false,
        "deviceTypeIdentifier" : "com.apple.CoreSimulator.SimDeviceType.iPhone-15",
        "state" : "Shutdown",
        "name" : "iPhone 15",
        "availabilityError" : "runtime profile not found using \"System\" match policy"
      }
    ]
  }
}`

func simctlListMatch() process.Matcher {
	return process.ExactMatch("xcrun", "simctl", "list", "devices", "--json")
}

func TestLookupSimulatorAvailability(t *testing.T) {
	tests := []struct {
		name       string
		udid       string
		result     process.Result
		err        error
		want       simulatorAvailability
		wantReason string
	}{
		{name: "absent", udid: "GONE-SIM", result: process.Result{Stdout: simctlDeviceListJSON}, want: simulatorAbsent},
		{
			name:       "unavailable runtime",
			udid:       "NO-RUNTIME-SIM",
			result:     process.Result{Stdout: simctlDeviceListJSON},
			want:       simulatorRuntimeUnavailable,
			wantReason: `runtime profile not found using "System" match policy`,
		},
		{name: "available", udid: "AVAILABLE-SIM", result: process.Result{Stdout: simctlDeviceListJSON}, want: simulatorAvailable},
		{name: "lookup error", udid: "AVAILABLE-SIM", err: errors.New("exit status 1"), want: simulatorAvailabilityUnknown},
		{name: "malformed JSON", udid: "GONE-SIM", result: process.Result{Stdout: "CoreSimulatorService connection interrupted"}, want: simulatorAvailabilityUnknown},
		{name: "no devices object", udid: "GONE-SIM", result: process.Result{Stdout: "{}"}, want: simulatorAvailabilityUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := process.NewFake()
			runner.Stub(simctlListMatch(), tt.result, tt.err)
			got, reason := lookupSimulatorAvailability(context.Background(), runner, tt.udid)
			if got != tt.want || reason != tt.wantReason {
				t.Errorf("got %v %q, want %v %q", got, reason, tt.want, tt.wantReason)
			}
			if n := len(runner.Invocations()); n != 1 {
				t.Errorf("invocations = %d, want exactly one simulator list query", n)
			}
		})
	}
}

func TestLookupSimulatorAvailability_NoUDIDSkipsTheQuery(t *testing.T) {
	runner := process.NewFake()
	if got, _ := lookupSimulatorAvailability(context.Background(), runner, ""); got != simulatorAvailabilityUnknown {
		t.Errorf("got %v, want unknown", got)
	}
	if n := len(runner.Invocations()); n != 0 {
		t.Errorf("invocations = %d, want none without a simulator id", n)
	}
}

func TestRefineSimulatorUnavailable(t *testing.T) {
	base := &XctestLauncherError{Code: XctestErrSimUnavailable, Message: "Device SIM-1 is not available for the runner build"}
	tests := []struct {
		name         string
		err          *XctestLauncherError
		availability simulatorAvailability
		reason       string
		wantCode     XctestLauncherErrorCode
		wantContains string
	}{
		{name: "absent", err: base, availability: simulatorAbsent, wantCode: XctestErrSimRuntimeUnavailable, wantContains: "Simulator SIM-1 is not in the selected Xcode's simulator list."},
		{
			name: "unavailable runtime", err: base, availability: simulatorRuntimeUnavailable, reason: "runtime profile not found",
			wantCode: XctestErrSimRuntimeUnavailable, wantContains: "Simulator SIM-1 is listed as unavailable: runtime profile not found.",
		},
		{name: "available", err: base, availability: simulatorAvailable, wantCode: XctestErrSimUnavailable},
		{name: "unknown", err: base, availability: simulatorAvailabilityUnknown, wantCode: XctestErrSimUnavailable},
		{
			name:         "other code untouched",
			err:          &XctestLauncherError{Code: XctestErrBuildFailed, Message: "build failed"},
			availability: simulatorAbsent,
			wantCode:     XctestErrBuildFailed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := refineSimulatorUnavailable(tt.err, tt.availability, tt.reason, "SIM-1")
			if got.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", got.Code, tt.wantCode)
			}
			if !strings.HasPrefix(got.Message, tt.err.Message) {
				t.Errorf("Message = %q, want it to keep %q", got.Message, tt.err.Message)
			}
			if tt.wantContains != "" && !strings.Contains(got.Message, tt.wantContains) {
				t.Errorf("Message = %q, want it to contain %q", got.Message, tt.wantContains)
			}
			if tt.wantContains == "" && got.Message != tt.err.Message {
				t.Errorf("Message = %q, want it unchanged", got.Message)
			}
		})
	}
}
