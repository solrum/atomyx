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

    private final class Clock {
        var now: TimeInterval = 100
    }

    private func makeState(_ apps: ScriptedApps, clock: Clock = Clock(), candidates: [String]? = nil) -> DriverState {
        let state = DriverState(foregroundCandidates: ForegroundAppCandidates(
            probe: apps.match.outcome,
            missTimeToLive: 1.0,
            now: { clock.now }
        ))
        let resp = OpenLinkCommand().handle(
            Request(id: 1, type: "openLink", args: [
                "url": "https://example.com",
                "bundleIdCandidates": candidates ?? self.candidates,
            ]),
            bridge: MockXCUIBridge(),
            state: state
        )
        XCTAssertTrue(resp.ok)
        return state
    }

    private func resolve(_ apps: ScriptedApps) -> (DriverState, ForegroundApp?) {
        let state = makeState(apps)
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

    // MARK: - Window queries on a foreground candidate with no window

    func testAnIdNamedTwiceInOnePassIsWindowQueriedOnce() {
        let apps = ScriptedApps()
        apps.states = ["com.apple.CarPlayApp": .runningForeground]
        let list = ["com.apple.CarPlayApp", "com.apple.Preferences", "com.apple.CarPlayApp"]
        let state = makeState(apps, candidates: list)

        XCTAssertNil(state.resolveForegroundApp(probing: .list(list)) { _ in false })
        XCTAssertNil(state.resolveForegroundApp(probing: .allRemembered) { _ in false })

        XCTAssertEqual(apps.windowQueries, ["com.apple.CarPlayApp", "com.apple.CarPlayApp"])
    }

    /// With a tracked app in the background, finds Preferences in front
    /// through a full probe that sees CarPlay without a window, then puts
    /// Preferences in the background too.
    private func inFrontThenBackgrounded(_ apps: ScriptedApps, clock: Clock) -> DriverState {
        apps.states = ["com.apple.CarPlayApp": .runningForeground, "com.apple.Preferences": .runningForeground]
        apps.windows = ["com.apple.Preferences": [screen]]
        let state = makeState(apps, clock: clock)
        state.currentApp = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentBundleId = "com.example.app"
        XCTAssertNotNil(state.resolveForegroundApp(probing: .allRemembered) { _ in false })
        XCTAssertEqual(apps.windowQueries, ["com.apple.CarPlayApp", "com.apple.Preferences"])
        apps.states["com.apple.Preferences"] = .runningBackground
        return state
    }

    func testTheCappedPassSkipsAnIdSeenWithoutAWindow() {
        let apps = ScriptedApps()
        let state = inFrontThenBackgrounded(apps, clock: Clock())

        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })

        XCTAssertEqual(apps.windowQueries, ["com.apple.CarPlayApp", "com.apple.Preferences"])
    }

    func testAFullProbeStillQueriesAnIdSeenWithoutAWindow() {
        let apps = ScriptedApps()
        let state = inFrontThenBackgrounded(apps, clock: Clock())

        XCTAssertNil(state.resolveForegroundApp(probing: .allRemembered) { _ in false })

        XCTAssertEqual(apps.windowQueries.filter { $0 == "com.apple.CarPlayApp" }.count, 2)
    }

    func testTheCappedPassQueriesTheIdAgainAfterAForegroundChange() {
        let apps = ScriptedApps()
        let state = inFrontThenBackgrounded(apps, clock: Clock())

        state.noteForegroundChange()
        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })

        XCTAssertEqual(apps.windowQueries.filter { $0 == "com.apple.CarPlayApp" }.count, 2)
    }

    func testTheCappedPassQueriesTheIdAgainAfterItsTimeToLive() {
        let apps = ScriptedApps()
        let clock = Clock()
        let state = inFrontThenBackgrounded(apps, clock: clock)

        clock.now += 1.1
        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })

        XCTAssertEqual(apps.windowQueries.filter { $0 == "com.apple.CarPlayApp" }.count, 2)
    }
}
