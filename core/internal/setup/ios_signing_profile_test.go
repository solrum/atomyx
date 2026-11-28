package setup

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

var otherDER = []byte("certificate-bytes-nobody-holds")

func profileIdentities() fakeIdentities {
	return fakeIdentities{output: `  1) ` + certHash(certDER) + ` "` + devName + `"` + "\n"}
}

type fakeProfiles struct {
	signedIn    bool
	signedInErr error
	profiles    []SigningProfile
	err         error
}

func (f fakeProfiles) XcodeAccountSignedIn(context.Context) (bool, error) {
	return f.signedIn, f.signedInErr
}

func (f fakeProfiles) SigningProfiles(context.Context) ([]SigningProfile, error) {
	return f.profiles, f.err
}

func TestIOSSigningProfileStep(t *testing.T) {
	with := func(edit func(*SigningProfile)) []SigningProfile {
		p := goodProfile()
		edit(&p)
		return []SigningProfile{p}
	}
	cfg := IOSSigningProfileConfig{Team: profTeam, DeviceID: strings.ToLower(profPhone)}
	cases := []struct {
		name     string
		target   IOSTarget
		cfg      IOSSigningProfileConfig
		source   fakeProfiles
		status   Status
		contains []string
	}{
		{"simulator", IOSTargetSimulator, cfg, fakeProfiles{err: errors.New("unused")}, StatusOK, nil},
		{"manual style", IOSTargetPhysical, IOSSigningProfileConfig{Team: profTeam, Style: "Manual"}, fakeProfiles{err: errors.New("unused")}, StatusOK, nil},
		{"no team", IOSTargetPhysical, IOSSigningProfileConfig{}, fakeProfiles{err: errors.New("unused")}, StatusOK, nil},
		{"account signed in", IOSTargetPhysical, cfg, fakeProfiles{signedIn: true, err: errors.New("unused")}, StatusOK, []string{"Apple account is signed in"}},
		{"usable profile", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(*SigningProfile) {})}, StatusOK, []string{"****1111"}},
		{"no profile", IOSTargetPhysical, cfg, fakeProfiles{}, StatusFailed, []string{"no Apple account", "****1111"}},
		{"profile cert not in keychain", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.CertificateHashes = []string{certHash(otherDER)} })}, StatusFailed, nil},
		{"expired", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.Expires = profNow.Add(-time.Hour) })}, StatusFailed, nil},
		{"other team", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.TeamID = "UUUUU22222" })}, StatusFailed, nil},
		{"not xcode managed", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.XcodeManaged = false })}, StatusFailed, nil},
		{"device missing", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.Devices = []string{"00008101-0000000000000002"} })}, StatusFailed, nil},
		{"other bundle", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.AppID = profTeam + ".com.example.app" })}, StatusFailed, nil},
		{"exact runner bundle", IOSTargetPhysical, cfg, fakeProfiles{profiles: with(func(p *SigningProfile) { p.AppID = profTeam + "." + DefaultIOSBundleID })}, StatusOK, nil},
		{"unreadable profiles", IOSTargetPhysical, cfg, fakeProfiles{err: errors.New("denied")}, StatusFailed, []string{"could not read"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			step := NewIOSSigningProfileStep(tc.target, tc.cfg, tc.source, profileIdentities()).(iosSigningProfileStep)
			step.now = func() time.Time { return profNow }
			got := step.Check(context.Background())
			assertResult(t, got, tc.status, tc.contains)
			if tc.status == StatusFailed && !strings.Contains(got.Remedy, "ATOMYX_CODE_SIGN_STYLE=Manual") {
				t.Errorf("remedy = %q, want the manual signing instruction", got.Remedy)
			}
			if strings.Contains(got.Message+got.Remedy, profTeam) {
				t.Errorf("output leaks the full team id: %q", got.Message)
			}
		})
	}
}
