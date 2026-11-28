package device

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/version"
)

// DeviceNotFoundError reports that a device a caller named, or asked to
// be inferred, is not reachable. A caller maps it to its own user-facing
// error surface. ID is empty when the caller named no device, and Reason
// then says why none could be inferred.
type DeviceNotFoundError struct {
	Platform Platform
	ID       string
	Reason   string
}

// Error implements error.
func (e *DeviceNotFoundError) Error() string {
	if e.ID == "" && e.Reason != "" {
		return fmt.Sprintf("no %s device was named and none could be inferred: %s", e.Platform, e.Reason)
	}
	return fmt.Sprintf("no reachable %s device with id %q", e.Platform, e.ID)
}

// DefaultPlatformUnavailableError reports that a caller who named no
// platform got the Android default, whose tooling could not run, while
// a scan found iOS devices the caller could target instead. Err is the
// coded Android failure, so diag.Describe still reports its code,
// message, and remedy. A caller that lets the user name a platform adds
// its own wording for doing so.
type DefaultPlatformUnavailableError struct {
	Err error
	// IOSDevicesConnected reports that the scan found at least one iOS
	// device.
	IOSDevicesConnected bool
}

// Error implements error.
func (e *DefaultPlatformUnavailableError) Error() string { return e.Err.Error() }

// Unwrap returns the Android failure.
func (e *DefaultPlatformUnavailableError) Unwrap() error { return e.Err }

// ResolveDescriptorSuggestingPlatform resolves like ResolveDescriptor.
// In addition, when platform is empty and the Android default fails
// because its tooling could not run, it scans the iOS probes, and when
// that scan finds a device it wraps the failure in a
// *DefaultPlatformUnavailableError so the caller can tell the user how
// to name iOS instead. The extra scan runs the iOS tooling, so only a
// caller that can act on the suggestion should pay for it. The iOS
// tooling runs at most once per call. When platform is empty and id is
// not an Android device but names a usable iOS device, it returns a
// DEVICE_NOT_FOUND error telling the caller to pass the iOS platform,
// instead of treating the id as an Android serial. A
// *SimulatorUnavailableError is returned unwrapped, because it already
// names the iOS simulator the caller meant.
func ResolveDescriptorSuggestingPlatform(ctx context.Context, probe Probe, runners RunnerIdentifier, platform Platform, id string) (Descriptor, error) {
	ios := &iosScanMemo{ctx: ctx, probe: probe}
	desc, err := resolveDescriptor(ctx, probe, runners, platform, id, ios, true)
	var unavailable *SimulatorUnavailableError
	if err == nil || platform != "" || errors.As(err, &unavailable) || ios.namedIOS || isAmbiguousChoice(err) {
		return desc, err
	}
	for _, d := range ios.report().Devices {
		if d.Platform == PlatformIOS {
			return Descriptor{}, &DefaultPlatformUnavailableError{Err: err, IOSDevicesConnected: true}
		}
	}
	return Descriptor{}, err
}

// isAmbiguousChoice reports whether err is the failure of a caller that
// named no device while several were ready, whose message already lists
// every platform's candidates.
func isAmbiguousChoice(err error) bool {
	code, _, _ := diag.Describe(err)
	return code == diag.CodeInvalidArgument
}

