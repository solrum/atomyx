import XCTest

/// Unit tests for finding a foreground app the runner does not track,
/// through the candidates the host sent. A scripted probe stands in for
/// the application state query, so no app has to run.
final class ForegroundAppCandidatesTests: XCTestCase {

    private final class ScriptedProbe {
        var foreground: Set<String> = []
        private(set) var probed: [String] = []
        private(set) var apps: [String: XCUIApplication] = [:]

        func probe(_ bundleId: String) -> XCUIApplication? {
            probed.append(bundleId)
            guard foreground.contains(bundleId) else { return nil }
            let app = apps[bundleId] ?? XCUIApplication(bundleIdentifier: bundleId)
            apps[bundleId] = app
            return app
        }
    }

    private let portraitFrame = CGSize(width: 428, height: 926)
    private let landscapeFrame = CGSize(width: 926, height: 428)

    private func makeState(_ probe: ScriptedProbe) -> DriverState {
        return DriverState(foregroundCandidates: ForegroundAppCandidates(probe: probe.probe))
    }

    private func openLink(_ state: DriverState, candidates: [String]) {
        let resp = OpenLinkCommand().handle(
            Request(id: 1, type: "openLink", args: [
                "url": "https://example.com",
                "bundleIdCandidates": candidates,
            ]),
            bridge: MockXCUIBridge(),
            state: state
        )
        XCTAssertTrue(resp.ok)
    }

    func testUntrackedForegroundCandidateMapsByItsFrameAndBecomesTracked() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let state = makeState(probe)
        openLink(state, candidates: ["com.example.notes", "com.example.browser"])
        let tracker = DeviceOrientationTracker()
        tracker.record(.landscapeLeft)
        let orientation = ForegroundInterfaceOrientation(
            landscapeSide: tracker,
            readTrackedAppSize: { [landscapeFrame] in
                state.resolveForegroundApp { _ in false }.map { _ in landscapeFrame }
            },
            readFallbackAppSize: { [portraitFrame] in portraitFrame }
        )

        XCTAssertEqual(orientation.interfaceOrientationCode, tracker.interfaceOrientationCode)
        XCTAssertNotEqual(tracker.interfaceOrientationCode, InterfaceOrientationCode.portrait)
        XCTAssertEqual(state.currentBundleId, "com.example.browser")
        XCTAssertTrue(state.currentApp === probe.apps["com.example.browser"])
    }

    func testNoForegroundCandidateFallsBackToSpringboard() {
        let probe = ScriptedProbe()
        let state = makeState(probe)
        openLink(state, candidates: ["com.example.notes", "com.example.browser"])
        let orientation = ForegroundInterfaceOrientation(
            landscapeSide: DeviceOrientationTracker(),
            readTrackedAppSize: { [landscapeFrame] in
                state.resolveForegroundApp { _ in false }.map { _ in landscapeFrame }
            },
            readFallbackAppSize: { [portraitFrame] in portraitFrame }
        )

        XCTAssertEqual(orientation.interfaceOrientationCode, InterfaceOrientationCode.portrait)
        XCTAssertEqual(probe.probed, ["com.example.notes", "com.example.browser"])
        XCTAssertNil(state.currentApp)
        XCTAssertEqual(state.currentBundleId, "")
    }

    func testTrackedForegroundAppSkipsTheProbe() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let state = makeState(probe)
        let tracked = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentApp = tracked
        state.currentBundleId = "com.example.app"
        openLink(state, candidates: ["com.example.browser"])

        XCTAssertTrue(state.resolveForegroundApp { $0 === tracked } === tracked)
        XCTAssertTrue(probe.probed.isEmpty)
    }

    func testTheMostRecentAppIsProbedFirst() {
        let probe = ScriptedProbe()
        let state = makeState(probe)
        _ = LaunchAppCommand().handle(
            Request(id: 1, type: "launchApp", args: ["bundleId": "com.example.browser"]),
            bridge: MockXCUIBridge(),
            state: state
        )
        openLink(state, candidates: ["com.example.alpha", "com.example.browser", "com.example.zeta"])

        XCTAssertNil(state.resolveForegroundApp { _ in false })
        XCTAssertEqual(probe.probed, ["com.example.browser", "com.example.alpha", "com.example.zeta"])
    }

    func testABoundCandidateIsProbedFirstNextTime() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.zeta"]
        let state = makeState(probe)
        openLink(state, candidates: ["com.example.alpha", "com.example.zeta"])
        _ = state.resolveForegroundApp { _ in false }

        probe.foreground = []
        _ = state.resolveForegroundApp { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.alpha", "com.example.zeta", "com.example.zeta", "com.example.alpha"])
    }

    func testOpenLinkWithoutCandidatesKeepsTheRememberedList() {
        let probe = ScriptedProbe()
        let state = makeState(probe)
        openLink(state, candidates: ["com.example.browser"])
        _ = OpenLinkCommand().handle(
            Request(id: 2, type: "openLink", args: ["url": "https://example.com"]),
            bridge: MockXCUIBridge(),
            state: state
        )

        _ = state.resolveForegroundApp { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.browser"])
    }

    func testDumpRawTreeCandidatesAreRemembered() {
        let probe = ScriptedProbe()
        let state = makeState(probe)
        let bridge = MockXCUIBridge()
        bridge.rawTreeBehavior = { ["elementType": "other"] }
        _ = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: ["bundleIdCandidates": ["com.example.browser"]]),
            bridge: bridge,
            state: state
        )
        probe.foreground = ["com.example.browser"]

        XCTAssertNotNil(state.resolveForegroundApp { _ in false })
        XCTAssertEqual(state.currentBundleId, "com.example.browser")
    }

    func testGetScreenSizeReadsTheForegroundCandidate() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let state = makeState(probe)
        openLink(state, candidates: ["com.example.browser"])
        let bridge = MockXCUIBridge()
        var sizedApps: [XCUIApplication] = []
        bridge.screenSizeForApp = { app in
            sizedApps.append(app)
            return CGSize(width: 926, height: 428)
        }

        let resp = GetScreenSizeCommand().handle(
            Request(id: 1, type: "getScreenSize", args: [:]),
            bridge: bridge,
            state: state
        )

        XCTAssertTrue(resp.ok)
        XCTAssertEqual(resp.data["width"] as? Int, 926)
        XCTAssertEqual(sizedApps.count, 1)
        XCTAssertTrue(sizedApps.first === probe.apps["com.example.browser"])
        XCTAssertEqual(state.currentBundleId, "com.example.browser")
    }

    func testGetScreenSizeWithABackgroundedTrackedAppAndNoCandidateReadsSpringboard() {
        let probe = ScriptedProbe()
        let state = makeState(probe)
        let tracked = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentApp = tracked
        openLink(state, candidates: ["com.example.browser"])
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }
        var sizedApps: [XCUIApplication] = []
        bridge.screenSizeForApp = { app in
            sizedApps.append(app)
            return CGSize(width: 428, height: 926)
        }

        _ = GetScreenSizeCommand().handle(
            Request(id: 1, type: "getScreenSize", args: [:]),
            bridge: bridge,
            state: state
        )

        XCTAssertEqual(probe.probed, ["com.example.browser"])
        XCTAssertEqual(sizedApps.count, 1)
        XCTAssertFalse(sizedApps.first === tracked)
        XCTAssertTrue(state.currentApp === tracked)
    }
}
