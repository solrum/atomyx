import Foundation
import CoreGraphics

/// Interface orientation of the app on screen, read live on every query.
///
/// Gesture coordinates and element frames are in the interface space of
/// the app on screen, which can differ from the physical device
/// orientation: a portrait-only app stays portrait on a phone lying on its
/// side, and an app stays as it is when rotation lock is on. The shape of
/// the app's frame decides between portrait and landscape. The frame
/// cannot tell the two landscape orientations apart, so the cached
/// orientation, which holds the runner's last orientation change or else
/// the physical orientation read at startup, picks the side.
///
/// When the app frame cannot be read, the cached orientation is returned
/// unchanged.
final class ForegroundInterfaceOrientation: InterfaceOrientationSource {
    private let cached: InterfaceOrientationSource
    private let readAppSize: () -> CGSize?
    private let readQueue: DispatchQueue

    /// - Parameters:
    ///   - cached: orientation used for the landscape side and as the
    ///     fallback when no app frame is available.
    ///   - readQueue: queue `readAppSize` runs on. XCUIAutomation requires
    ///     element reads on the main thread, so production passes the main
    ///     queue.
    ///   - readAppSize: size of the foreground app's frame in points, or
    ///     nil when no app is known to be in the foreground.
    init(
        cached: InterfaceOrientationSource,
        readQueue: DispatchQueue = DispatchQueue.main,
        readAppSize: @escaping () -> CGSize?
    ) {
        self.cached = cached
        self.readQueue = readQueue
        self.readAppSize = readAppSize
    }

    var interfaceOrientationCode: Int {
        return Self.code(appSize: readOnQueue(), cachedCode: cached.interfaceOrientationCode)
    }

    var portraitSize: CGSize? {
        return cached.portraitSize
    }

    /// Interface orientation code for an app frame of `appSize`.
    ///
    /// - A frame taller than wide, or square, is portrait.
    /// - A frame wider than tall is landscape, on the side `cachedCode`
    ///   names when it is a landscape code. Otherwise it is landscape-right,
    ///   the side UIKit prefers for an app that supports only landscape.
    /// - No frame, or an empty one, returns `cachedCode`.
    static func code(appSize: CGSize?, cachedCode: Int) -> Int {
        guard let size = appSize, size.width > 0, size.height > 0 else { return cachedCode }
        guard size.width > size.height else { return InterfaceOrientationCode.portrait }
        switch cachedCode {
        case InterfaceOrientationCode.landscapeLeft, InterfaceOrientationCode.landscapeRight:
            return cachedCode
        default:
            return InterfaceOrientationCode.landscapeRight
        }
    }

    private func readOnQueue() -> CGSize? {
        if readQueue == DispatchQueue.main && Thread.isMainThread {
            return readAppSize()
        }
        return readQueue.sync(execute: readAppSize)
    }
}
