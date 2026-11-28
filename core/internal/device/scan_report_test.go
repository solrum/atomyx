package device

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

const missingAdbIOSUDID = "SIM-1"

func missingAdbProbe() *AndroidAdbProbe {
	fake := process.NewFake()
	fake.Stub(process.ExactMatch("adb", "devices", "-l"), process.Result{}, &exec.Error{Name: "adb", Err: exec.ErrNotFound})
	return NewAndroidAdbProbe(fake)
}

func iosWithMissingAdb() *CompositeProbe {
	ios := &scopedStaticProbe{platform: PlatformIOS, devices: []Descriptor{
		{ID: missingAdbIOSUDID, Platform: PlatformIOS, Name: "iPhone 15", Kind: KindSimulator, State: StateOnline},
	}}
	return NewCompositeProbe(nil, missingAdbProbe(), ios)
}

// scopedStaticProbe reports a fixed list for one platform on every scan.
type scopedStaticProbe struct {
	platform Platform
	devices  []Descriptor
}

func (p *scopedStaticProbe) Scan(context.Context) []Descriptor { return p.devices }
func (p *scopedStaticProbe) ProbePlatform() Platform           { return p.platform }

func TestAndroidAdbProbe_MissingAdbIsASetupFailure(t *testing.T) {
	report := missingAdbProbe().ScanReport(context.Background())
	if len(report.Devices) != 0 {
		t.Fatalf("devices = %+v, want none", report.Devices)
	}
	code, message, remedy := diag.Describe(report.FailureFor(PlatformAndroid))
	if code != diag.CodeAgentSetupFailed || message != "adb was not found on PATH" || remedy != noAdbRemedy {
		t.Fatalf("failure = %s %q %q, want AGENT_SETUP_FAILED with the install remedy", code, message, remedy)
	}
	if got := missingAdbProbe().Scan(context.Background()); len(got) != 0 {
		t.Fatalf("Scan() = %+v, want none", got)
	}
}

func TestAndroidAdbProbe_FailingAdbReportsNoFailure(t *testing.T) {
	fake := process.NewFake()
	fake.Stub(process.ExactMatch("adb", "devices", "-l"), process.Result{}, &exec.ExitError{})
	report := NewAndroidAdbProbe(fake).ScanReport(context.Background())
	if len(report.Devices) != 0 || len(report.Failures) != 0 {
		t.Fatalf("report = %+v, want empty", report)
	}
}

func TestCompositeProbe_MissingAdbKeepsTheOtherPlatformsDevices(t *testing.T) {
	report := ScanWithReport(context.Background(), iosWithMissingAdb())
	if len(report.Devices) != 1 || report.Devices[0].ID != missingAdbIOSUDID {
		t.Fatalf("devices = %+v, want the iOS simulator", report.Devices)
	}
	if len(report.Failures) != 1 || report.Failures[0].Platform != PlatformAndroid {
		t.Fatalf("failures = %+v, want one Android failure", report.Failures)
	}
	if err := report.FailureFor(PlatformIOS); err != nil {
		t.Fatalf("FailureFor(ios) = %v, want nil", err)
	}
}

func TestScanWithReport_PlainProbeReportsNoFailures(t *testing.T) {
	report := ScanWithReport(context.Background(), stubProbe{result: []Descriptor{{ID: "a"}}})
	if len(report.Devices) != 1 || len(report.Failures) != 0 {
		t.Fatalf("report = %+v, want one device and no failures", report)
	}
	if got := ScanWithReport(context.Background(), nil); len(got.Devices) != 0 || len(got.Failures) != 0 {
		t.Fatalf("nil probe report = %+v, want empty", got)
	}
}

func TestResolveDescriptor_MissingAdbFailsAnAndroidTarget(t *testing.T) {
	for _, platform := range []Platform{PlatformAndroid, ""} {
		for _, id := range []string{"", "R58N90ABCDE"} {
			if platform == "" && id == "" {
				continue
			}
			_, err := ResolveDescriptor(context.Background(), iosWithMissingAdb(), nil, platform, id)
			if code, _, _ := diag.Describe(err); code != diag.CodeAgentSetupFailed {
				t.Fatalf("platform %q id %q: code = %q (%v), want AGENT_SETUP_FAILED", platform, id, code, err)
			}
		}
	}
}

func TestResolveDescriptor_MissingAdbWithNoNamedDeviceUsesTheOnlyIOSDevice(t *testing.T) {
	desc, err := ResolveDescriptor(context.Background(), iosWithMissingAdb(), nil, "", "")
	if err != nil || desc.ID != missingAdbIOSUDID || desc.Platform != PlatformIOS {
		t.Fatalf("got %+v, %v, want the iOS simulator", desc, err)
	}
	_, err = ResolveDescriptor(context.Background(), iosWithMissingAdb(), nil, PlatformAndroid, "")
	if code, _, _ := diag.Describe(err); code != diag.CodeAgentSetupFailed {
		t.Fatalf("android: code = %q (%v), want AGENT_SETUP_FAILED", code, err)
	}
}

func TestResolveDescriptor_MissingAdbDoesNotHideAnIOSTarget(t *testing.T) {
	desc, err := ResolveDescriptor(context.Background(), iosWithMissingAdb(), nil, PlatformIOS, missingAdbIOSUDID)
	if err != nil {
		t.Fatalf("ResolveDescriptor(ios) error = %v", err)
	}
	if desc.ID != missingAdbIOSUDID || desc.Kind != KindSimulator {
		t.Fatalf("got %+v, want the iOS simulator", desc)
	}

	_, err = ResolveDescriptor(context.Background(), iosWithMissingAdb(), nil, PlatformIOS, "GHOST")
	var notFound *DeviceNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("unknown iOS id: err = %v, want *DeviceNotFoundError", err)
	}
}

