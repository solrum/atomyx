package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"dev.atomyx/internal/config"
	"dev.atomyx/internal/device"
	"dev.atomyx/internal/diag"
	mockdriver "dev.atomyx/internal/driver/mock"
	"dev.atomyx/internal/session/sessiontest"
)

const (
	testSimulatorUDID = "SIM-UDID-1"
	testPhysicalUDID  = "00008110-000A1B2C3D4E5F60"
)

func iosDevicesProbe() device.Probe {
	return device.NewStaticProbe([]device.Descriptor{
		{ID: testSimulatorUDID, Platform: device.PlatformIOS, Name: "iPhone 15", Kind: device.KindSimulator, State: device.StateOnline},
		{ID: testPhysicalUDID, Platform: device.PlatformIOS, Name: "Test iPhone", Kind: device.KindDevice, State: device.StateOnline},
	})
}

// missingAdbStub stands in for the Android probe on a host whose adb
// is not on PATH: it lists nothing and reports the setup failure the
// real probe reports.
type missingAdbStub struct{}

func (missingAdbStub) Scan(context.Context) []device.Descriptor { return nil }
func (missingAdbStub) ProbePlatform() device.Platform           { return device.PlatformAndroid }
func (missingAdbStub) ScanReport(context.Context) device.ScanReport {
	err := diag.New(diag.CodeAgentSetupFailed, "adb was not found on PATH",
		"Install Android platform-tools and make sure adb is on PATH, then try again.", nil)
	return device.ScanReport{Failures: []device.ScanFailure{{Platform: device.PlatformAndroid, Err: err}}}
}

// missingAdbWithIOSProbe composes a missing adb with an iOS probe that
// lists the test simulator.
func missingAdbWithIOSProbe() device.Probe {
	ios := device.NewStaticProbe([]device.Descriptor{
		{ID: testSimulatorUDID, Platform: device.PlatformIOS, Name: "iPhone 15", Kind: device.KindSimulator, State: device.StateOnline},
	}, []device.Descriptor{
		{ID: testSimulatorUDID, Platform: device.PlatformIOS, Name: "iPhone 15", Kind: device.KindSimulator, State: device.StateOnline},
	})
	return device.NewCompositeProbe(nil, missingAdbStub{}, ios)
}

func configEnvDeviceProbe() device.Probe {
	return device.NewStaticProbe([]device.Descriptor{
		{ID: "config-device-1", Platform: device.PlatformIOS, Name: "Config device", Kind: device.KindSimulator, State: device.StateOnline},
	})
}

type recordingFactory struct {
	inner device.Factory
	got   []device.Descriptor
}

func (f *recordingFactory) WithDriverWrap(wrap device.DriverWrap) device.Factory {
	return sessiontest.Wrapping(f).WithDriverWrap(wrap)
}

func (f *recordingFactory) Build(ctx context.Context, desc device.Descriptor) (device.Built, error) {
	f.got = append(f.got, desc)
	return f.inner.Build(ctx, desc)
}

func TestResolveDescriptorIosSimulatorUdid(t *testing.T) {
	desc, err := resolveDescriptor(context.Background(), iosDevicesProbe(), nil, "ios", testSimulatorUDID)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Kind != device.KindSimulator || desc.ID != testSimulatorUDID {
		t.Fatalf("got %+v, want simulator %s", desc, testSimulatorUDID)
	}
}

func TestResolveDescriptorIosPhysicalUdid(t *testing.T) {
	desc, err := resolveDescriptor(context.Background(), iosDevicesProbe(), nil, "ios", testPhysicalUDID)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Kind != device.KindDevice || desc.ID != testPhysicalUDID {
		t.Fatalf("got %+v, want physical device %s", desc, testPhysicalUDID)
	}
}

func TestResolveDescriptorIosUnknownUdidIsDeviceNotFound(t *testing.T) {
	_, err := resolveDescriptor(context.Background(), iosDevicesProbe(), nil, "ios", "UNKNOWN")
	if err == nil {
		t.Fatal("want an error for an unknown udid")
	}
	code, message, remedy := diag.Describe(err)
	if code != diag.CodeDeviceNotFound {
		t.Errorf("code = %q, want %q", code, diag.CodeDeviceNotFound)
	}
	if !strings.Contains(message, "UNKNOWN") {
		t.Errorf("message %q does not name the udid", message)
	}
	want := "Run `atomyx devices` to see the reachable devices, then pass one of those ids with --device. A simulator or emulator must be booted. A physical device must be connected over USB, unlocked, and must trust this computer or allow USB debugging."
	if remedy != want {
		t.Errorf("remedy = %q, want %q", remedy, want)
	}
}