// ResolveDescriptor builds the Descriptor a caller targets from a
// platform and an optional device id, deciding the device kind from
// the device's identity rather than from a caller-supplied hint.
//
// Platform notes:
//
//   - Android, which is also the target when platform is empty: when
//     the Android scan reports that its tooling could not run, such as
//     adb missing from PATH, that failure is returned with its
//     AGENT_SETUP_FAILED code, because no Android device can be driven
//     until it is fixed. Otherwise the id is used as given. An empty id
//     picks the one ready device the scan finds, see pickOnlyDevice.
//     The kind is the one probe reports for a listed serial. A serial
//     the probe does not list, such as one reachable over the network,
//     or a nil probe, gets the kind its name implies: an
//     emulator-prefixed serial is an emulator and any other is a
//     physical device. The id is not rejected for being unknown,
//     because the Android driver only needs a serial adb accepts.
//     When platform is Android, only the probes that can report
//     Android are scanned, so a composite probe does not run its iOS
//     tooling for an Android id. When platform is empty and the caller
//     named an id adb does not list, the iOS probes are scanned too,
//     and an id that names an unavailable iOS simulator returns a
//     *SimulatorUnavailableError, because the caller most likely meant
//     that simulator and it cannot be driven until it is set up.
//   - iOS with an id: probe is scanned for a reachable iOS device
//     whose id matches, ignoring case, and the match's Kind
//     (simulator or physical device) is returned. An id that names a
//     simulator simctl reports as unavailable, such as one whose
//     runtime is missing, returns a *SimulatorUnavailableError with
//     the AGENT_SETUP_FAILED code. Any other id no scan finds
//     returns a *DeviceNotFoundError, because a driver built with a
//     guessed kind either dials a control port nothing serves or
//     skips the USB tunnel a physical device needs. When the runner
//     served on the default control port reports the same device
//     (the simulator udid for a simulator, the target udid for a
//     physical device, compared ignoring case) and speaks the host
//     protocol, the Descriptor carries the default control port so
//     that runner is used and nothing is launched. A matching
//     runner that speaks another protocol returns an
//     AGENT_VERSION_MISMATCH error, because launching a second
//     runner would put two runners on one device. A runner for
//     another device, a runner that reports no device, and no
//     answering runner all leave the port unset so a runner is
//     launched.
//   - iOS without an id: the device comes from the runner served on
//     the default control port, asked through runners. A runner that
//     reports a simulator udid or a target device udid names that
//     device. A runner that reports neither was served by hand for a
//     physical device, so the single connected iPhone is used. Either
//     Descriptor carries the default control port, so nothing is
//     launched. With no usable served runner, the single booted
//     simulator or connected iPhone is picked like an iOS device named
//     by id. None returns DEVICE_NOT_FOUND and several return
//     INVALID_ARGUMENT listing them.
func ResolveDescriptor(ctx context.Context, probe Probe, runners RunnerIdentifier, platform Platform, id string) (Descriptor, error) {
	return resolveDescriptor(ctx, probe, runners, platform, id, &iosScanMemo{ctx: ctx, probe: probe}, false)
}

// iosScanMemo runs the iOS scan on first use and returns the same
// report afterwards, so one resolve never scans iOS twice.
type iosScanMemo struct {
	ctx   context.Context
	probe Probe
	done  bool
	rep   ScanReport
	// namedIOS is set when the resolve rejected its id as an iOS device.
	namedIOS bool
}

func (m *iosScanMemo) report() ScanReport {
	if !m.done {
		m.rep = scanPlatformReport(m.ctx, m.probe, PlatformIOS)
		m.done = true
	}
	return m.rep
}

// usableIOSDevice reports whether the scan lists id as a usable iOS
// device, ignoring case.
func usableIOSDevice(devices []Descriptor, id string) bool {
	for _, d := range devices {
		if d.Platform == PlatformIOS && strings.EqualFold(d.ID, id) {
			return true
		}
	}
	return false
}

// resolveDescriptor implements ResolveDescriptor over a shared iOS scan.
// rejectIOSID makes an empty platform with an id that only iOS lists
// fail instead of passing through as an Android serial.
func resolveDescriptor(ctx context.Context, probe Probe, runners RunnerIdentifier, platform Platform, id string, ios *iosScanMemo, rejectIOSID bool) (Descriptor, error) {
	if id == "" && platform != PlatformIOS {
		return pickOnlyDevice(ctx, probe, runners, platform, ios)
	}
	if platform != PlatformIOS {
		named := id != ""
		report := scanPlatformReport(ctx, probe, PlatformAndroid)
		if platform == "" && named && !listsAndroidSerial(report.Devices, id) {
			iosReport := ios.report()
			if err := unavailableSimulatorError(iosReport.Unavailable, id); err != nil {
				return Descriptor{}, err
			}
			if rejectIOSID && usableIOSDevice(iosReport.Devices, id) {
				ios.namedIOS = true
				return Descriptor{}, diag.New(
					diag.CodeDeviceNotFound,
					fmt.Sprintf("device %s is an iOS device, not an Android device", id),
					"Pass --platform ios to use this iOS device.",
					nil,
				)
			}
		}
		if err := report.FailureFor(PlatformAndroid); err != nil {
			return Descriptor{}, err
		}
		return Descriptor{ID: id, Platform: PlatformAndroid, Kind: resolveAndroidKind(report.Devices, id)}, nil
	}
	if id == "" {
		desc, err := resolveServedRunner(ctx, ios, runners)
		var notFound *DeviceNotFoundError
		if errors.As(err, &notFound) {
			return pickOnlyDevice(ctx, probe, runners, PlatformIOS, ios)
		}
		return desc, err
	}
	report := ios.report()
	for _, d := range report.Devices {
		if d.Platform == PlatformIOS && strings.EqualFold(d.ID, id) {
			desc := Descriptor{ID: d.ID, Platform: PlatformIOS, Name: d.Name, Kind: d.Kind, State: d.State}
			if err := reuseServedRunner(ctx, runners, &desc); err != nil {
				return Descriptor{}, err
			}
			return desc, nil
		}
	}
	if err := unavailableSimulatorError(report.Unavailable, id); err != nil {
		return Descriptor{}, err
	}
	return Descriptor{}, &DeviceNotFoundError{Platform: PlatformIOS, ID: id}
}

