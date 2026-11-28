package cli

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"dev.atomyx/internal/setup"
)

// profileDirs are the folders Xcode installs provisioning profiles in,
// relative to the home folder. Newer Xcode versions use the first.
var profileDirs = []string{
	"Library/Developer/Xcode/UserData/Provisioning Profiles",
	"Library/MobileDevice/Provisioning Profiles",
}

// xcodeAccountList matches a signed-in Apple account entry of the
// Xcode account list, which is empty when no account exists.
var xcodeAccountList = regexp.MustCompile(`\(\s*[^\s)][^)]*\)`)

// xcodeSigningProfiles reads the signing state Xcode keeps on disk.
type xcodeSigningProfiles struct {
	run  HostCommand
	home string
}

func (d Deps) signingProfileSource() setup.SigningProfileSource {
	home, _ := os.UserHomeDir()
	return xcodeSigningProfiles{run: d.HostCommand, home: home}
}

func (x xcodeSigningProfiles) XcodeAccountSignedIn(ctx context.Context) (bool, error) {
	if x.run == nil {
		return false, errHostCommandMissing
	}
	out, err := x.run(ctx, "defaults", "read", "com.apple.dt.Xcode", "DVTDeveloperAccountManagerAppleIDLists")
	if err != nil {
		return false, nil
	}
	return xcodeAccountList.MatchString(out), nil
}

func (x xcodeSigningProfiles) SigningProfiles(ctx context.Context) ([]setup.SigningProfile, error) {
	if x.run == nil {
		return nil, errHostCommandMissing
	}
	var profiles []setup.SigningProfile
	for _, dir := range profileDirs {
		files, err := filepath.Glob(filepath.Join(x.home, dir, "*.mobileprovision"))
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			plist, err := x.run(ctx, "security", "cms", "-D", "-i", file)
			if err != nil {
				continue
			}
			p, err := setup.ParseSigningProfile([]byte(strings.TrimSpace(plist)))
			if err != nil {
				continue
			}
			profiles = append(profiles, p)
		}
	}
	return profiles, nil
}

func iosSigningProfileEntry(t setupTarget) setup.Entry {
	cfg := setup.IOSSigningProfileConfig{
		Style:    os.Getenv("ATOMYX_CODE_SIGN_STYLE"),
		Team:     os.Getenv("ATOMYX_DEV_TEAM"),
		DeviceID: t.DeviceID,
		BundleID: os.Getenv("ATOMYX_BUNDLE_ID"),
	}
	return setup.Entry{
		Step:     setup.NewIOSSigningProfileStep(iosTarget(t), cfg, t.Deps.signingProfileSource(), t.Deps.signingIdentityLister()),
		Requires: []string{setup.IOSSigningTeamStepID},
	}
}
