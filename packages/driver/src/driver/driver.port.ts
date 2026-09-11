import type { TreeNode } from "../tree/tree-node.js";

/**
 * Primitive device surface. Each concrete driver (iOS, Android,
 * future Web) implements this interface as a thin wrapper over its
 * native control channel. Selector resolution, scroll-into-view,
 * obscurement detection, retry, and any cross-platform ergonomics
 * live in the core framework — NOT here.
 *
 * Rule of thumb: if a method can be implemented in TypeScript using
 * other Driver methods, it does NOT belong on this interface.
 * Example: `tap(selector)` is composable from `hierarchy()` +
 * `tap(point)` and therefore stays in `core/selectors`, not here.
 *
 * Capability flags (see {@link Capabilities}) cover optional
 * features. Core MUST check `capabilities.canX` before invoking a
 * conditionally-supported method and fall back to a portable
 * implementation when the driver returns false.
 */
export interface Driver {
  /** Platform identifier — "ios", "android", or a future platform. */
  readonly platform: string;

  /** Static capability flags for this driver instance. */
  readonly capabilities: Capabilities;

  // ── Lifecycle ───────────────────────────────────────────────

  /** Open the transport, perform handshake, reach ready state. */
  connect(opts?: CallOptions): Promise<void>;

  /** Close transport, release resources. Idempotent. */
  disconnect(): Promise<void>;

  /** True when the transport is connected and ready to serve calls. */
  isConnected(): boolean;

  // ── Hierarchy & state ───────────────────────────────────────

  /**
   * Capture the current UI hierarchy. Drivers MUST return a fully
   * normalized tree (see `AttrKeys` for canonical key set). No
   * platform-native field names may leak to the caller.
   */
  hierarchy(opts?: CallOptions): Promise<TreeNode>;

  /**
   * Block until the UI reaches an idle state or the timeout
   * expires. Returns `true` when idle was reached, `false` on
   * timeout.
   *
   * ONLY callable when `capabilities.canWaitForIdle === true`;
   * otherwise core falls back to tree-diff polling and this method
   * is not invoked.
   */
  waitForIdle(timeoutMs: number, opts?: CallOptions): Promise<boolean>;

  // ── Gesture primitives (coordinate-only) ────────────────────

  tap(point: Point, opts?: CallOptions): Promise<void>;

  longPress(point: Point, durationMs: number, opts?: CallOptions): Promise<void>;

  swipe(from: Point, to: Point, durationMs: number, opts?: CallOptions): Promise<void>;

  /**
   * Dispatch an arbitrary W3C-Actions gesture composed of one or
   * more pointers with time-ordered waypoints. Used by the YAML
   * `pointer` command for gestures the narrower primitives above
   * can't express (long-press + drag, multi-waypoint paths,
   * pinch, rotate, multi-finger custom).
   *
   * Validation contract:
   *   - Drivers MUST reject multi-pointer gestures when
   *     `capabilities.canMultiPointer === false`.
   *   - Drivers MUST reject pressure-carrying waypoints when
   *     `capabilities.canPressure === false`.
   *   - Rejections throw an `Error` whose message is safe to
   *     surface to an agent.
   */
  dispatchGesture(gesture: Gesture, opts?: CallOptions): Promise<void>;

  // ── Text input primitives ───────────────────────────────────

  /** Type `text` into whatever element currently has focus. */
  inputText(text: string, opts?: CallOptions): Promise<void>;

  /**
   * Erase `count` characters backwards from the focused field.
   * Drivers without native erase support return via
   * `capabilities.canEraseText === false`; core falls back to
   * issuing the platform's backspace key `count` times.
   */
  eraseText(count: number, opts?: CallOptions): Promise<void>;

  /**
   * Press a system or navigation key. The result indicates
   * whether a verifiable affordance was used — iOS has no system
   * back primitive, so on iOS this may return `ok:false` with a
   * hint to fall back to an on-screen Cancel/Close button via
   * the core finder.
   */
  pressKey(key: KeyCode, opts?: CallOptions): Promise<KeyResult>;

