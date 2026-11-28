package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"dev.atomyx/internal/device"
)

type stubBooter struct {
	candidates []device.BootCandidate
	booted     []string
	gotTimeout time.Duration
}

func (s *stubBooter) Platform() device.Platform { return device.PlatformIOS }

func (s *stubBooter) Candidates(context.Context) ([]device.BootCandidate, error) {
	return s.candidates, nil
}

func (s *stubBooter) Boot(_ context.Context, c device.BootCandidate, timeout time.Duration) (string, error) {
	s.booted = append(s.booted, c.ID)
	s.gotTimeout = timeout
	return c.ID, nil
}

func runBoot(t *testing.T, b *stubBooter, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	deps := Deps{Probe: defaultTestProbe(), Stdout: &out, Stderr: &errOut, Booters: []device.Booter{b}}
	code := ExecuteDriver(context.Background(), deps, append([]string{"boot"}, args...))
	return code, out.String(), errOut.String()
}

func TestBootCommandBootsASimulatorByName(t *testing.T) {
	b := &stubBooter{candidates: []device.BootCandidate{{Platform: device.PlatformIOS, ID: "UDID-1", Name: "iPhone 16"}}}
	code, out, _ := runBoot(t, b, "iPhone 16", "--timeout", "90")
	if code != 0 || !strings.Contains(out, "Booted: iPhone 16 (ios UDID-1)") {
		t.Fatalf("code = %d, out = %q", code, out)
	}
	if b.gotTimeout != 90*time.Second {
		t.Fatalf("timeout = %s", b.gotTimeout)
	}
}

func TestBootCommandReportsARunningDeviceAsSuccess(t *testing.T) {
	b := &stubBooter{candidates: []device.BootCandidate{{Platform: device.PlatformIOS, ID: "UDID-1", Name: "iPhone 16", DeviceID: "UDID-1", Booted: true}}}
	code, out, _ := runBoot(t, b, "iPhone 16")
	if code != 0 || !strings.Contains(out, "Already booted") || len(b.booted) != 0 {
		t.Fatalf("code = %d, out = %q, booted = %v", code, out, b.booted)
	}
}

func TestBootCommandUnknownDeviceReportsTheCode(t *testing.T) {
	code, _, errOut := runBoot(t, &stubBooter{}, "nope")
	if code != 1 || !strings.Contains(errOut, "error [DEVICE_NOT_FOUND]") {
		t.Fatalf("code = %d, stderr = %q", code, errOut)
	}
}

func TestBootCommandUsageMistakesExitTwo(t *testing.T) {
	for _, args := range [][]string{{}, {"x", "--platform", "tizen"}, {"x", "--timeout", "soon"}, {"x", "--timeout", "0"}} {
		code, _, errOut := runBoot(t, &stubBooter{}, args...)
		if code != 2 || !strings.Contains(errOut, "error: ") {
			t.Fatalf("args %v: code = %d, stderr = %q", args, code, errOut)
		}
	}
}

func TestDevicesBootShortcutReachesTheBootCommand(t *testing.T) {
	module, args := Shortcuts["devices"]([]string{"boot", "iPhone 16"})
	if module != "driver" || len(args) != 2 || args[0] != "boot" {
		t.Fatalf("module = %q, args = %v", module, args)
	}
	_, args = Shortcuts["devices"]([]string{"--json"})
	if args[0] != "list-devices" {
		t.Fatalf("args = %v", args)
	}
}
