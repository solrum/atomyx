package device

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"dev.atomyx/internal/diag"
)

const unavailableSimUDID = "5A1C0DE0-0000-4000-8000-000000000001"

var missingRuntimeSim = UnavailableSimulator{
	UDID:   unavailableSimUDID,
	Name:   "iPhone 17 Pro",
	Reason: "runtime profile not found",
}

// unavailableSimProbe is an iOS probe that sees one available simulator
// and one unavailable simulator.
type unavailableSimProbe struct{}

func (unavailableSimProbe) Scan(ctx context.Context) []Descriptor {
	return unavailableSimProbe{}.ScanReport(ctx).Devices
}

func (unavailableSimProbe) ScanReport(context.Context) ScanReport {
	return ScanReport{
		Devices:     []Descriptor{{ID: "SIM-OK", Platform: PlatformIOS, Name: "iPhone 15", Kind: KindSimulator, State: StateOnline}},
		Unavailable: []UnavailableSimulator{missingRuntimeSim},
	}
}

func (unavailableSimProbe) ProbePlatform() Platform { return PlatformIOS }

func withUnavailableSim(android Probe) *CompositeProbe {
	return NewCompositeProbe(nil, android, unavailableSimProbe{})
}

func androidEmulatorProbe() Probe {
	return &scopedStaticProbe{platform: PlatformAndroid, devices: []Descriptor{
		{ID: "emulator-5554", Platform: PlatformAndroid, Kind: KindEmulator, State: StateOnline},
	}}
}

const wantUnavailableMessage = "simulator iPhone 17 Pro (" + unavailableSimUDID + ") is unavailable: runtime profile not found"

func assertUnavailableSimError(t *testing.T, err error) {
	t.Helper()
	var typed *SimulatorUnavailableError
	if !errors.As(err, &typed) {
		t.Fatalf("err = %v, want a *SimulatorUnavailableError", err)
	}
	code, message, remedy := diag.Describe(err)
	if code != diag.CodeAgentSetupFailed || message != wantUnavailableMessage || remedy != UnavailableSimulatorRemedy {
		t.Fatalf("got %s %q %q, want AGENT_SETUP_FAILED %q with the runtime remedy", code, message, remedy, wantUnavailableMessage)
	}
}

func TestResolveDescriptor_UnavailableSimulatorIsASetupFailure(t *testing.T) {
	for _, platform := range []Platform{PlatformIOS, ""} {
		t.Run("platform "+string(platform), func(t *testing.T) {
			_, err := ResolveDescriptor(context.Background(), withUnavailableSim(androidEmulatorProbe()), nil, platform, "5a1c0de0-0000-4000-8000-000000000001")
			assertUnavailableSimError(t, err)
		})
	}
}

func TestResolveDescriptorSuggestingPlatform_UnavailableSimulatorIsASetupFailure(t *testing.T) {
	cases := map[string]struct {
		platform Platform
		android  Probe
	}{
		"ios":                    {PlatformIOS, androidEmulatorProbe()},
		"no platform":            {"", androidEmulatorProbe()},
		"no platform and no adb": {"", missingAdbProbe()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ResolveDescriptorSuggestingPlatform(context.Background(), withUnavailableSim(tc.android), nil, tc.platform, unavailableSimUDID)
			var suggestion *DefaultPlatformUnavailableError
			if errors.As(err, &suggestion) {
				t.Fatalf("err = %v, want it returned without a platform suggestion", err)
			}
			assertUnavailableSimError(t, err)
		})
	}
}

func TestResolveDescriptor_OtherUnknownIdsKeepTheirBehavior(t *testing.T) {
	probe := withUnavailableSim(androidEmulatorProbe())
	_, err := ResolveDescriptor(context.Background(), probe, nil, PlatformIOS, "NOPE")
	var nf *DeviceNotFoundError
	if !errors.As(err, &nf) || nf.ID != "NOPE" {
		t.Fatalf("ios: err = %v, want DeviceNotFoundError for NOPE", err)
	}
	d, err := ResolveDescriptor(context.Background(), probe, nil, "", "TESTSERIAL01")
	if err != nil || d.Platform != PlatformAndroid || d.ID != "TESTSERIAL01" {
		t.Fatalf("no platform: got %+v, %v, want the Android serial passed through", d, err)
	}
	d, err = ResolveDescriptor(context.Background(), probe, nil, PlatformAndroid, unavailableSimUDID)
	if err != nil || d.Platform != PlatformAndroid {
		t.Fatalf("android: got %+v, %v, want an explicit Android platform to skip the iOS check", d, err)
	}
}

func TestScanReportWarnings_UnavailableSimulators(t *testing.T) {
	report := ScanWithReport(context.Background(), withUnavailableSim(missingAdbProbe()))
	simWarning := "Simulator iPhone 17 Pro (" + unavailableSimUDID + ") is unavailable: runtime profile not found. " +
		"Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."
	adbWarning := report.Failures[0].Warning()

	if got := report.Warnings(PlatformIOS); !reflect.DeepEqual(got, []string{simWarning}) {
		t.Fatalf("Warnings(ios) = %q, want %q", got, simWarning)
	}
	if got := report.Warnings(PlatformAndroid); !reflect.DeepEqual(got, []string{adbWarning}) {
		t.Fatalf("Warnings(android) = %q, want only the adb warning", got)
	}
	if got := report.Warnings(""); !reflect.DeepEqual(got, []string{adbWarning, simWarning}) {
		t.Fatalf("Warnings(all) = %q, want the adb warning then the simulator warning", got)
	}
	for _, d := range report.Devices {
		if d.ID == unavailableSimUDID {
			t.Fatalf("Devices = %+v, an unavailable simulator must not be listed", report.Devices)
		}
	}
}

func TestUnavailableSimulatorWarning_ReasonEdgeCases(t *testing.T) {
	cases := map[string]struct {
		reason string
		want   string
	}{
		"empty reason":           {"", "Simulator iPad (U1) is unavailable. " + UnavailableSimulatorRemedy},
		"blank reason":           {"  ", "Simulator iPad (U1) is unavailable. " + UnavailableSimulatorRemedy},
		"reason ending a period": {"runtime missing.", "Simulator iPad (U1) is unavailable: runtime missing. " + UnavailableSimulatorRemedy},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got := UnavailableSimulator{UDID: "U1", Name: "iPad", Reason: tc.reason}.Warning()
			if got != tc.want {
				t.Fatalf("Warning() = %q, want %q", got, tc.want)
			}
		})
	}
}
