package iosdriver

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"dev.atomyx/internal/process"
)

// simulatorLookupTimeout bounds the one simulator list query a failed
// simulator build makes. The query only sharpens the error, so a slow
// simulator service must not hold the failure report up for long.
const simulatorLookupTimeout = 10 * time.Second

// simulatorAvailability is what the simulator list says about one
// simulator.
type simulatorAvailability int

const (
	// simulatorAvailabilityUnknown means the list could not be read, so
	// nothing is known beyond the build failure itself.
	simulatorAvailabilityUnknown simulatorAvailability = iota
	// simulatorAvailable means the list has the simulator and marks it
	// usable.
	simulatorAvailable
	// simulatorAbsent means the list was read and has no such simulator.
	simulatorAbsent
	// simulatorRuntimeUnavailable means the list has the simulator but
	// marks it unusable, which is how a missing or unavailable iOS
	// runtime shows.
	simulatorRuntimeUnavailable
)

// simctlDeviceList is the part of "xcrun simctl list devices --json"
// the lookup reads: devices keyed by runtime identifier.
type simctlDeviceList struct {
	Devices map[string][]simctlDevice `json:"devices"`
}

// simctlDevice is one simulator entry of the device list.
type simctlDevice struct {
	UDID              string `json:"udid"`
	IsAvailable       bool   `json:"isAvailable"`
	AvailabilityError string `json:"availabilityError"`
}

// lookupSimulatorAvailability reports what the simulator list says
// about udid, along with the list's own reason when it marks the
// simulator unusable. A query that fails or prints output that does
// not parse yields simulatorAvailabilityUnknown.
func lookupSimulatorAvailability(ctx context.Context, proc process.Runner, udid string) (simulatorAvailability, string) {
	if udid == "" {
		return simulatorAvailabilityUnknown, ""
	}
	lookupCtx, cancel := context.WithTimeout(ctx, simulatorLookupTimeout)
	defer cancel()
	result, err := proc.Run(lookupCtx, "xcrun", "simctl", "list", "devices", "--json")
	if err != nil {
		return simulatorAvailabilityUnknown, ""
	}
	availability, reason, err := parseSimulatorAvailability([]byte(result.Stdout), udid)
	if err != nil {
		return simulatorAvailabilityUnknown, ""
	}
	return availability, reason
}

// parseSimulatorAvailability reads the simulator list JSON and reports
// what it says about udid, and the list's reason when it marks the
// simulator unusable. Output with no devices object is an error rather
// than an absent simulator, because it says nothing about the host.
func parseSimulatorAvailability(data []byte, udid string) (simulatorAvailability, string, error) {
	var list simctlDeviceList
	if err := json.Unmarshal(data, &list); err != nil {
		return simulatorAvailabilityUnknown, "", fmt.Errorf("parse simulator list: %w", err)
	}
	if list.Devices == nil {
		return simulatorAvailabilityUnknown, "", fmt.Errorf("parse simulator list: no devices object")
	}
	for _, devices := range list.Devices {
		for _, device := range devices {
			if device.UDID != udid {
				continue
			}
			if device.IsAvailable {
				return simulatorAvailable, "", nil
			}
			return simulatorRuntimeUnavailable, device.AvailabilityError, nil
		}
	}
	return simulatorAbsent, "", nil
}

// refineSimulatorUnavailable narrows a simulator build that could not
// find its destination by what the simulator list says. A simulator the
// list lacks or marks unusable needs its iOS runtime installed or
// another simulator picked, so it becomes XctestErrSimRuntimeUnavailable
// with the list's finding added to the message. Any other finding,
// including a list that could not be read, leaves err unchanged.
func refineSimulatorUnavailable(err *XctestLauncherError, availability simulatorAvailability, reason, udid string) *XctestLauncherError {
	if err == nil || err.Code != XctestErrSimUnavailable {
		return err
	}
	var finding string
	switch availability {
	case simulatorAbsent:
		finding = fmt.Sprintf("Simulator %s is not in the selected Xcode's simulator list.", udid)
	case simulatorRuntimeUnavailable:
		finding = fmt.Sprintf("Simulator %s is listed as unavailable", udid)
		if reason != "" {
			finding += ": " + reason
		}
		finding += "."
	default:
		return err
	}
	return &XctestLauncherError{Code: XctestErrSimRuntimeUnavailable, Message: err.Message + "\n" + finding}
}
