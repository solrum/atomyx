import Foundation

/// Bundle ids recently seen running in the foreground with no window,
/// such as the CarPlay app on a physical device, so the capped candidate
/// pass behind every gesture can skip them instead of querying their
/// windows each time.
///
/// An id is kept for `timeToLive` seconds or until `forgetAll()`,
/// whichever comes first.
///
/// Not synchronized: every caller runs on the main thread, the same
/// constraint `DriverState` relies on.
final class WindowlessForegroundIds {
    private let timeToLive: TimeInterval
    private let now: () -> TimeInterval
    private var seenAt: [String: TimeInterval] = [:]

    /// - Parameters:
    ///   - timeToLive: seconds an id is kept.
    ///   - now: monotonic clock in seconds.
    init(timeToLive: TimeInterval, now: @escaping () -> TimeInterval) {
        self.timeToLive = timeToLive
        self.now = now
    }

    func remember(_ bundleId: String) {
        seenAt[bundleId] = now()
    }

    func forget(_ bundleId: String) {
        seenAt[bundleId] = nil
    }

    func forgetAll() {
        seenAt.removeAll()
    }

    /// Whether `bundleId` was seen without a window within `timeToLive`.
    func contains(_ bundleId: String) -> Bool {
        guard let at = seenAt[bundleId] else { return false }
        if now() - at < timeToLive { return true }
        seenAt[bundleId] = nil
        return false
    }
}
