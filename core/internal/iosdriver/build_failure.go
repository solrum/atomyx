package iosdriver

import (
	"fmt"
	"strings"

	"dev.atomyx/internal/process"
)

// xctestBuildOutputTailChars bounds the raw output excerpt a build
// failure message carries when xcodebuild printed no error diagnostic,
// so the message stays readable on a verbose failure.
const xctestBuildOutputTailChars = 800

// signingFailureMarkers are the xcodebuild output fragments that mark
// a failure as a code signing problem rather than a compile or project
// problem.
var signingFailureMarkers = [...]string{
	"requires a development team",
	"No profiles were found",
	"Signing for",
	"Provisioning profile",
	"provisioning profile",
	"signing certificate",
	"No signing certificate",
}

// deviceUnavailableMarkers are the xcodebuild error fragments that say
// the build could not use its destination: the device is not
// connected, not paired, locked, or still preparing for development.
// Each names the destination lookup itself, so a compile or signing
// error never carries one.
var deviceUnavailableMarkers = [...]string{
	"Unable to find a device matching the provided destination specifier",
	"Unable to find a destination matching the provided destination specifier",
	"Timed out waiting for all destinations matching the provided destination specifier to become available",
}

// buildSigning is the signing configuration a build ran with. The
// launcher resolves it from its configuration, so classifying a
// failure never reads the process environment.
type buildSigning struct {
	Device        bool
	DevTeam       string
	CodeSignStyle string
}

// classifyBuildFailure turns the output of a failed
// "xcodebuild build-for-testing" into a launcher error that names the
// actual cause. A build that could not use its destination yields
// XctestErrDeviceUnavailable, because no compile or signing step ran.
// A physical device build whose output names a signing problem yields
// XctestErrSigning, phrased for a missing team or for a profile and
// certificate mismatch. Every other failure yields
// XctestErrBuildFailed. Each quotes the distinct xcodebuild error
// lines, or the tail of the raw output when there are none. deviceID
// fills the device the message names and the setup command it
// suggests.
func classifyBuildFailure(result process.Result, signing buildSigning, deviceID string) *XctestLauncherError {
	output := result.Stdout + "\n" + result.Stderr
	errorLines := xcodebuildErrorDiagnostics(output)
	details := buildFailureDetails(result, quoteXcodebuildErrorLines(errorLines))

	if cause, ok := deviceUnavailableCause(errorLines); ok {
		return &XctestLauncherError{
			Code:    XctestErrDeviceUnavailable,
			Message: fmt.Sprintf("Device %s is not available for the runner build: %s", deviceID, cause) + details,
		}
	}
	if signing.Device && isSigningBuildFailure(errorLines, output) {
		if signing.DevTeam == "" {
			return &XctestLauncherError{Code: XctestErrSigning, Message: missingDevTeamMessage(deviceID) + details}
		}
		style := signing.CodeSignStyle
		if style == "" {
			style = codeSignStyleAutomatic
		}
		return &XctestLauncherError{
			Code: XctestErrSigning,
			Message: fmt.Sprintf(
				"Code signing failed for team %s with the %s signing style: %s\n"+
					"The provisioning profile must include the signing certificate on this Mac. "+
					"Set ATOMYX_CODE_SIGN_STYLE, and for Manual signing ATOMYX_PROVISIONING_PROFILE_SPECIFIER, "+
					"to a profile that includes your certificate, then run "+
					"`atomyx setup --platform ios --device %s --check` to verify signing.",
				signing.DevTeam, style, signingCause(errorLines, output), deviceID,
			) + details,
		}
	}
	return &XctestLauncherError{
		Code: XctestErrBuildFailed,
		Message: fmt.Sprintf(
			"xcodebuild build-for-testing failed (exit code %d). Run `atomyx setup --platform ios --device %s --check` to diagnose.",
			result.ExitCode, deviceID,
		) + details,
	}
}

// deviceUnavailableCause returns the error line that says the build
// could not use its destination, and whether there is one. Only error
// lines count, so a destination note elsewhere in the output never
// turns a compile or signing failure into an unavailable device.
func deviceUnavailableCause(errorLines []string) (string, bool) {
	for _, line := range errorLines {
		for _, marker := range deviceUnavailableMarkers {
			if strings.Contains(line, marker) {
				return quoteXcodebuildErrorLine(xcodebuildErrorText(line)), true
			}
		}
	}
	return "", false
}

// missingDevTeamMessage is the remedy for a physical device build with
// no Apple Development Team configured.
func missingDevTeamMessage(deviceID string) string {
	return fmt.Sprintf(
		"No Apple Development Team is set for the physical device build. "+
			"Set ATOMYX_DEV_TEAM to your team ID, then run "+
			"`atomyx setup --platform ios --device %s --check` to verify signing.",
		deviceID,
	)
}

// isSigningBuildFailure reports whether a failed build failed on code
// signing. errorLines are the whole, uncapped diagnostics, so a marker
// late in a long line or in a late line counts. The error lines decide
// when xcodebuild printed any, because
// the full output also carries warnings, and a signing warning such as
// a profile expiry notice must not turn a compile failure into a
// signing failure. The full output decides only when no error line was
// extracted.
func isSigningBuildFailure(errorLines []string, output string) bool {
	if len(errorLines) == 0 {
		return isSigningFailure(output)
	}
	for _, line := range errorLines {
		if isSigningFailure(line) {
			return true
		}
	}
	return false
}

// isSigningFailure reports whether xcodebuild output names a code
// signing problem.
func isSigningFailure(output string) bool {
	for _, marker := range signingFailureMarkers {
		if strings.Contains(output, marker) {
			return true
		}
	}
	return false
}

// signingCause returns the one diagnostic that best names a signing
// failure: the first error line that mentions signing, else the first
// error line, else the first output line that mentions signing. The
// lines are searched whole and only the returned text is cut.
func signingCause(errorLines []string, output string) string {
	for _, line := range errorLines {
		if isSigningFailure(line) {
			return quoteXcodebuildErrorLine(xcodebuildErrorText(line))
		}
	}
	if len(errorLines) > 0 {
		return quoteXcodebuildErrorLine(xcodebuildErrorText(errorLines[0]))
	}
	for _, line := range strings.Split(output, "\n") {
		if isSigningFailure(line) {
			return quoteXcodebuildErrorLine(strings.TrimSpace(line))
		}
	}
	return "unrecognized signing error"
}

// buildFailureDetails renders the diagnostic section appended to a
// build failure message: the error lines when xcodebuild printed any,
// else the tail of its raw output.
func buildFailureDetails(result process.Result, errorLines []string) string {
	if len(errorLines) > 0 {
		return "\n\nxcodebuild errors:\n" + strings.Join(errorLines, "\n")
	}
	raw := result.Stderr
	if strings.TrimSpace(raw) == "" {
		raw = result.Stdout
	}
	tail := strings.TrimSpace(tailString(raw, xctestBuildOutputTailChars))
	if tail == "" {
		tail = "(no output)"
	}
	return fmt.Sprintf("\n\nxcodebuild output (last %d chars):\n%s", xctestBuildOutputTailChars, tail)
}
