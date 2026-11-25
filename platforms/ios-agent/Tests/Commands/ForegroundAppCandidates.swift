import Foundation
import XCTest

/// Bundle ids the host named as possibly in the foreground, kept so the
/// runner can find an app it does not track.
///
/// XCUITest has no public query for the app in front. An app the runner
/// did not launch, such as the handler of a link opened without a bundle
/// id or an app started from its home screen icon, is found only by
/// asking each candidate's `XCUIApplication.state`. The host sends a
/// candidate list with some commands, and the latest list replaces the
/// earlier one.
///
/// On a physical device the list holds every installed app, so a pass
/// over all of it on the home screen costs one state query per app. The
/// remembered list is therefore probed in passes of at most
/// `maxProbesPerPass` candidates that walk the list in turn, and once
/// probes have covered the whole list without a match, the miss is
/// remembered until `forgetProbeResults()` or for `missTimeToLive` seconds,
/// whichever comes first.
///
/// Only the capped pass reads the remembered miss. A probe of the whole
/// list always queries afresh, because a gesture can bring another app
/// to the front without the runner noticing, and a stale miss there
/// would send input to a backgrounded app.
///
/// Ids seen running in the foreground with no window are skipped by the
/// capped pass for the same lifetime, see `WindowlessForegroundIds`.
///
/// Not synchronized: every caller runs on the main thread, the same
/// constraint `DriverState` relies on.
final class ForegroundAppCandidates {
    typealias Match = (app: XCUIApplication, bundleId: String)

    /// Sixteen state queries take about 20 ms cold on a simulator, and passes still cover a few hundred apps within a few dozen reads.
    static let maxProbesPerPass = 16

    private let probe: (String) -> ForegroundAppMatch.Outcome
    private let maxProbesPerPass: Int
    private let missTimeToLive: TimeInterval
    private let now: () -> TimeInterval
    private let windowless: WindowlessForegroundIds

    private var remembered: [String] = []
    private var mostRecent: String?
    private var cursor = 0
    private var probedWithoutMatch = 0
    private var missKnownAt: TimeInterval?

    /// - Parameters:
    ///   - probe: whether the application for a bundle id is in front.
    ///   - maxProbesPerPass: most candidates one pass over the remembered
    ///     list probes.
    ///   - missTimeToLive: seconds a miss over the whole list, or an id
    ///     seen in the foreground without a window, is kept.
    ///   - now: monotonic clock in seconds.
    init(
        probe: @escaping (String) -> ForegroundAppMatch.Outcome = ForegroundAppMatch().outcome,
        maxProbesPerPass: Int = ForegroundAppCandidates.maxProbesPerPass,
        missTimeToLive: TimeInterval = CachedInterfaceOrientation.defaultTimeToLive,
        now: @escaping () -> TimeInterval = { ProcessInfo.processInfo.systemUptime }
    ) {
        self.probe = probe
        self.maxProbesPerPass = max(1, maxProbesPerPass)
        self.missTimeToLive = missTimeToLive
        self.now = now
        self.windowless = WindowlessForegroundIds(timeToLive: missTimeToLive, now: now)
    }

    /// Replaces the remembered list. An empty list keeps the earlier one,
    /// because a command that sends none says nothing about the screen.
    func remember(_ bundleIds: [String]) {
        guard !bundleIds.isEmpty else { return }
        remembered = bundleIds
        cursor = 0
        forgetMiss()
    }

    /// Records the app most recently launched, opened, or bound, which is
    /// probed first because it is the likeliest to be in front.
    func noteMostRecent(_ bundleId: String) {
        mostRecent = bundleId.isEmpty ? nil : bundleId
    }

    /// Drops the remembered miss and the ids seen without a window, so the
    /// next pass probes every candidate again. Called on every change the
    /// runner makes that can bring another app to the front.
    func forgetProbeResults() {
        forgetMiss()
        windowless.forgetAll()
    }

