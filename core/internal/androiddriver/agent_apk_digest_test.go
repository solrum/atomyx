package androiddriver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dev.atomyx/internal/process"
)

// pullingRunner answers adb pull by writing content to the requested
// host path, the way adb does, and sends every other command to the
// fake.
type pullingRunner struct {
	*process.Fake
	content []byte
	pullErr error
	pulled  string
}

func (r *pullingRunner) Run(ctx context.Context, name string, args ...string) (process.Result, error) {
	if len(args) == 5 && args[2] == "pull" {
		r.pulled = args[4]
		if r.pullErr != nil {
			return process.Result{ExitCode: 1}, r.pullErr
		}
		return process.Result{}, os.WriteFile(args[4], r.content, 0o600)
	}
	return r.Fake.Run(ctx, name, args...)
}

func hexDigest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestAPKFileDigest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.apk")
	if err := os.WriteFile(path, []byte("apk bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := APKFileDigest(path); err != nil || got != hexDigest([]byte("apk bytes")) {
		t.Errorf("APKFileDigest = %q, %v", got, err)
	}
	if _, err := APKFileDigest(filepath.Join(t.TempDir(), "missing.apk")); err == nil {
		t.Error("a missing file must be an error")
	}
}

func TestParseBaseAPKPath(t *testing.T) {
	cases := []struct {
		name, stdout, want string
		found              bool
	}{
		{"single", "package:/data/app/~~a==/dev.atomyx.agent-b==/base.apk\n", "/data/app/~~a==/dev.atomyx.agent-b==/base.apk", true},
		{"splits list base later", "package:/data/app/x/split_config.arm64.apk\npackage:/data/app/x/base.apk\n", "/data/app/x/base.apk", true},
		{"no base falls back to the first", "package:/data/app/x/only.apk\n", "/data/app/x/only.apk", true},
		{"absent", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, found := parseBaseAPKPath(tc.stdout)
			if got != tc.want || found != tc.found {
				t.Errorf("parseBaseAPKPath = %q, %v, want %q, %v", got, found, tc.want, tc.found)
			}
		})
	}
}

func TestAgentInspectorInstalledAPKDigest(t *testing.T) {
	const apk = "/data/app/x/base.apk"
	pmPath := process.ExactMatch("adb", "-s", "s1", "shell", "pm", "path", "dev.atomyx.agent")
	hash := process.ExactMatch("adb", "-s", "s1", "shell", "sha256sum", apk)
	onDevice := strings.Repeat("ab", 32)
	pulled := []byte("pulled apk")

	cases := []struct {
		name     string
		hashOut  string
		hashErr  error
		pullErr  error
		want     string
		wantErr  bool
		wantPull bool
	}{
		{"hashed on the device", onDevice + "  " + apk + "\n", nil, nil, onDevice, false, false},
		{"uppercase device output is normalized", strings.ToUpper(onDevice) + "  " + apk + "\n", nil, nil, onDevice, false, false},
		{"no sha256sum falls back to a pull", "", errors.New("exit status 127"), nil, hexDigest(pulled), false, true},
		{"garbage output falls back to a pull", "sha256sum: not found\n", nil, nil, hexDigest(pulled), false, true},
		{"pull failure is an error", "", errors.New("exit status 127"), errors.New("permission denied"), "", true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fake := process.NewFake()
			fake.Stub(pmPath, process.Result{Stdout: "package:" + apk + "\n"}, nil)
			fake.Stub(hash, process.Result{Stdout: tc.hashOut}, tc.hashErr)
			runner := &pullingRunner{Fake: fake, content: pulled, pullErr: tc.pullErr}
			got, err := NewAgentInspector(runner, "s1").InstalledAPKDigest(context.Background())
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("InstalledAPKDigest = %q, %v, want %q, error %v", got, err, tc.want, tc.wantErr)
			}
			if (runner.pulled != "") != tc.wantPull {
				t.Errorf("pulled = %q, want a pull %v", runner.pulled, tc.wantPull)
			}
			if runner.pulled != "" {
				if _, statErr := os.Stat(filepath.Dir(runner.pulled)); !os.IsNotExist(statErr) {
					t.Errorf("the temporary pull folder must be removed: %v", statErr)
				}
			}
		})
	}
}

func TestAgentInspectorInstalledAPKDigestWithoutAPackagePath(t *testing.T) {
	pmPath := process.ExactMatch("adb", "-s", "s1", "shell", "pm", "path", "dev.atomyx.agent")
	for name, err := range map[string]error{"empty output": nil, "adb failure": errors.New("device offline")} {
		t.Run(name, func(t *testing.T) {
			fake := process.NewFake()
			fake.Stub(pmPath, process.Result{}, err)
			if _, got := NewAgentInspector(fake, "s1").InstalledAPKDigest(context.Background()); got == nil {
				t.Error("a missing package path must be an error")
			}
		})
	}
}
