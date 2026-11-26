package iosdriver

import (
	"context"
	"errors"
	"fmt"

	"dev.atomyx/internal/diag"
)

// iproxyNotInstalledRemedy is the remedy for a host with no iproxy
// binary on PATH.
const iproxyNotInstalledRemedy = "Install libimobiledevice, which provides iproxy, then try again."

// runnerBuildTimeoutRemedy is the remedy for a runner build that did
// not finish within its timeout. Another Atomyx process building the
// same runner can hold the build up, so waiting for it comes first.
const runnerBuildTimeoutRemedy = "Wait for any other Atomyx process that is building the runner to finish, check that Xcode is installed and responsive, then try again."

// ProvisionFailure turns an error from bringing the runner up for udid
// into the coded error a caller reports. A failure to prepare the
// runner on this host, which is a missing Xcode, project, or iproxy, a
// failed build, a code signing problem, or a simulator whose iOS
// runtime is missing or unavailable, carries
// diag.CodeAgentSetupFailed, because retrying cannot clear it until the
// setup is fixed. A build that outlasted the launcher's build timeout
// carries diag.CodeRunnerBuildTimeout. Every other failure, such as a
// runner that was launched and never answered or a device that was not
// available for the build, carries diag.CodeAgentUnreachable. Each
// keeps the launcher's own message, so a signing or build problem names
// its xcodebuild line and its remedy. Cancellation and deadline errors,
// and an error that already carries a code, pass through unchanged. The
// original error stays reachable through errors.As.
func ProvisionFailure(udid string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var coded diag.Coded
	if errors.As(err, &coded) {
		return err
	}
	var launchErr *XctestLauncherError
	if errors.As(err, &launchErr) {
		return diag.New(launchCode(launchErr), launchErr.Message, launchRemedy(launchErr), err)
	}
	if setupErr := tunnelSetupFailure(err); setupErr != nil {
		return setupErr
	}
	var tunnelErr *IproxyError
	if errors.As(err, &tunnelErr) {
		return diag.New(diag.CodeAgentUnreachable, tunnelErr.Message,
			"Confirm the device is connected and unlocked and that iproxy is installed, then try again.", err)
	}
	return diag.New(diag.CodeAgentUnreachable,
		fmt.Sprintf("could not start the agent on device %s: %v", udid, err),
		"Confirm the device is connected and unlocked, then try again.", err)
}

// tunnelSetupFailure returns the diag.CodeAgentSetupFailed error for a
// tunnel that could not start because iproxy is not installed, and nil
// for any other error.
func tunnelSetupFailure(err error) error {
	var tunnelErr *IproxyError
	if !errors.As(err, &tunnelErr) || tunnelErr.Code != IproxyErrNotInstalled {
		return nil
	}
	return diag.New(diag.CodeAgentSetupFailed, tunnelErr.Message, iproxyNotInstalledRemedy, err)
}

// launchCode names the diag code of a launcher failure. The runner is
// prepared on this host before it is started, so a failure in that
// preparation is a setup failure, except a build that ran out of time,
// which keeps its own code. A simulator whose iOS runtime is missing or
// unavailable is a setup failure too, because retrying cannot clear it.
// A failure after the start, or another device the build could not use,
// is an unreachable agent.
func launchCode(err *XctestLauncherError) string {
	switch err.Code {
	case XctestErrNoXcode, XctestErrNoProject, XctestErrBuildFailed, XctestErrSigning, XctestErrSimRuntimeUnavailable:
		return diag.CodeAgentSetupFailed
	case XctestErrBuildTimeout:
		return diag.CodeRunnerBuildTimeout
	default:
		return diag.CodeAgentUnreachable
	}
}

// launchRemedy names the action that clears a launcher failure, or an
// empty string when its message already says what to do.
func launchRemedy(err *XctestLauncherError) string {
	switch err.Code {
	case XctestErrSimUnavailable:
		return "Boot the simulator and wait until it finishes starting, and make sure the selected Xcode is the one that has this simulator, then try again."
	case XctestErrSimRuntimeUnavailable:
		return "Install the simulator's iOS runtime in Xcode, or pick an available simulator, then try again."
	case XctestErrRunnerMismatch:
		return "Stop the other runner or release the port it uses, then try again."
	case XctestErrBuildTimeout:
		return runnerBuildTimeoutRemedy
	case XctestErrDeviceUnavailable:
		return "Connect and unlock the device, wait until it finishes preparing, then try again."
	case XctestErrLaunchTimeout, XctestErrSpawnExit:
		return "Confirm the device is connected and unlocked, then try again."
	default:
		return ""
	}
}
