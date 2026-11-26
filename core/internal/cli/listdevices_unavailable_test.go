package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/process"
)

const cliUnavailableSimUDID = "5A1C0DE0-0000-4000-8000-000000000003"

const cliUnavailableSimWarning = "Simulator iPhone 17 Pro (" + cliUnavailableSimUDID + ") is unavailable: runtime profile not found. " +
	"Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."

// unavailableSimulatorListProbe scans through the probe the CLI wires,
// over a fake simctl that reports one booted simulator and one whose
// runtime is missing.
func unavailableSimulatorListProbe() device.Probe {
	fake := process.NewFake()
	fake.Stub(process.ExactMatch("xcrun", "simctl", "list", "devices", "--json"), process.Result{Stdout: `{
		"devices": {
			"com.apple.CoreSimulator.SimRuntime.iOS-26-0": [
				{"udid": "` + testSimulatorUDID + `", "name": "iPhone 15", "state": "Booted", "isAvailable": true},
				{"udid": "` + cliUnavailableSimUDID + `", "name": "iPhone 17 Pro", "state": "Shutdown",
				 "isAvailable": false, "availabilityError": "runtime profile not found"}
			]
		}
	}`}, nil)
	fake.Stub(process.ExactMatch("idevice_id", "-l"), process.Result{}, nil)
	return device.NewCompositeProbe(nil, device.NewIosBootedSimulatorProbe(fake))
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
