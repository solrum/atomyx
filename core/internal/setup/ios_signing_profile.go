package setup

import (
	"context"
	"regexp"
	"strings"
	"time"

	"dev.atomyx/internal/diag"
)

// SigningProfileSource reads what automatic signing relies on when no
// Apple account is signed in to Xcode.
type SigningProfileSource interface {
	// XcodeAccountSignedIn reports whether Xcode has an Apple account,
	// which lets it create or renew profiles during a build.
	XcodeAccountSignedIn(ctx context.Context) (bool, error)
	// SigningProfiles returns the provisioning profiles installed for
	// Xcode. A profile that cannot be decoded is left out.
	SigningProfiles(ctx context.Context) ([]SigningProfile, error)
}

// IOSSigningProfileStepID is the stable identifier the step reports.
const IOSSigningProfileStepID = "ios-signing-profile"

type iosSigningProfileStep struct {
	target   IOSTarget
	cfg      IOSSigningProfileConfig
	profiles SigningProfileSource
	idents   SigningIdentityLister
	now      func() time.Time
}

// IOSSigningProfileConfig selects what the profile check looks for.
type IOSSigningProfileConfig struct {
	// Style is the value of ATOMYX_CODE_SIGN_STYLE.
	Style string
	// Team is the value of ATOMYX_DEV_TEAM.
	Team string
	// DeviceID is the device the build targets, empty when unknown.
	DeviceID string
	// BundleID is the bundle id of the runner host, empty for the
	// default.
	BundleID string
}

// NewIOSSigningProfileStep returns the step that proves automatic
// signing can sign a physical device build. With no Apple account in
// Xcode, automatic signing can only reuse a profile Xcode created
// earlier, so the step requires a current profile of the team that
// covers the runner, lists the device, and allows a certificate whose
// private key is in the keychain. With an account signed in Xcode can
// create what is missing, so the step passes. Manual signing, a
// simulator build and an unset team are not its concern. The step
// never writes a file.
func NewIOSSigningProfileStep(target IOSTarget, cfg IOSSigningProfileConfig, profiles SigningProfileSource, identities SigningIdentityLister) Step {
	cfg.Style = strings.TrimSpace(cfg.Style)
	cfg.Team = strings.TrimSpace(cfg.Team)
	cfg.DeviceID = strings.ToUpper(strings.TrimSpace(cfg.DeviceID))
	cfg.BundleID = strings.TrimSpace(cfg.BundleID)
	if cfg.BundleID == "" {
		cfg.BundleID = DefaultIOSBundleID
	}
	return iosSigningProfileStep{target: target, cfg: cfg, profiles: profiles, idents: identities, now: time.Now}
}

func (iosSigningProfileStep) ID() string { return IOSSigningProfileStepID }

func (s iosSigningProfileStep) Check(ctx context.Context) Result {
	if s.target == IOSTargetSimulator || s.cfg.Team == "" || (s.cfg.Style != "" && s.cfg.Style != signStyleAutomatic) {
		return Result{Status: StatusOK, Message: "no automatic signing profile check applies"}
	}
	if signedIn, err := s.profiles.XcodeAccountSignedIn(ctx); err == nil && signedIn {
		return Result{Status: StatusOK, Message: "an Apple account is signed in to Xcode, which creates the signing profile during the build"}
	}
	list, err := s.profiles.SigningProfiles(ctx)
	if err != nil {
		return failedFrom("could not read the installed provisioning profiles", err, signingProfileRemedy)
	}
	output, err := s.idents.CodeSigningIdentities(ctx)
	if err != nil {
		return failedFrom("could not list the code signing identities", err, signingProfileRemedy)
	}
	keychain := identityHashes(output)
	for _, p := range list {
		if s.usable(p, keychain) {
			return Result{Status: StatusOK, Message: "automatic signing has a current profile for the team " + diag.MaskTail(s.cfg.Team) + " that allows a keychain certificate"}
		}
	}
	return Result{
		Status:  StatusFailed,
		Message: "automatic signing cannot sign this build, because no Apple account is signed in to Xcode and no current Xcode-managed provisioning profile of the team " + diag.MaskTail(s.cfg.Team) + " covers the runner, lists the device and allows a certificate in the keychain",
		Remedy:  signingProfileRemedy,
	}
}

const signingProfileRemedy = "Sign in to Xcode with the Apple ID of the team, under Settings then Accounts, or run export " + signStyleEnvVar + "=" + signStyleManual + " and export " + profileEnvVar + "=<profile name> with a development profile that includes your certificate and this device."

func (s iosSigningProfileStep) usable(p SigningProfile, keychain map[string]bool) bool {
	if !p.XcodeManaged || p.TeamID != s.cfg.Team || !p.Expires.After(s.now()) {
		return false
	}
	if !coversBundle(p.AppID, p.TeamID, s.cfg.BundleID) {
		return false
	}
	if len(p.Devices) > 0 && s.cfg.DeviceID != "" && !contains(p.Devices, s.cfg.DeviceID) {
		return false
	}
	for _, h := range p.CertificateHashes {
		if keychain[h] {
			return true
		}
	}
	return false
}

// coversBundle reports whether the application identifier is the
// team wildcard or names a bundle id that the runner bundle id starts
// with, because the runner derives its bundle ids from the host one.
func coversBundle(appID, team, bundleID string) bool {
	rest, ok := strings.CutPrefix(appID, team+".")
	if !ok {
		return false
	}
	if rest == "*" {
		return true
	}
	return rest != "" && strings.HasPrefix(bundleID, strings.TrimSuffix(rest, "*"))
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

var identityHashLine = regexp.MustCompile(`^\s*\d+\)\s+([0-9A-Fa-f]{40})\s+"(.*)"\s*$`)

// identityHashes returns the certificate hashes of the development
// identities in the output of security find-identity, upper case.
func identityHashes(output string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		if m := identityHashLine.FindStringSubmatch(line); m != nil && isDevelopmentIdentity(m[2]) {
			out[strings.ToUpper(m[1])] = true
		}
	}
	return out
}
