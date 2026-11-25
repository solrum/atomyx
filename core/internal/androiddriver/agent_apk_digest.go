package androiddriver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// sha256HexLen is the length of a SHA-256 digest written in hex.
const sha256HexLen = sha256.Size * 2

// APKFileDigest returns the SHA-256 of the file at path as lowercase
// hex.
func APKFileDigest(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// InstalledAPKDigest returns the SHA-256 of the agent's installed base
// APK as lowercase hex. It hashes on the device when the device has
// sha256sum, and otherwise pulls the APK to a temporary host file and
// hashes it there. The device is never changed.
func (i *AgentInspector) InstalledAPKDigest(ctx context.Context) (string, error) {
	path, err := i.installedAPKPath(ctx)
	if err != nil {
		return "", err
	}
	if digest, ok := i.deviceDigest(ctx, path); ok {
		return digest, nil
	}
	return i.pulledDigest(ctx, path)
}

func (i *AgentInspector) installedAPKPath(ctx context.Context) (string, error) {
	result, err := i.proc.Run(ctx, "adb", "-s", i.serial, "shell", "pm", "path", agentPackage)
	if err != nil {
		return "", err
	}
	path, found := parseBaseAPKPath(result.Stdout)
	if !found {
		return "", errors.New("the device reports no APK path for the agent package")
	}
	return path, nil
}

// parseBaseAPKPath picks the base APK out of pm path output, which
// lists one package: line per APK when the app ships split APKs.
func parseBaseAPKPath(stdout string) (string, bool) {
	var first string
	for _, line := range strings.Split(stdout, "\n") {
		path, ok := strings.CutPrefix(strings.TrimSpace(line), "package:")
		if !ok || path == "" {
			continue
		}
		if strings.HasSuffix(path, "/base.apk") {
			return path, true
		}
		if first == "" {
			first = path
		}
	}
	return first, first != ""
}

// deviceDigest reports false when the device cannot hash the file, for
// example because its toolbox has no sha256sum. Older adb versions exit
// zero whatever the remote command did, so the output is validated
// rather than trusted.
func (i *AgentInspector) deviceDigest(ctx context.Context, path string) (string, bool) {
	result, err := i.proc.Run(ctx, "adb", "-s", i.serial, "shell", "sha256sum", path)
	if err != nil {
		return "", false
	}
	fields := strings.Fields(result.Stdout)
	if len(fields) == 0 || !isSHA256Hex(fields[0]) {
		return "", false
	}
	return strings.ToLower(fields[0]), true
}

func (i *AgentInspector) pulledDigest(ctx context.Context, path string) (string, error) {
	dir, err := os.MkdirTemp("", "atomyx-agent-apk-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	local := filepath.Join(dir, "base.apk")
	if _, err := i.proc.Run(ctx, "adb", "-s", i.serial, "pull", path, local); err != nil {
		return "", fmt.Errorf("could not copy the installed agent APK from the device: %w", err)
	}
	return APKFileDigest(local)
}

func isSHA256Hex(s string) bool {
	if len(s) != sha256HexLen {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}
