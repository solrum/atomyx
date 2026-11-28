package device

import (
	"context"
	"testing"
	"time"

	"dev.atomyx/internal/process"
	"dev.atomyx/internal/version"
)

// gatedRunner holds every unpack until release is closed or the
// command's context ends, so a test can observe callers while an
// unpack is in flight.
type gatedRunner struct {
	*sourcesRunner
	started chan struct{}
	release chan struct{}
}

func newGatedRunner() *gatedRunner {
	return &gatedRunner{
		sourcesRunner: &sourcesRunner{xcode: testXcodeBuild, runtime: "18-2"},
		started:       make(chan struct{}, 8),
		release:       make(chan struct{}),
	}
}

func (g *gatedRunner) Run(ctx context.Context, name string, args ...string) (process.Result, error) {
	if name == "ditto" {
		g.started <- struct{}{}
		select {
		case <-g.release:
		case <-ctx.Done():
			return process.Result{}, ctx.Err()
		}
	}
	return g.sourcesRunner.Run(ctx, name, args...)
}

func TestIosSourcesAnotherTargetDoesNotWaitForAnUnpack(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := newGatedRunner()
	sources := newTestSources(t, share, cache, runner)

	simulator := make(chan IosSource, 1)
	go func() {
		simulator <- sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	}()
	<-runner.started

	device := make(chan IosSource, 1)
	go func() {
		device <- sources.Resolve(context.Background(), "DEVICE-1", IosAgentKindDevice, "", "")
	}()
	select {
	case got := <-device:
		if got.ProjectDir == "" {
			t.Fatalf("the device target resolved to %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a device target waited for the simulator's unpack")
	}

	close(runner.release)
	if got := <-simulator; got.PrebuiltBuildDir == "" {
		t.Fatalf("the simulator resolved to %+v", got)
	}
}

func TestIosSourcesACanceledWaiterReturnsWhileTheTargetUnpacks(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := newGatedRunner()
	sources := newTestSources(t, share, cache, runner)

	leader := make(chan IosSource, 1)
	go func() {
		leader <- sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "")
	}()
	<-runner.started

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	waiter := make(chan IosSource, 1)
	go func() { waiter <- sources.Resolve(ctx, testSimUDID, IosAgentKindSimulator, "", "") }()
	select {
	case got := <-waiter:
		if got != (IosSource{}) {
			t.Fatalf("a canceled waiter resolved to %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a canceled waiter kept waiting for the unpack")
	}

	close(runner.release)
	if got := <-leader; got.PrebuiltBuildDir == "" {
		t.Fatalf("the leader resolved to %+v", got)
	}
	if n := runner.count("ditto"); n != 1 {
		t.Fatalf("ditto ran %d times, want 1", n)
	}
}

func TestIosSourcesTwoTargetsShareOneUnpack(t *testing.T) {
	share, cache := bundledShare(t, testManifest(version.AgentProtocolVersion))
	runner := newGatedRunner()
	sources := newTestSources(t, share, cache, runner)
	other := "SIM-0002"
	runner.sourcesRunner.extraUDID = other

	results := make(chan IosSource, 2)
	go func() { results <- sources.Resolve(context.Background(), testSimUDID, IosAgentKindSimulator, "", "") }()
	<-runner.started
	go func() { results <- sources.Resolve(context.Background(), other, IosAgentKindSimulator, "", "") }()
	time.Sleep(50 * time.Millisecond)
	close(runner.release)

	first, second := <-results, <-results
	if first.PrebuiltBuildDir == "" || first != second {
		t.Fatalf("the targets resolved to %+v and %+v, want the same runner", first, second)
	}
	if n := runner.count("ditto"); n != 1 {
		t.Fatalf("ditto ran %d times for one runner, want 1", n)
	}
}