// pickOnlyDevice resolves a caller that named no device. It scans the
// ready devices of platform, or of every platform when platform is
// empty, and uses the single one found. For iOS the ready devices are
// the booted simulators and the connected iPhones. No ready device returns a
// DEVICE_NOT_FOUND error and several return an INVALID_ARGUMENT error
// that lists them, so the caller never guesses between devices. When
// Android is the named platform and its tooling could not run, that
// setup failure is returned, because it is the reason no device was
// found. With no platform named, missing Android tooling does not
// decide the outcome: iOS is scanned too, and when nothing is ready
// the DEVICE_NOT_FOUND remedy says the tooling is missing. A chosen iOS device resolves like an iOS device
// named by id.
func pickOnlyDevice(ctx context.Context, probe Probe, runners RunnerIdentifier, platform Platform, ios *iosScanMemo) (Descriptor, error) {
	var report ScanReport
	var ready []Descriptor
	if platform != PlatformIOS {
		report = scanPlatformReport(ctx, probe, PlatformAndroid)
		ready = readyDevices(report.Devices, PlatformAndroid)
	}
	if platform != PlatformAndroid {
		ready = append(ready, readyDevices(ios.report().Devices, PlatformIOS)...)
	}
	switch len(ready) {
	case 0:
		remedy := noReadyDeviceRemedy
		if platform == PlatformAndroid {
			if err := report.FailureFor(PlatformAndroid); err != nil {
				return Descriptor{}, err
			}
		} else if platform == "" && report.FailureFor(PlatformAndroid) != nil {
			remedy = noReadyDeviceNoAdbRemedy
		}
		return Descriptor{}, diag.New(diag.CodeDeviceNotFound, noReadyDeviceMessage(platform), remedy, nil)
	case 1:
		only := ready[0]
		if only.Platform == PlatformIOS {
			return resolveDescriptor(ctx, probe, runners, PlatformIOS, only.ID, ios, false)
		}
		return Descriptor{ID: only.ID, Platform: PlatformAndroid, Name: only.Name, Kind: only.Kind, State: only.State}, nil
	}
	candidates := make([]string, len(ready))
	for i, d := range ready {
		candidates[i] = fmt.Sprintf("%s %s (%s)", d.Platform, d.ID, d.Kind)
	}
	return Descriptor{}, diag.New(
		diag.CodeInvalidArgument,
		fmt.Sprintf("%d ready devices were found and none was named: %s", len(ready), strings.Join(candidates, ", ")),
		"Pass the id of one of them, for example --device <id>, or name a platform to narrow the choice.",
		nil,
	)
}

const (
	noReadyDeviceRemedy = "Connect a device over USB and unlock it, or boot one with `atomyx devices boot`, then run `atomyx devices` to confirm it is listed."

	// noReadyDeviceNoAdbRemedy is the remedy when no platform was named
	// and adb is missing, so the Android scan could not run and only iOS
	// was checked.
	noReadyDeviceNoAdbRemedy = "adb is not installed, which only Android needs, so only iOS was checked. Connect an iPhone or boot a device with `atomyx devices boot`, then run `atomyx devices` to confirm it is listed."
)

func noReadyDeviceMessage(platform Platform) string {
	if platform == "" {
		return "no ready device was found"
	}
	return fmt.Sprintf("no ready %s device was found", platform)
}

