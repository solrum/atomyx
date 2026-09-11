import type {
  CallOptions,
  Capabilities,
  ClearAppDataOptions,
  DeviceInfo,
  Driver,
  ForegroundInfo,
  Gesture,
  InstalledApp,
  KeyCode,
  KeyResult,
  LaunchArgs,
  Point,
  Size,
} from "../driver/driver.port.js";
import type { TreeNode } from "../tree/tree-node.js";

/**
 * In-memory `Driver` implementation for unit tests.
 *
 * The mock is intentionally scripted rather than simulated:
 * tests stage a QUEUE of hierarchy snapshots, one per expected
 * `hierarchy()` call, and the mock returns them in order.
 * Gesture methods (`tap`, `swipe`, `longPress`, `pressKey`,
 * `inputText`) are RECORDED in the `calls` array so the test can
 * assert the right gestures were dispatched in the right order.
 *
 * Design decisions:
 *
 *   - Queue-based hierarchies lets tests model state changes
 *     between calls: "tree 1 is pre-scroll, tree 2 is after
 *     swipe, tree 3 is after second swipe". The mock does NOT
 *     try to actually mutate a tree — that's a simulation, which
 *     would be harder to get right than writing the expected
 *     tree out by hand.
 *
 *   - `calls` is a public mutable array. Tests push/pop/read
 *     freely. No assertion DSL inside the mock — callers use
 *     whatever framework they prefer (node:test + assert here).
 *
 *   - `launchApp` honors `args.noReset` as a tri-state, the same
 *     way the real adapters do. Plain (`noReset` undefined) records
 *     the launch unconditionally — no `stopApp` call, no foreground
 *     check. Fresh (`noReset` false) calls `stopApp` first, then
 *     records the launch. Attach (`noReset` true) checks
 *     `currentForeground()` and skips the launch entirely, with no
 *     `calls` entry, when `runningApp` already matches, else falls
 *     back to a plain launch. Tests assert on the order and
 *     presence of entries in `calls`, or set `runningApp` directly
 *     to seed an "already running" state.
 *
 *   - `onSwipe` hook lets tests react to swipes — for example,
 *     advance the `hierarchyQueue` to the "post-scroll" tree.
 *     This is how ScrollController tests verify that swipes
 *     actually move the element.
 *
 *   - All optional methods return safe defaults (`canX: false`
 *     for capabilities the test hasn't explicitly enabled) so
 *     tests only need to stub what they exercise.
 *
 *   - Every method honors `opts.signal` BEFORE doing its work
 *     and throws an `AbortError` when already aborted. Tests
 *     for abort-propagation can stage a tree, abort the signal,
 *     and assert the next call rejects without consuming the
 *     queued tree. The optional `hangOnNextHierarchy` flag puts
 *     the next `hierarchy()` call into an unresolving Promise
 *     that only completes via signal abort — modeling a stuck
 *     driver transport for timeout integration tests.
 */
export class MockDriver implements Driver {
  readonly platform = "mock";
  capabilities: Capabilities = {
    canScreenshot: true,
    canEraseText: true,
    canWaitForIdle: false,
    canSetLocation: false,
    canSetOrientation: false,
    canHideKeyboard: true,
    canMultiPointer: false,
    canPressure: false,
    supportedKeyCodes: ["back", "home", "enter"],
  };

  private connected = false;

  /**
   * Queue of trees to return from successive `hierarchy()`
   * calls. `stageHierarchy()` pushes, `hierarchy()` shifts.
   * When the queue is empty, the last-staged tree is returned
   * repeatedly (sticky final state).
   */
  private hierarchyQueue: TreeNode[] = [];
  private lastHierarchy: TreeNode | null = null;

  /**
   * When true, the next `hierarchy()` call returns a promise
   * that NEVER resolves except via `opts.signal` abort. Tests
   * use this to simulate a hung driver — confirming the abort
   * signal propagates through the orchestra all the way down.
   * Auto-resets to false after the next `hierarchy()` call.
   */
  public hangOnNextHierarchy = false;

