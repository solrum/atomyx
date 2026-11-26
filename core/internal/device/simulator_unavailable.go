package device

import (
	"fmt"
	"strings"

	"dev.atomyx/internal/diag"
)

// UnavailableSimulatorRemedy is the action a user takes when a
// simulator exists but cannot boot, most often because its iOS
// runtime is not installed.
const UnavailableSimulatorRemedy = "Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."

// UnavailableSimulator is an iOS simulator that exists on this host
// but that simctl reports as unavailable, so it can never be driven
// until the cause is fixed. It is never listed as a device.
type UnavailableSimulator struct {
	UDID string
	Name string
	// Reason is simctl's availability error, such as a missing runtime.
	// It is empty when simctl gives none.
	Reason string
}

// description names the simulator and why it is unavailable, without a
// leading capital or a trailing period, so callers can embed it.
func (u UnavailableSimulator) description() string {
	text := fmt.Sprintf("%s (%s) is unavailable", u.Name, u.UDID)
	// simctl's reason may already end with a period, which would double
	// up once a sentence break follows it.
	reason := strings.TrimRight(strings.TrimSpace(u.Reason), ".")
	if reason == "" {
		return text
	}
	return text + ": " + reason
}

// Warning renders one line telling the user the simulator is
// unavailable and how to fix it.
func (u UnavailableSimulator) Warning() string {
	return "Simulator " + u.description() + ". " + UnavailableSimulatorRemedy
}

// SimulatorUnavailableError reports that a caller named a simulator
// that exists but is unavailable. It carries the AGENT_SETUP_FAILED
// code, because the host cannot drive it until it is set up.
type SimulatorUnavailableError struct {
	Simulator UnavailableSimulator
}

// Error implements error.
func (e *SimulatorUnavailableError) Error() string {
	return "simulator " + e.Simulator.description()
}

// Code implements diag.Coded.
func (*SimulatorUnavailableError) Code() string { return diag.CodeAgentSetupFailed }

// Remedy implements diag.Coded.
func (*SimulatorUnavailableError) Remedy() string { return UnavailableSimulatorRemedy }

var _ diag.Coded = (*SimulatorUnavailableError)(nil)

// unavailableSimulatorError returns a *SimulatorUnavailableError when id
// names one of unavailable, ignoring case, and nil otherwise.
func unavailableSimulatorError(unavailable []UnavailableSimulator, id string) error {
	for _, u := range unavailable {
		if strings.EqualFold(u.UDID, id) {
			return &SimulatorUnavailableError{Simulator: u}
		}
	}
	return nil
}
