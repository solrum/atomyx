package setup

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// ProjectFileReader reads a file of the iOS driver project.
type ProjectFileReader interface {
	// ReadProjectFile returns the content of the file at path. When the
	// file does not exist the error wraps fs.ErrNotExist.
	ReadProjectFile(path string) ([]byte, error)
}

// HostCommandRunner runs a command line tool on the host.
type HostCommandRunner interface {
	// RunHostCommand runs name with args and returns the combined
	// standard output and standard error. A tool that cannot start or
	// exits with a non-zero status returns an error.
	RunHostCommand(ctx context.Context, name string, args ...string) (string, error)
}

// IOSProjectStepID is the stable identifier the step reports.
const IOSProjectStepID = "ios-project"

// DefaultIOSBundleID is the bundle id the driver project is generated
// with when the operator requests none.
const DefaultIOSBundleID = "dev.atomyx.driver.host"

const (
	bundleIDEnvVar     = "ATOMYX_BUNDLE_ID"
	iosDriverDirEnvVar = "ATOMYX_IOS_DRIVER_DIR"
	iosProjectFile     = "AtomyxDriver.xcodeproj"
	iosHostAppProduct  = "AtomyxHostApp"
	xcodegenRemedy     = "Install it with brew install xcodegen, then run atomyx setup again."
)

// IOSProjectConfig is what the project step needs to know about the
// driver project it prepares.
type IOSProjectConfig struct {
	// ProjectDir is the platforms/ios-agent directory, empty when it
	// was not found.
	ProjectDir string
	// BundleID is the bundle id the project must be generated with.
	// Empty selects DefaultIOSBundleID.
	BundleID string
	// DevTeam is passed to the generation when set. The check ignores
	// it because every build overrides the team.
	DevTeam string
}

type iosProjectStep struct {
	cfg   IOSProjectConfig
	tools ToolLocator
	files ProjectFileReader
	run   HostCommandRunner
}

// NewIOSProjectStep returns the step that requires the generated Xcode
// project of the iOS driver to exist with the requested bundle id,
// which generation bakes into the project and no build overrides. Its
// fix runs the driver directory's generate target, which needs
// xcodegen on the host search path. When xcodegen is missing the fix
// reports the install command and installs nothing.
func NewIOSProjectStep(cfg IOSProjectConfig, tools ToolLocator, files ProjectFileReader, run HostCommandRunner) Fixer {
	cfg.ProjectDir = strings.TrimSpace(cfg.ProjectDir)
	cfg.BundleID = strings.TrimSpace(cfg.BundleID)
	cfg.DevTeam = strings.TrimSpace(cfg.DevTeam)
	if cfg.BundleID == "" {
		cfg.BundleID = DefaultIOSBundleID
	}
	return iosProjectStep{cfg: cfg, tools: tools, files: files, run: run}
}

func (iosProjectStep) ID() string { return IOSProjectStepID }

func (s iosProjectStep) Check(context.Context) Result {
	if s.cfg.ProjectDir == "" {
		return s.missingDir()
	}
	ids, err := s.generatedBundleIDs()
	if errors.Is(err, fs.ErrNotExist) {
		return s.needsGeneration("the iOS driver project has not been generated in " + s.cfg.ProjectDir)
	}
	if err != nil {
		return failedFrom("could not read the iOS driver project", err,
			"Check that "+s.pbxprojPath()+" is readable, then run atomyx setup again.")
	}
	if s.matches(ids) {
		return Result{Status: StatusOK, Message: "the iOS driver project is generated for the bundle id " + s.cfg.BundleID}
	}
	return s.needsGeneration(s.mismatch(ids))
}