func TestResolveDescriptorSuggestingPlatform_MissingAdbWithoutAPlatformFlagsTheIOSDevices(t *testing.T) {
	_, err := ResolveDescriptorSuggestingPlatform(context.Background(), iosWithMissingAdb(), nil, "", "R58N90ABCDE")
	var unavailable *DefaultPlatformUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("err = %v, want *DefaultPlatformUnavailableError", err)
	}
	if !unavailable.IOSDevicesConnected {
		t.Fatal("IOSDevicesConnected = false, want true")
	}
	code, message, remedy := diag.Describe(err)
	if code != diag.CodeAgentSetupFailed || message != "adb was not found on PATH" || remedy != noAdbRemedy {
		t.Fatalf("got %s %q %q, want the Android failure unchanged", code, message, remedy)
	}
}

func TestResolveDescriptorSuggestingPlatform_MissingAdbWithAnExplicitAndroidPlatformIsNotWrapped(t *testing.T) {
	_, err := ResolveDescriptorSuggestingPlatform(context.Background(), iosWithMissingAdb(), nil, PlatformAndroid, "")
	var unavailable *DefaultPlatformUnavailableError
	if errors.As(err, &unavailable) {
		t.Fatalf("err = %v, want the bare Android failure for an explicit platform", err)
	}
}

func TestResolveDescriptorSuggestingPlatform_MissingAdbWithoutIOSDevicesIsNotWrapped(t *testing.T) {
	_, err := ResolveDescriptorSuggestingPlatform(context.Background(), NewCompositeProbe(nil, missingAdbProbe()), nil, "", "")
	var unavailable *DefaultPlatformUnavailableError
	if errors.As(err, &unavailable) {
		t.Fatalf("err = %v, want the bare failure when no iOS device is found", err)
	}
	if code, _, _ := diag.Describe(err); code != diag.CodeDeviceNotFound {
		t.Fatalf("code = %q, want DEVICE_NOT_FOUND", code)
	}
}

// countingScopedProbe is a scopedStaticProbe that counts its scans.
type countingScopedProbe struct {
	scopedStaticProbe
	scans atomic.Int32
}

func (p *countingScopedProbe) Scan(ctx context.Context) []Descriptor {
	p.scans.Add(1)
	return p.scopedStaticProbe.Scan(ctx)
}

func TestResolveDescriptor_NoNamedDeviceScansIOSOnceEvenWhenAdbIsMissing(t *testing.T) {
	ios := &countingScopedProbe{scopedStaticProbe: scopedStaticProbe{platform: PlatformIOS, devices: []Descriptor{
		{ID: missingAdbIOSUDID, Platform: PlatformIOS, Kind: KindSimulator, State: StateOnline},
	}}}
	desc, err := ResolveDescriptor(context.Background(), NewCompositeProbe(nil, missingAdbProbe(), ios), nil, "", "")
	if err != nil || desc.ID != missingAdbIOSUDID {
		t.Fatalf("got %+v, %v, want the iOS simulator", desc, err)
	}
	if n := ios.scans.Load(); n != 1 {
		t.Fatalf("iOS probe scanned %d times, want 1", n)
	}
}

func TestScanReport_WarningsRenderTheFailuresOfOnePlatform(t *testing.T) {
	report := ScanWithReport(context.Background(), iosWithMissingAdb())
	want := "adb was not found on PATH. " + noAdbRemedy
	for _, platform := range []Platform{"", PlatformAndroid} {
		got := report.Warnings(platform)
		if len(got) != 1 || got[0] != want {
			t.Fatalf("Warnings(%q) = %q, want [%q]", platform, got, want)
		}
	}
	if got := report.Warnings(PlatformIOS); got != nil {
		t.Fatalf("Warnings(ios) = %q, want nil", got)
	}
}

func TestScanFailure_WarningWithoutARemedyIsTheMessage(t *testing.T) {
	f := ScanFailure{Platform: PlatformAndroid, Err: errors.New("adb failed")}
	if got := f.Warning(); got != "adb failed" {
		t.Fatalf("Warning() = %q, want the message alone", got)
	}
}

func TestResolveDescriptor_MissingAdbWithNothingReadyIsDeviceNotFound(t *testing.T) {
	_, err := ResolveDescriptor(context.Background(), missingAdbProbe(), nil, "", "")
	code, _, remedy := diag.Describe(err)
	if code != diag.CodeDeviceNotFound {
		t.Fatalf("code = %q (%v), want DEVICE_NOT_FOUND", code, err)
	}
	if !strings.Contains(remedy, "adb is not installed") || !strings.Contains(remedy, "atomyx devices boot") {
		t.Fatalf("remedy = %q, want it to say adb is missing and name `atomyx devices boot`", remedy)
	}
	_, err = ResolveDescriptor(context.Background(), missingAdbProbe(), nil, PlatformAndroid, "")
	if code, _, _ := diag.Describe(err); code != diag.CodeAgentSetupFailed {
		t.Fatalf("explicit android: code = %q (%v), want AGENT_SETUP_FAILED", code, err)
	}
}
