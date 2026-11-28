package device

import (
	"context"
	"errors"

	"dev.atomyx/internal/androiddriver"
	"dev.atomyx/internal/orchestra"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/transport"
	"dev.atomyx/internal/version"
)

// AndroidAgentSetupDeps configures an AndroidAgentSetup.
type AndroidAgentSetupDeps struct {
	Runner process.Runner
	Clock  orchestra.Clock
	// APKPath is the agent APK to install. Empty falls back to the
	// ATOMYX_ANDROID_APK environment variable, then to the built
	// output in the source tree, then to BundledAPK.
	APKPath string
	// BundledAPK is the agent APK shipped with a release install. Empty
	// means the install ships none.
	BundledAPK string
}

// AndroidAgentSetup reads and repairs the Atomyx agent on an Android
// device for the setup command. It reaches the agent through adb and
// the agent's HTTP routes, never through a driver, so a broken agent
// cannot fail a connect. Every method takes the serial of the device
// it acts on.
type AndroidAgentSetup struct {
	runner     process.Runner
	clock      orchestra.Clock
	apkPath    string
	bundledAPK string
}

// NewAndroidAgentSetup returns an AndroidAgentSetup. A nil Clock
// defaults to orchestra.SystemClock{}.
func NewAndroidAgentSetup(deps AndroidAgentSetupDeps) *AndroidAgentSetup {
	clk := deps.Clock
	if clk == nil {
		clk = orchestra.SystemClock{}
	}
	return &AndroidAgentSetup{runner: deps.Runner, clock: clk, apkPath: deps.APKPath, bundledAPK: deps.BundledAPK}
}

// ResolveAgentAPK reports the agent APK path and whether a file exists
// there, resolved the way the agent launcher resolves it.
func (s *AndroidAgentSetup) ResolveAgentAPK() (string, bool) {
	return androiddriver.ResolveAgentAPK(s.apkPath, s.bundledAPK)
}

// agentSession is the launcher and HTTP client of one call, together
// with the release that removes the adb forward when the call created
// it. A forward that existed before the call stays.
type agentSession struct {
	launcher *androiddriver.AgentLauncher
	client   *transport.HTTPClient
	release  func()
}

// open forwards the agent port of the device with the given serial and
// returns the session that reaches it. The caller must call release.
func (s *AndroidAgentSetup) open(ctx context.Context, serial string) (agentSession, error) {
	hostPort, created, err := androiddriver.EnsureForward(ctx, s.runner, serial, androidControlPort)
	if err != nil {
		return agentSession{}, adbFailure(err)
	}
	launcher, client := launcherForForward(s.runner, s.clock, serial, s.apkPath, s.bundledAPK, hostPort)
	release := func() {}
	if created {
		release = func() {
			// A forward left behind is harmless, so a failed removal is
			// not worth failing the step that already finished.
			_ = androiddriver.RemoveForward(context.WithoutCancel(ctx), s.runner, serial, hostPort)
		}
	}
	return agentSession{launcher: launcher, client: client, release: release}, nil
}

// AgentInstalled reports whether the agent package is installed.
func (s *AndroidAgentSetup) AgentInstalled(ctx context.Context, serial string) (bool, error) {
	installed, err := androiddriver.NewAgentInspector(s.runner, serial).Installed(ctx)
	return installed, adbFailure(err)
}

// InstallAgent installs the agent when it is not already answering and
// brings it up.
func (s *AndroidAgentSetup) InstallAgent(ctx context.Context, serial string) error {
	session, err := s.open(ctx, serial)
	if err != nil {
		return err
	}
	defer session.release()
	return adbFailure(session.launcher.EnsureRunning(ctx))
}

// ReinstallAgent replaces the agent with the resolved APK even when it
// is answering.
func (s *AndroidAgentSetup) ReinstallAgent(ctx context.Context, serial string) error {
	session, err := s.open(ctx, serial)
	if err != nil {
		return err
	}
	defer session.release()
	return adbFailure(session.launcher.Reinstall(ctx))
}

// StartAgent starts the installed agent and waits for it to answer,
// without reinstalling it or changing the accessibility setting.
func (s *AndroidAgentSetup) StartAgent(ctx context.Context, serial string) error {
	session, err := s.open(ctx, serial)
	if err != nil {
		return err
	}
	defer session.release()
	return adbFailure(session.launcher.Start(ctx))
}

// AccessibilityServices reports whether the Atomyx accessibility
// service is enabled and which other services are.
func (s *AndroidAgentSetup) AccessibilityServices(ctx context.Context, serial string) (agentEnabled bool, others []string, err error) {
	agentEnabled, others, err = androiddriver.NewAgentInspector(s.runner, serial).AccessibilityServices(ctx)
	return agentEnabled, others, adbFailure(err)
}

// EnableAgentAccessibility makes the Atomyx accessibility service the
// only enabled one.
func (s *AndroidAgentSetup) EnableAgentAccessibility(ctx context.Context, serial string) error {
	session, err := s.open(ctx, serial)
	if err != nil {
		return err
	}
	defer session.release()
	return adbFailure(session.launcher.EnableAccessibility(ctx))
}

// AgentHealth asks the agent's health route whether it is ready and
// has its accessibility service bound. An agent that answers with an
// error status is reported as not ready. An error is returned only when
// the agent cannot be reached.
func (s *AndroidAgentSetup) AgentHealth(ctx context.Context, serial string) (ready, accessibilityConnected bool, err error) {
	session, err := s.open(ctx, serial)
	if err != nil {
		return false, false, err
	}
	defer session.release()
	health, err := session.client.Health(ctx)
	var agentErr *transport.AgentError
	if errors.As(err, &agentErr) {
		return false, false, nil
	}
	if err != nil {
		return false, false, agentUnreachable(err)
	}
	return health.Ok, health.AccessibilityConnected, nil
}

// AgentProtocol reads the protocol version the agent reports on its
// ping route, together with the version this host requires. An agent
// that answers with an error status predates the route and counts as
// version 0. An error is returned only when the agent cannot be
// reached.
func (s *AndroidAgentSetup) AgentProtocol(ctx context.Context, serial string) (agent, host int, err error) {
	session, err := s.open(ctx, serial)
	if err != nil {
		return 0, 0, err
	}
	defer session.release()
	pong, pingErr := session.client.Ping(ctx)
	agentVersion, known := androiddriver.PingedProtocolVersion(pong, pingErr)
	if !known {
		return 0, 0, agentUnreachable(pingErr)
	}
	return agentVersion, version.AgentProtocolVersion, nil
}
