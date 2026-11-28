package iosdriver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"dev.atomyx/internal/process"
)

// RunnerManifestSchemaVersion is the manifest layout this host reads.
const RunnerManifestSchemaVersion = 1

// RunnerManifest describes the toolchain a prebuilt simulator runner
// was built with. It is the manifest the runner packaging writes next to
// the runner archive.
type RunnerManifest struct {
	SchemaVersion int `json:"schemaVersion"`
	// Archive is the file name of the zip that holds the build products,
	// next to the manifest.
	Archive string `json:"archive"`
	// XcodeBuild is the build version of the Xcode that built the
	// runner, such as the value after "Build version" in xcodebuild
	// -version.
	XcodeBuild string `json:"xcodeBuild"`
	// DeploymentTarget is the lowest simulator runtime version the
	// runner supports.
	DeploymentTarget string `json:"deploymentTarget"`
	// Architectures lists the processor architectures the runner holds.
	Architectures []string `json:"architectures"`
	// AgentProtocolVersion is the wire protocol the runner speaks.
	AgentProtocolVersion int `json:"agentProtocolVersion"`
}

// ParseRunnerManifest decodes a manifest and rejects one that names an
// archive outside its own directory or lacks a field the match needs,
// because an empty field would otherwise match any host. The error
// names the missing field so the reason can be reported when the host
// builds from sources instead.
func ParseRunnerManifest(data []byte) (RunnerManifest, error) {
	var m RunnerManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return RunnerManifest{}, fmt.Errorf("iosdriver: read the runner manifest: %w", err)
	}
	if m.Archive == "" || m.Archive != filepath.Base(m.Archive) || m.Archive == "." || m.Archive == ".." {
		return RunnerManifest{}, fmt.Errorf("iosdriver: the runner manifest names the archive %q, which is not a file name", m.Archive)
	}
	switch {
	case strings.TrimSpace(m.XcodeBuild) == "":
		return RunnerManifest{}, errors.New("iosdriver: the runner manifest names no xcodeBuild")
	case strings.TrimSpace(m.DeploymentTarget) == "":
		return RunnerManifest{}, errors.New("iosdriver: the runner manifest names no deploymentTarget")
	case len(m.Architectures) == 0:
		return RunnerManifest{}, errors.New("iosdriver: the runner manifest lists no architectures")
	case slices.Contains(m.Architectures, ""):
		return RunnerManifest{}, errors.New("iosdriver: the runner manifest lists an empty architecture")
	case m.AgentProtocolVersion <= 0:
		return RunnerManifest{}, errors.New("iosdriver: the runner manifest names no agentProtocolVersion")
	}
	return m, nil
}

// RunnerHost is what the machine offers a prebuilt runner.
type RunnerHost struct {
	// XcodeBuild is the build version of the selected Xcode.
	XcodeBuild string
	// Architecture is the host processor architecture in the names lipo
	// prints, such as arm64 or x86_64.
	Architecture string
	// RuntimeVersion is the iOS version of the target simulator's
	// runtime, such as 18.2. Empty means it could not be read.
	RuntimeVersion string
	// ProtocolVersion is the agent protocol version the host expects.
	ProtocolVersion int
}

// Mismatch returns why the prebuilt runner cannot serve host, as a
// sentence without a trailing period, or an empty string when it can.
// The runner is usable only when the manifest layout is understood, the
// protocol and the Xcode build are exactly the host's, the host
// architecture is among the runner's, and the simulator runtime is at
// or above the deployment target.
func (m RunnerManifest) Mismatch(host RunnerHost) string {
	switch {
	case m.SchemaVersion != RunnerManifestSchemaVersion:
		return fmt.Sprintf("the runner manifest has schema version %d, but this host reads version %d", m.SchemaVersion, RunnerManifestSchemaVersion)
	case m.AgentProtocolVersion != host.ProtocolVersion:
		return fmt.Sprintf("the prebuilt runner speaks protocol version %d, but this host requires version %d", m.AgentProtocolVersion, host.ProtocolVersion)
	case host.XcodeBuild == "":
		return "the selected Xcode build version could not be read"
	case m.XcodeBuild != host.XcodeBuild:
		return fmt.Sprintf("the prebuilt runner was built with Xcode build %s, but %s is selected", m.XcodeBuild, host.XcodeBuild)
	case !containsString(m.Architectures, host.Architecture):
		return fmt.Sprintf("the prebuilt runner holds %s, which does not include the host architecture %s", strings.Join(m.Architectures, " "), host.Architecture)
	case host.RuntimeVersion == "":
		return "the simulator runtime version could not be read"
	case CompareVersions(host.RuntimeVersion, m.DeploymentTarget) < 0:
		return fmt.Sprintf("the simulator runs iOS %s, below the prebuilt runner's deployment target %s", host.RuntimeVersion, m.DeploymentTarget)
	}
	return ""
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

// HostArchitecture maps a Go architecture name to the name lipo prints.
func HostArchitecture(goarch string) string {
	if goarch == "amd64" {
		return "x86_64"
	}
	return goarch
}

// CompareVersions compares two dotted numeric versions, such as 18.2
// and 17.5.1. A missing component counts as zero, and a component that
// is not a number counts as zero. It returns a negative number when a
// is lower, zero when they are equal, and a positive number otherwise.
func CompareVersions(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(left) || i < len(right); i++ {
		x, y := versionPart(left, i), versionPart(right, i)
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionPart(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
	if err != nil {
		return 0
	}
	return n
}

var xcodeBuildLine = regexp.MustCompile(`(?m)^Build version\s+(\S+)\s*$`)

// SelectedXcodeBuild returns the build version of the selected Xcode,
// read from xcodebuild -version.
func SelectedXcodeBuild(ctx context.Context, runner process.Runner) (string, error) {
	result, err := runner.Run(ctx, "xcodebuild", "-version")
	if err != nil {
		return "", fmt.Errorf("iosdriver: read the Xcode version: %w", err)
	}
	match := xcodeBuildLine.FindStringSubmatch(result.Stdout)
	if match == nil {
		return "", errors.New("iosdriver: xcodebuild -version printed no build version")
	}
	return match[1], nil
}

var simulatorRuntimeLabel = regexp.MustCompile(`^com\.apple\.CoreSimulator\.SimRuntime\.iOS-(\d+(?:-\d+)*)$`)

// SimulatorRuntimeVersion returns the iOS version of the runtime the
// simulator udid is installed under, such as 18.2, read from simctl.
func SimulatorRuntimeVersion(ctx context.Context, runner process.Runner, udid string) (string, error) {
	result, err := runner.Run(ctx, "xcrun", "simctl", "list", "devices", "--json")
	if err != nil {
		return "", fmt.Errorf("iosdriver: list the simulators: %w", err)
	}
	var listing struct {
		Devices map[string][]struct {
			UDID string `json:"udid"`
		} `json:"devices"`
	}
	if err := json.Unmarshal([]byte(result.Stdout), &listing); err != nil {
		return "", fmt.Errorf("iosdriver: read the simulator list: %w", err)
	}
	for runtime, devices := range listing.Devices {
		for _, d := range devices {
			if !strings.EqualFold(d.UDID, udid) {
				continue
			}
			match := simulatorRuntimeLabel.FindStringSubmatch(runtime)
			if match == nil {
				return "", fmt.Errorf("iosdriver: simulator %s belongs to the runtime %s, which is not an iOS runtime", udid, runtime)
			}
			return strings.ReplaceAll(match[1], "-", "."), nil
		}
	}
	return "", fmt.Errorf("iosdriver: simulator %s is not in the simulator list", udid)
}
