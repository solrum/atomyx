package device

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

const (
	iosScanSimUDID     = "5A1C0DE0-0000-4000-8000-0000000000AA"
	iosScanPhoneUDID   = "00008030-0011223344556677"
	wantIOSNamedRemedy = "Pass --platform ios to use this iOS device."
)

// countingIOSProbe reports a fixed iOS list and counts its scans.
type countingIOSProbe struct {
	devices []Descriptor
	scans   atomic.Int32
}

func (p *countingIOSProbe) Scan(context.Context) []Descriptor {
	p.scans.Add(1)
	return p.devices
}
func (p *countingIOSProbe) ProbePlatform() Platform { return PlatformIOS }

func countingIOS() *countingIOSProbe {
	return &countingIOSProbe{devices: []Descriptor{
		{ID: iosScanSimUDID, Platform: PlatformIOS, Name: "iPhone 15", Kind: KindSimulator, State: StateOnline},
		{ID: iosScanPhoneUDID, Platform: PlatformIOS, Name: "iPhone", Kind: KindDevice, State: StateOnline},
	}}
}

func TestResolveDescriptorSuggestingPlatform_ScansIOSOnceWhenAdbIsMissing(t *testing.T) {
	ios := countingIOS()
	probe := NewCompositeProbe(nil, missingAdbProbe(), ios)
	_, err := ResolveDescriptorSuggestingPlatform(context.Background(), probe, nil, "", "GHOST")
	var unavailable *DefaultPlatformUnavailableError
	if !errors.As(err, &unavailable) || !unavailable.IOSDevicesConnected {
		t.Fatalf("err = %v, want the platform suggestion", err)
	}
	if got := ios.scans.Load(); got != 1 {
		t.Fatalf("iOS scans = %d, want 1", got)
	}
}

func TestResolveDescriptor_ScansIOSOnceForAnUnlistedId(t *testing.T) {
	ios := countingIOS()
	d, err := ResolveDescriptor(context.Background(), NewCompositeProbe(nil, androidEmulatorProbe(), ios), nil, "", "REMOTE:5555")
	if err != nil || d.Platform != PlatformAndroid {
		t.Fatalf("got %+v, %v, want the id passed through as Android", d, err)
	}
	if got := ios.scans.Load(); got != 1 {
		t.Fatalf("iOS scans = %d, want 1", got)
	}
}

func TestResolveDescriptorSuggestingPlatform_IOSIdWithoutPlatformIsRejected(t *testing.T) {
	for name, id := range map[string]string{
		"simulator":        iosScanSimUDID,
		"simulator casing": strings.ToLower(iosScanSimUDID),
		"iphone":           iosScanPhoneUDID,
	} {
		t.Run(name, func(t *testing.T) {
			ios := countingIOS()
			for _, android := range []Probe{androidEmulatorProbe(), missingAdbProbe()} {
				_, err := ResolveDescriptorSuggestingPlatform(context.Background(), NewCompositeProbe(nil, android, ios), nil, "", id)
				code, message, remedy := diag.Describe(err)
				if code != diag.CodeDeviceNotFound || remedy != wantIOSNamedRemedy ||
					message != "device "+id+" is an iOS device, not an Android device" {
					t.Fatalf("got %s %q %q, want DEVICE_NOT_FOUND naming the iOS device", code, message, remedy)
				}
			}
		})
	}
}

func TestResolveDescriptorSuggestingPlatform_ExplicitAndroidKeepsTheSerial(t *testing.T) {
	ios := countingIOS()
	d, err := ResolveDescriptorSuggestingPlatform(context.Background(), NewCompositeProbe(nil, androidEmulatorProbe(), ios), nil, PlatformAndroid, iosScanSimUDID)
	if err != nil || d.Platform != PlatformAndroid || d.ID != iosScanSimUDID {
		t.Fatalf("got %+v, %v, want the id passed through as an Android serial", d, err)
	}
	if got := ios.scans.Load(); got != 0 {
		t.Fatalf("iOS scans = %d, want 0", got)
	}
}

func TestResolveDescriptor_PlainResolveStillPassesAnIOSIdThrough(t *testing.T) {
	d, err := ResolveDescriptor(context.Background(), NewCompositeProbe(nil, androidEmulatorProbe(), countingIOS()), nil, "", iosScanSimUDID)
	if err != nil || d.Platform != PlatformAndroid {
		t.Fatalf("got %+v, %v, want the MCP path to keep the Android passthrough", d, err)
	}
}

func TestResolveDescriptorSuggestingPlatform_UnknownIdsStillPassThrough(t *testing.T) {
	d, err := ResolveDescriptorSuggestingPlatform(context.Background(), NewCompositeProbe(nil, androidEmulatorProbe(), countingIOS()), nil, "", "192.168.1.9:5555")
	if err != nil || d.Platform != PlatformAndroid || d.ID != "192.168.1.9:5555" {
		t.Fatalf("got %+v, %v, want a remote adb target passed through", d, err)
	}
}

func TestResolveDescriptor_AnIdAdbListsNeverRunsIOSTooling(t *testing.T) {
	fake := process.NewFake()
	fake.Stub(process.ExactMatch("adb", "devices", "-l"), process.Result{Stdout: "List of devices attached\nemulator-5554          device product:sdk model:sdk device:emu\n"}, nil)
	probe := NewCompositeProbe(nil, NewAndroidAdbProbe(fake), NewIosProbe(fake))
	for _, resolve := range []func() (Descriptor, error){
		func() (Descriptor, error) {
			return ResolveDescriptor(context.Background(), probe, nil, "", "emulator-5554")
		},
		func() (Descriptor, error) {
			return ResolveDescriptorSuggestingPlatform(context.Background(), probe, nil, "", "emulator-5554")
		},
	} {
		d, err := resolve()
		if err != nil || d.Platform != PlatformAndroid || d.ID != "emulator-5554" {
			t.Fatalf("got %+v, %v, want the listed Android device", d, err)
		}
	}
	for _, inv := range fake.Invocations() {
		if inv.Name != "adb" {
			t.Fatalf("ran %s %v, want only adb for an id adb lists", inv.Name, inv.Args)
		}
	}
}