func (s iosProjectStep) Fix(ctx context.Context) Result {
	if s.cfg.ProjectDir == "" {
		return s.missingDir()
	}
	if _, found := s.tools.Locate("xcodegen"); !found {
		return Result{Status: StatusManual, Message: "xcodegen was not found on PATH, so the iOS driver project cannot be generated", Remedy: xcodegenRemedy}
	}
	args := []string{"-C", s.cfg.ProjectDir, "generate", "BUNDLE_ID=" + s.cfg.BundleID}
	if s.cfg.DevTeam != "" {
		args = append(args, "DEV_TEAM="+s.cfg.DevTeam)
	}
	const retry = "Check that xcodegen runs and that project.yml in the driver directory is valid, then run atomyx setup again."
	if out, err := s.run.RunHostCommand(ctx, "make", args...); err != nil {
		result := failedFrom("could not generate the iOS driver project", err, retry)
		if tail := lastLine(out); tail != "" {
			result.Message += ". The generator said: " + tail
		}
		return result
	}
	ids, err := s.generatedBundleIDs()
	if err != nil {
		return failedFrom("generated the iOS driver project but could not read it back", err, retry)
	}
	if !s.matches(ids) {
		return Result{Status: StatusFailed, Message: "generated the iOS driver project, but " + s.mismatch(ids), Remedy: retry}
	}
	return Result{Status: StatusFixed, Message: "generated the iOS driver project for the bundle id " + s.cfg.BundleID}
}

func (s iosProjectStep) missingDir() Result {
	return Result{
		Status:  StatusManual,
		Message: "the iOS driver directory platforms/ios-agent was not found",
		Remedy:  "Run export " + iosDriverDirEnvVar + "=<path> with the absolute path of platforms/ios-agent in an Atomyx checkout, then run atomyx setup again.",
	}
}

// needsGeneration reports a project that must be generated, naming the
// missing generator up front so a check run already gives the full
// remedy.
func (s iosProjectStep) needsGeneration(message string) Result {
	if _, found := s.tools.Locate("xcodegen"); !found {
		return Result{Status: StatusManual, Message: message + ", and xcodegen was not found on PATH", Remedy: xcodegenRemedy}
	}
	return Result{
		Status:  StatusManual,
		Message: message,
		Remedy:  "Run atomyx setup without --check to generate it. Set " + bundleIDEnvVar + " first to use a bundle id other than " + DefaultIOSBundleID + ".",
	}
}

func (s iosProjectStep) mismatch(ids []string) string {
	if len(ids) == 0 {
		return "the bundle id of the iOS driver project could not be read, and " + s.cfg.BundleID + " is requested"
	}
	return "the iOS driver project was generated for the bundle id " + strings.Join(ids, ", ") + ", and " + s.cfg.BundleID + " is requested"
}

func (s iosProjectStep) matches(ids []string) bool {
	return len(ids) == 1 && ids[0] == s.cfg.BundleID
}

func (s iosProjectStep) pbxprojPath() string {
	return filepath.Join(s.cfg.ProjectDir, iosProjectFile, "project.pbxproj")
}

// generatedBundleIDs reads the bundle ids of the host app target from
// the generated project itself rather than from a record of the last
// generation, because the project can also be regenerated by hand and
// only the project decides what a build signs.
func (s iosProjectStep) generatedBundleIDs() ([]string, error) {
	content, err := s.files.ReadProjectFile(s.pbxprojPath())
	if err != nil {
		return nil, err
	}
	return HostAppBundleIDs(string(content)), nil
}

var (
	buildSettingsBlock = regexp.MustCompile(`(?s)buildSettings = \{(.*?)\n\s*\};`)
	productNameSetting = regexp.MustCompile(`(?m)^\s*PRODUCT_NAME = "?([^";]*)"?;`)
	bundleIDSetting    = regexp.MustCompile(`(?m)^\s*PRODUCT_BUNDLE_IDENTIFIER = "?([^";]*)"?;`)
)

// HostAppBundleIDs returns the distinct bundle ids, in first-seen
// order, of the build configurations of the driver host app in the
// content of a project.pbxproj file. A configuration is the host app's
// when its product name is the host app product.
func HostAppBundleIDs(pbxproj string) []string {
	var ids []string
	seen := map[string]bool{}
	for _, block := range buildSettingsBlock.FindAllStringSubmatch(pbxproj, -1) {
		name := productNameSetting.FindStringSubmatch(block[1])
		id := bundleIDSetting.FindStringSubmatch(block[1])
		if name == nil || name[1] != iosHostAppProduct || id == nil || seen[id[1]] {
			continue
		}
		seen[id[1]] = true
		ids = append(ids, id[1])
	}
	return ids
}

func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
