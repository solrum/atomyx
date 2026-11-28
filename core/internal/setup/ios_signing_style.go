package setup

import (
	"context"
	"strings"

	"dev.atomyx/internal/diag"
)

// IOSSigningStyleStepID is the stable identifier the step reports.
const IOSSigningStyleStepID = "ios-signing-style"

const (
	signStyleEnvVar      = "ATOMYX_CODE_SIGN_STYLE"
	profileEnvVar        = "ATOMYX_PROVISIONING_PROFILE_SPECIFIER"
	signStyleAutomatic   = "Automatic"
	signStyleManual      = "Manual"
	manualStyleAlternate = "To sign with a provisioning profile you manage instead, run export " + signStyleEnvVar + "=" + signStyleManual + " and export " + profileEnvVar + "=<profile name>."
)

// IOSSigningStyleConfig is the signing selection of a physical device
// build.
type IOSSigningStyleConfig struct {
	// Style is the value of ATOMYX_CODE_SIGN_STYLE. Empty selects
	// Automatic.
	Style string
	// ProvisioningProfile is the value of
	// ATOMYX_PROVISIONING_PROFILE_SPECIFIER.
	ProvisioningProfile string
	// Team is the value of ATOMYX_DEV_TEAM.
	Team string
}

type iosSigningStyleStep struct {
	target     IOSTarget
	cfg        IOSSigningStyleConfig
	identities SigningIdentityLister
}

// NewIOSSigningStyleStep returns the step that requires the signing
// style of a physical device build to be usable. Manual signing needs
// a provisioning profile name. Automatic signing always passes, with a
// warning when the keychain holds no development identity of the
// selected team, because Xcode can still create one during the build.
// A style other than Automatic or Manual needs the operator. A
// simulator build needs no signing. The step never writes a file or an
// environment variable.
func NewIOSSigningStyleStep(target IOSTarget, cfg IOSSigningStyleConfig, identities SigningIdentityLister) Step {
	cfg.Style = strings.TrimSpace(cfg.Style)
	cfg.ProvisioningProfile = strings.TrimSpace(cfg.ProvisioningProfile)
	cfg.Team = strings.TrimSpace(cfg.Team)
	return iosSigningStyleStep{target: target, cfg: cfg, identities: identities}
}

func (iosSigningStyleStep) ID() string { return IOSSigningStyleStepID }

func (s iosSigningStyleStep) Check(ctx context.Context) Result {
	if s.target == IOSTargetSimulator {
		return Result{Status: StatusOK, Message: "a simulator build needs no code signing"}
	}
	switch s.cfg.Style {
	case "", signStyleAutomatic:
		return s.automatic(ctx)
	case signStyleManual:
		if s.cfg.ProvisioningProfile == "" {
			return Result{
				Status:  StatusManual,
				Message: signStyleEnvVar + " is " + signStyleManual + ", but " + profileEnvVar + " is not set",
				Remedy:  "Run export " + profileEnvVar + "=<profile name> with the name of a development provisioning profile of your team, or unset " + signStyleEnvVar + " to sign automatically.",
			}
		}
		return Result{Status: StatusOK, Message: "manual signing uses the provisioning profile " + s.cfg.ProvisioningProfile}
	default:
		return Result{
			Status:  StatusManual,
			Message: signStyleEnvVar + " is " + s.cfg.Style + ", which is neither " + signStyleAutomatic + " nor " + signStyleManual,
			Remedy:  "Run export " + signStyleEnvVar + "=" + signStyleAutomatic + ", or export " + signStyleEnvVar + "=" + signStyleManual + " together with " + profileEnvVar + ".",
		}
	}
}

// automatic never fails, because a missing identity is only a hint:
// Xcode creates a development certificate during an automatic build
// when the team's account is signed in.
func (s iosSigningStyleStep) automatic(ctx context.Context) Result {
	if s.cfg.Team == "" {
		return Result{Status: StatusOK, Message: "automatic signing is selected. The signing team is checked by " + IOSSigningTeamStepID}
	}
	output, err := s.identities.CodeSigningIdentities(ctx)
	if err != nil {
		return Result{
			Status:  StatusOK,
			Message: "automatic signing is selected, but the keychain identities could not be listed, so no identity of the team " + diag.MaskTail(s.cfg.Team) + " was confirmed",
			Remedy:  manualStyleAlternate,
		}
	}
	for _, team := range readIdentityTeams(ctx, s.identities, ParseDevelopmentIdentities(output)) {
		if team == s.cfg.Team {
			return Result{Status: StatusOK, Message: "automatic signing is selected and the team " + diag.MaskTail(s.cfg.Team) + " has a development signing identity"}
		}
	}
	return Result{
		Status:  StatusOK,
		Message: "automatic signing is selected, but no development signing identity of the team " + diag.MaskTail(s.cfg.Team) + " was found in the keychain. Xcode creates one during the build only when that team's Apple ID is signed in to Xcode",
		Remedy:  manualStyleAlternate,
	}
}
