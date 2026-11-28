package iosdriver_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/process"
)

func matchingManifest() iosdriver.RunnerManifest {
	return iosdriver.RunnerManifest{
		SchemaVersion:        1,
		Archive:              "runner.zip",
		XcodeBuild:           "27A266a",
		DeploymentTarget:     "17.0",
		Architectures:        []string{"arm64", "x86_64"},
		AgentProtocolVersion: 6,
	}
}

func matchingHost() iosdriver.RunnerHost {
	return iosdriver.RunnerHost{XcodeBuild: "27A266a", Architecture: "arm64", RuntimeVersion: "18.2", ProtocolVersion: 6}
}

func TestRunnerManifestMismatch(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*iosdriver.RunnerManifest, *iosdriver.RunnerHost)
		want   string
	}{
		{"everything matches", func(*iosdriver.RunnerManifest, *iosdriver.RunnerHost) {}, ""},
		{"runtime equal to the deployment target", func(_ *iosdriver.RunnerManifest, h *iosdriver.RunnerHost) { h.RuntimeVersion = "17.0" }, ""},
		{"unknown schema", func(m *iosdriver.RunnerManifest, _ *iosdriver.RunnerHost) { m.SchemaVersion = 2 }, "schema version 2"},
		{"other protocol", func(m *iosdriver.RunnerManifest, _ *iosdriver.RunnerHost) { m.AgentProtocolVersion = 5 }, "protocol version 5"},
		{"other Xcode build", func(m *iosdriver.RunnerManifest, _ *iosdriver.RunnerHost) { m.XcodeBuild = "26A1" }, "Xcode build 26A1"},
		{"Xcode build unreadable", func(_ *iosdriver.RunnerManifest, h *iosdriver.RunnerHost) { h.XcodeBuild = "" }, "could not be read"},
		{"other architecture", func(_ *iosdriver.RunnerManifest, h *iosdriver.RunnerHost) { h.Architecture = "i386" }, "architecture i386"},
		{"runtime below the deployment target", func(_ *iosdriver.RunnerManifest, h *iosdriver.RunnerHost) { h.RuntimeVersion = "16.4" }, "iOS 16.4"},
		{"runtime unreadable", func(_ *iosdriver.RunnerManifest, h *iosdriver.RunnerHost) { h.RuntimeVersion = "" }, "runtime version could not be read"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, h := matchingManifest(), matchingHost()
			tc.mutate(&m, &h)
			got := m.Mismatch(h)
			if tc.want == "" {
				if got != "" {
					t.Fatalf("Mismatch = %q, want a match", got)
				}
				return
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("Mismatch = %q, want it to contain %q", got, tc.want)
			}
		})
	}
}

func TestParseRunnerManifest(t *testing.T) {
	good := `{"schemaVersion":1,"archive":"a.zip","xcodeBuild":"1","deploymentTarget":"17.0","architectures":["arm64"],"agentProtocolVersion":6}`
	m, err := iosdriver.ParseRunnerManifest([]byte(good))
	if err != nil || m.Archive != "a.zip" || m.AgentProtocolVersion != 6 {
		t.Fatalf("ParseRunnerManifest = %+v, %v", m, err)
	}
	for _, bad := range []string{`{`, `{"archive":""}`, `{"archive":"../x.zip"}`, `{"archive":"dir/x.zip"}`} {
		if _, err := iosdriver.ParseRunnerManifest([]byte(bad)); err == nil {
			t.Errorf("ParseRunnerManifest(%s) succeeded", bad)
		}
	}
}

