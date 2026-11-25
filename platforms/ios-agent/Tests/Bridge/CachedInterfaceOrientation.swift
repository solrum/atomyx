import Foundation
import CoreGraphics

/// Drops a cached interface orientation so the next read goes back to
/// its source.
protocol InterfaceOrientationInvalidating: AnyObject {
    func invalidate()

    /// Drops the cached orientation and keeps every read going to the
    /// source for the next `duration` seconds.
    func invalidate(bypassingFor duration: TimeInterval)
}

/// Interface orientation source that remembers the code another source
/// resolved, for at most `timeToLive` seconds or until `invalidate()`.
///
/// Gestures read the interface orientation on every call, and the source
/// it wraps reads the foreground app's frame on the main thread, which
/// costs about 100 ms on a physical device. Callers invalidate after any
/// change the runner makes that can rotate the interface or replace the
/// app on screen. The time to live bounds how long a change the runner
/// did not make, such as the app rotating itself, goes unnoticed.
///
/// Safe to call from any thread. A read that misses calls the source
/// without holding the lock, so an invalidation from the main thread
/// never waits on a source read that itself waits for the main thread.
final class CachedInterfaceOrientation: InterfaceOrientationSource, InterfaceOrientationInvalidating {
    /// One second spans a burst of scripted taps yet follows an app that rotates on its own.
    static let defaultTimeToLive: TimeInterval = 1.0

    private let source: InterfaceOrientationSource
    private let timeToLive: TimeInterval
    private let now: () -> TimeInterval

    private let lock = NSLock()
    private var cachedCode: Int?
    private var cachedAt: TimeInterval = 0
    private var generation = 0
    private var bypassUntil: TimeInterval = -.infinity

    /// - Parameters:
    ///   - source: orientation read on a miss.
    ///   - timeToLive: seconds a resolved code stays valid.
    ///   - now: monotonic clock in seconds.
    init(
        source: InterfaceOrientationSource,
        timeToLive: TimeInterval = CachedInterfaceOrientation.defaultTimeToLive,
        now: @escaping () -> TimeInterval = { ProcessInfo.processInfo.systemUptime }
    ) {
        self.source = source
        self.timeToLive = timeToLive
        self.now = now
    }

    var interfaceOrientationCode: Int {
        lock.lock()
        let readAt = now()
        let bypassing = readAt < bypassUntil
        if !bypassing, let code = cachedCode, readAt - cachedAt < timeToLive {
            lock.unlock()
            return code
        }
        let startGeneration = generation
        lock.unlock()

        let code = source.interfaceOrientationCode

        lock.lock()
        defer { lock.unlock() }
        // An invalidation during the read means the value may predate the
        // change, and a read inside a bypass window may predate a rotation
        // still in progress, so either is returned to this caller but not kept.
        if generation == startGeneration && !bypassing {
            cachedCode = code
            cachedAt = readAt
        }
        return code
    }

    var portraitSize: CGSize? {
        return source.portraitSize
    }

    func invalidate() {
        lock.lock()
        defer { lock.unlock() }
        cachedCode = nil
        generation += 1
    }

    func invalidate(bypassingFor duration: TimeInterval) {
        lock.lock()
        defer { lock.unlock() }
        cachedCode = nil
        generation += 1
        bypassUntil = max(bypassUntil, now() + duration)
    }
}
