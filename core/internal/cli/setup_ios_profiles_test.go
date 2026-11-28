package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIOSSetupAutomaticSigningWithoutAnAccountOrProfileFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ATOMYX_DEV_TEAM", fakeTeam)
	tools := fakeTools{"xcrun": "/usr/bin/xcrun", "iproxy": "/opt/bin/iproxy"}
	base := hostTools(t, "/Applications/Xcode.app/Contents/Developer", fakeIdentityLine, nil)
	host := func(ctx context.Context, name string, args ...string) (string, error) {
		if name == "defaults" {
			return "", errors.New("The domain/default pair does not exist")
		}
		return base(ctx, name, args...)
	}
	code, report := runIOSSetup(t, map[string]FlagValue{"--device": "PHONE-1"}, tools, host)

	step := report.Steps[5]
	if code != 1 || step.ID != "ios-signing-profile" || step.Status != "failed" {
		t.Fatalf("code = %d, steps = %s", code, statuses(report))
	}
	if !strings.Contains(step.Remedy, "ATOMYX_CODE_SIGN_STYLE=Manual") || strings.Contains(step.Message+step.Remedy, fakeTeam) {
		t.Errorf("step = %+v", step)
	}
}

func TestXcodeSigningProfilesReadsInstalledProfiles(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, profileDirs[0])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"good.mobileprovision", "broken.mobileprovision"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("signed"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(_ context.Context, name string, args ...string) (string, error) {
		file := args[len(args)-1]
		if strings.HasSuffix(file, "broken.mobileprovision") {
			return "", errors.New("decode failed")
		}
		return `<plist><dict><key>Name</key><string>Dev</string><key>IsXcodeManaged</key><true/></dict></plist>`, nil
	}
	got, err := xcodeSigningProfiles{run: run, home: home}.SigningProfiles(context.Background())
	if err != nil || len(got) != 1 || got[0].Name != "Dev" || !got[0].XcodeManaged {
		t.Errorf("SigningProfiles = %+v, %v", got, err)
	}
}

func TestXcodeAccountSignedIn(t *testing.T) {
	cases := map[string]bool{
		"{\n    \"IDE.Identifiers.Prod\" =     (\n    );\n}\n":                  false,
		"{\n    \"IDE.Identifiers.Prod\" =     (\n        \"abc\"\n    );\n}\n": true,
	}
	for out, want := range cases {
		run := func(context.Context, string, ...string) (string, error) { return out, nil }
		got, err := xcodeSigningProfiles{run: run}.XcodeAccountSignedIn(context.Background())
		if err != nil || got != want {
			t.Errorf("XcodeAccountSignedIn(%q) = %v, %v, want %v", out, got, err, want)
		}
	}
}
