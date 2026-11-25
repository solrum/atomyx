package device

import (
	"context"

	"dev.atomyx/internal/androiddriver"
)

// LocalAgentDigest returns the SHA-256 of the agent APK file at path as
// lowercase hex.
func (s *AndroidAgentSetup) LocalAgentDigest(path string) (string, error) {
	return androiddriver.APKFileDigest(path)
}

// InstalledAgentDigest returns the SHA-256 of the agent APK installed
// on the device with the given serial as lowercase hex.
func (s *AndroidAgentSetup) InstalledAgentDigest(ctx context.Context, serial string) (string, error) {
	digest, err := androiddriver.NewAgentInspector(s.runner, serial).InstalledAPKDigest(ctx)
	return digest, adbFailure(err)
}