func TestResolveDescriptorAndroidWithAdbMissingIsASetupFailure(t *testing.T) {
	_, err := resolveDescriptor(context.Background(), missingAdbWithIOSProbe(), nil, "android", "")
	code, message, remedy := diag.Describe(err)
	if code != diag.CodeAgentSetupFailed || message != "adb was not found on PATH" || !strings.Contains(remedy, "platform-tools") {
		t.Fatalf("got %s %q %q, want AGENT_SETUP_FAILED naming adb and the platform-tools install", code, message, remedy)
	}
}

func TestResolveDescriptorIosWithAdbMissingStillResolves(t *testing.T) {
	desc, err := resolveDescriptor(context.Background(), missingAdbWithIOSProbe(), nil, "ios", testSimulatorUDID)
	if err != nil || desc.ID != testSimulatorUDID {
		t.Fatalf("got %+v, %v, want simulator %s", desc, err, testSimulatorUDID)
	}
}

func TestResolveDescriptorAndroidWithoutDevicePicksTheOnlyReadyDevice(t *testing.T) {
	phone := device.NewStaticProbe([]device.Descriptor{
		{ID: "PHONE0001", Platform: device.PlatformAndroid, Kind: device.KindDevice, State: device.StateOnline},
	})
	got, err := resolveDescriptor(context.Background(), phone, nil, "android", "")
	if err != nil || got.ID != "PHONE0001" || got.Kind != device.KindDevice {
		t.Fatalf("one phone: got %+v, %v", got, err)
	}
	_, err = resolveDescriptor(context.Background(), device.NewStaticProbe(nil), nil, "android", "")
	if code, _, remedy := diag.Describe(err); code != diag.CodeDeviceNotFound || !strings.Contains(remedy, "atomyx devices boot") {
		t.Fatalf("no device: got %s %q, want DEVICE_NOT_FOUND with the boot remedy", code, remedy)
	}
}

type servedSimulatorRunner struct{}

func (servedSimulatorRunner) IdentifyRunner(context.Context, int) (device.ServedRunner, bool) {
	return device.ServedRunner{SimulatorUDID: testSimulatorUDID}, true
}

func TestResolveDescriptorIosWithoutDeviceUsesTheServedRunner(t *testing.T) {
	desc, err := resolveDescriptor(context.Background(), nil, servedSimulatorRunner{}, "ios", "")
	if err != nil || desc.ID != testSimulatorUDID || desc.Kind != device.KindSimulator {
		t.Fatalf("got %+v, %v, want simulator %s", desc, err, testSimulatorUDID)
	}
}

func TestResolveDescriptorIosWithoutDeviceAndNoRunnerPicksTheOnlyReadyDevice(t *testing.T) {
	sim := device.NewStaticProbe([]device.Descriptor{
		{ID: testSimulatorUDID, Platform: device.PlatformIOS, Kind: device.KindSimulator, State: device.StateOnline},
	})
	got, err := resolveDescriptor(context.Background(), sim, nil, "ios", "")
	if err != nil || got.ID != testSimulatorUDID || got.Kind != device.KindSimulator {
		t.Fatalf("one simulator: got %+v, %v", got, err)
	}
	_, err = resolveDescriptor(context.Background(), iosDevicesProbe(), nil, "ios", "")
	if code, _, _ := diag.Describe(err); code != diag.CodeInvalidArgument {
		t.Fatalf("simulator and iPhone: code = %q, want INVALID_ARGUMENT", code)
	}
	_, err = resolveDescriptor(context.Background(), device.NewStaticProbe(nil), nil, "ios", "")
	code, _, remedy := diag.Describe(err)
	if code != diag.CodeDeviceNotFound || !strings.Contains(remedy, "atomyx devices boot") || strings.Contains(remedy, "make serve") {
		t.Fatalf("no device: got %s %q, want DEVICE_NOT_FOUND naming atomyx devices boot and not make serve", code, remedy)
	}
}

