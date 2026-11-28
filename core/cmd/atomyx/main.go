// Command atomyx is the CLI binary: it parses argv, routes to a
// module command, and runs it against real connected devices.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"dev.atomyx/cmd/internal/browseropen"
	"dev.atomyx/cmd/internal/runnerprovision"
	"dev.atomyx/cmd/internal/sessionwire"
	"dev.atomyx/internal/assets"
	"dev.atomyx/internal/cli"
	"dev.atomyx/internal/device"
	"dev.atomyx/internal/logging"
	"dev.atomyx/internal/orchestra"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/shard"
	"dev.atomyx/internal/shutdown"
)

func main() {
	procRunner := process.NewExec()
	background := process.NewExecBackground()
	clock := orchestra.SystemClock{}
	logger := logging.FromEnvOr(logging.LevelWarn)
	// This scan backs list-devices and also resolves an iOS --device
	// udid to a simulator or a physical device. list-devices renders
	// devices for a human to read, so it scans
	// iOS through IosBootedSimulatorProbe rather than IosProbe, because
	// the probe the sidecar uses for device selection appends a
	// runtime-label suffix to each simulator's name and reorders booted
	// simulators first, which a plain device listing should not do.
	probe := device.NewCompositeProbe(
		logger,
		device.NewAndroidAdbProbe(procRunner),
		device.NewIosBootedSimulatorProbe(procRunner),
	)
	share := assets.FromEnvironment()
	bundledAPK, _ := share.AndroidAPK()
	iosSources := device.NewIosSources(device.IosSourcesDeps{Share: share, Runner: procRunner, Logger: logger})
	provisioner, keeper := runnerprovision.New(procRunner, background, clock, logger, share, iosSources)
	factory := device.NewDriverFactory(device.DriverFactoryDeps{Runner: procRunner, Background: background, Clock: clock, Logger: logger, Provisioner: provisioner, OwnAndroidForwards: true})
	recorder := device.NewScreenRecorder(device.RecorderDeps{Runner: procRunner, Background: background, Logger: logger})

	var shards shard.Launcher
	selfExecutable, err := os.Executable()
	if err == nil {
		shards = shard.NewProcessLauncher(background, selfExecutable)
	}

	sessionDeps, err := sessionwire.Deps(procRunner, clock, logger, "", "cli")
	if err != nil {
		fmt.Fprintf(os.Stderr, "atomyx: %v\n", err)
		os.Exit(1)
	}
	sessionDeps.Preparer = provisioner

	deps := cli.Deps{
		Probe: probe,
		Booters: []device.Booter{
			device.NewSimulatorBooter(procRunner),
			device.NewEmulatorBooter(device.EmulatorBooterDeps{Runner: procRunner, Clock: clock, SDKRoots: androidSDKRoots()}),
		},
		Runners:      device.TunnelRunnerIdentifier{Background: background, Clock: clock},
		Factory:      factory,
		Clock:        clock,
		Logger:       logger,
		Stdout:       os.Stdout,
		Stderr:       os.Stderr,
		Browser:      browseropen.New(procRunner, runtime.GOOS),
		Stdin:        os.Stdin,
		Session:      sessionDeps,
		Recorder:     recorder,
		Shards:       shards,
		Timeouts:     sessionwire.ResolveTimeouts(sessionwire.LoadConfigBestEffort(logger), os.Getenv, logger),
		IosSources:   iosSources,
		AndroidAgent: device.NewAndroidAgentSetup(device.AndroidAgentSetupDeps{Runner: procRunner, Clock: clock, BundledAPK: bundledAPK}),
		HostCommand: func(ctx context.Context, name string, args ...string) (string, error) {
			res, err := procRunner.Run(ctx, name, args...)
			return res.Stdout + res.Stderr, err
		},
		Executable: selfExecutable,
		Invoked:    os.Args[0],
		PathEnv:    os.Getenv("PATH"),
		Debug:      os.Getenv("ATOMYX_DEBUG") == "1",
	}
	deps.StdinTerminal = stdinIsTerminal()

	// A plain cli.Run would leave Ctrl-C during a run or suite command
	// killing the process immediately, skipping every deferred driver
	// Disconnect and adb-forward, XCUITest, or netcapture teardown a
	// command has already started. Trapping SIGINT and SIGTERM here
	// and threading the cancelable context through RunContext instead
	// lets those defers run on the way out. The command writes its
	// report and flushes its logs before RunContext returns, and the
	// watchdog only fires once the whole grace period has lapsed, so
	// a flush that finishes in time is never cut short.
	ctx, cancel := context.WithCancelCause(context.Background())
	sigCh := make(chan os.Signal, 1)
	cleanup := runnerprovision.Cleanup(keeper, nil)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	stopGrace := cli.StopGrace(os.Args[1:])
	go func() {
		sig := <-sigCh
		shutdown.HandleStop(clock, sig, shutdown.StopHooks{Cancel: func() { cancel(shutdown.InterruptCause(sig)) }, Cleanup: cleanup, Exit: os.Exit, Grace: stopGrace})
	}()

	// cancel deliberately does not run before this os.Exit: the process
	// is terminating either way, and cancel only releases in-process
	// context bookkeeping the OS reclaims regardless.
	code := cli.RunContext(ctx, os.Args[1:], deps)
	// Closing a session leaves its runner running, so the process stops
	// the runners it owns itself before it exits.
	if !shutdown.Bounded(ctx, clock, shutdown.GracePeriod, cleanup) {
		fmt.Fprintln(os.Stderr, "atomyx: runner cleanup did not finish in time")
	}
	//nolint:gocritic // see the comment above
	os.Exit(code)
}

// stdinIsTerminal reports whether standard input is an interactive
// terminal rather than a pipe or a file.
func stdinIsTerminal() bool {
	info, err := os.Stdin.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// androidSDKRoots lists the Android SDK directories the environment
// names, which the emulator booter searches when emulator is not on
// PATH.
func androidSDKRoots() []string {
	var roots []string
	for _, key := range []string{"ANDROID_HOME", "ANDROID_SDK_ROOT"} {
		if v := os.Getenv(key); v != "" {
			roots = append(roots, v)
		}
	}
	return roots
}