    private func forgetMiss() {
        missKnownAt = nil
        probedWithoutMatch = 0
    }

    /// First remembered candidate running in the foreground among the
    /// next pass of at most `maxProbesPerPass` candidates, or nil when
    /// none of them is or a miss over the whole list is still remembered.
    func firstForeground() -> Match? {
        guard !missIsRemembered() else { return nil }
        return pass(limit: maxProbesPerPass)
    }

    /// First remembered candidate running in the foreground, probing the
    /// whole list, or nil when none is. Never reads a remembered miss.
    /// For commands that must not miss the app in front, because a capped
    /// pass over a long list can take several calls to reach it.
    ///
    /// A miss found here is remembered for the capped pass: the whole
    /// list was just probed, so the capped reads would only repeat the
    /// same queries within the miss lifetime.
    func firstForegroundOfAll() -> Match? {
        pass(limit: nil)
    }

    private func pass(limit: Int?) -> Match? {
        guard !remembered.isEmpty else { return nil }
        let others = remembered.filter { $0 != mostRecent }
        let leadsWithRecent = others.count < remembered.count
        let capped = limit != nil
        var probed = Set<String>()

        if leadsWithRecent, let recent = mostRecent, let app = probeOnce(recent, capped: capped, probed: &probed) {
            forgetMiss()
            return (app, recent)
        }
        let budget: Int
        if let limit = limit {
            let uncovered = max(0, others.count - probedWithoutMatch)
            budget = min(uncovered, limit - (leadsWithRecent ? 1 : 0))
        } else {
            budget = others.count
        }
        for offset in 0..<budget {
            let index = (cursor + offset) % others.count
            if let app = probeOnce(others[index], capped: capped, probed: &probed) {
                // The next pass starts at the match, because an app found
                // in front while the tracked app is in the background is
                // not bound and would otherwise be probed last.
                cursor = index
                forgetMiss()
                return (app, others[index])
            }
        }
        if !others.isEmpty {
            cursor = (cursor + budget) % others.count
        }
        probedWithoutMatch += budget
        if probedWithoutMatch >= others.count {
            missKnownAt = now()
        }
        return nil
    }

    /// First of `bundleIds` running in the foreground, probing the most
    /// recent app first when it is among them. Never reads a remembered
    /// miss. Probes the whole list, so a miss on the remembered list is
    /// remembered for the capped pass.
    func firstForeground(in bundleIds: [String]) -> Match? {
        var probed = Set<String>()
        for bundleId in probeOrder(bundleIds) {
            if let app = probeOnce(bundleId, capped: false, probed: &probed) {
                forgetMiss()
                return (app, bundleId)
            }
        }
        if bundleIds == remembered {
            missKnownAt = now()
        }
        return nil
    }

    /// The application for `bundleId` when it is in front, else nil.
    /// Probes each id at most once per pass, because a list can name an
    /// id twice and a second probe would repeat the same queries.
    private func probeOnce(_ bundleId: String, capped: Bool, probed: inout Set<String>) -> XCUIApplication? {
        guard probed.insert(bundleId).inserted else { return nil }
        if capped && windowless.contains(bundleId) { return nil }
        switch probe(bundleId) {
        case .inFront(let app):
            windowless.forget(bundleId)
            return app
        case .foregroundWithoutWindow:
            windowless.remember(bundleId)
            return nil
        case .notInFront:
            windowless.forget(bundleId)
            return nil
        }
    }

    private func missIsRemembered() -> Bool {
        guard let at = missKnownAt else { return false }
        if now() - at < missTimeToLive { return true }
        forgetMiss()
        return false
    }

    private func probeOrder(_ bundleIds: [String]) -> [String] {
        guard let recent = mostRecent, let index = bundleIds.firstIndex(of: recent), index > 0 else {
            return bundleIds
        }
        var ordered = bundleIds
        ordered.remove(at: index)
        ordered.insert(recent, at: 0)
        return ordered
    }
}
