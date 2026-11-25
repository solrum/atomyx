import XCTest

/// Unit tests for finding a foreground app the runner does not track,
/// through the candidates the host sent. A scripted probe stands in for
/// the application state query, so no app has to run.
final class ForegroundAppCandidatesTests: XCTestCase {

    private final class ScriptedProbe {
        var foreground: Set<String> = []
        private(set) var probed: [String] = []
        private(set) var apps: [String: XCUIApplication] = [:]

        func probe(_ bundleId: String) -> ForegroundAppMatch.Outcome {
            probed.append(bundleId)
            guard foreground.contains(bundleId) else { return .notInFront }
            let app = apps[bundleId] ?? XCUIApplication(bundleIdentifier: bundleId)
            apps[bundleId] = app
            return .inFront(app)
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
                state.resolveForegroundApp(probing: .nextPass) { _ in false }.map { _ in landscapeFrame }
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
                state.resolveForegroundApp(probing: .nextPass) { _ in false }.map { _ in landscapeFrame }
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

        XCTAssertTrue(state.resolveForegroundApp(probing: .nextPass) { $0 === tracked }?.app === tracked)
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

        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        XCTAssertEqual(probe.probed, ["com.example.browser", "com.example.alpha", "com.example.zeta"])
    }

    func testABoundCandidateIsProbedFirstNextTime() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.zeta"]
        let state = makeState(probe)
        openLink(state, candidates: ["com.example.alpha", "com.example.zeta"])
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        probe.foreground = []
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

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

        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.browser"])
    }

