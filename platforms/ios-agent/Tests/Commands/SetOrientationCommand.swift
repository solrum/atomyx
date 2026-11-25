import Foundation

/// Rotate the device to one of the named orientations.
///
/// Request args:
///   - `orientation`: `portrait`, `landscapeLeft` or `landscapeRight`.
///     Required.
///
/// Response data:
///   - `orientation`: the name that was applied.
///
/// The change is requested from the system and recorded for the gesture
/// synthesizer, which names the interface orientation on every pointer
/// event. The reply does not wait for the interface to finish rotating, so
/// the host reads the screen size until it reflects the new orientation.
/// An app that does not support the orientation stays as it is, which the
/// host sees as a screen size that never changes.
final class SetOrientationCommand: CommandHandler {
    let type = "setOrientation"

    /// Seconds after a set during which the interface orientation is read
    /// live instead of cached. The system can report the new orientation
    /// before the app finishes rotating, so a value read in that time may
    /// hold the old frame shape. Two seconds covers the rotation animation
    /// with margin.
    static let rotationSettleWindow: TimeInterval = 2.0

    private let tracker: DeviceOrientationTracker
    private let interfaceOrientationCache: InterfaceOrientationInvalidating

    init(tracker: DeviceOrientationTracker, interfaceOrientationCache: InterfaceOrientationInvalidating) {
        self.tracker = tracker
        self.interfaceOrientationCache = interfaceOrientationCache
    }

    func handle(_ request: Request, bridge: XCUIBridge, state: DriverState) -> Response {
        guard let raw = request.args["orientation"] as? String, !raw.isEmpty else {
            return .error(id: request.id, message: "missing orientation")
        }
        guard let orientation = DeviceOrientation(rawValue: raw) else {
            return .error(id: request.id, message: "unsupported orientation: \(raw)")
        }
        bridge.setDeviceOrientation(orientation)
        tracker.record(orientation)
        interfaceOrientationCache.invalidate(bypassingFor: Self.rotationSettleWindow)
        state.foregroundCandidates.forgetProbeResults()
        return .ok(id: request.id, data: ["orientation": orientation.rawValue])
    }
}