func TestDoctorBuildsPhysicalDeviceForPhysicalUdid(t *testing.T) {
	var stdout, stderr bytes.Buffer
	factory := &recordingFactory{inner: singleMockDriverFactory{driver: mockdriver.New()}}
	deps := Deps{Probe: iosDevicesProbe(), Factory: factory, Stdout: &stdout, Stderr: &stderr}

	code := Doctor(context.Background(), deps, map[string]FlagValue{"--platform": "ios", "--device": testPhysicalUDID})
	if code != 0 {
		t.Fatalf("exit code %d, stderr: %s", code, stderr.String())
	}
	if len(factory.got) != 1 || factory.got[0].Kind != device.KindDevice || factory.got[0].ID != testPhysicalUDID {
		t.Fatalf("factory descriptors = %+v, want one physical device %s", factory.got, testPhysicalUDID)
	}
}

func TestDoctorUnknownIosUdidFailsBeforeBuilding(t *testing.T) {
	var stdout, stderr bytes.Buffer
	factory := &recordingFactory{inner: singleMockDriverFactory{driver: mockdriver.New()}}
	deps := Deps{Probe: iosDevicesProbe(), Factory: factory, Stdout: &stdout, Stderr: &stderr}

	code := Doctor(context.Background(), deps, map[string]FlagValue{"--platform": "ios", "--device": "UNKNOWN"})
	if code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if len(factory.got) != 0 {
		t.Errorf("factory was called for an unresolvable device: %+v", factory.got)
	}
	if !strings.Contains(stderr.String(), diag.CodeDeviceNotFound) {
		t.Errorf("stderr %q lacks %s", stderr.String(), diag.CodeDeviceNotFound)
	}
}

// unlistedAndroidSerial is an id adb does not list, so a resolve with no
// platform treats it as an Android serial and reports the Android failure.
const unlistedAndroidSerial = "R58N90ABCDE"

const wantDefaultAndroidRemedy = "Install Android platform-tools and make sure adb is on PATH, then try again. To use one of the connected iOS devices instead, pass --platform ios."

func TestResolveDescriptorDefaultPlatformWithAdbMissingSuggestsIOS(t *testing.T) {
	_, err := resolveDescriptor(context.Background(), missingAdbWithIOSProbe(), nil, "", unlistedAndroidSerial)
	code, message, remedy := diag.Describe(err)
	if code != diag.CodeAgentSetupFailed || message != "adb was not found on PATH" || remedy != wantDefaultAndroidRemedy {
		t.Fatalf("got %s %q %q, want AGENT_SETUP_FAILED with remedy %q", code, message, remedy, wantDefaultAndroidRemedy)
	}
}

func TestResolveDescriptorExplicitAndroidWithAdbMissingDoesNotSuggestIOS(t *testing.T) {
	_, err := resolveDescriptor(context.Background(), missingAdbWithIOSProbe(), nil, "android", "")
	if _, _, remedy := diag.Describe(err); strings.Contains(remedy, "--platform ios") {
		t.Fatalf("remedy %q suggests --platform ios for an explicit android platform", remedy)
	}
}

func TestResolveDescriptorDefaultPlatformWithAdbMissingAndNoIOSDeviceIsDeviceNotFound(t *testing.T) {
	_, err := resolveDescriptor(context.Background(), device.NewCompositeProbe(nil, missingAdbStub{}), nil, "", "")
	code, _, remedy := diag.Describe(err)
	if code != diag.CodeDeviceNotFound || strings.Contains(remedy, "--platform ios") || !strings.Contains(remedy, "adb is not installed") {
		t.Fatalf("got %s %q, want DEVICE_NOT_FOUND saying adb is not installed, without the iOS suggestion", code, remedy)
	}
}

func TestDoctorWithoutAPlatformAndAdbMissingSuggestsIOS(t *testing.T) {
	var stdout, stderr bytes.Buffer
	factory := &recordingFactory{inner: singleMockDriverFactory{driver: mockdriver.New()}}
	deps := Deps{Probe: missingAdbWithIOSProbe(), Factory: factory, Stdout: &stdout, Stderr: &stderr}

	if code := Doctor(context.Background(), deps, map[string]FlagValue{"--device": unlistedAndroidSerial}); code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "--platform ios") {
		t.Fatalf("stderr %q does not suggest --platform ios", stderr.String())
	}
}

func TestRequestedPlatformIsEmptyOnlyWhenNoneIsNamed(t *testing.T) {
	if got := requestedPlatform(map[string]FlagValue{}, nil); got != "" {
		t.Errorf("no flag and no env: got %q, want empty", got)
	}
	if got := requestedPlatform(map[string]FlagValue{"--platform": "android"}, nil); got != "android" {
		t.Errorf("--platform android: got %q, want android", got)
	}
}

