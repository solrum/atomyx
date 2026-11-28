package device

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dev.atomyx/internal/clock"
	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

// emulatorPollMs is how often a booting emulator is checked.
const emulatorPollMs = 2000

// EmulatorBooterDeps configures an EmulatorBooter. A nil Clock defaults
// to clock.SystemClock{}.
type EmulatorBooterDeps struct {
	Runner process.Runner
	Clock  clock.Clock
	// SDKRoots are Android SDK directories searched for the emulator
	// binary when it is not on the search path.
	SDKRoots []string
}

// EmulatorBooter starts Android virtual devices with the SDK emulator
// and waits for them through adb.
type EmulatorBooter struct {
	runner   process.Runner
	clock    clock.Clock
	sdkRoots []string

	mu     sync.Mutex
	binary string
}

// NewEmulatorBooter constructs an EmulatorBooter.
func NewEmulatorBooter(deps EmulatorBooterDeps) *EmulatorBooter {
	clk := deps.Clock
	if clk == nil {
		clk = clock.SystemClock{}
	}
	return &EmulatorBooter{runner: deps.Runner, clock: clk, sdkRoots: deps.SDKRoots}
}

var _ Booter = (*EmulatorBooter)(nil)

// Platform implements Booter.
func (*EmulatorBooter) Platform() Platform { return PlatformAndroid }

// Candidates implements Booter. Each AVD is booted when a running
// emulator reports its name.
func (b *EmulatorBooter) Candidates(ctx context.Context) ([]BootCandidate, error) {
	avds, err := b.listAVDs(ctx)
	if err != nil {
		return nil, err
	}
	running := b.runningEmulators(ctx)
	out := make([]BootCandidate, 0, len(avds))
	for _, name := range avds {
		serial, booted := running[name]
		out = append(out, BootCandidate{Platform: PlatformAndroid, ID: name, Name: name, DeviceID: serial, Booted: booted})
	}
	return out, nil
}

// Boot implements Booter. The emulator is started detached, so it
// keeps running after this process exits.
func (b *EmulatorBooter) Boot(ctx context.Context, c BootCandidate, timeout time.Duration) (string, error) {
	binary, err := b.emulatorBinary(ctx)
	if err != nil {
		return "", err
	}
	if _, err := b.runner.Run(ctx, "sh", "-c", `nohup "$0" -avd "$1" >/dev/null 2>&1 &`, binary, c.ID); err != nil {
		return "", diag.New(diag.CodeAgentSetupFailed, "the emulator for "+c.Name+" could not start", "Run `emulator -avd "+c.ID+"` in a terminal to see why.", err)
	}
	deadline := b.clock.NowMs() + timeout.Milliseconds()
	waited := false
	for {
		if serial, ok := b.runningEmulators(ctx)[c.ID]; ok {
			if !waited {
				waited = true
				b.waitForDevice(ctx, serial, time.Duration(deadline-b.clock.NowMs())*time.Millisecond)
			}
			if res, err := b.runner.Run(ctx, "adb", "-s", serial, "shell", "getprop", "sys.boot_completed"); err == nil && strings.TrimSpace(res.Stdout) == "1" {
				return serial, nil
			}
		}
		if b.clock.NowMs() >= deadline {
			return "", bootTimeoutError(c.Name, timeout, nil)
		}
		if err := b.clock.Sleep(ctx, emulatorPollMs); err != nil {
			return "", err
		}
	}
}

func (b *EmulatorBooter) waitForDevice(ctx context.Context, serial string, remaining time.Duration) {
	if remaining <= 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, remaining)
	defer cancel()
	_, _ = b.runner.Run(ctx, "adb", "-s", serial, "wait-for-device")
}

// runningEmulators maps the AVD name of every running emulator to its
// adb serial. An emulator that does not answer yet is left out.
func (b *EmulatorBooter) runningEmulators(ctx context.Context) map[string]string {
	out := map[string]string{}
	res, err := b.runner.Run(ctx, "adb", "devices")
	if err != nil {
		return out
	}
	for _, e := range parseAdbDevicesOutput(res.Stdout) {
		if !strings.HasPrefix(e.serial, "emulator-") {
			continue
		}
		named, err := b.runner.Run(ctx, "adb", "-s", e.serial, "emu", "avd", "name")
		if err != nil {
			continue
		}
		if name := firstLine(named.Stdout); name != "" {
			out[name] = e.serial
		}
	}
	return out
}

func (b *EmulatorBooter) listAVDs(ctx context.Context) ([]string, error) {
	binary, err := b.emulatorBinary(ctx)
	if err != nil {
		return nil, err
	}
	res, err := b.runner.Run(ctx, binary, "-list-avds")
	if err != nil {
		return nil, diag.New(diag.CodeAgentSetupFailed, "the emulator could not list virtual devices", "Run `emulator -list-avds` in a terminal to see why.", err)
	}
	var names []string
	for _, line := range strings.Split(res.Stdout, "\n") {
		if name := strings.TrimSpace(line); name != "" && !strings.Contains(name, " ") {
			names = append(names, name)
		}
	}
	return names, nil
}

// emulatorBinary finds the emulator on the search path first, then in
// each SDK root, and remembers the first one that answers.
func (b *EmulatorBooter) emulatorBinary(ctx context.Context) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.binary != "" {
		return b.binary, nil
	}
	options := []string{"emulator"}
	for _, root := range b.sdkRoots {
		options = append(options, filepath.Join(root, "emulator", "emulator"))
	}
	var last error
	for _, option := range options {
		if _, err := b.runner.Run(ctx, option, "-version"); err == nil {
			b.binary = option
			return option, nil
		} else {
			last = err
		}
	}
	if ctx.Err() != nil {
		return "", errors.Join(ctx.Err(), last)
	}
	return "", diag.New(diag.CodeAgentSetupFailed, "the Android emulator was not found", "Install the emulator through Android Studio, then put it on PATH or set ANDROID_HOME to the SDK directory.", last)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
