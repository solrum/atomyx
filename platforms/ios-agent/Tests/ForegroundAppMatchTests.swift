import XCTest

/// Unit tests for which foreground candidate counts as in front. Scripted
/// states and window frames stand in for the application queries, so no
/// app has to run.
final class ForegroundAppMatchTests: XCTestCase {

    private final class ScriptedApps {
        var states: [String: XCUIApplication.State] = [:]
        var windows: [String: [CGRect]] = [:]
        private(set) var windowQueries: [String] = []
        private var apps: [String: XCUIApplication] = [:]

        func app(_ bundleId: String) -> XCUIApplication {
            if let app = apps[bundleId] { return app }
            let app = XCUIApplication(bundleIdentifier: bundleId)
            apps[bundleId] = app
            return app
        }

        private func bundleId(of app: XCUIApplication) -> String {
            apps.first { $0.value === app }?.key ?? ""
        }

        var match: ForegroundAppMatch {
            ForegroundAppMatch(
                makeApplication: { [unowned self] in self.app($0) },
                state: { [unowned self] in self.states[self.bundleId(of: $0)] ?? .notRunning },
                windowFrames: { [unowned self] app in
                    let id = self.bundleId(of: app)
                    self.windowQueries.append(id)
                    return self.windows[id] ?? []
                }
            )
        }
    }

    private let screen = CGRect(x: 0, y: 0, width: 428, height: 926)
    private let candidates = ["com.apple.CarPlayApp", "com.apple.Preferences"]

    private func resolve(_ apps: ScriptedApps) -> (DriverState, ForegroundApp?) {
        let state = DriverState(foregroundCandidates: ForegroundAppCandidates(probe: apps.match.application))
        let resp = OpenLinkCommand().handle(
            Request(id: 1, type: "openLink", args: [
                "url": "https://example.com",
                "bundleIdCandidates": candidates,
            ]),
            bridge: MockXCUIBridge(),
            state: state
        )
        XCTAssertTrue(resp.ok)
        return (state, state.resolveForegroundApp(probing: .allRemembered) { _ in false })
    }

    func testARunningForegroundCandidateWithNoWindowIsSkipped() {
        let apps = ScriptedApps()
        apps.states = ["com.apple.CarPlayApp": .runningForeground, "com.apple.Preferences": .runningForeground]
        apps.windows = ["com.apple.Preferences": [screen]]

        let (state, front) = resolve(apps)

        XCTAssertTrue(front?.app === apps.app("com.apple.Preferences"))
        XCTAssertEqual(front?.boundBundleId, "com.apple.Preferences")
        XCTAssertEqual(state.currentBundleId, "com.apple.Preferences")
    }

    func testACandidateWithAnEmptyFrameWindowIsSkipped() {
        let apps = ScriptedApps()
        apps.states = ["com.apple.CarPlayApp": .runningForeground, "com.apple.Preferences": .runningForeground]
        apps.windows = ["com.apple.CarPlayApp": [.zero], "com.apple.Preferences": [screen]]

        let (state, front) = resolve(apps)

        XCTAssertTrue(front?.app === apps.app("com.apple.Preferences"))
        XCTAssertEqual(state.currentBundleId, "com.apple.Preferences")
    }

    func testACandidateInFrontWithAWindowBinds() {
        let apps = ScriptedApps()
        apps.states = ["com.apple.CarPlayApp": .runningBackground, "com.apple.Preferences": .runningForeground]
        apps.windows = ["com.apple.Preferences": [screen]]

        let (state, front) = resolve(apps)

        XCTAssertTrue(state.currentApp === apps.app("com.apple.Preferences"))
        XCTAssertEqual(front?.boundBundleId, "com.apple.Preferences")
    }

    func testWindowsAreQueriedOnlyAfterAStateMatch() {
        let apps = ScriptedApps()
        apps.states = ["com.apple.CarPlayApp": .runningBackground, "com.apple.Preferences": .runningForeground]
        apps.windows = ["com.apple.Preferences": [screen]]

        _ = resolve(apps)

        XCTAssertEqual(apps.windowQueries, ["com.apple.Preferences"])
    }

    func testNoCandidateIsInFrontWhenNoneHasAWindow() {
        let apps = ScriptedApps()
        apps.states = ["com.apple.CarPlayApp": .runningForeground]

        let (state, front) = resolve(apps)

        XCTAssertNil(front)
        XCTAssertNil(state.currentApp)
    }
}