func TestRequestedPlatformComesFromTheConfigEnvironment(t *testing.T) {
	for _, want := range []string{"android", "ios"} {
		env := &config.ResolvedEnvironment{Name: "e", Platform: want}
		if got := requestedPlatform(map[string]FlagValue{}, env); got != want {
			t.Errorf("env platform %s: got %q, want %q", want, got, want)
		}
	}
}

func TestResolveDescriptorConfigEnvironmentAndroidWithAdbMissingDoesNotSuggestIOS(t *testing.T) {
	env := &config.ResolvedEnvironment{Name: "e", Platform: "android"}
	_, err := resolveDescriptor(context.Background(), missingAdbWithIOSProbe(), nil, requestedPlatform(map[string]FlagValue{}, env), "")
	if _, _, remedy := diag.Describe(err); strings.Contains(remedy, "--platform ios") {
		t.Fatalf("remedy %q suggests --platform ios for a config environment that names android", remedy)
	}
}

// remedylessAdbStub reports an Android setup failure that carries no
// remedy of its own.
type remedylessAdbStub struct{ missingAdbStub }

func (remedylessAdbStub) ScanReport(context.Context) device.ScanReport {
	err := diag.New(diag.CodeAgentSetupFailed, "adb was not found on PATH", "", nil)
	return device.ScanReport{Failures: []device.ScanFailure{{Platform: device.PlatformAndroid, Err: err}}}
}

func TestResolveDescriptorDefaultPlatformSuggestionWithoutABaseRemedyHasNoLeadingSpace(t *testing.T) {
	sim := []device.Descriptor{
		{ID: testSimulatorUDID, Platform: device.PlatformIOS, Kind: device.KindSimulator, State: device.StateOnline},
	}
	probe := device.NewCompositeProbe(nil, remedylessAdbStub{}, device.NewStaticProbe(sim, sim))
	_, err := resolveDescriptor(context.Background(), probe, nil, "", unlistedAndroidSerial)
	if _, _, remedy := diag.Describe(err); remedy != passIOSPlatformRemedy {
		t.Fatalf("remedy = %q, want %q", remedy, passIOSPlatformRemedy)
	}
}

func TestExplicitEmptyPlatformIsRejected(t *testing.T) {
	parsed, err := ParseArgv([]string{"doctor", "--platform="})
	if err != nil {
		t.Fatalf("ParseArgv error = %v", err)
	}
	if got := resolvePlatform(parsed.Flags, nil); got != "" {
		t.Fatalf("resolvePlatform = %q, want the empty value as given", got)
	}
	var stdout, stderr bytes.Buffer
	factory := &recordingFactory{inner: singleMockDriverFactory{driver: mockdriver.New()}}
	deps := Deps{Probe: missingAdbWithIOSProbe(), Factory: factory, Stdout: &stdout, Stderr: &stderr}
	if code := Doctor(context.Background(), deps, parsed.Flags); code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), `Unknown platform ""`) {
		t.Fatalf("stderr %q does not reject the empty platform", stderr.String())
	}
}

func TestDoctorWithNoDeviceNamedUsesOrRefusesByTheReadyDevices(t *testing.T) {
	phone := device.Descriptor{ID: "PHONE0001", Platform: device.PlatformAndroid, Kind: device.KindDevice, State: device.StateOnline}
	emulator := device.Descriptor{ID: "emulator-5554", Platform: device.PlatformAndroid, Kind: device.KindEmulator, State: device.StateOnline}
	cases := []struct {
		name      string
		scanned   []device.Descriptor
		wantCode  int
		wantInErr string
	}{
		{"one phone", []device.Descriptor{phone}, 0, ""},
		{"no device", nil, 1, diag.CodeDeviceNotFound},
		{"two devices", []device.Descriptor{phone, emulator}, 1, diag.CodeInvalidArgument},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			deps := Deps{Probe: fixedProbe(tc.scanned), Factory: singleMockDriverFactory{driver: mockdriver.New()}, Stdout: &stdout, Stderr: &stderr}
			if code := Doctor(context.Background(), deps, map[string]FlagValue{}); code != tc.wantCode {
				t.Fatalf("exit code %d, want %d; stderr: %s", code, tc.wantCode, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.wantInErr) {
				t.Fatalf("stderr %q lacks %q", stderr.String(), tc.wantInErr)
			}
			if tc.name == "two devices" && !strings.Contains(stderr.String(), "PHONE0001") {
				t.Fatalf("stderr %q does not list the candidates", stderr.String())
			}
		})
	}
}
