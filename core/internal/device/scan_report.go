package device

import (
	"context"

	"dev.atomyx/internal/diag"
)

// ScanFailure reports that the tooling of one platform's probe could
// not run, so that platform was not scanned at all. Err carries a
// diagnostic code, a user-facing message, and a remedy.
type ScanFailure struct {
	Platform Platform
	Err      error
}

// Warning renders the failure as one line: its message, followed by
// its remedy when it has one.
func (f ScanFailure) Warning() string {
	_, message, remedy := diag.Describe(f.Err)
	if remedy == "" {
		return message
	}
	return message + ". " + remedy
}

// Warnings renders one line for each failure of platform, in the order
// the failures were reported, followed by one line for each unavailable
// simulator when platform is iOS. An empty platform covers every
// platform. It returns nil when there is nothing to report.
func (r ScanReport) Warnings(platform Platform) []string {
	var out []string
	for _, f := range r.Failures {
		if platform == "" || f.Platform == platform {
			out = append(out, f.Warning())
		}
	}
	if platform == "" || platform == PlatformIOS {
		for _, u := range r.Unavailable {
			out = append(out, u.Warning())
		}
	}
	return out
}

// ScanReport is the result of one scan: every device the probes that
// ran could see, a failure for each platform whose tooling could not
// run, and every iOS simulator that exists but is unavailable. A
// failure never removes the devices of another platform. An
// unavailable simulator is never among Devices.
type ScanReport struct {
	Devices     []Descriptor
	Failures    []ScanFailure
	Unavailable []UnavailableSimulator
}

// FailureFor returns the error of the first failure reported for
// platform, or nil when that platform's tooling ran.
func (r ScanReport) FailureFor(platform Platform) error {
	for _, f := range r.Failures {
		if f.Platform == platform {
			return f.Err
		}
	}
	return nil
}

// ReportingProbe is implemented by a probe that can say why its
// tooling could not run, rather than only reporting fewer devices.
type ReportingProbe interface {
	ScanReport(ctx context.Context) ScanReport
}

// platformReportScanner scans only the probes that can report one
// platform and keeps their failures.
type platformReportScanner interface {
	ScanPlatformReport(ctx context.Context, platform Platform) ScanReport
}

// ScanWithReport scans probe and returns its devices together with the
// failures it reports. A probe that is not a ReportingProbe reports no
// failures. A nil probe reports nothing.
func ScanWithReport(ctx context.Context, probe Probe) ScanReport {
	if probe == nil {
		return ScanReport{}
	}
	if r, ok := probe.(ReportingProbe); ok {
		return r.ScanReport(ctx)
	}
	return ScanReport{Devices: probe.Scan(ctx)}
}

// scanPlatformReport scans probe for platform, narrowing a probe that
// can scope its scan, and keeps the failures it reports.
func scanPlatformReport(ctx context.Context, probe Probe, platform Platform) ScanReport {
	if probe == nil {
		return ScanReport{}
	}
	if s, ok := probe.(platformReportScanner); ok {
		return s.ScanPlatformReport(ctx, platform)
	}
	if _, ok := probe.(platformScanner); ok {
		return ScanReport{Devices: scanPlatform(ctx, probe, platform)}
	}
	return ScanWithReport(ctx, probe)
}