// readyDevices returns the devices of platform that a scan reports as
// reachable. A device with no state counts as reachable, like the
// served-runner lookup treats it.
func readyDevices(scanned []Descriptor, platform Platform) []Descriptor {
	var out []Descriptor
	for _, d := range scanned {
		if d.Platform == platform && (d.State == "" || d.State == StateOnline) {
			out = append(out, d)
		}
	}
	return out
}

// listsAndroidSerial reports whether scanned holds the Android device id.
func listsAndroidSerial(scanned []Descriptor, id string) bool {
	for _, d := range scanned {
		if d.Platform == PlatformAndroid && d.ID == id {
			return true
		}
	}
	return false
}

// resolveAndroidKind reports the kind of the Android device id, from
// scanned when it lists the serial and from the serial's own shape
// otherwise.
func resolveAndroidKind(scanned []Descriptor, id string) Kind {
	for _, d := range scanned {
		if d.Platform == PlatformAndroid && d.ID == id {
			return d.Kind
		}
	}
	return androidKind(id)
}

// resolveServedRunner names the device behind the runner answering on
// the default control port.
func resolveServedRunner(ctx context.Context, ios *iosScanMemo, runners RunnerIdentifier) (Descriptor, error) {
	notFound := func(reason string) error {
		return &DeviceNotFoundError{Platform: PlatformIOS, Reason: reason}
	}
	if runners == nil {
		return Descriptor{}, notFound("no runner is being served")
	}
	got, ok := runners.IdentifyRunner(ctx, iosControlPort)
	if !ok {
		return Descriptor{}, notFound(fmt.Sprintf("no runner answers on port %d", iosControlPort))
	}
	switch {
	case got.SimulatorUDID != "":
		return Descriptor{ID: got.SimulatorUDID, Platform: PlatformIOS, Kind: KindSimulator, State: StateOnline, Port: iosControlPort, RunnerVerified: true}, nil
	case got.TargetUDID != "":
		return Descriptor{ID: got.TargetUDID, Platform: PlatformIOS, Kind: KindDevice, State: StateOnline, Port: iosControlPort, RunnerVerified: true}, nil
	}
	var phones []Descriptor
	for _, d := range readyDevices(ios.report().Devices, PlatformIOS) {
		if d.Kind == KindDevice {
			phones = append(phones, d)
		}
	}
	if len(phones) != 1 {
		return Descriptor{}, notFound(fmt.Sprintf("the served runner names no device and %d iPhones are connected", len(phones)))
	}
	d := phones[0]
	return Descriptor{ID: d.ID, Platform: PlatformIOS, Name: d.Name, Kind: KindDevice, State: d.State, Port: iosControlPort}, nil
}

// reuseServedRunner points desc at the runner served on the default
// control port, or through a tunnel to a physical device when the host
// has no listener, when that runner belongs to desc's device. It leaves
// desc untouched when no runner is wired, nothing answers, or the
// runner reports another device or none. A runner for the same device
// that speaks another protocol version fails with
// AGENT_VERSION_MISMATCH.
func reuseServedRunner(ctx context.Context, runners RunnerIdentifier, desc *Descriptor) error {
	if runners == nil {
		return nil
	}
	got, ok := runners.IdentifyRunner(ctx, iosControlPort)
	if !ok && desc.Kind == KindDevice {
		// A physical device has no host listener until a tunnel exists,
		// so a runner served by hand answers only through one.
		if tunneled, can := runners.(DeviceRunnerIdentifier); can {
			got, ok = tunneled.IdentifyDeviceRunner(ctx, desc.ID)
		}
	}
	if !ok {
		return nil
	}
	reported := got.TargetUDID
	if desc.Kind == KindSimulator {
		reported = got.SimulatorUDID
	}
	if reported == "" || !strings.EqualFold(reported, desc.ID) {
		return nil
	}
	if got.ProtocolVersion != version.AgentProtocolVersion {
		message := fmt.Sprintf("the on-device agent speaks protocol version %d, but this host requires version %d", got.ProtocolVersion, version.AgentProtocolVersion)
		remedy := fmt.Sprintf("Stop the runner served on port %d or rebuild it.", iosControlPort)
		return diag.New(diag.CodeAgentVersionMismatch, message, remedy, nil)
	}
	desc.Port = iosControlPort
	desc.RunnerVerified = true
	return nil
}
