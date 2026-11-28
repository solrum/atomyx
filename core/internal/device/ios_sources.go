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
// Each cache directory is named by a fingerprint of the bundled content
// it holds, so a changed bundle never reuses a stale directory.
//
// A definite choice is made once per target for the life of the value.
// A fallback caused by a probe that failed or timed out is not
// remembered, so the next call looks again. Targets are resolved
// independently, and a caller waiting on another call for the same
// target gives up when its context ends. A nil *IosSources serves a
// source checkout only.
type IosSources struct {
	deps IosSourcesDeps

	mu   sync.Mutex
	memo map[iosSourceKey]IosSource

	targets flightGroup[iosChoice]
	builds  flightGroup[error]
}

type iosSourceKey struct {
	udid string
	kind IosAgentKind
}

func (k iosSourceKey) String() string { return k.udid + "\x00" + string(k.kind) }

// iosChoice is a chosen source and whether the choice holds for the
// life of the process, which is false when a failed probe forced it.
type iosChoice struct {
	source   IosSource
	definite bool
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
// given kind, unpacking or copying bundled files into the cache when
// they are chosen. configured and env are the explicit project
// directory and the value of ATOMYX_IOS_DRIVER_DIR, which a source
// checkout search honors before anything is bundled. An empty udid or
// an unknown kind never selects the prebuilt runner. It returns the
// zero IosSource when ctx ends first.
func (s *IosSources) Resolve(ctx context.Context, udid string, kind IosAgentKind, configured, env string) IosSource {
	if dir := resolveIosProjectDir(configured, env); dir != "" {
		return IosSource{ProjectDir: dir}
	}
	if s == nil {
		return IosSource{}
	}
	key := iosSourceKey{udid: udid, kind: kind}
	if cached, ok := s.remembered(key); ok {
		return cached
	}
	choice, err := s.targets.do(ctx, key.String(), func() iosChoice {
		if cached, ok := s.remembered(key); ok {
			return iosChoice{source: cached, definite: true}
		}
		choice := s.choose(ctx, udid, kind, true)
		if choice.definite && ctx.Err() == nil {
			s.mu.Lock()
			s.memo[key] = choice.source
			s.mu.Unlock()
		}
		return choice
	})
	if err != nil {
		return IosSource{}
	}
	return choice.source
}

// Peek returns the source Resolve would choose without unpacking,
// copying or creating anything, so a check that must not change the
// machine can report where the runner would come from. The directories
// it names may not exist yet. It still runs the read-only toolchain
// probes, and it remembers nothing.
func (s *IosSources) Peek(ctx context.Context, udid string, kind IosAgentKind, configured, env string) IosSource {
	if dir := resolveIosProjectDir(configured, env); dir != "" {
		return IosSource{ProjectDir: dir}
	}
	if s == nil {
		return IosSource{}
	}
	if cached, ok := s.remembered(iosSourceKey{udid: udid, kind: kind}); ok {
		return cached
	}
	return s.choose(ctx, udid, kind, false).source
}

func (s *IosSources) remembered(key iosSourceKey) (IosSource, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cached, ok := s.memo[key]
	return cached, ok
}

// choose picks the source for one target. When apply is false it only
// names where the files would be and writes nothing.
func (s *IosSources) choose(ctx context.Context, udid string, kind IosAgentKind, apply bool) iosChoice {
	agentDir, haveAgent := s.deps.Share.IosAgentDir()
	runnerDir, haveRunner := s.deps.Share.SimulatorRunnerDir()
	if !haveAgent && !haveRunner {
		return iosChoice{definite: true}
	}
	cacheRoot, err := s.cacheRoot()
	if err != nil {
		s.deps.Logger.Warn("the bundled iOS runner cannot be used because the cache directory is unavailable", logging.LogContext{"error": err.Error()})
		return iosChoice{}
	}

	var reason string
	transient := false
	switch {
	case kind == IosAgentKindDevice:
		reason = "a physical device needs a runner signed for your team"
	case kind != IosAgentKindSimulator || udid == "":
		reason = "the target is not known to be a simulator"
	case !haveRunner:
		reason = "this install ships no prebuilt simulator runner"
	default:
		var plan prebuiltPlan
		plan, reason, transient = s.planPrebuilt(ctx, udid, runnerDir, cacheRoot)
		if plan.dest != "" {
			if !apply {
				return iosChoice{source: IosSource{PrebuiltBuildDir: plan.dest}}
			}
			err := s.materialize(ctx, plan.dest, func() error { return s.unpack(ctx, plan.archive, plan.dest) })
			if err == nil {
				s.deps.Logger.Info("using the prebuilt iOS simulator runner", logging.LogContext{"udid": udid, "reason": plan.fits})
				return iosChoice{source: IosSource{PrebuiltBuildDir: plan.dest}, definite: true}
			}
			reason, transient = "the prebuilt runner could not be unpacked: "+err.Error(), true
		}
	}

	if !haveAgent {
		s.deps.Logger.Warn("the bundled iOS agent sources are missing, so the runner cannot be built", logging.LogContext{"reason": reason})
		return iosChoice{definite: !transient}
	}
	fingerprint, err := assets.FingerprintTree(agentDir)
	if err != nil {
		s.deps.Logger.Warn("could not read the bundled iOS agent sources", logging.LogContext{"error": err.Error()})
		return iosChoice{}
	}
	dst := assets.EntryDir(cacheRoot, s.deps.Version, iosAgentCacheName, fingerprint)
	if !apply {
		return iosChoice{source: IosSource{ProjectDir: dst}}
	}
	err = s.materialize(ctx, dst, func() error {
		_, err := assets.CopyOnce(agentDir, dst)
		return err
	})
	if err != nil {
		s.deps.Logger.Warn("could not copy the bundled iOS agent sources into the cache", logging.LogContext{"error": err.Error()})
		return iosChoice{}
	}
	s.deps.Logger.Info("building the iOS runner from the bundled sources", logging.LogContext{"udid": udid, "reason": reason, "dir": dst})
	return iosChoice{source: IosSource{ProjectDir: dst}, definite: !transient}
}

// materialize runs build for the cache directory dest, once at a time
// per directory, so two targets that need the same runner share one
// unpack and a target that needs another directory never waits for it.
func (s *IosSources) materialize(ctx context.Context, dest string, build func() error) error {
	err, waitErr := s.builds.do(ctx, dest, build)
	if waitErr != nil {
		return waitErr
	}
	return err
}

func (s *IosSources) cacheRoot() (string, error) {
	if s.deps.CacheRoot != "" {
		return s.deps.CacheRoot, nil
	}
	return os.UserCacheDir()
}

// prebuiltPlan names the archive of a prebuilt runner that fits the
// machine, the cache directory it unpacks into, and why it fits.
type prebuiltPlan struct {
	archive string
	dest    string
	fits    string
}

// planPrebuilt decides whether the prebuilt runner fits the machine
// without unpacking it. When it does, the plan names the directory the
// runner unpacks into, which carries a fingerprint of the manifest and
// the archive. Otherwise the plan is empty and the reason says why. The
// transient result is true when a failed probe or an unreadable file,
// rather than a fact about the bundle or the machine, decided the
// outcome.
func (s *IosSources) planPrebuilt(ctx context.Context, udid, runnerDir, cacheRoot string) (plan prebuiltPlan, reason string, transient bool) {
	manifestPath := filepath.Join(runnerDir, assets.RunnerManifestName())
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return prebuiltPlan{}, "the prebuilt runner manifest cannot be read: " + err.Error(), true
	}
	manifest, err := iosdriver.ParseRunnerManifest(data)
	if err != nil {
		return prebuiltPlan{}, err.Error(), false
	}
	probeCtx, cancel := context.WithTimeout(ctx, iosSourceProbeTimeout)
	defer cancel()
	host := iosdriver.RunnerHost{
		Architecture:    iosdriver.HostArchitecture(s.deps.Architecture),
		ProtocolVersion: version.AgentProtocolVersion,
	}
	if build, err := iosdriver.SelectedXcodeBuild(probeCtx, s.deps.Runner); err == nil {
		host.XcodeBuild = build
	} else {
		transient = true
	}
	if runtimeVersion, err := iosdriver.SimulatorRuntimeVersion(probeCtx, s.deps.Runner, udid); err == nil {
		host.RuntimeVersion = runtimeVersion
	} else {
		transient = true
	}
	if mismatch := manifest.Mismatch(host); mismatch != "" {
		return prebuiltPlan{}, mismatch, transient
	}
	archive := filepath.Join(runnerDir, manifest.Archive)
	fingerprint, err := assets.FingerprintFiles(manifestPath, archive)
	if err != nil {
		return prebuiltPlan{}, "the prebuilt runner archive cannot be read: " + err.Error(), true
	}
	return prebuiltPlan{
		archive: archive,
		dest:    assets.EntryDir(cacheRoot, s.deps.Version, iosRunnerCacheName, fingerprint),
		fits:    fmt.Sprintf("it matches Xcode build %s and iOS %s on %s", host.XcodeBuild, host.RuntimeVersion, host.Architecture),
	}, "", false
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
	assets.PrunePartials(parent, assets.StalePartialAge)
	staging, err := os.MkdirTemp(parent, filepath.Base(dest)+".partial-")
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
