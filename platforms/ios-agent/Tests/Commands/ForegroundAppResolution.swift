import Foundation
import XCTest

extension DriverState {
    /// The app in the foreground whose frame describes the screen, or nil
    /// when only the home screen can.
    ///
    /// The tracked app wins while it is in the foreground. Otherwise the
    /// first remembered candidate in the foreground is bound as the
    /// tracked app and returned, so later reads skip the probe. With no
    /// match the tracked app is left unchanged.
    ///
    /// - Parameter isForeground: whether the tracked app is running in the
    ///   foreground.
    func resolveForegroundApp(isForeground: (XCUIApplication) -> Bool) -> XCUIApplication? {
        if let app = currentApp, isForeground(app) {
            return app
        }
        guard let match = foregroundCandidates.firstForeground() else { return nil }
        currentApp = match.app
        currentBundleId = match.bundleId
        return match.app
    }
}
