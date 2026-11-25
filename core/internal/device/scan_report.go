package device

import "context"

// ScanFailure reports that the tooling of one platform's probe could
// not run, so that platform was not scanned at all. Err carries a
// diagnostic code, a user-facing message, and a remedy.
type ScanFailure struct {
	Platform Platform
	Err      error
}

// ScanReport is the result of one scan: every device the probes that
// ran could see, and a failure for each platform whose tooling could
// not run. A failure never removes the devices of another platform.
type ScanReport struct {
	Devices  []Descriptor
	Failures []ScanFailure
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
