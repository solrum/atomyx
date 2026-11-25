package iosdriver

import (
	"context"
	"errors"
	"testing"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

// killedBuildRunner models an xcodebuild that runs until its context
// ends and is then killed, leaving partial output that alone would
// classify as a compile failure. started, when set, runs once the
// build has begun.
type killedBuildRunner struct {
	started func()
}

func (r *killedBuildRunner) Run(ctx context.Context, _ string, _ ...string) (process.Result, error) {
	if r.started != nil {
		r.started()
	}
	<-ctx.Done()
	return process.Result{
		Stdout:   "/p/Tests/AtomyxDriverAgent.swift:42:9: error: cannot find 'missingHelper' in scope\n",
		ExitCode: -1,
	}, errors.New("signal: killed")
}

func newKilledBuildLauncher(r *killedBuildRunner, buildTimeoutMs int64) *XctestLauncher {
	return &XctestLauncher{proc: r, cfg: LaunchConfig{Kind: KindSimulator, UDID: "SIM-1", BuildTimeoutMs: buildTimeoutMs}}
}

func TestBuild_StoppedByContextIsNotASetupFailure(t *testing.T) {
	const longBuildMs = 60_000

	t.Run("caller cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		l := newKilledBuildLauncher(&killedBuildRunner{started: cancel}, longBuildMs)

		err := l.build(ctx, "/p/AtomyxDriver.xcodeproj", "/p/build")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("build() error = %v, want one wrapping context.Canceled", err)
		}
		got := ProvisionFailure("SIM-1", err)
		if code, _, _ := diag.Describe(got); !errors.Is(got, context.Canceled) || code == diag.CodeAgentSetupFailed {
			t.Errorf("ProvisionFailure() = %v (code %q), want the context error passed through", got, code)
		}
	})

	t.Run("caller deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 0)
		defer cancel()
		l := newKilledBuildLauncher(&killedBuildRunner{}, longBuildMs)

		err := l.build(ctx, "/p/AtomyxDriver.xcodeproj", "/p/build")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("build() error = %v, want one wrapping context.DeadlineExceeded", err)
		}
		var launchErr *XctestLauncherError
		if errors.As(err, &launchErr) {
			t.Errorf("build() error carries launcher code %q, want a plain context error", launchErr.Code)
		}
	})

	t.Run("own build timeout", func(t *testing.T) {
		l := newKilledBuildLauncher(&killedBuildRunner{}, 1)

		err := l.build(context.Background(), "/p/AtomyxDriver.xcodeproj", "/p/build")
		var launchErr *XctestLauncherError
		if !errors.As(err, &launchErr) || launchErr.Code != XctestErrBuildTimeout {
			t.Fatalf("build() error = %v, want launcher code %q", err, XctestErrBuildTimeout)
		}
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			t.Errorf("build() error = %v, want no caller context error", err)
		}
		code, _, remedy := diag.Describe(ProvisionFailure("SIM-1", err))
		if code != diag.CodeRunnerBuildTimeout || remedy == "" {
			t.Errorf("ProvisionFailure() = %s %q, want %s with a remedy", code, remedy, diag.CodeRunnerBuildTimeout)
		}
	})
}
