package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dev.atomyx/internal/device"
)

var mcpConfigDevices = []device.Descriptor{
	{ID: "emulator-5554", Platform: device.PlatformAndroid, Name: "emulator-5554", Kind: device.KindEmulator, State: device.StateOnline},
	{ID: "R58N90OFFLINE", Platform: device.PlatformAndroid, Name: "Pixel", Kind: device.KindDevice, State: device.StateOffline},
	{ID: "00000000-0000-0000-0000-00000000AB12", Platform: device.PlatformIOS, Name: "iPhone", Kind: device.KindSimulator, State: device.StateOnline},
}

// mcpConfigEnv returns deps whose atomyx binary has an atomyx-mcp
// sibling, the project directory, and the captured streams.
func mcpConfigEnv(t *testing.T, devices []device.Descriptor) (Deps, string, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "atomyx-mcp"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	deps := Deps{
		Probe:      device.NewStaticProbe(devices),
		Executable: filepath.Join(bin, "atomyx"),
		Stdout:     &stdout,
		Stderr:     &stderr,
	}
	return deps, t.TempDir(), &stdout, &stderr
}

func readServers(t *testing.T, path string) map[string]map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Servers
}

func TestMcpConfigAutoWritesOneEntryPerReadyDevice(t *testing.T) {
	deps, dir, stdout, stderr := mcpConfigEnv(t, mcpConfigDevices)

	if code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir}); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	servers := readServers(t, filepath.Join(dir, ".mcp.json"))
	if len(servers) != 2 {
		t.Fatalf("got %d servers, want 2 (the offline device is skipped): %v", len(servers), servers)
	}
	entry := servers["atomyx-android-or5554"]
	if entry == nil || !strings.HasSuffix(entry["command"].(string), "atomyx-mcp") || !filepath.IsAbs(entry["command"].(string)) {
		t.Errorf("android entry: %v", entry)
	}
	if strings.Contains(stdout.String(), "00000000-0000") || strings.Contains(stdout.String(), "emulator-5554") {
		t.Errorf("summary leaks a full device id: %s", stdout)
	}
}

func TestMcpConfigCursorWritesItsOwnFile(t *testing.T) {
	deps, dir, _, stderr := mcpConfigEnv(t, mcpConfigDevices)

	if code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir, "--client", "cursor"}); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, ".cursor", "mcp.json")); err != nil {
		t.Errorf("cursor file missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); err == nil {
		t.Error("claude-code file written for the cursor client")
	}
}

