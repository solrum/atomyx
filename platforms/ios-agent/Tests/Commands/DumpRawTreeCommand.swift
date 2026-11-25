import Foundation
import XCTest

/// Dump the accessibility tree as a nested dictionary. Preserves
/// parent-to-child structure so host-side consumers that need
/// structural context (ancestor-descendant walks, preceding-
/// sibling lookups, layout-aware matchers) can operate on it.
///
/// Request args:
///   - none: dump the app in front. That is the tracked app while it is
///     in the foreground, else the first remembered candidate in the
///     foreground, so a dump after the tracked app handed off to another
///     app shows that app. With no known app in front, the dump is the
///     Springboard tree, and with no app tracked and no candidates it
///     fails.
///   - `bundleIdCandidates: [String]`: bundle ids that may be in the
///     foreground. The runner remembers the list, so later commands can
///     find the same app, and probes all of it for this dump. A match is
///     bound as the tracked app only when no app is tracked. When no
///     candidate is in the foreground, nothing is bound, so a visibility
///     check after the app was terminated externally sees the home screen
///     instead of an error.
///
/// `XCUIApplication()` with no bundle id is intentionally not
/// used here, because the runner is a standalone XCTest bundle with no
/// `TEST_HOST`, so the no-arg resolver traps before the snapshot
/// call lands.
///
/// Response data:
///   - `root`: nested dict with fields
///     `{elementType, identifier, label, value?, enabled, bounds, children?}`
///     maps one-to-one onto the host-side raw-element wire type.
///   - `bundleId` (optional): set when this dump bound a candidate as
///     the tracked app, so the host can remember it for follow-up calls.
final class DumpRawTreeCommand: CommandHandler {
    let type = "dumpRawTree"

    func handle(_ request: Request, bridge: XCUIBridge, state: DriverState) -> Response {
        let candidates = (request.args["bundleIdCandidates"] as? [String]) ?? []
        state.foregroundCandidates.remember(candidates)

        let front = state.resolveForegroundApp(probing: candidates.isEmpty ? .allRemembered : .list(candidates)) {
            bridge.appState(app: $0) == .runningForeground
        }
        let app: XCUIApplication
        if let front = front {
            app = front.app
        } else if state.currentApp != nil || !candidates.isEmpty {
            // Not bound: the home screen is not an app the host asked to
            // drive, and binding it would hide a later launch.
            app = DriverState.springboard()
        } else {
            return .error(
                id: request.id,
                message: "no app bound, pass bundleIdCandidates or call launchApp first"
            )
        }

        let root: [String: Any]
        do {
            root = try bridge.dumpRawTree(app: app)
        } catch {
            return .error(
                id: request.id,
                message: "snapshot failed: \(error.localizedDescription)"
            )
        }

        var data: [String: Any] = ["root": root]
        if let bid = front?.boundBundleId { data["bundleId"] = bid }
        return .ok(id: request.id, data: data)
    }
}
