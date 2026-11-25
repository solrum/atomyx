package mcp

import (
	"context"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
)

const setupFailureSimulatorUDID = "SIM-UDID-1"

// missingAdbStub stands in for the Android probe on a host whose adb
// is not on PATH: it lists nothing and reports the setup failure the
// real probe reports.
type missingAdbStub struct{}

func (missingAdbStub) Scan(context.Context) []device.Descriptor { return nil }
func (missingAdbStub) ProbePlatform() device.Platform           { return device.PlatformAndroid }
func (missingAdbStub) ScanReport(context.Context) device.ScanReport {
	err := diag.New(diag.CodeAgentSetupFailed, "adb was not found on PATH",
		"Install Android platform-tools and make sure adb is on PATH, then run atomyx setup again.", nil)
	return device.ScanReport{Failures: []device.ScanFailure{{Platform: device.PlatformAndroid, Err: err}}}
}

// missingAdbProbe composes a missing adb with an iOS probe that lists
// one simulator.
func missingAdbProbe() device.Probe {
	ios := stubProbe{devices: []device.Descriptor{
		{ID: setupFailureSimulatorUDID, Platform: device.PlatformIOS, Name: "iPhone 15", Kind: device.KindSimulator, State: device.StateOnline},
	}}
	return device.NewCompositeProbe(nil, missingAdbStub{}, ios)
}

func TestSelectDeviceAndroidWithAdbMissingIsASetupFailure(t *testing.T) {
	var built []device.Descriptor
	session := NewDeviceSession(DeviceSessionDeps{
		Factory: kindStubFactory{kind: driver.DeviceKindEmulator, built: &built},
		Probe:   missingAdbProbe(),
	})
	_, err := session.Select(context.Background(), SelectDeviceInput{Platform: device.PlatformAndroid, ID: "emulator-5554"})
	code, message, _ := diag.Describe(err)
	if code != diag.CodeAgentSetupFailed || message != "adb was not found on PATH" {
		t.Fatalf("Select error = %s %q, want AGENT_SETUP_FAILED naming adb", code, message)
	}
	if len(built) != 0 {
		t.Fatalf("Factory built %d drivers, want none", len(built))
	}
}

func TestSelectDeviceIOSWithAdbMissingStillBinds(t *testing.T) {
	var built []device.Descriptor
	session := NewDeviceSession(DeviceSessionDeps{
		Factory: kindStubFactory{kind: driver.DeviceKindSimulator, built: &built},
		Probe:   missingAdbProbe(),
	})
	if _, err := session.Select(context.Background(), SelectDeviceInput{Platform: device.PlatformIOS, ID: setupFailureSimulatorUDID}); err != nil {
		t.Fatalf("Select(ios) error = %v", err)
	}
	if len(built) != 1 || built[0].ID != setupFailureSimulatorUDID {
		t.Fatalf("Factory descriptors = %+v, want the simulator", built)
	}
}

func TestSelectDeviceNotFoundRemedyIsPlatformNeutral(t *testing.T) {
	session := NewDeviceSession(DeviceSessionDeps{
		Factory: kindStubFactory{kind: driver.DeviceKindSimulator, built: new([]device.Descriptor)},
		Probe:   missingAdbProbe(),
	})
	_, err := session.Select(context.Background(), SelectDeviceInput{Platform: device.PlatformIOS, ID: "GHOST"})
	code, _, remedy := diag.Describe(err)
	want := "Call list_devices to see the reachable devices, then pass one of those ids. A simulator or emulator must be booted. A physical device must be connected over USB, unlocked, and must trust this computer or allow USB debugging."
	if code != diag.CodeDeviceNotFound || remedy != want {
		t.Fatalf("got %s %q, want DEVICE_NOT_FOUND with %q", code, remedy, want)
	}
}
