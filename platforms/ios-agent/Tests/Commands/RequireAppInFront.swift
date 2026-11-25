import Foundation
import XCTest

extension CommandHandler {
    /// Guard for commands that act on an app, such as typing or pressing
    /// a key. Returns the app in the foreground, or the error response to
    /// send back when no app can take the command.
    ///
    /// The whole remembered candidate list is probed, because a capped
    /// pass could send the text to the backgrounded tracked app while the
    /// app in front waits for it. With no known app in front, a tracked
    /// app in the background still takes the command.
    func requireAppInFront(
        _ request: Request,
        bridge: XCUIBridge,
        state: DriverState
    ) -> (app: XCUIApplication?, failure: Response?) {
        // One state query serves both the foreground check and the
        // fallback below.
        let trackedState = state.currentApp.map { bridge.appState(app: $0) }
        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in
            trackedState == .runningForeground
        }
        if let front = front {
            return (front.app, nil)
        }
        switch (state.currentApp, trackedState) {
        case (let app?, .runningBackground?):
            return (app, nil)
        case (.some, _):
            return (nil, .error(id: request.id, message: "the app is not running, launch it first"))
        case (.none, _):
            return (nil, .error(id: request.id, message: "no app launched, call launchApp first"))
        }
    }
}
