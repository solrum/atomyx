package mcp

import (
	"testing"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/storage"
)

const missingAdbWarning = "adb was not found on PATH. Install Android platform-tools and make sure adb is on PATH, then try again."

func listDevicesWithMissingAdb(t *testing.T, args map[string]any) map[string]any {
	t.Helper()
	cs, ctx := testServer(t, ServerDeps{
		Probe:   missingAdbProbe(),
		Factory: device.NewMockDriverFactory(),
		Storage: storage.NewInMemoryStorage(),
	})
	_, decoded := callTool(t, cs, ctx, "list_devices", args)
	return decoded
}

func TestListDevicesWarnsAboutAMissingAdbWhileListingIOS(t *testing.T) {
	decoded := listDevicesWithMissingAdb(t, map[string]any{})
	devices, _ := decoded["devices"].([]any)
	if len(devices) != 1 || devices[0].(map[string]any)["id"] != setupFailureSimulatorUDID {
		t.Fatalf("devices = %v, want the iOS simulator", decoded["devices"])
	}
	warnings, _ := decoded["warnings"].([]any)
	if len(warnings) != 1 || warnings[0] != missingAdbWarning {
		t.Fatalf("warnings = %v, want [%q]", decoded["warnings"], missingAdbWarning)
	}
}

func TestListDevicesWarnsAboutAMissingAdbForTheAndroidFilter(t *testing.T) {
	decoded := listDevicesWithMissingAdb(t, map[string]any{"platform": "android"})
	warnings, _ := decoded["warnings"].([]any)
	if len(warnings) != 1 || warnings[0] != missingAdbWarning {
		t.Fatalf("warnings = %v, want [%q]", decoded["warnings"], missingAdbWarning)
	}
	if _, ok := decoded["hint"]; !ok {
		t.Fatalf("result %v lacks the empty-list hint", decoded)
	}
}

func TestListDevicesOmitsWarningsOutsideThePlatformFilter(t *testing.T) {
	decoded := listDevicesWithMissingAdb(t, map[string]any{"platform": "ios"})
	if _, ok := decoded["warnings"]; ok {
		t.Fatalf("warnings = %v, want the field omitted for the ios filter", decoded["warnings"])
	}
}

func TestListDevicesOmitsWarningsWhenEveryScanRan(t *testing.T) {
	cs, ctx := testServer(t, ServerDeps{
		Probe: device.NewStaticProbe([]device.Descriptor{
			{ID: "emulator-5554", Platform: device.PlatformAndroid, Kind: device.KindEmulator, State: device.StateOnline},
		}),
		Factory: device.NewMockDriverFactory(),
		Storage: storage.NewInMemoryStorage(),
	})
	_, decoded := callTool(t, cs, ctx, "list_devices", map[string]any{})
	if _, ok := decoded["warnings"]; ok {
		t.Fatalf("warnings = %v, want the field omitted", decoded["warnings"])
	}
}
