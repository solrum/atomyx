package device

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"dev.atomyx/internal/diag"
	"dev.atomyx/internal/process"
)

const simctlBootJSON = `{"devices":{
 "com.apple.CoreSimulator.SimRuntime.iOS-18-0":[
  {"udid":"UDID-1","name":"iPhone 16","state":"Shutdown","isAvailable":true},
  {"udid":"UDID-2","name":"iPhone 16 Pro","state":"Booted","isAvailable":true}],
 "com.apple.CoreSimulator.SimRuntime.iOS-12-0":[
  {"udid":"UDID-3","name":"iPhone 5","state":"Shutdown","isAvailable":false,"availabilityError":"runtime profile not found"}]}}`

func simulatorFake() *process.Fake {
	f := process.NewFake()
	f.Stub(process.ExactMatch("xcrun", "simctl", "list", "devices", "--json"), process.Result{Stdout: simctlBootJSON}, nil)
	return f
}

func TestSimulatorBooterListsShutdownBootedAndBlockedSimulators(t *testing.T) {
	cs, err := NewSimulatorBooter(simulatorFake()).Candidates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 3 {
		t.Fatalf("candidates = %+v", cs)
	}
	byID := map[string]BootCandidate{}
	for _, c := range cs {
		byID[c.ID] = c
	}
	if byID["UDID-1"].Booted || !byID["UDID-2"].Booted || byID["UDID-3"].Blocked == nil {
		t.Fatalf("candidates = %+v", cs)
	}
}

func TestSimulatorBooterBootsThenWaitsForBootstatus(t *testing.T) {
	f := simulatorFake()
	id, err := NewSimulatorBooter(f).Boot(context.Background(), BootCandidate{ID: "UDID-1", Name: "iPhone 16"}, time.Minute)
	if err != nil || id != "UDID-1" {
		t.Fatalf("id = %q, err = %v", id, err)
	}
	inv := f.Invocations()
	if len(inv) != 2 || inv[0].Args[1] != "boot" || inv[1].Args[1] != "bootstatus" {
		t.Fatalf("invocations = %+v", inv)
	}
}

func TestSimulatorBooterToleratesASimulatorThatBootedMeanwhile(t *testing.T) {
	f := simulatorFake()
	f.Stub(process.ExactMatch("xcrun", "simctl", "boot", "UDID-1"), process.Result{Stderr: "Unable to boot device in current state: Booted", ExitCode: 164}, errors.New("exit status 164"))
	if _, err := NewSimulatorBooter(f).Boot(context.Background(), BootCandidate{ID: "UDID-1", Name: "iPhone 16"}, time.Minute); err != nil {
		t.Fatal(err)
	}
}

func TestSimulatorBooterReportsABootFailureWithSimctlsReason(t *testing.T) {
	f := simulatorFake()
	f.Stub(process.ExactMatch("xcrun", "simctl", "boot", "UDID-1"), process.Result{Stderr: "No space left on device"}, errors.New("exit status 1"))
	_, err := NewSimulatorBooter(f).Boot(context.Background(), BootCandidate{ID: "UDID-1", Name: "iPhone 16"}, time.Minute)
	if got := bootCodeOf(t, err); got != diag.CodeAgentSetupFailed || !strings.Contains(err.Error(), "No space left") {
		t.Fatalf("err = %v", err)
	}
}

type expiringRunner struct{}

func (expiringRunner) Run(ctx context.Context, _ string, _ ...string) (process.Result, error) {
	<-ctx.Done()
	return process.Result{}, ctx.Err()
}

func TestSimulatorBooterTimeoutIsAToolTimeout(t *testing.T) {
	_, err := NewSimulatorBooter(expiringRunner{}).Boot(context.Background(), BootCandidate{ID: "UDID-1", Name: "iPhone 16"}, 20*time.Millisecond)
	if got := bootCodeOf(t, err); got != diag.CodeToolTimeout {
		t.Fatalf("code = %s, err = %v", got, err)
	}
}
