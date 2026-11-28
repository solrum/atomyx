package device

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"dev.atomyx/internal/assets"
	"dev.atomyx/internal/iosdriver"
	"dev.atomyx/internal/logging"
	"dev.atomyx/internal/process"
	"dev.atomyx/internal/version"
)

const (
	// iosSourceProbeTimeout bounds each command that reads the selected
	// Xcode or the simulator list while a source is chosen.
	iosSourceProbeTimeout = 30 * time.Second
	// iosExtractTimeout bounds unpacking the prebuilt runner archive.
	iosExtractTimeout = 5 * time.Minute

	quarantineAttribute = "com.apple.quarantine"

	iosAgentCacheName  = "ios-agent"
	iosRunnerCacheName = "ios-runner"
)

// IosSource says where the iOS runner of one target comes from.
type IosSource struct {
	// ProjectDir is the directory that holds the Xcode project
	// definition the runner is built from. It is empty when none was
	// found, or when PrebuiltBuildDir is set.
	ProjectDir string
	// PrebuiltBuildDir is the build directory that holds an unpacked
	// prebuilt simulator runner. It is empty unless the prebuilt runner
	// was chosen.
	PrebuiltBuildDir string
}

// IosSourcesDeps configures IosSources.
type IosSourcesDeps struct {
	// Share is the release install's bundled files. The zero value
	// means the install ships none, so only a source checkout serves.
	Share assets.Share
	// Runner runs the commands that read the toolchain and unpack the
	// prebuilt runner. It is required.
	Runner process.Runner
	// Logger receives one line for every source it chooses from the
	// bundled files. Nil discards it.
	Logger logging.Logger
	// CacheRoot is the per-user cache directory. Empty uses the
	// operating system's.
	CacheRoot string
	// Version keys the cache. Empty uses the running binary's version.
	Version string
	// Architecture is the Go architecture name of the host. Empty uses
	// the running process's.
	Architecture string
}

// IosSources chooses where the iOS runner comes from.
//
// A source checkout always wins. Otherwise, for a simulator whose
// toolchain fits the manifest, the prebuilt runner is unpacked once into
// the per-version cache and used as it is. In every other case the
// bundled sources are copied once into the same cache and built from
// there, because nothing is ever written into the install prefix. A
// physical device always builds, because only the operator's own team
// can sign for it.
//
// The choice is made once per target for the life of the value. A nil
// *IosSources serves a source checkout only.
type IosSources struct {
	deps IosSourcesDeps

	mu   sync.Mutex
	memo map[iosSourceKey]IosSource
}

type iosSourceKey struct {
	udid string
	kind IosAgentKind
}

// NewIosSources returns an IosSources.
func NewIosSources(deps IosSourcesDeps) *IosSources {
	if deps.Logger == nil {
		deps.Logger = logging.NoopLogger{}
	}
	if deps.Version == "" {
		deps.Version = version.Read().Version
	}
	if deps.Architecture == "" {
		deps.Architecture = runtime.GOARCH
	}
	return &IosSources{deps: deps, memo: make(map[iosSourceKey]IosSource)}
}

// Resolve returns the source of the runner for the target udid of the
// given kind. configured and env are the explicit project directory
// and the value of ATOMYX_IOS_DRIVER_DIR, which a source checkout
// search honors before anything is bundled. An empty udid or an unknown
// kind never selects the prebuilt runner.
func (s *IosSources) Resolve(ctx context.Context, udid string, kind IosAgentKind, configured, env string) IosSource {
	if dir := resolveIosProjectDir(configured, env); dir != "" {
		return IosSource{ProjectDir: dir}
	}
	if s == nil {
		return IosSource{}
	}
	key := iosSourceKey{udid: udid, kind: kind}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cached, ok := s.memo[key]; ok {
		return cached
	}
	source := s.choose(ctx, udid, kind)
	if ctx.Err() == nil {
		s.memo[key] = source
	}
	return source
}

