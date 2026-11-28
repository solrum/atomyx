package cli

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"dev.atomyx/internal/device"
)

// BootDevices runs the boot command: it resolves name to a simulator or
// emulator, starts it, and waits until it is ready. A device that is
// already running is reported as a success. It returns 2 for a usage
// mistake and 1 when the device cannot be found, resolved or booted.
func BootDevices(ctx context.Context, deps Deps, flags map[string]FlagValue, name *string) int {
	if name == nil {
		_, _ = fmt.Fprintf(deps.stderr(), "error: Command %q needs a simulator or AVD name or id.\n\n", string(CommandBoot))
		PrintCommandHelp(CommandBoot, deps.stderr())
		return 2
	}
	platform, timeout, err := bootOptions(flags)
	if err != nil {
		_, _ = fmt.Fprintf(deps.stderr(), "error: %s\n\n", err)
		PrintCommandHelp(CommandBoot, deps.stderr())
		return 2
	}
	outcome, err := device.BootDevice(ctx, deps.Booters, *name, platform, timeout)
	if err != nil {
		return reportUncaught(ctx, deps.stderr(), deps.Debug, err)
	}
	verb := "Booted"
	if outcome.AlreadyBooted {
		verb = "Already booted"
	}
	_, _ = fmt.Fprintf(deps.stdout(), "%s: %s (%s %s)\nRun `atomyx devices` to list it.\n", verb, outcome.Name, outcome.Platform, outcome.DeviceID)
	return 0
}

func bootOptions(flags map[string]FlagValue) (device.Platform, time.Duration, error) {
	var platform device.Platform
	if v, ok := flagString(flags, "--platform"); ok {
		if err := validatePlatform(v); err != nil {
			return "", 0, err
		}
		platform = device.Platform(v)
	}
	var timeout time.Duration
	if v, ok := flagString(flags, "--timeout"); ok {
		parsed, err := parseBootTimeout(v)
		if err != nil {
			return "", 0, err
		}
		timeout = parsed
	}
	return platform, timeout, nil
}

// parseBootTimeout reads a duration such as 90s or 5m, or a bare
// number of seconds. It rejects zero and negative values.
func parseBootTimeout(v string) (time.Duration, error) {
	text := strings.TrimSpace(v)
	d, err := time.ParseDuration(text)
	if err != nil {
		seconds, serr := strconv.Atoi(text)
		if serr != nil {
			return 0, newArgvError("Flag %q takes a duration such as 90s or 5m, got %q.", "--timeout", v)
		}
		d = time.Duration(seconds) * time.Second
	}
	if d <= 0 {
		return 0, newArgvError("Flag %q must be positive, got %q.", "--timeout", v)
	}
	return d, nil
}
