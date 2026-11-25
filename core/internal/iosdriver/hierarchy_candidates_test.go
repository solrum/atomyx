package iosdriver_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
)

const simulatorListApps = "xcrun simctl listapps 'SIM-1' | plutil -convert json -o - -- -"

// dumpCandidates records the bundleIdCandidates of every dumpRawTree
// call, nil for a call that carried none.
func dumpCandidates(conn *fakeConn) [][]string {
	var out [][]string
	for _, call := range conn.Calls() {
		if call.cmdType != "dumpRawTree" {
			continue
		}
		candidates, _ := call.args["bundleIdCandidates"].([]string)
		out = append(out, candidates)
	}
	return out
}

func TestIosDriver_Hierarchy_TrackedApp_SendsInstalledBundleIdsOncePerTrackedApp(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(
		process.ExactMatch("sh", "-c", simulatorListApps),
		process.Result{Stdout: `{"com.apple.mobilesafari":{"CFBundleDisplayName":"Safari"},"com.apple.Preferences":{"CFBundleDisplayName":"Settings"}}`},
		nil,
	)
	conn := newFakeConn()
	d := iosdriver.New(conn, runner, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "SIM-1", Kind: iosdriver.KindSimulator})
	ctx := context.Background()

	if err := d.LaunchApp(ctx, "com.apple.Preferences", driver.LaunchArgs{}); err != nil {
		t.Fatalf("LaunchApp() error = %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := d.Hierarchy(ctx); err != nil {
			t.Fatalf("Hierarchy() call %d error = %v", i+1, err)
		}
	}
	if err := d.LaunchApp(ctx, "dev.atomyx.app", driver.LaunchArgs{}); err != nil {
		t.Fatalf("LaunchApp() error = %v", err)
	}
	if _, err := d.Hierarchy(ctx); err != nil {
		t.Fatalf("Hierarchy() after a new launch error = %v", err)
	}

	installed := []string{"com.apple.Preferences", "com.apple.mobilesafari"}
	want := [][]string{installed, nil, installed}
	if got := dumpCandidates(conn); !reflect.DeepEqual(got, want) {
		t.Fatalf("dumpRawTree candidates = %#v, want %#v", got, want)
	}
	if len(runner.Invocations()) != 2 {
		t.Fatalf("invocations = %+v, want one installed-app query per tracked app", runner.Invocations())
	}
}

func TestIosDriver_Hierarchy_TrackedApp_FailedAppQueryIsNotRetried(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(
		process.ExactMatch("xcrun", "devicectl", "device", "info", "apps", "--device", "DEV-1", "--include-default-apps", "--json-output", "-"),
		process.Result{},
		errors.New("devicectl: device not paired"),
	)
	conn := newFakeConn()
	d := iosdriver.New(conn, runner, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "DEV-1", Kind: iosdriver.KindDevice})
	ctx := context.Background()

	if err := d.LaunchApp(ctx, "dev.atomyx.demo", driver.LaunchArgs{}); err != nil {
		t.Fatalf("LaunchApp() error = %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := d.Hierarchy(ctx); err != nil {
			t.Fatalf("Hierarchy() call %d error = %v, want the dump to proceed without candidates", i+1, err)
		}
	}

	if got := dumpCandidates(conn); !reflect.DeepEqual(got, [][]string{nil, nil}) {
		t.Fatalf("dumpRawTree candidates = %#v, want none", got)
	}
	if len(runner.Invocations()) != 1 {
		t.Fatalf("invocations = %+v, want a single app query", runner.Invocations())
	}
}

func TestIosDriver_Hierarchy_TrackedApp_BlockedAppQueryLeavesTimeForTheDump(t *testing.T) {
	lister := &blockingAppLister{}
	conn := newFakeConn()
	d := iosdriver.New(conn, lister, iosdriver.Options{Background: process.NewFakeBackground(), UDID: "DEV-1", Kind: iosdriver.KindDevice})
	if err := d.LaunchApp(context.Background(), "dev.atomyx.demo", driver.LaunchArgs{}); err != nil {
		t.Fatalf("LaunchApp() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), openLinkCallerBudget)
	defer cancel()
	callerDeadline, _ := ctx.Deadline()

	if _, err := d.Hierarchy(ctx); err != nil {
		t.Fatalf("Hierarchy() error = %v, want the dump to proceed without candidates", err)
	}
	if ctx.Err() != nil {
		t.Fatalf("caller context ended (%v), want the candidate query to leave time for the dump", ctx.Err())
	}
	queryDeadline, bounded := lister.queryDeadline()
	if !bounded || !queryDeadline.Before(callerDeadline) {
		t.Fatalf("query deadline = %v (bounded %v), want one before the caller deadline %v", queryDeadline, bounded, callerDeadline)
	}
	if got := dumpCandidates(conn); !reflect.DeepEqual(got, [][]string{nil}) {
		t.Fatalf("dumpRawTree candidates = %#v, want none", got)
	}
}
