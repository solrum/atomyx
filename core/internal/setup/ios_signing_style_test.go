package setup

import (
	"context"
	"errors"
	"testing"
)

func TestIOSSigningStyleStep(t *testing.T) {
	oneTeam := fakeIdentities{output: devIdentity, teams: map[string]string{devName: "TTTTT11111"}}
	cases := []struct {
		name       string
		target     IOSTarget
		cfg        IOSSigningStyleConfig
		identities fakeIdentities
		status     Status
		contains   []string
		remedy     bool
	}{
		{"simulator needs no signing", IOSTargetSimulator, IOSSigningStyleConfig{Style: "Manual"}, fakeIdentities{err: errors.New("unused")}, StatusOK, []string{"needs no code signing"}, false},
		{"manual with a profile", IOSTargetPhysical, IOSSigningStyleConfig{Style: "Manual", ProvisioningProfile: "Wildcard Dev"}, fakeIdentities{}, StatusOK, []string{"Wildcard Dev"}, false},
		{"manual without a profile", IOSTargetPhysical, IOSSigningStyleConfig{Style: "Manual", Team: "TTTTT11111"}, oneTeam, StatusManual, []string{"ATOMYX_PROVISIONING_PROFILE_SPECIFIER is not set", "export ATOMYX_PROVISIONING_PROFILE_SPECIFIER=<profile name>"}, true},
		{"manual with a blank profile", IOSTargetUnknown, IOSSigningStyleConfig{Style: " Manual ", ProvisioningProfile: "  "}, fakeIdentities{}, StatusManual, []string{"ATOMYX_PROVISIONING_PROFILE_SPECIFIER"}, true},
		{"unknown style", IOSTargetPhysical, IOSSigningStyleConfig{Style: "manual"}, fakeIdentities{}, StatusManual, []string{"manual, which is neither Automatic nor Manual", "export ATOMYX_CODE_SIGN_STYLE=Automatic"}, true},
		{"automatic with the team's identity", IOSTargetPhysical, IOSSigningStyleConfig{Team: "TTTTT11111"}, oneTeam, StatusOK, []string{"TTTTT11111 has a development signing identity"}, false},
		{"explicit automatic with the team's identity", IOSTargetPhysical, IOSSigningStyleConfig{Style: "Automatic", Team: "TTTTT11111"}, oneTeam, StatusOK, []string{"has a development signing identity"}, false},
		{"automatic without the team's identity warns", IOSTargetPhysical, IOSSigningStyleConfig{Team: "ZZZZZ99999"}, oneTeam, StatusOK, []string{"no development signing identity of the team ZZZZZ99999", "ATOMYX_CODE_SIGN_STYLE=Manual", "ATOMYX_PROVISIONING_PROFILE_SPECIFIER"}, true},
		{"automatic with no identity warns", IOSTargetPhysical, IOSSigningStyleConfig{Team: "TTTTT11111"}, fakeIdentities{output: "     0 valid identities found\n"}, StatusOK, []string{"no development signing identity"}, true},
		{"automatic when listing fails warns", IOSTargetPhysical, IOSSigningStyleConfig{Team: "TTTTT11111"}, fakeIdentities{err: errors.New("security: not found")}, StatusOK, []string{"could not be listed"}, true},
		{"automatic without a team leaves it to the team step", IOSTargetPhysical, IOSSigningStyleConfig{}, fakeIdentities{err: errors.New("unused")}, StatusOK, []string{IOSSigningTeamStepID}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NewIOSSigningStyleStep(tc.target, tc.cfg, tc.identities).Check(context.Background())
			assertResult(t, got, tc.status, tc.contains)
			if (got.Remedy != "") != tc.remedy {
				t.Errorf("remedy = %q, want one: %v", got.Remedy, tc.remedy)
			}
		})
	}
}