  /** Static screen size returned from `screenSize()`. */
  screen: Size = { width: 430, height: 932 };

  /** Recorded gesture + lifecycle calls in dispatch order. */
  public calls: MockCall[] = [];

  /**
   * Bundle or package id the mock considers currently running and
   * in the foreground. Tracked so `launchApp` can honor `noReset`
   * the same way the real adapters do: plain launches unconditionally,
   * fresh stops the running app before relaunching, attach skips the
   * relaunch when the target is already foreground. Tests may set
   * this directly to seed an "already running" scenario before
   * calling `launchApp`.
   */
  public runningApp: string | null = null;

  /** Invoked AFTER each swipe — tests use to advance state. */
  public onSwipe: ((from: Point, to: Point) => void) | null = null;

  /**
   * App ids the mock currently considers installed:
   *
   *   - `installApp` adds whatever string it was called with.
   *   - `uninstallApp` removes it.
   *   - `isAppInstalled` checks membership.
   *
   * The mock does not parse artifacts, so `installApp(source)` and
   * `uninstallApp(appId)` and `isAppInstalled(appId)` share this one
   * namespace. A test that cares about the distinction between a
   * source path and an app id passes the same string to both, or
   * seeds this set directly.
   */
  public installedApps = new Set<string>();

  /** App ids passed to `clearAppData`, in call order. */
  public clearedApps: string[] = [];

  // ── Test setup helpers ─────────────────────────────────────

  /**
   * Stage one tree to be returned from the next `hierarchy()`
   * call. Chain multiple `stageHierarchy` calls to model a
   * scripted sequence of states.
   */
  stageHierarchy(tree: TreeNode): this {
    this.hierarchyQueue.push(tree);
    return this;
  }

  /** Convenience: stage the same tree for N calls. */
  stageHierarchyRepeated(tree: TreeNode, times: number): this {
    for (let i = 0; i < times; i++) this.hierarchyQueue.push(tree);
    return this;
  }

  /** Reset recorded calls without touching staged hierarchies. */
  clearCalls(): void {
    this.calls = [];
  }

  // ── Driver interface ───────────────────────────────────────

  async connect(opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.connected = true;
  }
  async disconnect(): Promise<void> {
    this.connected = false;
  }
  isConnected(): boolean {
    return this.connected;
  }

  async hierarchy(opts?: CallOptions): Promise<TreeNode> {
    checkAborted(opts);
    this.calls.push({ method: "hierarchy", args: [] });
    if (this.hangOnNextHierarchy) {
      this.hangOnNextHierarchy = false;
      return waitForAbort(opts);
    }
    const tree = this.hierarchyQueue.shift() ?? this.lastHierarchy;
    if (!tree) {
      throw new Error(
        "MockDriver.hierarchy(): no tree staged. Call stageHierarchy() first.",
      );
    }
    this.lastHierarchy = tree;
    return tree;
  }

  async waitForIdle(timeoutMs: number, opts?: CallOptions): Promise<boolean> {
    checkAborted(opts);
    this.calls.push({ method: "waitForIdle", args: [timeoutMs] });
    return true;
  }

