package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePlatform(t *testing.T) {
	cases := []struct {
		platform string
		wantErr  bool
	}{
		{"android", false},
		{"ios", false},
		{"", true},
		{"bogus", true},
		{"Android", true},
		{" ios", true},
	}
	for _, tc := range cases {
		err := validatePlatform(tc.platform)
		if (err != nil) != tc.wantErr {
			t.Errorf("validatePlatform(%q) error = %v, want error %v", tc.platform, err, tc.wantErr)
			continue
		}
		if err != nil && !strings.Contains(err.Error(), `Unknown platform "`+tc.platform+`"`) {
			t.Errorf("validatePlatform(%q) error = %q, want it to name the platform", tc.platform, err)
		}
	}
}

// rejectedPlatforms are the --platform values every device command must
// refuse with exit 2: an explicitly empty value and an unknown one.
var rejectedPlatforms = []string{"", "bogus"}

func assertPlatformRejected(t *testing.T, platform string, code int, stderr string) {
	t.Helper()
	if code != 2 {
		t.Errorf("--platform %q: exit code %d, want 2", platform, code)
	}
	if !strings.Contains(stderr, `Unknown platform "`+platform+`"`) {
		t.Errorf("--platform %q: stderr %q does not reject the platform", platform, stderr)
	}
}

func TestRunScriptRejectsAnEmptyOrUnknownPlatform(t *testing.T) {
	scriptPath := filepath.Join(t.TempDir(), "flow.yml")
	if err := os.WriteFile(scriptPath, []byte("- sleep: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, platform := range rejectedPlatforms {
		var stdout, stderr bytes.Buffer
		code := RunScript(context.Background(), mockDeps(&stdout, &stderr), map[string]FlagValue{
			"--file": scriptPath, "--platform": platform,
		})
		assertPlatformRejected(t, platform, code, stderr.String())
	}
}

func TestSetupRejectsAnEmptyOrUnknownPlatform(t *testing.T) {
	for _, platform := range rejectedPlatforms {
		var stdout, stderr bytes.Buffer
		code := Setup(context.Background(), setupDeps(t, &stdout, &stderr), map[string]FlagValue{"--platform": platform})
		assertPlatformRejected(t, platform, code, stderr.String())
	}
}

func TestInspectRejectsAnEmptyOrUnknownPlatform(t *testing.T) {
	for _, platform := range rejectedPlatforms {
		var stdout, stderr bytes.Buffer
		code := Inspect(context.Background(), mockDeps(&stdout, &stderr), map[string]FlagValue{"--platform": platform})
		assertPlatformRejected(t, platform, code, stderr.String())
	}
}

func TestRunSuiteRejectsAnEmptyOrUnknownPlatform(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "pass.yml", "- screenshot: home\n")
	modes := map[string]map[string]FlagValue{
		"plain":       {},
		"shard auto":  {"--shard": "auto"},
		"worker":      {"--worker": true, "--device": "emulator-5554"},
		"no selector": {},
	}
	for name, extra := range modes {
		for _, platform := range rejectedPlatforms {
			t.Run(fmt.Sprintf("%s with platform %q", name, platform), func(t *testing.T) {
				flags := map[string]FlagValue{"--glob": []string{"*.yml"}, "--platform": platform}
				if name == "no selector" {
					delete(flags, "--glob")
				}
				for k, v := range extra {
					flags[k] = v
				}
				var stdout, stderr bytes.Buffer
				code := RunSuite(context.Background(), mockDeps(&stdout, &stderr), flags, nil)
				assertPlatformRejected(t, platform, code, stderr.String())
				if strings.Contains(stderr.String(), passIOSPlatformRemedy) {
					t.Errorf("stderr %q suggests --platform ios after the user passed --platform", stderr.String())
				}
				if stdout.Len() != 0 {
					t.Errorf("stdout = %q, want nothing written before the platform is rejected", stdout.String())
				}
				entries, err := os.ReadDir(dir)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) != 1 || entries[0].Name() != "pass.yml" {
					names := make([]string, 0, len(entries))
					for _, e := range entries {
						names = append(names, e.Name())
					}
					t.Errorf("working directory holds %q, want only pass.yml and no run folder", names)
				}
			})
		}
	}
}
