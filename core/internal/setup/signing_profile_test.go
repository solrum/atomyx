package setup

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

var (
	certDER   = []byte("certificate-bytes-of-the-keychain-identity")
	profNow   = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	profTeam  = "TTTTT11111"
	profPhone = "00008101-000000000000001E"
)

func certHash(der []byte) string {
	sum := sha1.Sum(der)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func goodProfile() SigningProfile {
	return SigningProfile{
		Name: "iOS Team Provisioning Profile: *", TeamID: profTeam, AppID: profTeam + ".*",
		XcodeManaged: true, Expires: profNow.Add(time.Hour),
		CertificateHashes: []string{certHash(certDER)}, Devices: []string{profPhone},
	}
}

func TestParseSigningProfile(t *testing.T) {
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Name</key><string>iOS Team Provisioning Profile: *</string>
<key>IsXcodeManaged</key><true/>
<key>TeamIdentifier</key><array><string>` + profTeam + `</string></array>
<key>ExpirationDate</key><date>2026-01-01T01:00:00Z</date>
<key>DeveloperCertificates</key><array><data>` + base64.StdEncoding.EncodeToString(certDER) + `</data></array>
<key>ProvisionedDevices</key><array><string>` + strings.ToLower(profPhone) + `</string></array>
<key>Entitlements</key><dict><key>application-identifier</key><string>` + profTeam + `.*</string></dict>
</dict></plist>`
	got, err := ParseSigningProfile([]byte(plist))
	if err != nil {
		t.Fatal(err)
	}
	want := goodProfile()
	if got.Name != want.Name || got.TeamID != want.TeamID || got.AppID != want.AppID || !got.XcodeManaged ||
		!got.Expires.Equal(want.Expires) || len(got.CertificateHashes) != 1 || got.CertificateHashes[0] != want.CertificateHashes[0] ||
		len(got.Devices) != 1 || got.Devices[0] != profPhone {
		t.Errorf("ParseSigningProfile = %+v, want %+v", got, want)
	}
	if _, err := ParseSigningProfile([]byte("not a plist")); err == nil {
		t.Error("ParseSigningProfile accepted text that is not a property list")
	}
}