  /**
   * Dismiss the on-screen keyboard (IME) if one is visible. No-op
   * when no keyboard is up. Cross-platform by design — Android
   * uses `GLOBAL_ACTION_BACK`, iOS dismisses via the "Hide keyboard"
   * affordance or a tap outside the keyboard frame. Callers that
   * need to KNOW the keyboard is gone must poll `hierarchy()` with
   * the `waitForKeyboard` primitive — this method returns as soon
   * as the dismissal action is dispatched, not after the IME
   * animation completes.
   *
   * ONLY callable when `capabilities.canHideKeyboard === true`;
   * otherwise the method is not invoked and callers must use
   * a keyboard-aware tap or `pressKey("back")` fallback.
   */
  hideKeyboard(opts?: CallOptions): Promise<KeyResult>;

  // ── App lifecycle ───────────────────────────────────────────

  launchApp(bundleId: string, args?: LaunchArgs, opts?: CallOptions): Promise<void>;

  stopApp(bundleId: string, opts?: CallOptions): Promise<void>;

  killApp(bundleId: string, opts?: CallOptions): Promise<void>;

  currentForeground(opts?: CallOptions): Promise<ForegroundInfo>;

  listApps(opts?: CallOptions): Promise<readonly InstalledApp[]>;

  /**
   * Install the app artifact at `source` (a local file path, for
   * example an APK on Android or a `.app` or `.ipa` on iOS) onto
   * the current device. `source` MUST be a path reachable from the
   * host running this driver, not a device-side path.
   */
  installApp(source: string, opts?: CallOptions): Promise<void>;

  /**
   * Uninstall `appId` from the current device. Whether uninstalling
   * an app that is not installed throws or succeeds silently is
   * platform-specific. Callers that need to know first should check
   * `isAppInstalled`.
   */
  uninstallApp(appId: string, opts?: CallOptions): Promise<void>;

  /**
   * Reset `appId` to a clean data state.
   *
   * Platform notes (expand this list when adding support):
   *
   *   - Android: clears data in place via the platform's native
   *     clear primitive. The app stays installed. `opts.source` is
   *     ignored.
   *   - iOS: has no direct data-clear primitive reachable from the
   *     host. The driver uninstalls the app, then reinstalls it from
   *     `opts.source`. Throws when `opts.source` is absent, because
   *     there is no way to reach a clean state on iOS without the
   *     artifact to reinstall from.
   */
  clearAppData(appId: string, opts?: ClearAppDataOptions): Promise<void>;

  /** True when `appId` is currently installed on the device. */
  isAppInstalled(appId: string, opts?: CallOptions): Promise<boolean>;

  // ── Media & device info ─────────────────────────────────────

  /** PNG-encoded screenshot of the current screen. */
  screenshot(opts?: CallOptions): Promise<Uint8Array>;

  deviceInfo(opts?: CallOptions): Promise<DeviceInfo>;

  /** Logical screen size in points (NOT pixels). */
  screenSize(opts?: CallOptions): Promise<Size>;
}

/**
 * Per-call options threaded through every async Driver method.
 *
 * `signal` is the standard `AbortSignal` contract. When the
 * caller (typically the MCP tool wrapper) aborts the signal,
 * the driver MUST reject the in-flight call with an `AbortError`
 * (a `DOMException` with `name: "AbortError"`, or any `Error`
 * whose `name === "AbortError"`). Adapters are responsible for
 * tearing down whatever underlying transport request is hung
 * so the connection does not leak.
 *
 * Adapters that have nothing to cancel (e.g. a synchronous
 * accessor) MAY ignore the signal. Adapters that DO have I/O
 * MUST propagate it.
 */
export interface CallOptions {
  readonly signal?: AbortSignal;
}

/**
 * Options for `Driver.clearAppData`. Extends `CallOptions` with the
 * `source` artifact path a platform needs when it has no direct
 * clear primitive and must reinstall to reach a clean state (see
 * the platform notes on `clearAppData` itself).
 */
export interface ClearAppDataOptions extends CallOptions {
  readonly source?: string;
}

/**
 * Static capability flags. Used by core to decide whether to
 * invoke optional driver methods or fall back to a portable
 * host-side implementation.
 */
export interface Capabilities {
  readonly canScreenshot: boolean;
  readonly canEraseText: boolean;
  readonly canWaitForIdle: boolean;
  readonly canSetLocation: boolean;
  readonly canSetOrientation: boolean;
  readonly canHideKeyboard: boolean;
  /**
   * Driver supports dispatching a gesture with more than one
   * independent pointer path at the same time (pinch, rotate,
   * multi-finger custom). When false, callers must reject
   * multi-pointer sequences before dispatch. See `docs/pointer.md`
   * for the user-facing contract. On iOS, the capability is
   * determined by which event synthesizer the driver selected —
   * only the private-XCTest backend reports `true`.
   */
  readonly canMultiPointer: boolean;
  /**
   * Driver supports per-waypoint pressure for touches
   * (iOS 3D Touch, Android API 26+ `willContinue` strokes).
   * When false, scripts that rely on pressure-varying touches
   * must fail fast at the validator.
   */
  readonly canPressure: boolean;
  readonly supportedKeyCodes: readonly KeyCode[];
}

