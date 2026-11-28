package cli

import (
	"context"
	"errors"
	"os"
	"strings"

	"dev.atomyx/internal/device"
	"dev.atomyx/internal/setup"
)

var errHostCommandMissing = errors.New("this build cannot run host commands")

// hostToolOutput answers the iOS setup ports by running host tools
// through the command runner the composition root supplied.
type hostToolOutput struct{ run HostCommand }

func (h hostToolOutput) DeveloperDir(ctx context.Context) (string, error) {
	if h.run == nil {
		return "", errHostCommandMissing
	}
	out, err := h.run(ctx, "xcode-select", "-p")
	return strings.TrimSpace(out), err
}

func (h hostToolOutput) CodeSigningIdentities(ctx context.Context) (string, error) {
	if h.run == nil {
		return "", errHostCommandMissing
	}
	return h.run(ctx, "security", "find-identity", "-v", "-p", "codesigning")
}

func (h hostToolOutput) RunHostCommand(ctx context.Context, name string, args ...string) (string, error) {
	if h.run == nil {
		return "", errHostCommandMissing
	}
	return h.run(ctx, name, args...)
}

// osProjectFiles reads driver project files from the local disk.
type osProjectFiles struct{}

func (osProjectFiles) ReadProjectFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (d Deps) hostCommandRunner() setup.HostCommandRunner {
	return hostToolOutput{run: d.HostCommand}
}

func (d Deps) projectFileReader() setup.ProjectFileReader {
	return osProjectFiles{}
}

func (d Deps) developerDirReader() setup.DeveloperDirReader {
	return hostToolOutput{run: d.HostCommand}
}

func (d Deps) signingIdentityLister() setup.SigningIdentityLister {
	return hostToolOutput{run: d.HostCommand}
}

// iosTarget classifies the resolved device the way the runner
// provisioner does: a simulator kind is a simulator and any other
// resolved kind is a physical device. A target that was not resolved
// stays unknown.
func iosTarget(t setupTarget) setup.IOSTarget {
	switch t.Kind {
	case "":
		return setup.IOSTargetUnknown
	case device.KindSimulator:
		return setup.IOSTargetSimulator
	default:
		return setup.IOSTargetPhysical
	}
}

func iosXcodeEntry(t setupTarget) setup.Entry {
	return setup.Entry{Step: setup.NewIOSXcodeStep(t.Deps.toolLocator(), t.Deps.developerDirReader())}
}

// iosAgentKind maps the resolved target to the kind the runner source
// choice takes. A target that was not resolved stays unknown, which
// never selects the prebuilt runner.
func iosAgentKind(t setupTarget) device.IosAgentKind {
	switch iosTarget(t) {
	case setup.IOSTargetSimulator:
		return device.IosAgentKindSimulator
	case setup.IOSTargetPhysical:
		return device.IosAgentKindDevice
	default:
		return ""
	}
}

func iosProjectEntry(t setupTarget) setup.Entry {
	source := t.Deps.IosSources.Resolve(context.Background(), t.DeviceID, iosAgentKind(t), "", os.Getenv("ATOMYX_IOS_DRIVER_DIR"))
	cfg := setup.IOSProjectConfig{
		ProjectDir: source.ProjectDir,
		Prebuilt:   source.PrebuiltBuildDir != "",
		BundleID:   os.Getenv("ATOMYX_BUNDLE_ID"),
		DevTeam:    os.Getenv("ATOMYX_DEV_TEAM"),
	}
	return setup.Entry{
		Step:     setup.NewIOSProjectStep(cfg, t.Deps.toolLocator(), t.Deps.projectFileReader(), t.Deps.hostCommandRunner()),
		Requires: []string{setup.IOSXcodeStepID},
	}
}

func iosIproxyEntry(t setupTarget) setup.Entry {
	return setup.Entry{Step: setup.NewIOSIproxyStep(iosTarget(t), t.Deps.toolLocator())}
}

func iosSigningTeamEntry(t setupTarget) setup.Entry {
	return setup.Entry{Step: setup.NewIOSSigningTeamStep(iosTarget(t), os.Getenv("ATOMYX_DEV_TEAM"), t.Deps.signingIdentityLister())}
}

func iosSigningStyleEntry(t setupTarget) setup.Entry {
	cfg := setup.IOSSigningStyleConfig{
		Style:               os.Getenv("ATOMYX_CODE_SIGN_STYLE"),
		ProvisioningProfile: os.Getenv("ATOMYX_PROVISIONING_PROFILE_SPECIFIER"),
		Team:                os.Getenv("ATOMYX_DEV_TEAM"),
	}
	return setup.Entry{Step: setup.NewIOSSigningStyleStep(iosTarget(t), cfg, t.Deps.signingIdentityLister())}
}