func TestParseRunnerManifestRejectsAMissingMatchField(t *testing.T) {
	tests := []struct {
		name, body, field string
	}{
		{"no Xcode build", `{"schemaVersion":1,"archive":"a.zip","deploymentTarget":"17.0","architectures":["arm64"],"agentProtocolVersion":6}`, "xcodeBuild"},
		{"no deployment target", `{"schemaVersion":1,"archive":"a.zip","xcodeBuild":"1","architectures":["arm64"],"agentProtocolVersion":6}`, "deploymentTarget"},
		{"blank deployment target", `{"schemaVersion":1,"archive":"a.zip","xcodeBuild":"1","deploymentTarget":" ","architectures":["arm64"],"agentProtocolVersion":6}`, "deploymentTarget"},
		{"no architectures", `{"schemaVersion":1,"archive":"a.zip","xcodeBuild":"1","deploymentTarget":"17.0","architectures":[],"agentProtocolVersion":6}`, "architectures"},
		{"empty architecture", `{"schemaVersion":1,"archive":"a.zip","xcodeBuild":"1","deploymentTarget":"17.0","architectures":[""],"agentProtocolVersion":6}`, "architecture"},
		{"no protocol version", `{"schemaVersion":1,"archive":"a.zip","xcodeBuild":"1","deploymentTarget":"17.0","architectures":["arm64"]}`, "agentProtocolVersion"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := iosdriver.ParseRunnerManifest([]byte(tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("ParseRunnerManifest error = %v, want it to name %s", err, tc.field)
			}
		})
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"18.2", "18.2", 0},
		{"18.2", "18.10", -1},
		{"17.5.1", "17.5", 1},
		{"17", "17.0", 0},
		{"16.4", "17.0", -1},
		{"x", "0", 0},
	}
	for _, tc := range tests {
		got := iosdriver.CompareVersions(tc.a, tc.b)
		if (got < 0) != (tc.want < 0) || (got > 0) != (tc.want > 0) {
			t.Errorf("CompareVersions(%q, %q) = %d, want sign %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestHostArchitecture(t *testing.T) {
	if got := iosdriver.HostArchitecture("amd64"); got != "x86_64" {
		t.Errorf("amd64 maps to %q", got)
	}
	if got := iosdriver.HostArchitecture("arm64"); got != "arm64" {
		t.Errorf("arm64 maps to %q", got)
	}
}

func TestSelectedXcodeBuild(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(process.ExactMatch("xcodebuild", "-version"), process.Result{Stdout: "Xcode 27.0\nBuild version 27A266a\n"}, nil)
	got, err := iosdriver.SelectedXcodeBuild(context.Background(), runner)
	if err != nil || got != "27A266a" {
		t.Fatalf("SelectedXcodeBuild = %q, %v", got, err)
	}

	failing := process.NewFake()
	failing.Stub(process.ExactMatch("xcodebuild", "-version"), process.Result{}, errors.New("not found"))
	if _, err := iosdriver.SelectedXcodeBuild(context.Background(), failing); err == nil {
		t.Error("a failing xcodebuild succeeded")
	}

	odd := process.NewFake()
	odd.Stub(process.ExactMatch("xcodebuild", "-version"), process.Result{Stdout: "garbage"}, nil)
	if _, err := iosdriver.SelectedXcodeBuild(context.Background(), odd); err == nil {
		t.Error("output without a build version succeeded")
	}
}

const simulatorListing = `{"devices":{
 "com.apple.CoreSimulator.SimRuntime.iOS-17-5":[{"udid":"AAAA"}],
 "com.apple.CoreSimulator.SimRuntime.iOS-18-2":[{"udid":"BBBB"}],
 "com.apple.CoreSimulator.SimRuntime.tvOS-18-0":[{"udid":"CCCC"}]}}`

func TestSimulatorRuntimeVersion(t *testing.T) {
	runner := process.NewFake()
	runner.Stub(process.ExactMatch("xcrun", "simctl", "list", "devices", "--json"), process.Result{Stdout: simulatorListing}, nil)

	if got, err := iosdriver.SimulatorRuntimeVersion(context.Background(), runner, "bbbb"); err != nil || got != "18.2" {
		t.Errorf("SimulatorRuntimeVersion = %q, %v, want 18.2", got, err)
	}
	if _, err := iosdriver.SimulatorRuntimeVersion(context.Background(), runner, "CCCC"); err == nil {
		t.Error("a tvOS simulator was accepted")
	}
	if _, err := iosdriver.SimulatorRuntimeVersion(context.Background(), runner, "ZZZZ"); err == nil {
		t.Error("an unknown simulator was accepted")
	}
}
