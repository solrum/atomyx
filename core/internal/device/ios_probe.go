package device

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"dev.atomyx/internal/process"
)

// IosProbe scans iOS simulators via `xcrun simctl` and physical
// devices via `idevice_id` / `idevicename` (libimobiledevice). A
// missing xcrun (non-macOS) or a missing libimobiledevice tool is
// treated as no devices found for that half of the scan rather than
// an error, so the other half, including the Android probe, still
// produces results.
//
// Only devices the host can currently talk to are reported: a
// shutdown simulator is installed but not reachable, and listing it
// alongside booted simulators would make a device picker list dozens
// of inert choices. A simulator simctl reports as unavailable, such as
// one whose runtime is not installed, is never a device: ScanReport
// lists it under Unavailable so a caller can say why it cannot be
// used. Its simulator name carries a " · <runtime>"
// suffix and its result orders booted simulators first, both to make
// a device picker usable when several simulators are reachable at
// once. The CLI's list-devices command renders devices for a human
// to read rather than to pick from, so it uses
// IosBootedSimulatorProbe instead, which skips both.
type IosProbe struct {
	runner process.Runner
}

// NewIosProbe constructs an IosProbe that shells out through runner.
func NewIosProbe(runner process.Runner) *IosProbe {
	return &IosProbe{runner: runner}
}

var (
	_ Probe          = (*IosProbe)(nil)
	_ ReportingProbe = (*IosProbe)(nil)
	_ PlatformScoped = (*IosProbe)(nil)
)

// ProbePlatform implements PlatformScoped.
func (*IosProbe) ProbePlatform() Platform { return PlatformIOS }

// Scan implements Probe.
func (p *IosProbe) Scan(ctx context.Context) []Descriptor {
	return p.ScanReport(ctx).Devices
}

// ScanReport implements ReportingProbe. It reports the reachable
// devices and every unavailable simulator, and never a failure.
func (p *IosProbe) ScanReport(ctx context.Context) ScanReport {
	sims, unavailable := p.listSimulators(ctx)
	entries := append(sortBootedFirst(sims), listPhysicalIosDevices(ctx, p.runner)...)
	out := make([]Descriptor, 0, len(entries))
	for _, e := range entries {
		if !iosReachable(e.state) {
			continue
		}
		name := e.name
		if e.runtime != "" {
			name = e.name + " · " + e.runtime
		}
		kind := KindDevice
		if e.kind == "simulator" {
			kind = KindSimulator
		}
		out = append(out, Descriptor{
			ID:       e.udid,
			Platform: PlatformIOS,
			Name:     name,
			Kind:     kind,
			State:    StateOnline,
		})
	}
	return ScanReport{Devices: out, Unavailable: unavailable}
}

// iosReachable reports whether a simctl "Booted" simulator or an
// idevice_id "device" physical entry is addressable right now.
// Every other simctl state (Shutdown, Booting, ShuttingDown) is
// skipped.
func iosReachable(state string) bool {
	return state == "Booted" || state == "device"
}

// iosDeviceEntry is one simulator or physical device found by a scan,
// before the reachability filter in ScanReport.
type iosDeviceEntry struct {
	udid    string
	name    string
	kind    string // "simulator" | "device"
	state   string
	runtime string
}

type simctlDevice struct {
	UDID  string `json:"udid"`
	Name  string `json:"name"`
	State string `json:"state"`
	// IsAvailable is a pointer so an entry that omits the field counts
	// as available: only an explicit false marks a simulator unusable.
	IsAvailable       *bool  `json:"isAvailable"`
	AvailabilityError string `json:"availabilityError"`
}

func (d simctlDevice) available() bool {
	return d.IsAvailable == nil || *d.IsAvailable
}

type simctlListOutput struct {
	Devices map[string][]simctlDevice `json:"devices"`
}

var simRuntimePrefix = regexp.MustCompile(`^com\.apple\.CoreSimulator\.SimRuntime\.`)

func (p *IosProbe) listSimulators(ctx context.Context) ([]iosDeviceEntry, []UnavailableSimulator) {
	return listAllSimulators(ctx, p.runner)
}

// listAllSimulators runs `xcrun simctl list devices --json` and parses
// it with parseSimctlOutput. A failing or missing xcrun reports
// nothing.
func listAllSimulators(ctx context.Context, runner process.Runner) ([]iosDeviceEntry, []UnavailableSimulator) {
	result, err := runner.Run(ctx, "xcrun", "simctl", "list", "devices", "--json")
	if err != nil {
		return nil, nil
	}
	return parseSimctlOutput(result.Stdout)
}

