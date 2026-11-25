import Foundation
import CoreGraphics

/// Resolves an interface orientation code from the frame of a known app.
protocol AppFrameOrientationResolving: AnyObject {
    /// Interface orientation code for an app whose frame is `appSize`.
    func interfaceOrientationCode(appSize: CGSize?) -> Int

    /// Screen size in points with the shorter side as width, or nil
    /// until it has been read.
    var portraitSize: CGSize? { get }
}

/// Interface orientation of the app on screen, read live on every query.
///
/// Gesture coordinates and element frames are in the interface space of
/// the app on screen, which can differ from the physical device
/// orientation: a portrait-only app stays portrait on a phone lying on its
/// side, and an app stays as it is when rotation lock is on. The shape of
/// the app's frame alone decides between portrait and landscape. The frame
/// cannot tell the two landscape orientations apart, so `landscapeSide`,
/// which holds the runner's last orientation change or else the physical
/// orientation read at startup, only picks the side.
///
/// The frame read is the tracked foreground app's when there is one, and
/// otherwise the fallback app's, which is Springboard in production.
final class ForegroundInterfaceOrientation: InterfaceOrientationSource, AppFrameOrientationResolving {
    private let landscapeSide: InterfaceOrientationSource
    private let readTrackedAppSize: () -> CGSize?
    private let readFallbackAppSize: () -> CGSize?
    private let readQueue: DispatchQueue

    /// - Parameters:
    ///   - landscapeSide: orientation whose landscape code picks the side
    ///     of a landscape frame. Its portrait or landscape state is ignored.
    ///   - readQueue: queue the size readers run on. XCUIAutomation
    ///     requires element reads on the main thread, so production passes
    ///     the main queue.
    ///   - readTrackedAppSize: size of the tracked app's frame in points,
    ///     or nil when no tracked app is in the foreground.
    ///   - readFallbackAppSize: size of the frame of the app in front when
    ///     no tracked app is, or nil when it cannot be read.
    init(
        landscapeSide: InterfaceOrientationSource,
        readQueue: DispatchQueue = DispatchQueue.main,
        readTrackedAppSize: @escaping () -> CGSize?,
        readFallbackAppSize: @escaping () -> CGSize?
    ) {
        self.landscapeSide = landscapeSide
        self.readQueue = readQueue
        self.readTrackedAppSize = readTrackedAppSize
        self.readFallbackAppSize = readFallbackAppSize
    }

    var interfaceOrientationCode: Int {
        return interfaceOrientationCode(appSize: readOnQueue())
    }

    func interfaceOrientationCode(appSize: CGSize?) -> Int {
        return Self.code(appSize: appSize, sideCode: landscapeSide.interfaceOrientationCode)
    }

    var portraitSize: CGSize? {
        return landscapeSide.portraitSize
    }

    /// Interface orientation code for an app frame of `appSize`.
    ///
    /// - A frame taller than wide, or square, is portrait.
    /// - A frame wider than tall is landscape, on the side `sideCode`
    ///   names when it is a landscape code. Otherwise it is landscape-right,
    ///   the side UIKit prefers for an app that supports only landscape.
    /// - No frame, or an empty one, is portrait.
    static func code(appSize: CGSize?, sideCode: Int) -> Int {
        // With no frame there is no evidence of rotation, and the physical
        // orientation is not evidence because most screens stay portrait.
        guard let size = appSize, size.width > 0, size.height > 0 else { return InterfaceOrientationCode.portrait }
        guard size.width > size.height else { return InterfaceOrientationCode.portrait }
        switch sideCode {
        case InterfaceOrientationCode.landscapeLeft, InterfaceOrientationCode.landscapeRight:
            return sideCode
        default:
            return InterfaceOrientationCode.landscapeRight
        }
    }

    private func readOnQueue() -> CGSize? {
        let read = { [readTrackedAppSize, readFallbackAppSize] () -> CGSize? in
            if let tracked = readTrackedAppSize(), tracked.width > 0, tracked.height > 0 {
                return tracked
            }
            return readFallbackAppSize()
        }
        if readQueue == DispatchQueue.main && Thread.isMainThread {
            return read()
        }
        return readQueue.sync(execute: read)
    }
}
