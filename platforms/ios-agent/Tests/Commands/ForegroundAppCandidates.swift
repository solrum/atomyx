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
/// Not synchronized: every caller runs on the main thread, the same
/// constraint `DriverState` relies on.
final class ForegroundAppCandidates {
    private let probe: (String) -> XCUIApplication?
    private var remembered: [String] = []
    private var mostRecent: String?

    /// - Parameter probe: returns the application for a bundle id when it
    ///   is running in the foreground, else nil.
    init(probe: @escaping (String) -> XCUIApplication? = ForegroundAppCandidates.foregroundApplication) {
        self.probe = probe
    }

    /// Replaces the remembered list. An empty list keeps the earlier one,
    /// because a command that sends none says nothing about the screen.
    func remember(_ bundleIds: [String]) {
        guard !bundleIds.isEmpty else { return }
        remembered = bundleIds
    }

    /// Records the app most recently launched, opened, or bound, which is
    /// probed first because it is the likeliest to be in front.
    func noteMostRecent(_ bundleId: String) {
        mostRecent = bundleId.isEmpty ? nil : bundleId
    }

    /// First remembered candidate running in the foreground, or nil when
    /// none is. Each probe is one state query, so the order matters on the
    /// home screen, where every candidate is probed.
    func firstForeground() -> (app: XCUIApplication, bundleId: String)? {
        return firstForeground(in: remembered)
    }

    /// First of `bundleIds` running in the foreground, probing the most
    /// recent app first when it is among them.
    func firstForeground(in bundleIds: [String]) -> (app: XCUIApplication, bundleId: String)? {
        for bundleId in probeOrder(bundleIds) {
            if let app = probe(bundleId) {
                return (app, bundleId)
            }
        }
        return nil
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

    /// The application for `bundleId` when it is in the foreground. Reading
    /// `state` inspects the application proxy without launching or
    /// attaching to the app.
    static func foregroundApplication(_ bundleId: String) -> XCUIApplication? {
        let app = XCUIApplication(bundleIdentifier: bundleId)
        return app.state == .runningForeground ? app : nil
    }
}
