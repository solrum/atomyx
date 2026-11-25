import XCTest

/// Unit tests for the interface orientation cache and the commands that
/// invalidate it. A manual clock keeps every expiry deterministic.
final class CachedInterfaceOrientationTests: XCTestCase {

    private final class CountingSource: InterfaceOrientationSource {
        var code: Int
        private(set) var reads = 0

        init(code: Int) {
            self.code = code
        }

        var interfaceOrientationCode: Int {
            reads += 1
            return code
        }

        var portraitSize: CGSize? { CGSize(width: 428, height: 926) }
    }

    private final class ManualClock {
        var seconds: TimeInterval = 100
    }

    private func makeCache(
        _ source: CountingSource,
        clock: ManualClock
    ) -> CachedInterfaceOrientation {
        return CachedInterfaceOrientation(source: source, timeToLive: 1.0) { clock.seconds }
    }

    func testReadWithinTheTimeToLiveReturnsTheCachedCodeWithoutReading() {
        let source = CountingSource(code: InterfaceOrientationCode.landscapeRight)
        let clock = ManualClock()
        let cache = makeCache(source, clock: clock)

        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeRight)
        source.code = InterfaceOrientationCode.portrait
        clock.seconds += 0.9

        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeRight)
        XCTAssertEqual(source.reads, 1)
    }

    func testReadAfterTheTimeToLiveReadsTheSourceAgain() {
        let source = CountingSource(code: InterfaceOrientationCode.landscapeRight)
        let clock = ManualClock()
        let cache = makeCache(source, clock: clock)

        _ = cache.interfaceOrientationCode
        source.code = InterfaceOrientationCode.portrait
        clock.seconds += 1.0

        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.portrait)
        XCTAssertEqual(source.reads, 2)
    }

    func testInvalidateForcesTheNextReadToTheSource() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let clock = ManualClock()
        let cache = makeCache(source, clock: clock)

        _ = cache.interfaceOrientationCode
        source.code = InterfaceOrientationCode.landscapeLeft
        cache.invalidate()

        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeLeft)
        XCTAssertEqual(source.reads, 2)
    }

    func testPortraitSizeComesFromTheSource() {
        let cache = makeCache(CountingSource(code: 1), clock: ManualClock())
        XCTAssertEqual(cache.portraitSize, CGSize(width: 428, height: 926))
    }

    func testSetOrientationInvalidatesTheCache() {
        let tracker = DeviceOrientationTracker()
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let cache = makeCache(source, clock: ManualClock())
        let cmd = SetOrientationCommand(tracker: tracker, interfaceOrientationCache: cache)

        _ = cache.interfaceOrientationCode
        source.code = InterfaceOrientationCode.landscapeRight
        let resp = cmd.handle(
            Request(id: 1, type: "setOrientation", args: ["orientation": "landscapeLeft"]),
            bridge: MockXCUIBridge(),
            state: DriverState()
        )

        XCTAssertTrue(resp.ok)
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeRight)
        XCTAssertEqual(source.reads, 2)
    }

    func testRejectedSetOrientationKeepsTheCache() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let cache = makeCache(source, clock: ManualClock())
        let cmd = SetOrientationCommand(tracker: DeviceOrientationTracker(), interfaceOrientationCache: cache)

        _ = cache.interfaceOrientationCode
        _ = cmd.handle(
            Request(id: 1, type: "setOrientation", args: ["orientation": "sideways"]),
            bridge: MockXCUIBridge(),
            state: DriverState()
        )
        _ = cache.interfaceOrientationCode

        XCTAssertEqual(source.reads, 1)
    }

    func testAppLaunchInvalidatesTheCache() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let cache = makeCache(source, clock: ManualClock())
        let state = DriverState()
        state.onForegroundChange = { cache.invalidate() }

        _ = cache.interfaceOrientationCode
        source.code = InterfaceOrientationCode.landscapeRight
        let resp = LaunchAppCommand().handle(
            Request(id: 1, type: "launchApp", args: ["bundleId": "com.example.app"]),
            bridge: MockXCUIBridge(),
            state: state
        )

        XCTAssertTrue(resp.ok)
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeRight)
        XCTAssertEqual(source.reads, 2)
    }

    func testTerminateAndHomePressInvalidateTheCache() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let cache = makeCache(source, clock: ManualClock())
        let state = DriverState()
        var invalidations = 0
        state.onForegroundChange = {
            invalidations += 1
            cache.invalidate()
        }

        _ = ForceStopAppCommand().handle(
            Request(id: 1, type: "forceStopApp", args: ["bundleId": "com.example.other"]),
            bridge: MockXCUIBridge(),
            state: state
        )
        XCTAssertEqual(invalidations, 1)

        let registry = PressKeyRegistry(fallback: HomeKeyStub())
        _ = PressKeyCommand(registry: registry).handle(
            Request(id: 2, type: "pressKey", args: ["key": "home"]),
            bridge: MockXCUIBridge(),
            state: state
        )
        XCTAssertEqual(invalidations, 2)
    }

    func testNoFrameIsPortraitThroughTheCache() {
        let tracker = DeviceOrientationTracker()
        tracker.record(.landscapeLeft)
        let foreground = ForegroundInterfaceOrientation(
            landscapeSide: tracker,
            readTrackedAppSize: { nil },
            readFallbackAppSize: { nil }
        )
        let cache = CachedInterfaceOrientation(source: foreground, timeToLive: 1.0) { 0 }

        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.portrait)
    }

    func testReadsInsideABypassWindowGoToTheSourceAndAreNotKept() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let clock = ManualClock()
        let cache = makeCache(source, clock: clock)

        _ = cache.interfaceOrientationCode
        cache.invalidate(bypassingFor: 2.0)

        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.portrait)
        source.code = InterfaceOrientationCode.landscapeLeft
        clock.seconds += 0.1
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeLeft)
        clock.seconds += 1.8
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeLeft)
        XCTAssertEqual(source.reads, 4)

        clock.seconds += 0.2
        _ = cache.interfaceOrientationCode
        _ = cache.interfaceOrientationCode
        XCTAssertEqual(source.reads, 5)
    }

    func testSetOrientationCannotKeepAPreRotationShape() {
        let tracker = DeviceOrientationTracker()
        var appSize = CGSize(width: 428, height: 926)
        let foreground = ForegroundInterfaceOrientation(
            landscapeSide: tracker,
            readTrackedAppSize: { appSize },
            readFallbackAppSize: { nil }
        )
        let clock = ManualClock()
        let cache = CachedInterfaceOrientation(source: foreground, timeToLive: 1.0) { clock.seconds }
        let cmd = SetOrientationCommand(tracker: tracker, interfaceOrientationCache: cache)

        let resp = cmd.handle(
            Request(id: 1, type: "setOrientation", args: ["orientation": "landscapeLeft"]),
            bridge: MockXCUIBridge(),
            state: DriverState()
        )
        XCTAssertTrue(resp.ok)

        // The app has not rotated yet when the first gesture reads.
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.portrait)
        appSize = CGSize(width: 926, height: 428)
        clock.seconds += 0.3
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeRight)

        clock.seconds += SetOrientationCommand.rotationSettleWindow
        XCTAssertEqual(cache.interfaceOrientationCode, InterfaceOrientationCode.landscapeRight)
    }

    func testSetOrientationBypassesTheCacheForTheSettleWindow() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let clock = ManualClock()
        let cache = makeCache(source, clock: clock)
        let cmd = SetOrientationCommand(tracker: DeviceOrientationTracker(), interfaceOrientationCache: cache)

        _ = cmd.handle(
            Request(id: 1, type: "setOrientation", args: ["orientation": "landscapeRight"]),
            bridge: MockXCUIBridge(),
            state: DriverState()
        )
        _ = cache.interfaceOrientationCode
        _ = cache.interfaceOrientationCode
        XCTAssertEqual(source.reads, 2)

        clock.seconds += SetOrientationCommand.rotationSettleWindow
        _ = cache.interfaceOrientationCode
        _ = cache.interfaceOrientationCode
        XCTAssertEqual(source.reads, 3)
    }

    func testASecondSetOrientationInsideTheSettleWindowExtendsTheBypass() {
        let source = CountingSource(code: InterfaceOrientationCode.portrait)
        let clock = ManualClock()
        let cache = makeCache(source, clock: clock)
        let cmd = SetOrientationCommand(tracker: DeviceOrientationTracker(), interfaceOrientationCache: cache)
        let window = SetOrientationCommand.rotationSettleWindow

        _ = cmd.handle(
            Request(id: 1, type: "setOrientation", args: ["orientation": "landscapeRight"]),
            bridge: MockXCUIBridge(),
            state: DriverState()
        )
        clock.seconds += window / 2
        _ = cmd.handle(
            Request(id: 2, type: "setOrientation", args: ["orientation": "landscapeLeft"]),
            bridge: MockXCUIBridge(),
            state: DriverState()
        )

        // Past the first window but inside the second, reads still bypass.
        clock.seconds += window * 0.75
        _ = cache.interfaceOrientationCode
        _ = cache.interfaceOrientationCode
        XCTAssertEqual(source.reads, 2)

        clock.seconds += window
        _ = cache.interfaceOrientationCode
        _ = cache.interfaceOrientationCode
        XCTAssertEqual(source.reads, 3)
    }

    func testInvalidationDuringAReadDiscardsTheReadValue() {
        let clock = ManualClock()
        var cache: CachedInterfaceOrientation!
        var reads = 0
        let source = ClosureSource {
            reads += 1
            if reads == 1 { cache.invalidate() }
            return InterfaceOrientationCode.landscapeLeft
        }
        cache = CachedInterfaceOrientation(source: source, timeToLive: 1.0) { clock.seconds }

        _ = cache.interfaceOrientationCode
        _ = cache.interfaceOrientationCode

        XCTAssertEqual(reads, 2)
    }

    private final class ClosureSource: InterfaceOrientationSource {
        private let read: () -> Int

        init(read: @escaping () -> Int) {
            self.read = read
        }

        var interfaceOrientationCode: Int { read() }
        var portraitSize: CGSize? { nil }
    }

    private struct HomeKeyStub: PressKeyStrategy {
        let key = "home"
        let requiresApp = false

        func execute(key _: String, app _: XCUIApplication?) -> PressKeyResult {
            return PressKeyResult(affordanceFound: true, strategy: "home")
        }
    }
}
