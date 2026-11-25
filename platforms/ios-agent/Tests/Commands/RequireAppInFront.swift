import Foundation
import XCTest

extension CommandHandler {
    /// Guard for commands that act on an app, such as typing or pressing
    /// a key. Returns the app in the foreground, or the error response to
    /// send back when no app can take the command.
    ///
    /// The whole remembered candidate list is probed, because a capped
    /// pass could send the text to the backgrounded tracked app while the
    /// app in front waits for it. A tracked app in the background never
    /// takes the command: with no known app in front, the command fails
    /// instead of acting on an app the user cannot see.
    func requireAppInFront(
        _ request: Request,
        bridge: XCUIBridge,
        state: DriverState
    ) -> (app: XCUIApplication?, failure: Response?) {
        // One state query serves both the foreground check and the
        // failure classification below.
        let trackedState = state.currentApp.map { bridge.appState(app: $0) }
        let front = state.resolveForegroundApp(probing: .allRemembered) { _ in
            trackedState == .runningForeground
        }
        if let front = front {
            return (front.app, nil)
        }
        switch (state.currentApp, trackedState) {
        case (.some, .runningBackground?), (.some, .runningBackgroundSuspended?):
            return (nil, .error(
                id: request.id,
                message: "the app in front is not known to the driver, launch it with launchApp first"
            ))
        case (.some, _):
            return (nil, .error(id: request.id, message: "the app is not running, launch it first"))
        case (.none, _):
            return (nil, .error(id: request.id, message: "no app launched, call launchApp first"))
        }
    }
}
