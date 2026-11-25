package setup

import "context"

// AgentInstaller reads and changes whether the Atomyx agent is
// installed on an Android device.
type AgentInstaller interface {
	// AgentInstalled reports whether the agent package is installed on
	// the device with the given serial.
	AgentInstalled(ctx context.Context, serial string) (bool, error)
	// InstallAgent installs the agent from the resolved APK and brings
	// it up.
	InstallAgent(ctx context.Context, serial string) error
}

// AndroidAgentInstalledStepID is the stable identifier the step reports.
const AndroidAgentInstalledStepID = "android-agent-installed"

// AndroidAgentInstalledDeps is what the installed step reads and
// changes on the host and the device.
type AndroidAgentInstalledDeps struct {
	Installer   AgentInstaller
	Reinstaller AgentReinstaller
	APK         APKResolver
	Digests     AgentBuildDigests
	Services    AccessibilityReader
}

type androidAgentInstalledStep struct {
	serial string
	deps   AndroidAgentInstalledDeps
}

// agentBuild is how the installed agent compares with the local build.
type agentBuild int

const (
	agentBuildUnknown agentBuild = iota
	agentBuildSame
	agentBuildDifferent
)

const deviceRemedy = "Check that the device is connected and unlocked, then run atomyx setup again."

// NewAndroidAgentInstalledStep returns the step that requires the
// agent installed on the device to be the local build, compared by APK
// content. Its fix installs a missing agent or reinstalls one that
// differs, and states which accessibility services that disabled,
// because an install rebinds accessibility. When no local APK exists
// the step accepts any installed agent and its fix reports the
// android-apk step instead of attempting the install. When the
// installed APK cannot be read the step passes with a remedy, because
// a freshness check must never block setup.
func NewAndroidAgentInstalledStep(serial string, deps AndroidAgentInstalledDeps) Fixer {
	return androidAgentInstalledStep{serial: serial, deps: deps}
}

func (androidAgentInstalledStep) ID() string { return AndroidAgentInstalledStepID }

func (s androidAgentInstalledStep) Check(ctx context.Context) Result {
	installed, err := s.deps.Installer.AgentInstalled(ctx, s.serial)
	if err != nil {
		return failedFrom("could not tell whether the agent is installed", err, deviceRemedy)
	}
	if !installed {
		return Result{
			Status:  StatusManual,
			Message: "the agent is not installed on " + s.serial,
			Remedy:  "Run atomyx setup without --check to install it.",
		}
	}
	path, found := s.deps.APK.ResolveAgentAPK()
	if !found {
		return Result{Status: StatusOK, Message: "the agent is installed on " + s.serial}
	}
	switch s.compare(ctx, path) {
	case agentBuildSame:
		return Result{Status: StatusOK, Message: "the agent installed on " + s.serial + " matches the local build"}
	case agentBuildDifferent:
		return Result{
			Status:  StatusManual,
			Message: "the agent installed on " + s.serial + " differs from the local build at " + path,
			Remedy:  "Run atomyx setup without --check to reinstall it.",
		}
	default:
		return Result{
			Status:  StatusOK,
			Message: "the agent is installed on " + s.serial + ", but whether it matches the local build could not be checked",
			Remedy:  "If you rebuilt the agent, install it with adb -s " + s.serial + " install -r " + path + ", then run atomyx setup again.",
		}
	}
}

func (s androidAgentInstalledStep) compare(ctx context.Context, path string) agentBuild {
	local, err := s.deps.Digests.LocalAgentDigest(path)
	if err != nil {
		return agentBuildUnknown
	}
	installed, err := s.deps.Digests.InstalledAgentDigest(ctx, s.serial)
	if err != nil {
		return agentBuildUnknown
	}
	if local == installed {
		return agentBuildSame
	}
	return agentBuildDifferent
}

func (s androidAgentInstalledStep) Fix(ctx context.Context) Result {
	if _, found := s.deps.APK.ResolveAgentAPK(); !found {
		return Result{
			Status:  StatusManual,
			Message: "the agent APK was not found, so the agent cannot be installed",
			Remedy:  "Resolve the " + AndroidAPKStepID + " step first, then run atomyx setup again.",
		}
	}
	_, before, err := s.deps.Services.AccessibilityServices(ctx, s.serial)
	if err != nil {
		return failedFrom("could not read the enabled accessibility services", err, deviceRemedy)
	}
	installed, err := s.deps.Installer.AgentInstalled(ctx, s.serial)
	if err != nil {
		return failedFrom("could not tell whether the agent is installed", err, deviceRemedy)
	}
	const installRemedy = "Check the adb output, make sure the device is unlocked and allows installs over USB, then run atomyx setup again."
	if !installed {
		if err := s.deps.Installer.InstallAgent(ctx, s.serial); err != nil {
			return failedFrom("could not install the agent", err, installRemedy)
		}
		return Result{Status: StatusFixed, Message: withDisabledServices("installed the agent on "+s.serial, before)}
	}
	// A plain install keeps an agent that already answers, so an agent
	// that differs from the local build needs the forced reinstall.
	if err := s.deps.Reinstaller.ReinstallAgent(ctx, s.serial); err != nil {
		return failedFrom("could not reinstall the agent", err, installRemedy)
	}
	return Result{Status: StatusFixed, Message: withDisabledServices("reinstalled the agent on "+s.serial+" from the local build", before)}
}
