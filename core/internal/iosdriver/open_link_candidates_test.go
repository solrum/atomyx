package iosdriver_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
)

// openLinkCallerBudget is the caller deadline in the bounded-query
// tests. It is far longer than the share the candidate query may use,
// so an openLink that finishes inside it proves the query gave up
// early.
const openLinkCallerBudget = 2 * time.Second

// blockingAppLister stands in for a devicectl that never answers: it
// blocks until its context ends and records the deadline it was given.
type blockingAppLister struct {
	mu       sync.Mutex
	deadline time.Time
	bounded  bool
}

func (b *blockingAppLister) Run(ctx context.Context, _ string, _ ...string) (process.Result, error) {
	b.mu.Lock()
	b.deadline, b.bounded = ctx.Deadline()
	b.mu.Unlock()
	<-ctx.Done()
	return process.Result{}, ctx.Err()
}

func (b *blockingAppLister) queryDeadline() (time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.deadline, b.bounded
}

func TestIosDriver_OpenLink_Device_BlockedAppQueryOpensTheLinkWithoutCandidates(t *testing.T) {
	lister := &blockingAppLister{}
	conn := newDefaultFakeConn()
	d := iosdriver.New(conn, lister, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "DEV-1", Kind: iosdriver.KindDevice})

	ctx, cancel := context.WithTimeout(context.Background(), openLinkCallerBudget)
	defer cancel()
	callerDeadline, _ := ctx.Deadline()

	if err := d.OpenLink(ctx, "https://example.com", driver.OpenLinkOptions{}); err != nil {
		t.Fatalf("OpenLink() error = %v, want the link opened without candidates", err)
	}
	if ctx.Err() != nil {
		t.Fatalf("caller context ended (%v), want the candidate query to leave time for openLink", ctx.Err())
	}
	queryDeadline, bounded := lister.queryDeadline()
	if !bounded || !queryDeadline.Before(callerDeadline) {
		t.Fatalf("query deadline = %v (bounded %v), want one before the caller deadline %v", queryDeadline, bounded, callerDeadline)
	}
	want := map[string]any{"url": "https://example.com"}
	if got := conn.Calls()[0].args; !reflect.DeepEqual(got, want) {
		t.Fatalf("openLink args = %#v, want %#v", got, want)
	}
}

func TestIosDriver_OpenLink_Device_FailedAppQueryOpensTheLinkWithoutCandidates(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(
		process.ExactMatch("xcrun", "devicectl", "device", "info", "apps", "--device", "DEV-1", "--include-default-apps", "--json-output", "-"),
		process.Result{},
		errors.New("devicectl: device not paired"),
	)
	conn := newDefaultFakeConn()
	d := iosdriver.New(conn, runner, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "DEV-1", Kind: iosdriver.KindDevice})

	if err := d.OpenLink(context.Background(), "https://example.com", driver.OpenLinkOptions{}); err != nil {
		t.Fatalf("OpenLink() error = %v, want the link opened without candidates", err)
	}
	if len(runner.Invocations()) != 1 {
		t.Fatalf("invocations = %+v, want one app query", runner.Invocations())
	}
	want := map[string]any{"url": "https://example.com"}
	if got := conn.Calls()[0].args; !reflect.DeepEqual(got, want) {
		t.Fatalf("openLink args = %#v, want %#v", got, want)
	}
}

func TestIosDriver_OpenLink_Device_NeverSendsSpringboardAsACandidate(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(
		process.ExactMatch("xcrun", "devicectl", "device", "info", "apps", "--device", "DEV-1", "--include-default-apps", "--json-output", "-"),
		process.Result{Stdout: `{"result":{"apps":[{"bundleIdentifier":"com.apple.springboard","name":"SpringBoard"},{"bundleIdentifier":"dev.atomyx.demo","name":"Demo"}]}}`},
		nil,
	)
	conn := newDefaultFakeConn()
	d := iosdriver.New(conn, runner, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "DEV-1", Kind: iosdriver.KindDevice})

	if err := d.OpenLink(context.Background(), "https://example.com", driver.OpenLinkOptions{}); err != nil {
		t.Fatalf("OpenLink() error = %v", err)
	}
	candidates, _ := conn.Calls()[0].args["bundleIdCandidates"].([]string)
	if want := []string{"dev.atomyx.demo"}; !reflect.DeepEqual(candidates, want) {
		t.Fatalf("bundleIdCandidates = %#v, want %#v", candidates, want)
	}
}

func TestIosDriver_Hierarchy_Simulator_NeverSendsSpringboardAsACandidate(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(
		process.ExactMatch("xcrun", "simctl", "spawn", "SIM-1", "launchctl", "list"),
		process.Result{Stdout: "PID\tStatus\tLabel\n" +
			"90\t0\tUIKitApplication:com.apple.springboard[1a2b][100]\n" +
			"123\t0\tUIKitApplication:dev.atomyx.app[abcd][100]\n"},
		nil,
	)
	conn := newFakeConn()
	var got []string
	conn.Respond("dumpRawTree", func(args map[string]any) (map[string]any, error) {
		got, _ = args["bundleIdCandidates"].([]string)
		return map[string]any{"root": map[string]any{"elementType": "window"}}, nil
	})
	d := iosdriver.New(conn, runner, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "SIM-1", Kind: iosdriver.KindSimulator})

	if _, err := d.Hierarchy(context.Background()); err != nil {
		t.Fatalf("Hierarchy() error = %v", err)
	}
	if want := []string{"dev.atomyx.app"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("bundleIdCandidates = %#v, want %#v", got, want)
	}
}

func TestIosDriver_Hierarchy_Device_NeverSendsSpringboardAsACandidate(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(
		process.ExactMatch("xcrun", "devicectl", "device", "info", "apps", "--device", "DEV-1", "--include-default-apps", "--json-output", "-"),
		process.Result{Stdout: `{"result":{"apps":[{"bundleIdentifier":"dev.atomyx.demo","name":"Demo"},{"bundleIdentifier":"com.apple.springboard","name":"SpringBoard"}]}}`},
		nil,
	)
	conn := newFakeConn()
	var got []string
	conn.Respond("dumpRawTree", func(args map[string]any) (map[string]any, error) {
		got, _ = args["bundleIdCandidates"].([]string)
		return map[string]any{"root": map[string]any{"elementType": "window"}}, nil
	})
	d := iosdriver.New(conn, runner, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "DEV-1", Kind: iosdriver.KindDevice})

	if _, err := d.Hierarchy(context.Background()); err != nil {
		t.Fatalf("Hierarchy() error = %v", err)
	}
	if want := []string{"dev.atomyx.demo"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("bundleIdCandidates = %#v, want %#v", got, want)
	}
}
