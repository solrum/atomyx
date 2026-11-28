package setup

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

// SigningProfile is the part of an installed provisioning profile the
// automatic signing check reads.
type SigningProfile struct {
	// Name is the profile name.
	Name string
	// TeamID is the team the profile belongs to.
	TeamID string
	// AppID is the application identifier, the team id and a dot and
	// then a bundle id or a wildcard.
	AppID string
	// XcodeManaged is true for a profile Xcode created for automatic
	// signing.
	XcodeManaged bool
	// Expires is the expiration time of the profile.
	Expires time.Time
	// CertificateHashes holds the SHA-1 of each certificate the profile
	// allows to sign, in upper case hex.
	CertificateHashes []string
	// Devices holds the device ids the profile lists, in upper case.
	// Empty means the profile does not restrict devices.
	Devices []string
}

// ParseSigningProfile reads the decoded property list of a
// provisioning profile.
func ParseSigningProfile(plist []byte) (SigningProfile, error) {
	root, err := decodePlist(plist)
	if err != nil {
		return SigningProfile{}, err
	}
	dict, ok := root.(map[string]any)
	if !ok {
		return SigningProfile{}, errors.New("the profile is not a dictionary")
	}
	p := SigningProfile{Name: plistString(dict["Name"])}
	if managed, ok := dict["IsXcodeManaged"].(bool); ok {
		p.XcodeManaged = managed
	}
	if teams, ok := dict["TeamIdentifier"].([]any); ok && len(teams) > 0 {
		p.TeamID = plistString(teams[0])
	}
	if ent, ok := dict["Entitlements"].(map[string]any); ok {
		p.AppID = plistString(ent["application-identifier"])
	}
	if exp, err := time.Parse(time.RFC3339, plistString(dict["ExpirationDate"])); err == nil {
		p.Expires = exp
	}
	if certs, ok := dict["DeveloperCertificates"].([]any); ok {
		for _, c := range certs {
			if der, ok := c.([]byte); ok {
				sum := sha1.Sum(der)
				p.CertificateHashes = append(p.CertificateHashes, strings.ToUpper(hex.EncodeToString(sum[:])))
			}
		}
	}
	if devs, ok := dict["ProvisionedDevices"].([]any); ok {
		for _, d := range devs {
			p.Devices = append(p.Devices, strings.ToUpper(plistString(d)))
		}
	}
	return p, nil
}

func plistString(v any) string {
	s, _ := v.(string)
	return s
}