func TestMcpConfigKeepsOtherServersAndIsIdempotent(t *testing.T) {
	deps, dir, _, stderr := mcpConfigEnv(t, mcpConfigDevices)
	path := filepath.Join(dir, ".mcp.json")
	if err := os.WriteFile(path, []byte(`{"mcpServers":{"other":{"command":"x"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		deps.Probe = device.NewStaticProbe(mcpConfigDevices)
		if code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir}); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr)
		}
	}
	first, _ := os.ReadFile(path)
	deps.Probe = device.NewStaticProbe(mcpConfigDevices)
	ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir})
	second, _ := os.ReadFile(path)

	servers := readServers(t, path)
	if _, ok := servers["other"]; !ok || len(servers) != 3 {
		t.Errorf("servers: %v", servers)
	}
	if !bytes.Equal(first, second) {
		t.Error("a repeated run changed the file")
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("file mode: got %v, want 0600 kept", info.Mode().Perm())
	}
}

func TestMcpConfigPrintWritesToStdoutAndNoFile(t *testing.T) {
	deps, dir, stdout, stderr := mcpConfigEnv(t, mcpConfigDevices)

	if code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir, "--print"}); code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); err == nil {
		t.Error("--print wrote a file")
	}
}

func TestMcpConfigExplicitDevicesSkipTheScan(t *testing.T) {
	deps, dir, _, stderr := mcpConfigEnv(t, nil)

	code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir, "--devices", "android:SERIAL000111,ios:UDID-ABCDEF"})
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	servers := readServers(t, filepath.Join(dir, ".mcp.json"))
	if _, ok := servers["atomyx-android-000111"]; !ok || len(servers) != 2 {
		t.Errorf("servers: %v", servers)
	}
}

func TestMcpConfigMalformedExistingFileFailsCodedAndIsUntouched(t *testing.T) {
	deps, dir, _, stderr := mcpConfigEnv(t, mcpConfigDevices)
	path := filepath.Join(dir, ".mcp.json")
	if err := os.WriteFile(path, []byte(`{"mcpServers":`), 0o644); err != nil {
		t.Fatal(err)
	}

	code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir})
	if code != 1 || !strings.Contains(stderr.String(), "error [INVALID_ARGUMENT]") || !strings.Contains(stderr.String(), path) {
		t.Errorf("exit %d, stderr: %s", code, stderr)
	}
	if got, _ := os.ReadFile(path); string(got) != `{"mcpServers":` {
		t.Errorf("the malformed file was changed: %s", got)
	}
}

func TestMcpConfigNoReadyDeviceFailsWithDeviceNotFound(t *testing.T) {
	deps, dir, _, stderr := mcpConfigEnv(t, mcpConfigDevices[1:2])

	code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir})
	if code != 1 || !strings.Contains(stderr.String(), "error [DEVICE_NOT_FOUND]") {
		t.Errorf("exit %d, stderr: %s", code, stderr)
	}
}

func TestMcpConfigMissingSiblingBinaryFailsCoded(t *testing.T) {
	deps, dir, _, stderr := mcpConfigEnv(t, mcpConfigDevices)
	deps.Executable = filepath.Join(t.TempDir(), "atomyx")

	code := ExecuteMcpConfig(context.Background(), deps, []string{"--dir", dir})
	if code != 1 || !strings.Contains(stderr.String(), "atomyx-mcp binary was not found") {
		t.Errorf("exit %d, stderr: %s", code, stderr)
	}
}

func TestMcpConfigFindsTheSiblingBesideASymlinkTarget(t *testing.T) {
	deps, _, _, _ := mcpConfigEnv(t, nil)
	real := deps.Executable
	if err := os.WriteFile(real, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "atomyx")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	command, err := resolveMcpBinary(link)
	if err != nil {
		t.Fatal(err)
	}
	resolvedDir, err := filepath.EvalSymlinks(filepath.Dir(real))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(resolvedDir, "atomyx-mcp"); command != want {
		t.Errorf("command: got %s, want %s", command, want)
	}
}

func TestParseMcpConfigArgv(t *testing.T) {
	opts, err := parseMcpConfigArgv(nil)
	if err != nil || !opts.Auto || opts.Client != "claude-code" {
		t.Errorf("defaults: %+v, %v", opts, err)
	}
	opts, err = parseMcpConfigArgv([]string{"--devices=android:abc,ios:def", "--client", "cursor", "--print"})
	if err != nil || opts.Auto || len(opts.Targets) != 2 || opts.Client != "cursor" || !opts.Print {
		t.Errorf("explicit: %+v, %v", opts, err)
	}
	for _, bad := range [][]string{
		{"--client", "vim"},
		{"--devices", "android"},
		{"--devices", "windows:abc"},
		{"--devices", "ios:"},
		{"--bogus"},
		{"--print", "--print"},
	} {
		if _, err := parseMcpConfigArgv(bad); err == nil {
			t.Errorf("%v: expected an argv error", bad)
		}
	}
}

func TestMcpConfigUsageErrorExitsTwoWithHelp(t *testing.T) {
	deps, _, _, stderr := mcpConfigEnv(t, nil)
	if code := ExecuteMcpConfig(context.Background(), deps, []string{"--client", "vim"}); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "atomyx mcp-config") {
		t.Errorf("stderr lacks the help: %s", stderr)
	}
}
