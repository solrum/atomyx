package mcp

import (
	"context"
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/storage"
)

const unavailableSimulatorUDID = "5A1C0DE0-0000-4000-8000-000000000002"

const unavailableSimulatorWarning = "Simulator iPhone 17 Pro (" + unavailableSimulatorUDID + ") is unavailable: runtime profile not found. " +
	"Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."

// unavailableSimulatorIosStub stands in for the iOS probe on a host
// with one booted simulator and one whose runtime is missing. The
// device package's probe tests cover turning simctl output into this
// report.
type unavailableSimulatorIosStub struct{}

func (s unavailableSimulatorIosStub) Scan(ctx context.Context) []device.Descriptor {
	return s.ScanReport(ctx).Devices
}

func (unavailableSimulatorIosStub) ProbePlatform() device.Platform { return device.PlatformIOS }

func (unavailableSimulatorIosStub) ScanReport(context.Context) device.ScanReport {
	return device.ScanReport{
		Devices: []device.Descriptor{
			{ID: "SIM-BOOTED", Platform: device.PlatformIOS, Name: "iPhone 15", Kind: device.KindSimulator, State: device.StateOnline},
		},
		Unavailable: []device.UnavailableSimulator{
			{UDID: unavailableSimulatorUDID, Name: "iPhone 17 Pro", Reason: "runtime profile not found"},
		},
	}
}

func unavailableSimulatorProbe() device.Probe {
	return device.NewCompositeProbe(nil, unavailableSimulatorIosStub{})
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
