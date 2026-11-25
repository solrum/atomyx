package setup

import "context"

// AgentBuildDigests reads content digests of the agent APK, so setup
// can tell whether the agent on a device is the local build. Debug
// builds share one version code, so only the content tells two builds
// apart.
type AgentBuildDigests interface {
	// LocalAgentDigest returns the SHA-256 of the APK file at path as
	// lowercase hex.
	LocalAgentDigest(path string) (string, error)
	// InstalledAgentDigest returns the SHA-256 of the agent APK
	// installed on the device with the given serial as lowercase hex.
	InstalledAgentDigest(ctx context.Context, serial string) (string, error)
}
