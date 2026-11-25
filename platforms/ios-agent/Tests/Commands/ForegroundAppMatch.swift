import Foundation
import XCTest

/// Decides whether an application is the app shown in front, for a
/// candidate the runner does not track.
///
/// A state of `.runningForeground` alone is not enough on a physical
/// device. Some system processes, such as the CarPlay app, report that
/// state on the home screen and over other apps while they show nothing,
/// and their hierarchy is one empty application node. An application
/// counts as in front only when it is running in the foreground and has
/// at least one window with a non-empty frame.
struct ForegroundAppMatch {
    enum Outcome {
        case inFront(XCUIApplication)
        /// Running in the foreground with no window that has a frame.
        case foregroundWithoutWindow
        case notInFront
    }

    private let makeApplication: (String) -> XCUIApplication
    private let state: (XCUIApplication) -> XCUIApplication.State
    private let windowFrames: (XCUIApplication) -> [CGRect]

    /// - Parameters:
    ///   - makeApplication: the application proxy for a bundle id.
    ///   - state: the application's state.
    ///   - windowFrames: the frames of the application's windows. Called
    ///     only on an application whose state is `.runningForeground`.
    init(
        makeApplication: @escaping (String) -> XCUIApplication = { XCUIApplication(bundleIdentifier: $0) },
        state: @escaping (XCUIApplication) -> XCUIApplication.State = { $0.state },
        windowFrames: @escaping (XCUIApplication) -> [CGRect] = { app in
            app.windows.allElementsBoundByIndex.map { $0.frame }
        }
    ) {
        self.makeApplication = makeApplication
        self.state = state
        self.windowFrames = windowFrames
    }

    /// Whether the application for `bundleId` is in front. Reading the
    /// state and the windows inspects the application proxy without
    /// launching or attaching to the app.
    func outcome(_ bundleId: String) -> Outcome {
        let app = makeApplication(bundleId)
        guard state(app) == .runningForeground else { return .notInFront }
        // The windows are read only after the state matched, so the query
        // costs time only on a matched candidate, and a window query on an
        // app that is not running fails the runner's test.
        return windowFrames(app).contains { !$0.isEmpty } ? .inFront(app) : .foregroundWithoutWindow
    }
}
