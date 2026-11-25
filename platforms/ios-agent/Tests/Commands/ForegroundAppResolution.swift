import Foundation
import XCTest

/// How far a resolution probes the candidates when the tracked app is not
/// in the foreground.
enum ForegroundProbe {
    /// The next capped pass over the remembered list. For reads that run
    /// on every gesture, where a few calls to reach the app are cheaper
    /// than probing a long list each time. Probes nothing while a miss
    /// over the whole list is remembered.
    case nextPass
    /// The whole remembered list, for commands that must find the app in
    /// front on the first call.
    case allRemembered
    /// The whole of a list the host sent with the command.
    case list([String])
}

/// The app in the foreground that a command acts on.
struct ForegroundApp {
    let app: XCUIApplication
    /// The candidate's bundle id when this resolution bound it as the
    /// tracked app, else nil.
    let boundBundleId: String?
}

extension DriverState {
    /// The app in the foreground, or nil when no known app is.
    ///
    /// The tracked app wins while it is in the foreground. Otherwise the
    /// first candidate in the foreground is returned, so a command acts on
    /// the app a tracked app handed off to, such as a browser opened from
    /// a link. The candidate is bound as the tracked app only when no app
    /// is tracked. A tracked app in the background stays tracked, and
    /// commands act on it again once it is back in front.
    ///
    /// - Parameters:
    ///   - probe: how far to probe the candidates.
    ///   - isForeground: whether the tracked app is running in the
    ///     foreground. Called at most once, and only on the tracked app.
    func resolveForegroundApp(
        probing probe: ForegroundProbe,
        isForeground: (XCUIApplication) -> Bool
    ) -> ForegroundApp? {
        if let app = currentApp, isForeground(app) {
            return ForegroundApp(app: app, boundBundleId: nil)
        }
        let match: ForegroundAppCandidates.Match?
        switch probe {
        case .nextPass:
            match = foregroundCandidates.firstForeground()
        case .allRemembered:
            match = foregroundCandidates.firstForegroundOfAll()
        case .list(let bundleIds):
            match = foregroundCandidates.firstForeground(in: bundleIds)
        }
        guard let match = match else { return nil }
        guard currentApp == nil else {
            return ForegroundApp(app: match.app, boundBundleId: nil)
        }
        currentApp = match.app
        currentBundleId = match.bundleId
        return ForegroundApp(app: match.app, boundBundleId: match.bundleId)
    }
}

extension DriverState {
    /// Springboard proxy whose frame matches the full screen, used when
    /// no known app is in the foreground.
    static func springboard() -> XCUIApplication {
        XCUIApplication(bundleIdentifier: "com.apple.springboard")
    }
}
