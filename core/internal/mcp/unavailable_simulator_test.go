package mcp

import (
	"context"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/storage"
)

const unavailableSimulatorUDID = "5A1C0DE0-0000-4000-8000-000000000002"

const unavailableSimulatorWarning = "Simulator iPhone 17 Pro (" + unavailableSimulatorUDID + ") is unavailable: runtime profile not found. " +
	"Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."

// unavailableSimulatorProbe scans through the real iOS probe over a
// fake simctl that reports one booted simulator and one whose runtime
// is missing.
func unavailableSimulatorProbe() device.Probe {
	fake := process.NewFake()
	fake.Stub(process.ExactMatch("xcrun", "simctl", "list", "devices", "--json"), process.Result{Stdout: `{
		"devices": {
			"com.apple.CoreSimulator.SimRuntime.iOS-26-0": [
				{"udid": "SIM-BOOTED", "name": "iPhone 15", "state": "Booted", "isAvailable": true},
				{"udid": "` + unavailableSimulatorUDID + `", "name": "iPhone 17 Pro", "state": "Shutdown",
				 "isAvailable": false, "availabilityError": "runtime profile not found"}
			]
		}
	}`}, nil)
	fake.Stub(process.ExactMatch("idevice_id", "-l"), process.Result{}, nil)
	return device.NewCompositeProbe(nil, device.NewIosProbe(fake))
}

func TestListDevicesWarnsAboutAnUnavailableSimulator(t *testing.T) {
	for _, platform := range []string{"ios", "all"} {
		t.Run(platform, func(t *testing.T) {
			cs, ctx := testServer(t, ServerDeps{
				Probe:   unavailableSimulatorProbe(),
				Factory: device.NewMockDriverFactory(),
				Storage: storage.NewInMemoryStorage(),
			})
			_, decoded := callTool(t, cs, ctx, "list_devices", map[string]any{"platform": platform})
			devices, _ := decoded["devices"].([]any)
			if len(devices) != 1 || devices[0].(map[string]any)["id"] != "SIM-BOOTED" {
				t.Fatalf("devices = %v, want only the booted simulator", decoded["devices"])
			}
			warnings, _ := decoded["warnings"].([]any)
			if len(warnings) != 1 || warnings[0] != unavailableSimulatorWarning {
				t.Fatalf("warnings = %v, want [%q]", decoded["warnings"], unavailableSimulatorWarning)
			}
		})
	}
}

func TestListDevicesOmitsTheUnavailableSimulatorForTheAndroidFilter(t *testing.T) {
	cs, ctx := testServer(t, ServerDeps{
		Probe:   unavailableSimulatorProbe(),
		Factory: device.NewMockDriverFactory(),
		Storage: storage.NewInMemoryStorage(),
	})
	_, decoded := callTool(t, cs, ctx, "list_devices", map[string]any{"platform": "android"})
	if _, ok := decoded["warnings"]; ok {
		t.Fatalf("warnings = %v, want the field omitted for the android filter", decoded["warnings"])
	}
}

func TestSelectDeviceUnavailableSimulatorIsASetupFailure(t *testing.T) {
	var built []device.Descriptor
	session := NewDeviceSession(DeviceSessionDeps{
		Factory: kindStubFactory{kind: driver.DeviceKindSimulator, built: &built},
		Probe:   unavailableSimulatorProbe(),
	})
	_, err := session.Select(context.Background(), SelectDeviceInput{Platform: device.PlatformIOS, ID: unavailableSimulatorUDID})
	code, message, remedy := diag.Describe(err)
	wantMessage := "simulator iPhone 17 Pro (" + unavailableSimulatorUDID + ") is unavailable: runtime profile not found"
	if code != diag.CodeAgentSetupFailed || message != wantMessage || remedy != device.UnavailableSimulatorRemedy {
		t.Fatalf("Select error = %s %q %q, want AGENT_SETUP_FAILED %q", code, message, remedy, wantMessage)
	}
	if len(built) != 0 {
		t.Fatalf("Factory built %d drivers, want none", len(built))
	}
}
