package device

import (
	"context"
	"errors"
	"testing"
	"time"

	"dev.atomyx/internal/clock"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

func emulatorFake() *process.Fake {
	f := process.NewFake()
	f.Stub(process.ExactMatch("emulator", "-version"), process.Result{}, nil)
	f.Stub(process.ExactMatch("emulator", "-list-avds"), process.Result{Stdout: "Pixel_8\nTablet_API_34\n"}, nil)
	return f
}

func newEmulatorBooter(f *process.Fake) *EmulatorBooter {
	return NewEmulatorBooter(EmulatorBooterDeps{Runner: f, Clock: clock.NewFakeClock(0)})
}

func TestEmulatorBooterMarksARunningAVDAsBooted(t *testing.T) {
	f := emulatorFake()
	f.Stub(process.ExactMatch("adb", "devices"), process.Result{Stdout: "List of devices attached\nemulator-5554\tdevice\nR58N90ABCDE\tdevice\n"}, nil)
	f.Stub(process.ExactMatch("adb", "-s", "emulator-5554", "emu", "avd", "name"), process.Result{Stdout: "Pixel_8\r\nOK\n"}, nil)
	cs, err := newEmulatorBooter(f).Candidates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || !cs[0].Booted || cs[0].DeviceID != "emulator-5554" || cs[1].Booted {
		t.Fatalf("candidates = %+v", cs)
	}
}

func TestEmulatorBooterWithoutTheEmulatorIsASetupFailure(t *testing.T) {
	f := process.NewFake()
	f.DefaultErr = errors.New("not found")
	_, err := newEmulatorBooter(f).Candidates(context.Background())
	if got := bootCodeOf(t, err); got != diag.CodeAgentSetupFailed {
		t.Fatalf("code = %s", got)
	}
}

func TestEmulatorBooterFindsTheEmulatorInAnSDKRoot(t *testing.T) {
	f := process.NewFake()
	f.Stub(process.ExactMatch("/sdk/emulator/emulator", "-version"), process.Result{}, nil)
	f.Stub(process.ExactMatch("/sdk/emulator/emulator", "-list-avds"), process.Result{Stdout: "Pixel_8\n"}, nil)
	f.DefaultErr = errors.New("not found")
	b := NewEmulatorBooter(EmulatorBooterDeps{Runner: f, Clock: clock.NewFakeClock(0), SDKRoots: []string{"/sdk"}})
	cs, err := b.Candidates(context.Background())
	if err != nil || len(cs) != 1 {
		t.Fatalf("candidates = %+v, err = %v", cs, err)
	}
}

func TestEmulatorBooterStartsDetachedAndWaitsForBootCompleted(t *testing.T) {
	f := emulatorFake()
	f.Stub(process.ExactMatch("adb", "devices"), process.Result{Stdout: "List of devices attached\nemulator-5554\tdevice\n"}, nil)
	f.Stub(process.ExactMatch("adb", "-s", "emulator-5554", "emu", "avd", "name"), process.Result{Stdout: "Pixel_8\nOK\n"}, nil)
	f.Stub(process.ExactMatch("adb", "-s", "emulator-5554", "shell", "getprop", "sys.boot_completed"), process.Result{Stdout: "1\n"}, nil)
	serial, err := newEmulatorBooter(f).Boot(context.Background(), BootCandidate{ID: "Pixel_8", Name: "Pixel_8"}, time.Minute)
	if err != nil || serial != "emulator-5554" {
		t.Fatalf("serial = %q, err = %v", serial, err)
	}
	var launched, waited bool
	for _, inv := range f.Invocations() {
		if inv.Name == "sh" && inv.Args[2] == "emulator" && inv.Args[3] == "Pixel_8" {
			launched = true
		}
		if inv.Name == "adb" && len(inv.Args) == 3 && inv.Args[2] == "wait-for-device" {
			waited = true
		}
	}
	if !launched || !waited {
		t.Fatalf("launched = %v, waited = %v, invocations = %+v", launched, waited, f.Invocations())
	}
}

func TestEmulatorBooterTimesOutWhenTheEmulatorNeverAppears(t *testing.T) {
	f := emulatorFake()
	f.Stub(process.ExactMatch("adb", "devices"), process.Result{Stdout: "List of devices attached\n"}, nil)
	_, err := newEmulatorBooter(f).Boot(context.Background(), BootCandidate{ID: "Pixel_8", Name: "Pixel_8"}, 10*time.Second)
	if got := bootCodeOf(t, err); got != diag.CodeToolTimeout {
		t.Fatalf("code = %s, err = %v", got, err)
	}
}

func TestEmulatorBooterTimesOutWhenBootNeverCompletes(t *testing.T) {
	f := emulatorFake()
	f.Stub(process.ExactMatch("adb", "devices"), process.Result{Stdout: "List of devices attached\nemulator-5554\tdevice\n"}, nil)
	f.Stub(process.ExactMatch("adb", "-s", "emulator-5554", "emu", "avd", "name"), process.Result{Stdout: "Pixel_8\nOK\n"}, nil)
	f.Stub(process.ExactMatch("adb", "-s", "emulator-5554", "shell", "getprop", "sys.boot_completed"), process.Result{Stdout: "\n"}, nil)
	_, err := newEmulatorBooter(f).Boot(context.Background(), BootCandidate{ID: "Pixel_8", Name: "Pixel_8"}, 10*time.Second)
	if got := bootCodeOf(t, err); got != diag.CodeToolTimeout {
		t.Fatalf("code = %s, err = %v", got, err)
	}
}