func (s *IosSources) choose(ctx context.Context, udid string, kind IosAgentKind) IosSource {
	agentDir, haveAgent := s.deps.Share.IosAgentDir()
	runnerDir, haveRunner := s.deps.Share.SimulatorRunnerDir()
	if !haveAgent && !haveRunner {
		return IosSource{}
	}
	cacheRoot, err := s.cacheRoot()
	if err != nil {
		s.deps.Logger.Warn("the bundled iOS runner cannot be used because the cache directory is unavailable", logging.LogContext{"error": err.Error()})
		return IosSource{}
	}
	cache := assets.CacheDir(cacheRoot, s.deps.Version)

	var reason string
	switch {
	case kind == IosAgentKindDevice:
		reason = "a physical device needs a runner signed for your team"
	case kind != IosAgentKindSimulator || udid == "":
		reason = "the target is not known to be a simulator"
	case !haveRunner:
		reason = "this install ships no prebuilt simulator runner"
	default:
		prebuilt, why := s.tryPrebuilt(ctx, udid, runnerDir, filepath.Join(cache, iosRunnerCacheName))
		if prebuilt != "" {
			s.deps.Logger.Info("using the prebuilt iOS simulator runner", logging.LogContext{"udid": udid, "reason": why})
			return IosSource{PrebuiltBuildDir: prebuilt}
		}
		reason = why
	}

	if !haveAgent {
		s.deps.Logger.Warn("the bundled iOS agent sources are missing, so the runner cannot be built", logging.LogContext{"reason": reason})
		return IosSource{}
	}
	dst := filepath.Join(cache, iosAgentCacheName)
	if _, err := assets.CopyOnce(agentDir, dst); err != nil {
		s.deps.Logger.Warn("could not copy the bundled iOS agent sources into the cache", logging.LogContext{"error": err.Error()})
		return IosSource{}
	}
	s.deps.Logger.Info("building the iOS runner from the bundled sources", logging.LogContext{"udid": udid, "reason": reason, "dir": dst})
	return IosSource{ProjectDir: dst}
}

func (s *IosSources) cacheRoot() (string, error) {
	if s.deps.CacheRoot != "" {
		return s.deps.CacheRoot, nil
	}
	return os.UserCacheDir()
}

// tryPrebuilt returns the build directory of the unpacked prebuilt
// runner when its manifest fits the machine. Otherwise it returns an
// empty directory and the reason it was not used. On success the second
// value says why the runner fits.
func (s *IosSources) tryPrebuilt(ctx context.Context, udid, runnerDir, dest string) (dir, reason string) {
	manifestPath := filepath.Join(runnerDir, assets.RunnerManifestName())
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", "the prebuilt runner manifest cannot be read: " + err.Error()
	}
	manifest, err := iosdriver.ParseRunnerManifest(data)
	if err != nil {
		return "", err.Error()
	}
	probeCtx, cancel := context.WithTimeout(ctx, iosSourceProbeTimeout)
	defer cancel()
	host := iosdriver.RunnerHost{
		Architecture:    iosdriver.HostArchitecture(s.deps.Architecture),
		ProtocolVersion: version.AgentProtocolVersion,
	}
	if build, err := iosdriver.SelectedXcodeBuild(probeCtx, s.deps.Runner); err == nil {
		host.XcodeBuild = build
	}
	if runtimeVersion, err := iosdriver.SimulatorRuntimeVersion(probeCtx, s.deps.Runner, udid); err == nil {
		host.RuntimeVersion = runtimeVersion
	}
	if mismatch := manifest.Mismatch(host); mismatch != "" {
		return "", mismatch
	}
	if err := s.unpack(ctx, filepath.Join(runnerDir, manifest.Archive), dest); err != nil {
		return "", "the prebuilt runner could not be unpacked: " + err.Error()
	}
	return dest, fmt.Sprintf("it matches Xcode build %s and iOS %s on %s", host.XcodeBuild, host.RuntimeVersion, host.Architecture)
}

// unpack extracts the runner archive into dest unless dest exists. The
// archive is extracted beside dest and renamed into place, so a
// concurrent or interrupted unpack never leaves a partial runner.
func (s *IosSources) unpack(ctx context.Context, archive, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	}
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(parent, iosRunnerCacheName+".partial-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	unpackCtx, cancel := context.WithTimeout(ctx, iosExtractTimeout)
	defer cancel()
	build := filepath.Join(staging, "Build")
	// A downloaded archive carries the quarantine mark, and extraction
	// copies it onto every file. Gatekeeper would then assess each
	// unpacked binary on first launch, so the mark is neither
	// propagated nor left behind, whichever way it reached the files.
	if _, err := s.deps.Runner.Run(unpackCtx, "ditto", "-x", "-k", "--noqtn", archive, build); err != nil {
		return err
	}
	if _, err := s.deps.Runner.Run(unpackCtx, "xattr", "-dr", quarantineAttribute, build); err != nil {
		return fmt.Errorf("could not clear the quarantine mark: %w", err)
	}
	if _, err := os.Stat(filepath.Join(staging, "Build", "Products")); err != nil {
		return fmt.Errorf("the archive holds no Products directory: %w", err)
	}
	if err := os.Rename(staging, dest); err != nil {
		if _, statErr := os.Stat(dest); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}
