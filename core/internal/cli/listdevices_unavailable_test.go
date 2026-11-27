package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
)

const cliUnavailableSimUDID = "5A1C0DE0-0000-4000-8000-000000000003"

const cliUnavailableSimWarning = "Simulator iPhone 17 Pro (" + cliUnavailableSimUDID + ") is unavailable: runtime profile not found. " +
	"Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."

// unavailableSimulatorIosStub stands in for the iOS probe the CLI wires
// on a host with one booted simulator and one whose runtime is missing.
// The device package's probe tests cover turning simctl output into
// this report.
type unavailableSimulatorIosStub struct{}

func (s unavailableSimulatorIosStub) Scan(ctx context.Context) []device.Descriptor {
	return s.ScanReport(ctx).Devices
}

func (unavailableSimulatorIosStub) ProbePlatform() device.Platform { return device.PlatformIOS }

func (unavailableSimulatorIosStub) ScanReport(context.Context) device.ScanReport {
	return device.ScanReport{
		Devices: []device.Descriptor{
			{ID: testSimulatorUDID, Platform: device.PlatformIOS, Name: "iPhone 15", Kind: device.KindSimulator, State: device.StateOnline},
		},
		Unavailable: []device.UnavailableSimulator{
			{UDID: cliUnavailableSimUDID, Name: "iPhone 17 Pro", Reason: "runtime profile not found"},
		},
	}
}

func unavailableSimulatorListProbe() device.Probe {
	return device.NewCompositeProbe(nil, unavailableSimulatorIosStub{})
}

func TestListDevicesJSONWarnsAboutAnUnavailableSimulator(t *testing.T) {
	var buf bytes.Buffer
	ListDevices(context.Background(), listDeps(unavailableSimulatorListProbe(), &fakeLeases{}), true, &buf)
	var envelope devicesEnvelope
	if err := json.Unmarshal(buf.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if len(envelope.Devices) != 1 || envelope.Devices[0].ID != testSimulatorUDID {
		t.Fatalf("devices = %+v, want only the booted simulator", envelope.Devices)
	}
	if len(envelope.Warnings) != 1 || envelope.Warnings[0] != cliUnavailableSimWarning {
		t.Fatalf("warnings = %q, want [%q]", envelope.Warnings, cliUnavailableSimWarning)
	}
}

func TestListDevicesTextWarnsAboutAnUnavailableSimulator(t *testing.T) {
	var buf bytes.Buffer
	ListDevices(context.Background(), listDeps(unavailableSimulatorListProbe(), &fakeLeases{}), false, &buf)
	want := "iOS Simulators (booted):\n  " + testSimulatorUDID + "  [booted] iPhone 15\n  " + cliUnavailableSimWarning + "\n"
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("output missing the unavailable simulator line, got:\n%s", buf.String())
	}
}

func TestResolveDescriptorUnavailableSimulatorIsASetupFailure(t *testing.T) {
	for _, platform := range []string{"ios", ""} {
		t.Run("platform "+platform, func(t *testing.T) {
			_, err := resolveDescriptor(context.Background(), unavailableSimulatorListProbe(), nil, platform, cliUnavailableSimUDID)
			var unavailable *device.SimulatorUnavailableError
			if !errors.As(err, &unavailable) {
				t.Fatalf("err = %v, want a *device.SimulatorUnavailableError", err)
			}
			if !strings.Contains(err.Error(), "runtime profile not found") {
				t.Fatalf("err = %q, want it to carry the availability error", err)
			}
		})
	}
}

func TestResolveDescriptorIOSIdWithoutPlatformNamesTheIOSPlatform(t *testing.T) {
	_, err := resolveDescriptor(context.Background(), unavailableSimulatorListProbe(), nil, "", testSimulatorUDID)
	code, message, remedy := diag.Describe(err)
	if code != diag.CodeDeviceNotFound || remedy != "Pass --platform ios to use this iOS device." ||
		message != "device "+testSimulatorUDID+" is an iOS device, not an Android device" {
		t.Fatalf("got %s %q %q, want DEVICE_NOT_FOUND with the iOS platform remedy", code, message, remedy)
	}
}
