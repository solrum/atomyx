package device

import (
	"context"
	"errors"
	"strings"
	"time"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

// SimulatorBooter starts iOS simulators through `xcrun simctl`.
type SimulatorBooter struct {
	runner process.Runner
}

// NewSimulatorBooter constructs a SimulatorBooter that shells out
// through runner.
func NewSimulatorBooter(runner process.Runner) *SimulatorBooter {
	return &SimulatorBooter{runner: runner}
}

var _ Booter = (*SimulatorBooter)(nil)

// Platform implements Booter.
func (*SimulatorBooter) Platform() Platform { return PlatformIOS }

// Candidates implements Booter. It lists every simulator simctl knows,
// shut down or not, and marks an unavailable one as blocked.
func (b *SimulatorBooter) Candidates(ctx context.Context) ([]BootCandidate, error) {
	result, err := b.runner.Run(ctx, "xcrun", "simctl", "list", "devices", "--json")
	if err != nil {
		return nil, diag.New(diag.CodeAgentSetupFailed, "xcrun simctl could not list simulators", "Install Xcode and its command line tools, then run `xcode-select --install`.", err)
	}
	sims, unavailable := parseSimctlOutput(result.Stdout)
	out := make([]BootCandidate, 0, len(sims)+len(unavailable))
	for _, s := range sims {
		out = append(out, BootCandidate{
			Platform: PlatformIOS,
			ID:       s.udid,
			Name:     s.name,
			Detail:   s.runtime,
			DeviceID: s.udid,
			Booted:   s.state == "Booted",
		})
	}
	for _, u := range unavailable {
		out = append(out, BootCandidate{
			Platform: PlatformIOS,
			ID:       u.UDID,
			Name:     u.Name,
			DeviceID: u.UDID,
			Blocked:  &SimulatorUnavailableError{Simulator: u},
		})
	}
	return out, nil
}

// Boot implements Booter. bootstatus waits for the simulator to finish
// starting its services, which simctl boot alone does not.
func (b *SimulatorBooter) Boot(ctx context.Context, c BootCandidate, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if res, err := b.runner.Run(ctx, "xcrun", "simctl", "boot", c.ID); err != nil && !alreadyBooted(res) {
		return "", b.bootFailure(ctx, c, timeout, err, res)
	}
	if res, err := b.runner.Run(ctx, "xcrun", "simctl", "bootstatus", c.ID); err != nil {
		return "", b.bootFailure(ctx, c, timeout, err, res)
	}
	return c.ID, nil
}

func (b *SimulatorBooter) bootFailure(ctx context.Context, c BootCandidate, timeout time.Duration, err error, res process.Result) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return bootTimeoutError(c.Name, timeout, err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	message := "simulator " + c.Name + " could not boot"
	if detail := strings.TrimSpace(res.Stderr); detail != "" {
		message += ": " + detail
	}
	return diag.New(diag.CodeAgentSetupFailed, message, "Check `xcrun simctl list devices` for the simulator state, then try again.", err)
}

// alreadyBooted reports whether simctl refused to boot because the
// simulator is already running, which another process may have started
// since the scan.
func alreadyBooted(res process.Result) bool {
	return strings.Contains(res.Stderr, "current state: Booted")
}