  async tap(point: Point, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "tap", args: [point] });
  }

  async longPress(point: Point, durationMs: number, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "longPress", args: [point, durationMs] });
  }

  async swipe(
    from: Point,
    to: Point,
    durationMs: number,
    opts?: CallOptions,
  ): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "swipe", args: [from, to, durationMs] });
    if (this.onSwipe) this.onSwipe(from, to);
  }

  async dispatchGesture(gesture: Gesture, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "dispatchGesture", args: [gesture] });
  }

  async inputText(text: string, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "inputText", args: [text] });
  }

  async eraseText(count: number, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "eraseText", args: [count] });
  }

  async pressKey(key: KeyCode, opts?: CallOptions): Promise<KeyResult> {
    checkAborted(opts);
    this.calls.push({ method: "pressKey", args: [key] });
    return { ok: true };
  }

  /**
   * Handler invoked on `hideKeyboard()`. Tests use this to
   * simulate the keyboard going away — e.g. by advancing the
   * hierarchy queue to a tree without a keyboard subtree.
   */
  public onHideKeyboard: (() => KeyResult | void) | null = null;

  setHideKeyboardHandler(fn: () => KeyResult | void): void {
    this.onHideKeyboard = fn;
  }

  async hideKeyboard(opts?: CallOptions): Promise<KeyResult> {
    checkAborted(opts);
    this.calls.push({ method: "hideKeyboard", args: [] });
    const result = this.onHideKeyboard?.();
    return result ?? { ok: true };
  }

  async launchApp(bundleId: string, args?: LaunchArgs, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    const noReset = args?.noReset;
    if (noReset === true) {
      // Attach: reuse the running instance when it already matches.
      // Nothing is recorded in `calls`: reuse means no dispatch.
      const foreground = await this.currentForeground(opts);
      if (foreground.bundleId === bundleId) {
        return;
      }
    } else if (noReset === false) {
      // Fresh: stop the running app first, then launch a clean one.
      await this.stopApp(bundleId, opts);
    }
    // undefined: plain launch — dispatch unconditionally, no stop,
    // no foreground check.
    this.calls.push({ method: "launchApp", args: [bundleId, args] });
    this.runningApp = bundleId;
  }

  async stopApp(bundleId: string, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "stopApp", args: [bundleId] });
    if (this.runningApp === bundleId) {
      this.runningApp = null;
    }
  }

  async killApp(bundleId: string, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "killApp", args: [bundleId] });
    if (this.runningApp === bundleId) {
      this.runningApp = null;
    }
  }

  async currentForeground(opts?: CallOptions): Promise<ForegroundInfo> {
    checkAborted(opts);
    return { bundleId: this.runningApp };
  }

  async listApps(opts?: CallOptions): Promise<readonly InstalledApp[]> {
    checkAborted(opts);
    return [];
  }

  async installApp(source: string, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "installApp", args: [source] });
    this.installedApps.add(source);
  }

  async uninstallApp(appId: string, opts?: CallOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "uninstallApp", args: [appId] });
    this.installedApps.delete(appId);
  }

  async clearAppData(appId: string, opts?: ClearAppDataOptions): Promise<void> {
    checkAborted(opts);
    this.calls.push({ method: "clearAppData", args: [appId, opts?.source] });
    this.clearedApps.push(appId);
  }

  async isAppInstalled(appId: string, opts?: CallOptions): Promise<boolean> {
    checkAborted(opts);
    this.calls.push({ method: "isAppInstalled", args: [appId] });
    return this.installedApps.has(appId);
  }

  async screenshot(opts?: CallOptions): Promise<Uint8Array> {
    checkAborted(opts);
    return new Uint8Array();
  }

  async deviceInfo(opts?: CallOptions): Promise<DeviceInfo> {
    checkAborted(opts);
    return {
      platform: "mock",
      platformVersion: "0.0.0",
      model: "Mock",
      udid: "mock-udid",
      kind: "simulator",
    };
  }

  async screenSize(opts?: CallOptions): Promise<Size> {
    checkAborted(opts);
    return this.screen;
  }
}

export interface MockCall {
  readonly method: string;
  readonly args: readonly unknown[];
}

function checkAborted(opts: CallOptions | undefined): void {
  if (opts?.signal?.aborted) {
    throw opts.signal.reason ?? new DOMException("Aborted", "AbortError");
  }
}

function waitForAbort<T>(opts: CallOptions | undefined): Promise<T> {
  return new Promise<T>((_resolve, reject) => {
    const signal = opts?.signal;
    if (!signal) return;
    if (signal.aborted) {
      reject(signal.reason ?? new DOMException("Aborted", "AbortError"));
      return;
    }
    signal.addEventListener(
      "abort",
      () => reject(signal.reason ?? new DOMException("Aborted", "AbortError")),
      { once: true },
    );
  });
}
