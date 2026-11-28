package device

import (
	"context"
	"fmt"
	"strings"
	"time"

	"dev.atomyx/internal/diag"
)

// DefaultBootTimeout bounds how long BootDevice waits for a device to
// finish booting when the caller names no limit. A cold emulator boot
// on a busy host is the slowest case.
const DefaultBootTimeout = 3 * time.Minute

// BootCandidate is a simulator or emulator a Booter can start, or one
// that is already running.
type BootCandidate struct {
	Platform Platform
	// ID is what the user names the device by: a simulator udid or an
	// emulator AVD name.
	ID string
	// Name is the human-readable name, such as "iPhone 16".
	Name string
	// Detail tells apart candidates that share a name, such as the
	// runtime of a simulator.
	Detail string
	// DeviceID is the identifier atomyx devices lists once the device
	// runs: the simulator udid, or the emulator serial. It is empty for
	// a stopped emulator, whose serial exists only after it starts.
	DeviceID string
	Booted   bool
	// Blocked is non-nil when the candidate exists but can never boot
	// until the host is fixed. Choosing it returns this error.
	Blocked error
}

// Booter starts the simulators or emulators of one platform. It owns
// the platform tooling, so the caller above it never branches on the
// platform.
type Booter interface {
	// Platform names the platform whose devices this Booter starts.
	Platform() Platform
	// Candidates lists every device this Booter can start or has
	// running. It returns an error when the platform tooling cannot be
	// run, which is distinct from finding no devices.
	Candidates(ctx context.Context) ([]BootCandidate, error)
	// Boot starts c, then waits until the device is ready to be driven
	// or timeout elapses. It returns the identifier atomyx devices
	// lists for the running device. A timeout is reported as
	// diag.CodeToolTimeout.
	Boot(ctx context.Context, c BootCandidate, timeout time.Duration) (string, error)
}

// BootOutcome reports which device BootDevice resolved and whether it
// had to start it.
type BootOutcome struct {
	Platform Platform
	Name     string
	// DeviceID is the identifier atomyx devices lists for the device.
	DeviceID      string
	AlreadyBooted bool
}

// BootDevice resolves ref to one device and boots it. ref is a
// simulator udid, a simulator name or an emulator AVD name, matched
// ignoring case, and an exact id match wins over a name match. A
// non-empty platform limits the search to that platform. A device that
// is already running is a success reported through AlreadyBooted.
//
// It fails with DEVICE_NOT_FOUND when nothing matches, and with
// INVALID_ARGUMENT when several devices match and the caller must say
// which. A platform whose tooling cannot run is skipped, unless the
// caller named that platform or nothing else matched, in which case
// its error is returned.
func BootDevice(ctx context.Context, booters []Booter, ref string, platform Platform, timeout time.Duration) (BootOutcome, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return BootOutcome{}, diag.New(diag.CodeInvalidArgument, "a simulator or AVD name or id is required", "Run `atomyx devices` for what is running, or `xcrun simctl list devices` and `emulator -list-avds` for what can boot.", nil)
	}
	if timeout <= 0 {
		timeout = DefaultBootTimeout
	}
	var pool []BootCandidate
	var toolErr error
	byCandidate := make(map[string]Booter)
	for _, b := range booters {
		if platform != "" && b.Platform() != platform {
			continue
		}
		found, err := b.Candidates(ctx)
		if err != nil {
			if toolErr == nil {
				toolErr = err
			}
			continue
		}
		for _, c := range found {
			byCandidate[candidateKey(c)] = b
		}
		pool = append(pool, found...)
	}

	matches := matchCandidates(pool, ref)
	switch len(matches) {
	case 0:
		if toolErr != nil {
			return BootOutcome{}, toolErr
		}
		return BootOutcome{}, diag.New(diag.CodeDeviceNotFound, fmt.Sprintf("no simulator or emulator matches %q", ref), "Run `xcrun simctl list devices` or `emulator -list-avds` for the names that can boot, then pass one of them.", nil)
	case 1:
	default:
		return BootOutcome{}, diag.New(diag.CodeInvalidArgument, fmt.Sprintf("%q matches %d devices: %s", ref, len(matches), describeCandidates(matches)), "Pass the id of one of them, or add --platform when the name exists on both platforms.", nil)
	}

	chosen := matches[0]
	if chosen.Blocked != nil {
		return BootOutcome{}, chosen.Blocked
	}
	outcome := BootOutcome{Platform: chosen.Platform, Name: chosen.Name, DeviceID: chosen.DeviceID}
	if chosen.Booted {
		outcome.AlreadyBooted = true
		return outcome, nil
	}
	id, err := byCandidate[candidateKey(chosen)].Boot(ctx, chosen, timeout)
	if err != nil {
		return BootOutcome{}, err
	}
	outcome.DeviceID = id
	return outcome, nil
}

func candidateKey(c BootCandidate) string { return string(c.Platform) + "/" + c.ID }

// matchCandidates returns the candidates ref names. An exact id match
// is unambiguous by itself, so it hides name matches.
func matchCandidates(pool []BootCandidate, ref string) []BootCandidate {
	var byID, byName []BootCandidate
	for _, c := range pool {
		switch {
		case strings.EqualFold(c.ID, ref):
			byID = append(byID, c)
		case strings.EqualFold(c.Name, ref):
			byName = append(byName, c)
		}
	}
	if len(byID) > 0 {
		return byID
	}
	return byName
}

func describeCandidates(cs []BootCandidate) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		label := string(c.Platform) + " " + c.ID
		if c.Detail != "" {
			label += " (" + c.Detail + ")"
		}
		parts[i] = label
	}
	return strings.Join(parts, ", ")
}

func bootTimeoutError(name string, timeout time.Duration, cause error) error {
	return diag.New(diag.CodeToolTimeout, fmt.Sprintf("%s did not finish booting within %s", name, timeout), "Raise --timeout, or check that the host has enough free memory and disk space, then run the command again.", cause)
}
