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

// IosRunnerSources chooses where the iOS runner of a target comes from.
// Peek reports the choice without changing the machine, and Resolve
// prepares the files the choice names.
type IosRunnerSources interface {
	Peek(ctx context.Context, udid string, kind device.IosAgentKind, configured, env string) device.IosSource
	Resolve(ctx context.Context, udid string, kind device.IosAgentKind, configured, env string) device.IosSource
}

// iosProjectEntry registers the project step. Where the runner comes
// from is decided inside the step, not while the list is built, so a
// check run that must not change the machine, and a run that is
// interrupted, never pay for or are blocked by the choice.
func iosProjectEntry(t setupTarget) setup.Entry {
	return setup.Entry{
		Step:     lazyIOSProjectStep{target: t},
		Requires: []string{setup.IOSXcodeStepID},
	}
}

// lazyIOSProjectStep resolves the runner source when it runs. Check
// only looks at where the source would be, so it never unpacks or
// copies bundled files. Fix prepares them with the run's context.
type lazyIOSProjectStep struct{ target setupTarget }

func (lazyIOSProjectStep) ID() string { return setup.IOSProjectStepID }

func (l lazyIOSProjectStep) Check(ctx context.Context) setup.Result {
	source := l.sources().Peek(ctx, l.target.DeviceID, iosAgentKind(l.target), "", os.Getenv("ATOMYX_IOS_DRIVER_DIR"))
	return l.step(source).Check(ctx)
}

func (l lazyIOSProjectStep) Fix(ctx context.Context) setup.Result {
	source := l.sources().Resolve(ctx, l.target.DeviceID, iosAgentKind(l.target), "", os.Getenv("ATOMYX_IOS_DRIVER_DIR"))
	if ctx.Err() != nil {
		return setup.Result{
			Status:  setup.StatusFailed,
			Message: "the run was interrupted before the iOS driver sources were prepared",
			Remedy:  "Run atomyx setup again.",
		}
	}
	return l.step(source).Fix(ctx)
}

// sources returns the configured chooser. A nil one serves a source
// checkout only, which a nil *device.IosSources does.
func (l lazyIOSProjectStep) sources() IosRunnerSources {
	if l.target.Deps.IosSources == nil {
		return (*device.IosSources)(nil)
	}
	return l.target.Deps.IosSources
}

func (l lazyIOSProjectStep) step(source device.IosSource) setup.Fixer {
	t := l.target
	cfg := setup.IOSProjectConfig{
		ProjectDir: source.ProjectDir,
		Prebuilt:   source.PrebuiltBuildDir != "",
		BundleID:   os.Getenv("ATOMYX_BUNDLE_ID"),
		DevTeam:    os.Getenv("ATOMYX_DEV_TEAM"),
	}
	return setup.NewIOSProjectStep(cfg, t.Deps.toolLocator(), t.Deps.projectFileReader(), t.Deps.hostCommandRunner())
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
