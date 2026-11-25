package iosdriver_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"dev.atomyx/internal/clock"
	"dev.atomyx/internal/driver"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
)

// listOutcome is one scripted answer of scriptedAppLister.
type listOutcome struct {
	stdout string
	err    error
}

// scriptedAppLister answers successive app listings from outcomes in
// order and repeats the last outcome once they run out. Any other
// command, such as the foreign automation probe Connect starts, gets an
// empty result and is not counted, so it never consumes an outcome.
type scriptedAppLister struct {
	mu       sync.Mutex
	outcomes []listOutcome
	calls    int
}

func (s *scriptedAppLister) Run(_ context.Context, _ string, args ...string) (process.Result, error) {
	if len(args) != 2 || args[1] != simulatorListApps {
		return process.Result{}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := min(s.calls, len(s.outcomes)-1)
	s.calls++
	return process.Result{Stdout: s.outcomes[i].stdout}, s.outcomes[i].err
}

func (s *scriptedAppLister) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestIosDriver_Hierarchy_TrackedApp_InstalledCandidateRetry(t *testing.T) {
	const app = "dev.atomyx.demo"
	installedJSON := `{"com.apple.mobilesafari":{"CFBundleDisplayName":"Safari"},"dev.atomyx.demo":{"CFBundleDisplayName":"Demo"}}`
	installed := []string{"com.apple.mobilesafari", app}
	ok := listOutcome{stdout: installedJSON}
	failed := listOutcome{err: errors.New("simctl: device not booted")}
	empty := listOutcome{stdout: `{}`}
	interval := iosdriver.InstalledCandidateRetryIntervalMs

	type env struct {
		ctx context.Context
		d   *iosdriver.IosDriver
		clk *clock.FakeClock
	}
	dump := func(t *testing.T, e env) {
		t.Helper()
		if _, err := e.d.Hierarchy(e.ctx); err != nil {
			t.Fatalf("Hierarchy() error = %v", err)
		}
	}
	advance := func(ms int64) func(*testing.T, env) {
		return func(_ *testing.T, e env) { e.clk.Advance(ms) }
	}
	launch := func(t *testing.T, e env) {
		t.Helper()
		if err := e.d.LaunchApp(e.ctx, app, driver.LaunchArgs{}); err != nil {
			t.Fatalf("LaunchApp() error = %v", err)
		}
	}
	stop := func(t *testing.T, e env) {
		t.Helper()
		if err := e.d.StopApp(e.ctx, app); err != nil {
			t.Fatalf("StopApp() error = %v", err)
		}
	}
	connect := func(t *testing.T, e env) {
		t.Helper()
		if err := e.d.Connect(e.ctx); err != nil {
			t.Fatalf("Connect() error = %v", err)
		}
	}
	disconnect := func(t *testing.T, e env) {
		t.Helper()
		if err := e.d.Disconnect(); err != nil {
			t.Fatalf("Disconnect() error = %v", err)
		}
	}

	tests := []struct {
		name        string
		outcomes    []listOutcome
		steps       []func(*testing.T, env)
		wantDumps   [][]string
		wantQueries int
	}{
		{
			name:        "success records the app and does not query again",
			outcomes:    []listOutcome{ok},
			steps:       []func(*testing.T, env){dump, advance(interval), dump},
			wantDumps:   [][]string{installed, nil},
			wantQueries: 1,
		},
		{
			name:        "failure is not retried before the interval",
			outcomes:    []listOutcome{failed, ok},
			steps:       []func(*testing.T, env){dump, advance(interval - 1), dump},
			wantDumps:   [][]string{nil, nil},
			wantQueries: 1,
		},
		{
			name:        "failure is retried once the interval passes",
			outcomes:    []listOutcome{failed, ok},
			steps:       []func(*testing.T, env){dump, advance(interval), dump, dump},
			wantDumps:   [][]string{nil, installed, nil},
			wantQueries: 2,
		},
		{
			name:        "empty result counts as a failure",
			outcomes:    []listOutcome{empty, ok},
			steps:       []func(*testing.T, env){dump, dump, advance(interval), dump},
			wantDumps:   [][]string{nil, nil, installed},
			wantQueries: 2,
		},
		{
			name:        "stop then relaunch queries again",
			outcomes:    []listOutcome{ok},
			steps:       []func(*testing.T, env){dump, stop, launch, dump},
			wantDumps:   [][]string{installed, installed},
			wantQueries: 2,
		},
		{
			name:        "stop clears a pending retry wait",
			outcomes:    []listOutcome{failed, ok},
			steps:       []func(*testing.T, env){dump, stop, launch, dump},
			wantDumps:   [][]string{nil, installed},
			wantQueries: 2,
		},
		{
			name:        "connect then relaunch queries again",
			outcomes:    []listOutcome{ok},
			steps:       []func(*testing.T, env){dump, connect, launch, dump},
			wantDumps:   [][]string{installed, installed},
			wantQueries: 2,
		},
		{
			name:        "connect clears a pending retry wait",
			outcomes:    []listOutcome{failed, ok},
			steps:       []func(*testing.T, env){dump, connect, launch, dump},
			wantDumps:   [][]string{nil, installed},
			wantQueries: 2,
		},
		{
			name:        "disconnect then relaunch queries again",
			outcomes:    []listOutcome{ok},
			steps:       []func(*testing.T, env){dump, disconnect, launch, dump},
			wantDumps:   [][]string{installed, installed},
			wantQueries: 2,
		},
		{
			name:        "disconnect clears a pending retry wait",
			outcomes:    []listOutcome{failed, ok},
			steps:       []func(*testing.T, env){dump, disconnect, launch, dump},
			wantDumps:   [][]string{nil, installed},
			wantQueries: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lister := &scriptedAppLister{outcomes: tt.outcomes}
			clk := clock.NewFakeClock(1_000)
			conn := newFakeConn()
			d := iosdriver.New(conn, lister, iosdriver.Options{
				Background: process.NewFakeBackground(),
				UDID:       "SIM-1",
				Kind:       iosdriver.KindSimulator,
				Clock:      clk,
			})
			t.Cleanup(func() { _ = d.Disconnect() })
			e := env{ctx: context.Background(), d: d, clk: clk}
			launch(t, e)
			for _, step := range tt.steps {
				step(t, e)
			}
			if got := dumpCandidates(conn); !reflect.DeepEqual(got, tt.wantDumps) {
				t.Fatalf("dumpRawTree candidates = %#v, want %#v", got, tt.wantDumps)
			}
			if got := lister.count(); got != tt.wantQueries {
				t.Fatalf("app queries = %d, want %d", got, tt.wantQueries)
			}
		})
	}
}