export interface Point {
  readonly x: number;
  readonly y: number;
}

/**
 * One waypoint in a pointer sequence. Absolute time offsets are
 * measured from the first `down` across all pointers in a single
 * gesture. `pressure` is optional — only honoured when the driver
 * reports `capabilities.canPressure`.
 */
export interface GestureWaypoint {
  readonly phase: "down" | "move" | "up";
  readonly point: Point;
  readonly atOffsetSeconds: number;
  readonly pressure?: number;
}

/**
 * One pointer's time-ordered waypoint list. `id` is author-chosen
 * (used only for diagnostics / error messages). A gesture with
 * multiple pointers aligns them on a shared wall clock anchored
 * at the first `down`.
 */
export interface GesturePointer {
  readonly id: string;
  readonly waypoints: readonly GestureWaypoint[];
}

/**
 * Cross-platform gesture shape dispatched via
 * `Driver.dispatchGesture`. Covers every W3C Actions sequence:
 * tap, long-press, drag, press-and-drag, flick, pinch, rotate,
 * multi-finger custom. Callers must respect the driver's
 * `capabilities.canMultiPointer` and `canPressure` — a single-
 * pointer-only driver rejects `pointers.length > 1`, a
 * pressure-less driver rejects any waypoint with
 * `pressure !== undefined`.
 */
export interface Gesture {
  readonly pointers: readonly GesturePointer[];
}

export interface Size {
  readonly width: number;
  readonly height: number;
}

/**
 * Cross-platform key vocabulary. Core uses these names; drivers
 * translate to platform-native key codes internally.
 *
 * Strings outside this enum are allowed for driver-specific keys
 * (Android KEYCODE_ constants, iOS hardware keys); consumers who
 * use them sacrifice portability knowingly.
 */
export type KeyCode =
  | "back"
  | "home"
  | "enter"
  | "tab"
  | "escape"
  | "delete"
  | "space"
  | "up"
  | "down"
  | "left"
  | "right"
  | (string & {});

export interface KeyResult {
  readonly ok: boolean;
  /**
   * Freeform reason — e.g. "used: nav_bar_back" on iOS success,
   * or "no system back on iOS — use find_element on Close/Cancel"
   * on iOS failure.
   */
  readonly reason?: string;
}

export interface LaunchArgs {
  readonly args?: readonly string[];
  readonly environment?: Readonly<Record<string, string>>;
  /**
   * Selects the launch strategy for `launchApp`. A tri-state on an
   * optional boolean, not a binary flag — `undefined` is a distinct
   * case from `false`, not merely "unset means fresh".
   *
   *   - `undefined` (plain launch): the adapter dispatches the
   *     launch exactly as it did before this flag existed. No
   *     force-stop, no foreground check. This is the backward-
   *     compatible default for every caller that does not specify
   *     a mode.
   *   - `false` (fresh): the adapter stops `bundleId` first when it
   *     is running, then launches a clean process. Fresh does NOT
   *     clear the app's on-disk data. Clearing data is a separate
   *     capability outside this flag's scope.
   *   - `true` (attach): if `bundleId` is already the current
   *     foreground app, the adapter reuses that running instance
   *     and does not relaunch it, which is useful when the caller
   *     wants to drive an app without losing in-memory state (e.g.,
   *     Studio mirror tap forwarding). If the app is not currently
   *     in the foreground, the adapter falls back to a plain launch.
   */
  readonly noReset?: boolean;
}

export interface ForegroundInfo {
  readonly bundleId: string | null;
  /** Android activity name when available; undefined on iOS. */
  readonly activity?: string;
}

export interface InstalledApp {
  readonly bundleId: string;
  readonly displayName: string;
}

export interface DeviceInfo {
  readonly platform: string;
  readonly platformVersion: string;
  readonly model: string;
  readonly udid: string;
  readonly kind: "simulator" | "emulator" | "device";
}
