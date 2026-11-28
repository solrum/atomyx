// Package assets locates the files a release install ships next to the
// binaries, so the host can use them without a source checkout.
//
// A release archive holds the binaries and a share/atomyx directory.
// Homebrew links the binaries into its own bin directory, so the
// location is derived from the real path of the executable, never from
// the path it was started through.
//
// The package depends only on the standard library, so it sits below
// every consumer.
package assets

import (
	"os"
	"path/filepath"
)

const (
	// EnvShareDir names the environment variable that points at a
	// share/atomyx directory and overrides the location derived from
	// the executable.
	EnvShareDir = "ATOMYX_SHARE_DIR"

	shareDirName = "share"
	shareAppName = "atomyx"

	androidAPKRel      = "android/atomyx-agent.apk"
	iosRunnerRel       = "ios/simulator-runner"
	iosAgentRel        = "ios/ios-agent"
	runnerManifestName = "manifest.json"
	iosAgentMarker     = "project.yml"
)

// Share is the located share/atomyx directory. The zero value holds
// nothing, and every accessor of it reports not found.
type Share struct {
	dir string
}

// Locate finds the share directory. override is the value of
// EnvShareDir. When it is not empty it is the only candidate, because
// an explicit setting must never fall back to a guess. Otherwise the
// candidates are share/atomyx next to the real executable, then
// share/atomyx one level above it for a bin directory layout.
// executable is the path os.Executable reports, and it may be empty.
// A directory that does not exist is not a candidate, so Locate
// returns the zero Share when nothing is installed.
func Locate(override, executable string) Share {
	if override != "" {
		if isDir(override) {
			return Share{dir: override}
		}
		return Share{}
	}
	if executable == "" {
		return Share{}
	}
	real, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return Share{}
	}
	dir := filepath.Dir(real)
	for _, candidate := range []string{
		filepath.Join(dir, shareDirName, shareAppName),
		filepath.Join(filepath.Dir(dir), shareDirName, shareAppName),
	} {
		if isDir(candidate) {
			return Share{dir: candidate}
		}
	}
	return Share{}
}

// Dir returns the share directory, or an empty string when none was
// located.
func (s Share) Dir() string { return s.dir }

// AndroidAPK returns the bundled Android agent APK and whether the file
// exists.
func (s Share) AndroidAPK() (string, bool) {
	return s.file(androidAPKRel)
}

// SimulatorRunnerDir returns the directory of the prebuilt iOS
// Simulator runner, which holds the runner archive and its manifest. It
// reports not found unless the manifest exists.
func (s Share) SimulatorRunnerDir() (string, bool) {
	dir, ok := s.subdir(iosRunnerRel)
	if !ok {
		return "", false
	}
	if _, found := fileIn(dir, runnerManifestName); !found {
		return "", false
	}
	return dir, true
}

// RunnerManifestName is the file name of the runner manifest inside the
// directory SimulatorRunnerDir returns.
func RunnerManifestName() string { return runnerManifestName }

// IosAgentDir returns the bundled iOS agent sources. It reports not
// found unless the directory holds the project definition.
func (s Share) IosAgentDir() (string, bool) {
	dir, ok := s.subdir(iosAgentRel)
	if !ok {
		return "", false
	}
	if _, found := fileIn(dir, iosAgentMarker); !found {
		return "", false
	}
	return dir, true
}

func (s Share) subdir(rel string) (string, bool) {
	if s.dir == "" {
		return "", false
	}
	path := filepath.Join(s.dir, filepath.FromSlash(rel))
	return path, isDir(path)
}

func (s Share) file(rel string) (string, bool) {
	if s.dir == "" {
		return "", false
	}
	return fileIn(s.dir, filepath.FromSlash(rel))
}

func fileIn(dir, rel string) (string, bool) {
	path := filepath.Join(dir, rel)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return path, true
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// FromEnvironment locates the share directory for the running process,
// from EnvShareDir and the path of the executable. A composition root
// calls it once and hands the result to the components that need it.
func FromEnvironment() Share {
	executable, err := os.Executable()
	if err != nil {
		executable = ""
	}
	return Locate(os.Getenv(EnvShareDir), executable)
}