    func testDumpRawTreeCandidatesAreRemembered() {
        let probe = ScriptedProbe()
        let clock = Clock()
        let state = makeState(probe, clock: clock)
        let bridge = MockXCUIBridge()
        bridge.rawTreeBehavior = { ["elementType": "other"] }
        _ = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: ["bundleIdCandidates": ["com.example.browser"]]),
            bridge: bridge,
            state: state
        )
        probe.foreground = ["com.example.browser"]
        clock.now += 2

        XCTAssertNotNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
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

    // MARK: - A tracked app in the background

    func testBackgroundedTrackedAppMapsByTheForegroundCandidateAndStaysTracked() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let state = makeState(probe)
        let tracked = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentApp = tracked
        state.currentBundleId = "com.example.app"
        openLink(state, candidates: ["com.example.app", "com.example.browser"])
        let tracker = DeviceOrientationTracker()
        tracker.record(.landscapeLeft)
        let orientation = ForegroundInterfaceOrientation(
            landscapeSide: tracker,
            readTrackedAppSize: { [landscapeFrame, portraitFrame] in
                state.resolveForegroundApp(probing: .nextPass) { _ in false }.map { app in
                    app.app === probe.apps["com.example.browser"] ? landscapeFrame : portraitFrame
                }
            },
            readFallbackAppSize: { [portraitFrame] in portraitFrame }
        )

        XCTAssertEqual(orientation.interfaceOrientationCode, tracker.interfaceOrientationCode)
        XCTAssertNotEqual(tracker.interfaceOrientationCode, InterfaceOrientationCode.portrait)
        XCTAssertTrue(state.currentApp === tracked)
        XCTAssertEqual(state.currentBundleId, "com.example.app")
    }

    func testGetScreenSizeWithABackgroundedTrackedAppReadsTheForegroundCandidateWithoutRebinding() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let state = makeState(probe)
        let tracked = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentApp = tracked
        state.currentBundleId = "com.example.app"
        openLink(state, candidates: ["com.example.browser"])
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }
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

        XCTAssertEqual(resp.data["width"] as? Int, 926)
        XCTAssertTrue(sizedApps.first === probe.apps["com.example.browser"])
        XCTAssertTrue(state.currentApp === tracked)
        XCTAssertEqual(state.currentBundleId, "com.example.app")
    }

    func testAnUnboundMatchIsProbedFirstOnTheNextPass() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.c"]
        let state = makeState(probe)
        state.currentApp = XCUIApplication(bundleIdentifier: "com.example.app")
        openLink(state, candidates: ["com.example.a", "com.example.b", "com.example.c", "com.example.d"])

        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.a", "com.example.b", "com.example.c", "com.example.c"])
    }

    // MARK: - Remembered misses

    private final class Clock {
        var now: TimeInterval = 100
    }

    private func makeState(_ probe: ScriptedProbe, clock: Clock, maxProbesPerPass: Int = 16) -> DriverState {
        return DriverState(foregroundCandidates: ForegroundAppCandidates(
            probe: probe.probe,
            maxProbesPerPass: maxProbesPerPass,
            missTimeToLive: 1.0,
            now: { clock.now }
        ))
    }

    func testAFullMissIsRememberedUntilAForegroundChange() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a", "com.example.b"])

        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        XCTAssertEqual(probe.probed.count, 2)

        state.noteForegroundChange()
        probe.foreground = ["com.example.b"]

        XCTAssertNotNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        XCTAssertEqual(probe.probed.count, 4)
    }

    func testAFullMissIsForgottenWhenTheTrackedAppChanges() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a"])
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        state.currentApp = XCUIApplication(bundleIdentifier: "com.example.app")
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.a", "com.example.a"])
    }

    func testAFullMissIsForgottenAfterSetOrientation() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a"])
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        _ = SetOrientationCommand(
            tracker: DeviceOrientationTracker(),
            interfaceOrientationCache: CachedInterfaceOrientation(source: DeviceOrientationTracker())
        ).handle(
            Request(id: 2, type: "setOrientation", args: ["orientation": "landscapeLeft"]),
            bridge: MockXCUIBridge(),
            state: state
        )
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.a", "com.example.a"])
    }

    func testAFullMissIsProbedAgainAfterItsTimeToLive() {
        let probe = ScriptedProbe()
        let clock = Clock()
        let state = makeState(probe, clock: clock)
        openLink(state, candidates: ["com.example.a"])
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        clock.now += 0.9
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        XCTAssertEqual(probe.probed.count, 1)

        clock.now += 0.2
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        XCTAssertEqual(probe.probed.count, 2)
    }

    func testAFullMissOfTheDumpIsRemembered() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        let bridge = MockXCUIBridge()
        bridge.rawTreeBehavior = { ["elementType": "other"] }
        _ = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: ["bundleIdCandidates": ["com.example.a", "com.example.b"]]),
            bridge: bridge,
            state: state
        )

        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        XCTAssertEqual(probe.probed, ["com.example.a", "com.example.b"])
    }

    func testARememberedMissDoesNotBlockAProbeOfAllRemembered() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a", "com.example.b"])
        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })

        probe.foreground = ["com.example.b"]
        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in false }

        XCTAssertTrue(front?.app === probe.apps["com.example.b"])
        XCTAssertEqual(probe.probed.count, 4)
    }

    func testARememberedMissDoesNotBlockAListProbe() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a", "com.example.b"])
        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })

        probe.foreground = ["com.example.b"]
        let front = state.resolveForegroundApp(probing: .list(["com.example.a", "com.example.b"])) { _ in false }

        XCTAssertTrue(front?.app === probe.apps["com.example.b"])
    }

    func testTheCappedPassHonorsAMissFoundByAFullProbe() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a", "com.example.b"])
        XCTAssertNil(state.resolveForegroundApp(probing: .allRemembered) { _ in false })

        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        XCTAssertEqual(probe.probed.count, 2)
    }

    func testAMatchOnAFullProbeLetsTheCappedPassProbeAgain() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        openLink(state, candidates: ["com.example.a", "com.example.b"])
        XCTAssertNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
        probe.foreground = ["com.example.b"]
        XCTAssertNotNil(state.resolveForegroundApp(probing: .allRemembered) { _ in false })

        XCTAssertNotNil(state.resolveForegroundApp(probing: .nextPass) { _ in false })
    }

    func testTypeTextAfterADumpMissTypesIntoTheAppNowInFront() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock())
        let tracked = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentApp = tracked
        state.currentBundleId = "com.example.app"
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }
        bridge.rawTreeBehavior = { ["elementType": "application"] }
        _ = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: ["bundleIdCandidates": ["com.example.app", "com.example.browser"]]),
            bridge: bridge,
            state: state
        )

        probe.foreground = ["com.example.browser"]
        let resp = TypeTextCommand().handle(
            Request(id: 2, type: "typeText", args: ["text": "hello"]), bridge: bridge, state: state)

        XCTAssertTrue(resp.ok)
        XCTAssertTrue(bridge.typeTextApps.first === probe.apps["com.example.browser"])
        XCTAssertTrue(state.currentApp === tracked)
    }

    // MARK: - Probe cap

    func testOnePassProbesAtMostTheCapAndThePassesWalkTheWholeList() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock(), maxProbesPerPass: 4)
        let candidates = (0..<10).map { "com.example.app\($0)" }
        openLink(state, candidates: candidates)

        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        XCTAssertEqual(probe.probed, Array(candidates[0..<4]))
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        XCTAssertEqual(probe.probed, Array(candidates[0..<8]))
        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        XCTAssertEqual(probe.probed, candidates)

        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }
        XCTAssertEqual(probe.probed.count, 10, "the whole list was covered, so the miss is remembered")
    }

    func testTheMostRecentAppCountsTowardTheCap() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock(), maxProbesPerPass: 3)
        state.currentApp = XCUIApplication(bundleIdentifier: "com.example.app5")
        state.currentBundleId = "com.example.app5"
        let candidates = (0..<10).map { "com.example.app\($0)" }
        openLink(state, candidates: candidates)

        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        XCTAssertEqual(probe.probed, ["com.example.app5", "com.example.app0", "com.example.app1"])
    }

    func testTheDefaultCapIsHonored() {
        let probe = ScriptedProbe()
        let state = makeState(probe)
        openLink(state, candidates: (0..<300).map { "com.example.app\($0)" })

        _ = state.resolveForegroundApp(probing: .nextPass) { _ in false }

        XCTAssertEqual(probe.probed.count, ForegroundAppCandidates.maxProbesPerPass)
    }

    // MARK: - Acting on the app in front after a handoff

    private func handedOff(_ probe: ScriptedProbe) -> (DriverState, XCUIApplication) {
        let state = makeState(probe)
        let tracked = XCUIApplication(bundleIdentifier: "com.example.app")
        state.currentApp = tracked
        state.currentBundleId = "com.example.app"
        openLink(state, candidates: ["com.example.app", "com.example.browser"])
        return (state, tracked)
    }

    func testResolverReturnsTheTrackedAppInFrontWithoutProbing() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)

        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in true }

        XCTAssertTrue(front?.app === tracked)
        XCTAssertNil(front?.boundBundleId)
        XCTAssertTrue(probe.probed.isEmpty)
    }

    func testResolverReturnsTheForegroundCandidateWithoutRebindingABackgroundedTrackedApp() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)

        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in false }

        XCTAssertTrue(front?.app === probe.apps["com.example.browser"])
        XCTAssertNil(front?.boundBundleId)
        XCTAssertTrue(state.currentApp === tracked)
        XCTAssertEqual(state.currentBundleId, "com.example.app")
    }

    func testResolverReturnsNilWhenNoCandidateIsInFront() {
        let probe = ScriptedProbe()
        let (state, tracked) = handedOff(probe)

        XCTAssertNil(state.resolveForegroundApp(probing: .allRemembered) { _ in false })
        XCTAssertTrue(state.currentApp === tracked)
    }

    func testResolverReturnsTheTrackedAppOnceItIsBackInFront() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)
        _ = state.resolveForegroundApp(probing: .allRemembered) { _ in false }

        probe.foreground = []
        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in true }

        XCTAssertTrue(front?.app === tracked)
    }

    func testResolverProbesTheWholeRememberedListPastTheCap() {
        let probe = ScriptedProbe()
        let state = makeState(probe, clock: Clock(), maxProbesPerPass: 2)
        state.currentApp = XCUIApplication(bundleIdentifier: "com.example.app")
        let candidates = (0..<6).map { "com.example.app\($0)" }
        probe.foreground = ["com.example.app5"]
        openLink(state, candidates: candidates)

        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in false }

        XCTAssertTrue(front?.app === probe.apps["com.example.app5"])
        XCTAssertEqual(probe.probed, candidates)
    }

    func testDumpRawTreeSnapshotsTheForegroundCandidateAfterAHandoff() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }
        bridge.rawTreeBehavior = { ["elementType": "application"] }

        let resp = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: [:]), bridge: bridge, state: state)

        XCTAssertTrue(resp.ok)
        XCTAssertNil(resp.data["bundleId"])
        XCTAssertTrue(bridge.rawTreeApps.first === probe.apps["com.example.browser"])
        XCTAssertTrue(state.currentApp === tracked)
    }

    func testDumpRawTreeWithCandidatesSnapshotsTheForegroundCandidateWithoutRebinding() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }
        bridge.rawTreeBehavior = { ["elementType": "application"] }

        let resp = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: ["bundleIdCandidates": ["com.example.browser"]]),
            bridge: bridge,
            state: state
        )

        XCTAssertNil(resp.data["bundleId"])
        XCTAssertTrue(bridge.rawTreeApps.first === probe.apps["com.example.browser"])
        XCTAssertTrue(state.currentApp === tracked)
    }

    func testDumpRawTreeSnapshotsTheTrackedAppOnceItIsBackInFront() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)
        let bridge = MockXCUIBridge()
        bridge.rawTreeBehavior = { ["elementType": "application"] }
        bridge.appStateBehavior = { .runningBackground }
        _ = DumpRawTreeCommand().handle(
            Request(id: 1, type: "dumpRawTree", args: [:]), bridge: bridge, state: state)

        bridge.appStateBehavior = { .runningForeground }
        _ = DumpRawTreeCommand().handle(
            Request(id: 2, type: "dumpRawTree", args: [:]), bridge: bridge, state: state)

        XCTAssertTrue(bridge.rawTreeApps.last === tracked)
    }

    func testTypeTextTypesIntoTheForegroundCandidateAfterAHandoff() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }

        let resp = TypeTextCommand().handle(
            Request(id: 1, type: "typeText", args: ["text": "hello"]), bridge: bridge, state: state)

        XCTAssertTrue(resp.ok)
        XCTAssertTrue(bridge.typeTextApps.first === probe.apps["com.example.browser"])
        XCTAssertTrue(state.currentApp === tracked)
    }

    func testTypeTextRefusesTheBackgroundedTrackedAppWhenNoCandidateIsInFront() {
        let probe = ScriptedProbe()
        let (state, tracked) = handedOff(probe)
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }

        let resp = TypeTextCommand().handle(
            Request(id: 1, type: "typeText", args: ["text": "hello"]), bridge: bridge, state: state)

        XCTAssertFalse(resp.ok)
        XCTAssertEqual(resp.error, "the app in front is not known to the driver, launch it with launchApp first")
        XCTAssertTrue(bridge.typeTextApps.isEmpty)
        XCTAssertTrue(state.currentApp === tracked)
    }

    func testPressKeyActsOnTheForegroundCandidateAfterAHandoff() {
        let probe = ScriptedProbe()
        probe.foreground = ["com.example.browser"]
        let (state, tracked) = handedOff(probe)
        let bridge = MockXCUIBridge()
        bridge.appStateBehavior = { .runningBackground }
        let enter = FakePressKeyStrategy(
            key: "enter",
            requiresApp: true,
            result: PressKeyResult(affordanceFound: true, strategy: "enter")
        )
        let registry = PressKeyRegistry(fallback: FallbackTypeStrategy())
        registry.register(enter)

        let resp = PressKeyCommand(registry: registry).handle(
            Request(id: 1, type: "pressKey", args: ["key": "enter"]), bridge: bridge, state: state)

        XCTAssertTrue(resp.ok)
        XCTAssertTrue(enter.lastApp === probe.apps["com.example.browser"])
        XCTAssertTrue(state.currentApp === tracked)
    }
}
