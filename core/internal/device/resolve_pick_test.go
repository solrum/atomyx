package device

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/diag"
)

var (
	pickPhone     = Descriptor{ID: "PHONE0001", Platform: PlatformAndroid, Kind: KindDevice, State: StateOnline}
	pickEmulator  = Descriptor{ID: "emulator-5554", Platform: PlatformAndroid, Kind: KindEmulator, State: StateOnline}
	pickSimulator = Descriptor{ID: "SIM-UDID", Platform: PlatformIOS, Kind: KindSimulator, State: StateOnline}
)

func TestResolveDescriptor_NoIdPicksTheOnlyReadyDevice(t *testing.T) {
	cases := []struct {
		name     string
		scanned  []Descriptor
		platform Platform
		want     Descriptor
	}{
		{"one phone", []Descriptor{pickPhone}, "", pickPhone},
		{"one emulator", []Descriptor{pickEmulator}, "", pickEmulator},
		{"one phone named by platform", []Descriptor{pickPhone}, PlatformAndroid, pickPhone},
		{"one simulator", []Descriptor{pickSimulator}, "", pickSimulator},
		{"mixed platforms narrowed to android", []Descriptor{pickPhone, pickSimulator}, PlatformAndroid, pickPhone},
		{"an offline device is not ready", []Descriptor{pickPhone, {ID: "GONE", Platform: PlatformAndroid, Kind: KindDevice, State: StateOffline}}, "", pickPhone},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := ResolveDescriptor(context.Background(), stubProbe{result: tc.scanned}, nil, tc.platform, "")
			if err != nil || d.ID != tc.want.ID || d.Platform != tc.want.Platform || d.Kind != tc.want.Kind {
				t.Fatalf("got %+v, %v, want %+v", d, err, tc.want)
			}
		})
	}
}

func TestResolveDescriptor_NoIdAndNoReadyDeviceIsDeviceNotFound(t *testing.T) {
	cases := map[string]Platform{"any platform": "", "android": PlatformAndroid}
	for name, platform := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ResolveDescriptor(context.Background(), NewStaticProbe(nil), nil, platform, "")
			code, _, remedy := diag.Describe(err)
			if code != diag.CodeDeviceNotFound || !strings.Contains(remedy, "atomyx devices boot") {
				t.Fatalf("got %s %q, want DEVICE_NOT_FOUND naming how to boot a device", code, remedy)
			}
		})
	}
}

func TestResolveDescriptor_NoIdWithSeveralReadyDevicesListsThem(t *testing.T) {
	cases := []struct {
		name     string
		scanned  []Descriptor
		platform Platform
		want     []string
	}{
		{"phone and emulator", []Descriptor{pickPhone, pickEmulator}, "", []string{"PHONE0001", "emulator-5554"}},
		{"mixed platforms without a platform", []Descriptor{pickPhone, pickSimulator}, "", []string{"PHONE0001", "SIM-UDID"}},
		{"two android devices with a platform", []Descriptor{pickPhone, pickEmulator, pickSimulator}, PlatformAndroid, []string{"PHONE0001", "emulator-5554"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveDescriptor(context.Background(), stubProbe{result: tc.scanned}, nil, tc.platform, "")
			code, message, remedy := diag.Describe(err)
			if code != diag.CodeInvalidArgument || !strings.Contains(remedy, "--device") {
				t.Fatalf("got %s %q, want INVALID_ARGUMENT saying to pass --device", code, remedy)
			}
			for _, id := range tc.want {
				if !strings.Contains(message, id) {
					t.Errorf("message %q does not list %s", message, id)
				}
			}
			if tc.platform == PlatformAndroid && strings.Contains(message, "SIM-UDID") {
				t.Errorf("message %q lists a device of another platform", message)
			}
		})
	}
}

func TestResolveDescriptor_AnExplicitIdIgnoresOtherDevices(t *testing.T) {
	probe := NewStaticProbe([]Descriptor{pickPhone, pickEmulator})
	d, err := ResolveDescriptor(context.Background(), probe, nil, "", "emulator-5554")
	if err != nil || d.ID != "emulator-5554" || d.Kind != KindEmulator {
		t.Fatalf("got %+v, %v, want the named emulator", d, err)
	}
}

func TestResolveDescriptorSuggestingPlatform_SeveralReadyDevicesAddNoPlatformSuggestion(t *testing.T) {
	probe := stubProbe{result: []Descriptor{pickPhone, pickSimulator}}
	_, err := ResolveDescriptorSuggestingPlatform(context.Background(), probe, nil, "", "")
	var unavailable *DefaultPlatformUnavailableError
	if code, _, _ := diag.Describe(err); code != diag.CodeInvalidArgument || errors.As(err, &unavailable) {
		t.Fatalf("got %v, want the plain INVALID_ARGUMENT listing both devices", err)
	}
}