// parseSimctlOutput parses `xcrun simctl list devices --json` into the
// available simulators and the unavailable ones. An available entry's
// runtime identifier has the prefix common to every entry stripped to
// a short label (e.g. "iOS-17-4"). Runtimes are visited in sorted key
// order, because Go map iteration order is randomized per run and the
// result must be deterministic.
func parseSimctlOutput(raw string) ([]iosDeviceEntry, []UnavailableSimulator) {
	var parsed simctlListOutput
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, nil
	}
	runtimes := make([]string, 0, len(parsed.Devices))
	for runtime := range parsed.Devices {
		runtimes = append(runtimes, runtime)
	}
	sort.Strings(runtimes)

	var out []iosDeviceEntry
	var unavailable []UnavailableSimulator
	for _, runtime := range runtimes {
		label := simRuntimePrefix.ReplaceAllString(runtime, "")
		for _, e := range parsed.Devices[runtime] {
			if !e.available() {
				unavailable = append(unavailable, UnavailableSimulator{UDID: e.UDID, Name: e.Name, Reason: e.AvailabilityError})
				continue
			}
			out = append(out, iosDeviceEntry{
				udid:    e.UDID,
				name:    e.Name,
				kind:    "simulator",
				state:   e.State,
				runtime: label,
			})
		}
	}
	return out, unavailable
}

// listPhysicalIosDevices lists paired physical iOS devices via
// `idevice_id -l`. Shared by IosProbe and IosBootedSimulatorProbe:
// both report physical devices identically, so only the simulator
// half of the scan differs between them.
func listPhysicalIosDevices(ctx context.Context, runner process.Runner) []iosDeviceEntry {
	result, err := runner.Run(ctx, "idevice_id", "-l")
	if err != nil {
		return nil
	}
	out := make([]iosDeviceEntry, 0)
	for _, line := range strings.Split(result.Stdout, "\n") {
		udid := strings.TrimSpace(line)
		if udid == "" {
			continue
		}
		out = append(out, iosDeviceEntry{
			udid:  udid,
			name:  physicalIosDeviceName(ctx, runner, udid),
			kind:  "device",
			state: "device",
		})
	}
	return out
}

// physicalIosDeviceName resolves the display name for udid via
// `idevicename`, falling back to the udid itself when the tool is
// missing, fails, or reports a blank name.
func physicalIosDeviceName(ctx context.Context, runner process.Runner, udid string) string {
	result, err := runner.Run(ctx, "idevicename", "-u", udid)
	if err != nil {
		return udid
	}
	name := strings.TrimSpace(result.Stdout)
	if name == "" {
		return udid
	}
	return name
}

// IosBootedSimulatorProbe scans booted iOS simulators via `xcrun simctl
// list devices --json` and physical devices the same way IosProbe
// does. Unlike IosProbe, it reports a booted simulator exactly as
// simctl names it, with no runtime-label suffix and no reordering:
// this is the scan behind the CLI's list-devices command, which
// renders devices for a human to read rather than feeding a
// device-selection port, so it carries none of IosProbe's
// picker-usability behavior. Like IosProbe, it never lists an
// unavailable simulator as a device and reports it under Unavailable
// instead. It lists every simulator rather than asking simctl for
// booted ones only, because an unavailable simulator is never booted
// and would otherwise go unreported.
type IosBootedSimulatorProbe struct {
	runner process.Runner
}

// NewIosBootedSimulatorProbe constructs an IosBootedSimulatorProbe
// that shells out through runner.
func NewIosBootedSimulatorProbe(runner process.Runner) *IosBootedSimulatorProbe {
	return &IosBootedSimulatorProbe{runner: runner}
}

var (
	_ Probe          = (*IosBootedSimulatorProbe)(nil)
	_ ReportingProbe = (*IosBootedSimulatorProbe)(nil)
	_ PlatformScoped = (*IosBootedSimulatorProbe)(nil)
)

// ProbePlatform implements PlatformScoped.
func (*IosBootedSimulatorProbe) ProbePlatform() Platform { return PlatformIOS }

// Scan implements Probe.
func (p *IosBootedSimulatorProbe) Scan(ctx context.Context) []Descriptor {
	return p.ScanReport(ctx).Devices
}

// ScanReport implements ReportingProbe. It reports the booted
// simulators and connected physical devices, and every unavailable
// simulator, and never a failure.
func (p *IosBootedSimulatorProbe) ScanReport(ctx context.Context) ScanReport {
	sims, unavailable := listAllSimulators(ctx, p.runner)
	phys := listPhysicalIosDevices(ctx, p.runner)
	out := make([]Descriptor, 0, len(sims)+len(phys))
	for _, e := range sims {
		if e.state != "Booted" {
			continue
		}
		out = append(out, Descriptor{ID: e.udid, Platform: PlatformIOS, Name: e.name, Kind: KindSimulator, State: StateOnline})
	}
	for _, e := range phys {
		out = append(out, Descriptor{ID: e.udid, Platform: PlatformIOS, Name: e.name, Kind: KindDevice, State: StateOnline})
	}
	return ScanReport{Devices: out, Unavailable: unavailable}
}

// sortBootedFirst orders entries with any "Booted" simulator first,
// then alphabetically by name. A stable sort keeps the relative
// order of entries with an equal state and name.
func sortBootedFirst(entries []iosDeviceEntry) []iosDeviceEntry {
	out := append([]iosDeviceEntry(nil), entries...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.state == b.state {
			return a.name < b.name
		}
		if a.state == "Booted" {
			return true
		}
		if b.state == "Booted" {
			return false
		}
		return a.name < b.name
	})
	return out
}
