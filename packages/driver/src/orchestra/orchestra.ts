import type {
  CallOptions,
  ClearAppDataOptions,
  Driver,
  Gesture,
  KeyCode,
  LaunchArgs,
  Point,
  Size,
} from "../driver/driver.port.js";
import type { Clock } from "@atomyx/core/infra";
import type { Logger } from "@atomyx/core/infra";
import { NoopLogger } from "@atomyx/core/infra";
import type { TreeNode } from "../tree/tree-node.js";
import type { TreeCursor } from "../tree/tree-cursor.js";
import { rootNodeOf } from "../tree/tree-cursor.js";
import { AttrKeys, getAttr } from "../tree/tree-node.js";
import { parseBounds, boundsCenter, type Bounds } from "../tree/bounds.js";
import type { Selector } from "../selectors/selector.js";
import { compileSelector } from "../selectors/priority-broadening.js";
import { Finder, type WaitOptions } from "../finder/finder.js";
import { ScrollController, ScrollUnreachableError } from "../scroll/scroll-controller.js";
import { detectObscurement } from "../obscurement/obscurement.js";
import { type ActionResult, ok as okResult, fail as failResult } from "./action-result.js";
import { waitForKeyboard } from "../waits/wait-for-keyboard.js";
import { WaitTimeoutError } from "../waits/wait-until.js";

/**
 * The Orchestra is the high-level command layer of Atomyx. It is
 * the ONE place that composes:
 *
 *   Driver (primitives)
 *     + Finder (tree query + wait)
 *       + ScrollController (scroll-into-view)
 *         + compileSelector (priority broadening policy)
 *           + detectObscurement (z-order safety)
 *             = tap(selector) / inputText(selector) / ...
 *
 * Feature consumers (MCP server tools, CLI runners, external
 * test-management integrations) never assemble these pieces
 * themselves — they construct one `Orchestra` per session and call
 * its action methods. This keeps the "right way to use the
 * framework" explicit and prevents feature-side drift on how
 * tap-with-selector should actually behave.
 *
 * Contract:
 *
 *   - Every action that takes a `Selector` runs it through
 *     `compileSelector` (priority broadening: id > label > text
 *     > value > hint; role/enabled/clickable AND-ed).
 *
 *   - Every action that takes a selector goes through
 *     `ScrollController.ensureVisible` first. This covers two
 *     failure modes: virtualized-list recovery (scroll-search when
 *     the element isn't in the current snapshot) and positional
 *     scroll-into-view with safe-area insets.
 *
 *   - Every action then runs `detectObscurement` on the resolved
 *     node against the current hierarchy. An obscured element is
 *     NOT tapped blindly — the action returns
 *     `{ok:false, reason, obscurer}` with enough information for
 *     the consumer to dismiss the obscurer or tap it directly.
 *
 *   - Typed errors from the inner components
 *     (`ScrollUnreachableError`, `FindTimeoutError`) are caught
 *     at the Orchestra boundary and converted to `ok:false`
 *     ActionResult. Unexpected errors (driver transport failure,
 *     programming errors) propagate as exceptions — those are
 *     infrastructure problems, not action outcomes.
 *
 *   - Coordinate-based actions (`tapAt`, `swipeAt`, `longPressAt`)
 *     bypass selector/scroll/obscurement entirely and go straight
 *     to the driver. Useful as a fallback when an agent can see
 *     "where to tap" from a screenshot but has no stable selector.
 *
 * Dependency injection:
 *
 *   - `driver` is the only required dependency. Finder and
 *     ScrollController are constructed internally with their
 *     narrow Driver subsets. Consumers who need to swap Finder
 *     or ScrollController behavior (custom retry policy, different
 *     scroll insets) should NOT subclass Orchestra — they should
 *     inject configured instances via the `finder` / `scroll`
 *     overrides below.
 *
 *   - `clock` defaults to a `SystemClock` is NOT provided here;
 *     it IS required. Orchestra refuses to construct without an
 *     explicit clock so tests stay deterministic by default and
 *     accidental `Date.now()` reliance in core is caught early.
 *
 *   - `logger` defaults to `NoopLogger`. Provide a real logger in
 *     production flows.
 */
export interface OrchestraDeps {
  readonly driver: Driver;
  readonly clock: Clock;
  readonly logger?: Logger;
  /**
   * Optional pre-configured Finder. Defaults to `new Finder({driver,
   * clock, logger})`. Override when you need a custom poll interval
   * or when several Orchestra instances should share a finder.
   */
  readonly finder?: Finder;
  /**
   * Optional pre-configured ScrollController. Defaults to
   * `new ScrollController({driver, clock, logger})`. Override to
   * supply custom viewport insets, scroll iteration budget, or
   * scroll-search direction preference.
   */
  readonly scroll?: ScrollController;
}

export class Orchestra {
  private readonly driver: Driver;
  private readonly clock: Clock;
  private readonly logger: Logger;
  private readonly finder: Finder;
  private readonly scroll: ScrollController;
  /**
   * Session-level hint: set true after `inputText` completes because
   * typing opens the keyboard on both Android and iOS. Cleared on
   * `hideKeyboard`, `launchApp`, and `stopApp` (any of which reset
   * the keyboard state). Used by `tap()` to decide whether to pay
   * the cost of a keyboard-state RPC — avoids querying on every tap
   * when the session hasn't typed anything yet.
   */
  private maybeKeyboardOpen = false;

  constructor(deps: OrchestraDeps) {
    this.driver = deps.driver;
    this.clock = deps.clock;
    this.logger = deps.logger ?? new NoopLogger();
    this.finder =
      deps.finder ?? new Finder({ driver: deps.driver, clock: deps.clock, logger: this.logger });
    this.scroll =
      deps.scroll ??
      new ScrollController({ driver: deps.driver, clock: deps.clock, logger: this.logger });
  }

  // ── Tree inspection ──────────────────────────────────────────

  /** Current UI hierarchy as a canonical `TreeNode`. */
  async hierarchy(opts?: CallOptions): Promise<TreeNode> {
    return this.driver.hierarchy(opts);
  }

  /** Single-shot find. Returns all matches of the compiled selector. */
  async find(selector: Selector, opts?: CallOptions): Promise<TreeCursor[]> {
    return this.finder.find(compileSelector(selector), opts);
  }

  /** Single-shot find, first match or null. */
  async findOne(selector: Selector, opts?: CallOptions): Promise<TreeCursor | null> {
    return this.finder.findOne(compileSelector(selector), opts);
  }

  /**
   * Polling wait for selector. Throws `FindTimeoutError` on
   * deadline miss — this is a "caller wanted a specific element
   * and didn't get it" scenario, not an ActionResult case.
   */
  async waitFor(selector: Selector, opts: WaitOptions): Promise<TreeCursor[]> {
    return this.finder.waitFor(compileSelector(selector), opts);
  }

  // ── Selector actions ─────────────────────────────────────────

  // Keyboard-dismiss poll budget used by the tap keyboard-gate.
  // Named here so the warn-log message and the waitForKeyboard call
  // share one source of truth; see KEYBOARD_DISMISS_* declarations
  // near the bottom of the file.

  /**
   * Tap the element matching `selector`. Full pipeline:
   * compile → scroll-into-view → obscurement check → coordinate
   * tap. Returns `ActionResult` — never throws on action-level
   * failure, only on infrastructure errors.
   *
   * Set `opts.scrollToFind = false` to skip the scroll-into-view
   * stage. Useful when the caller knows the element is already on
   * screen and wants to avoid the hierarchy round-trip overhead of
   * the scroll controller. Defaults to `true`.
   */
  async tap(selector: Selector, opts?: CallOptions & { scrollToFind?: boolean }): Promise<ActionResult> {
    const prepared = await this.prepareSelectorForAction(selector, opts);
    if (!prepared.ok) {
      // Keyboard-gate at failure: when obscurement flags a node that
      // sits under the keyboard, dismiss the keyboard and retry.
      // Avoids an up-front keyboard RPC on every tap — we only pay
      // the RPC when the normal pipeline already decided we need it.
      if (
        this.maybeKeyboardOpen &&
        prepared.result.ok === false &&
        prepared.result.obscurer?.role === "keyboard"
      ) {
        await this.driver.hideKeyboard(opts);
        try {
          await waitForKeyboard({
            driver: this.driver,
            expectVisible: false,
            clock: this.clock,
            timeoutMs: KEYBOARD_DISMISS_TIMEOUT_MS,
            intervalMs: KEYBOARD_DISMISS_POLL_MS,
            signal: opts?.signal,
          });
        } catch (err) {
          if (!(err instanceof WaitTimeoutError)) throw err;
          this.logger.warn(
            `tap: keyboard did not confirm hidden within ${KEYBOARD_DISMISS_TIMEOUT_MS}ms — tapping anyway`,
          );
        }
        this.maybeKeyboardOpen = false;
        return this.tap(selector, opts);
      }
      return prepared.result;
    }
    await this.driver.tap(prepared.point, opts);
    return okResult({ resolvedBy: prepared.resolvedBy, detail: `tapped at ${pointStr(prepared.point)}` });
  }

  /**
   * Long-press the element matching `selector`. Same pipeline as
   * `tap`, but dispatches a long-press primitive instead of tap.
   */
  async longPress(
    selector: Selector,
    durationMs = 500,
    opts?: CallOptions,
  ): Promise<ActionResult> {
    const prepared = await this.prepareSelectorForAction(selector, opts);
    if (!prepared.ok) return prepared.result;
    await this.driver.longPress(prepared.point, durationMs, opts);
    return okResult({
      resolvedBy: prepared.resolvedBy,
      detail: `long-pressed at ${pointStr(prepared.point)} for ${durationMs}ms`,
    });
  }

  /**
   * Type `text` into the element matching `selector`. Pipeline:
   * compile → scroll-into-view → obscurement → tap-to-focus →
   * inputText primitive. iOS and Android drivers both require a
   * focus tap before `inputText` works, so we do it here instead
   * of pushing the concern into every feature.
   *
   * `opts.clearFirst` (default true) erases existing content with
   * `driver.eraseText(999)` before typing. Set false when
   * appending to an existing value.
   */
  async inputText(
    selector: Selector,
    text: string,
    opts: { clearFirst?: boolean; signal?: AbortSignal } = {},
  ): Promise<ActionResult> {
    const callOpts: CallOptions = { signal: opts.signal };
    const prepared = await this.prepareSelectorForAction(selector, callOpts);
    if (!prepared.ok) return prepared.result;
    await this.driver.tap(prepared.point, callOpts);
    // Delegate the empty/non-empty decision to the driver's clear
    // chain. A tree-level `text === label` check here is wrong on
    // Flutter / RN, which mirror the user value into the label
    // attribute after typing — a filled field then looks identical
    // to an empty placeholder. The driver chain reads the focused
    // node directly and exits in ~50 ms when there is nothing to
    // clear, so the round-trip cost is acceptable.
    if (opts.clearFirst !== false && this.driver.capabilities.canEraseText) {
      await this.driver.eraseText(999, callOpts);
    }
    await this.driver.inputText(text, callOpts);
    // Typing implicitly opens the keyboard on every platform —
    // remember it for the next `tap()` so it can decide whether to
    // dismiss before acting on an element that could be obscured.
    this.maybeKeyboardOpen = true;
    // No Orchestra-level post-type verification either. The agent-
    // level paths already guard silent drops:
    //   - Android `trySetText` verifies ACTION_SET_TEXT took effect
    //     and falls back to per-key keyboard dispatch when it
    //     didn't (handles Flutter obscureText rejections).
    //   - iOS `XCUIApplication.typeText` throws if the keyboard
    //     isn't presentable at dispatch time; silent acceptance
    //     with an empty field doesn't happen.
    // Keeping observation-driven verification at Orchestra would
    // require a fresh hierarchy round-trip per input, and on iOS
    // Flutter the Semantics value lags behind the typeText return
    // so a 1 s verification window falsely flags success as
    // unverified. Downstream script assertions (`waitFor`,
    // `assertVisible`) catch the rare real mis-type cases.
    return okResult({
      resolvedBy: prepared.resolvedBy,
      detail: `typed ${text.length} char(s) into field at ${pointStr(prepared.point)}`,
    });
  }

  // ── Coordinate primitives (bypass selector pipeline) ────────

  async tapAt(point: Point, opts?: CallOptions): Promise<void> {
    await this.driver.tap(point, opts);
  }

  async longPressAt(
    point: Point,
    durationMs = 500,
    opts?: CallOptions,
  ): Promise<void> {
    await this.driver.longPress(point, durationMs, opts);
  }

  async swipeAt(
    from: Point,
    to: Point,
    durationMs = 200,
    opts?: CallOptions,
  ): Promise<void> {
    await this.driver.swipe(from, to, durationMs, opts);
  }

  /**
   * Dispatch an arbitrary W3C-Actions gesture. Thin passthrough
   * to `Driver.dispatchGesture`; exposed on Orchestra so the
   * YAML `pointer` command and future MCP `pointer` tool share
   * one entry point. Caller is responsible for checking
   * `orchestra.capabilities.canMultiPointer` / `canPressure` —
   * the driver adapter also rejects mismatches defensively.
   */
  async dispatchGesture(gesture: Gesture, opts?: CallOptions): Promise<void> {
    await this.driver.dispatchGesture(gesture, opts);
  }

  /**
   * The driver's capability flags — proxied so callers (tool
   * layer, script commands) can gate behaviour without reaching
   * into `driver.capabilities` directly. The field is read-only
   * at the port level.
   */
  get capabilities() {
    return this.driver.capabilities;
  }

  /**
   * Resolve a selector to the coordinate the Orchestra's full
   * action pipeline would tap — applying scroll-into-view,
   * obscurement detection, and priority broadening — without
   * actually dispatching a gesture. Intended for callers like
   * the YAML `pointer` compiler that need coordinate-level
   * control over timing but still want the selector safety
   * guarantees of `tap` / `longPress`.
   *
   * Throws on failure (element not found, obscured, scroll
   * unreachable). Callers should wrap in a try/catch when they
   * want to surface errors as `ActionResult`.
   */
  async resolvePoint(selector: Selector, opts?: CallOptions): Promise<Point> {
    const prepared = await this.prepareSelectorForAction(selector, opts);
    if (!prepared.ok) {
      // `prepareSelectorForAction` only builds its failure branch
      // via `failResult(...)` which always yields `ok:false` +
      // `reason`, so this narrowing is always true here. The guard
      // is just a type-system formality.
      const reason = !prepared.result.ok
        ? prepared.result.reason
        : "selector resolution failed without a reason";
      throw new Error(reason);
    }
    return prepared.point;
  }

  /**
   * Resolve a selector to its element's bounds, running the same
   * scroll-into-view, obscurement, and priority-broadening pipeline
   * `resolvePoint` uses. Lets a caller compute a target other than
   * the element's center, such as a corner, an edge midpoint, or a
   * point offset outside the rect, without duplicating the
   * resolution pipeline.
   *
   * Throws on failure (element not found, obscured, scroll
   * unreachable), matching `resolvePoint`.
   */
  async resolveBounds(
    selector: Selector,
    opts?: CallOptions,
  ): Promise<Bounds> {
    const prepared = await this.prepareSelectorForAction(selector, opts);
    if (!prepared.ok) {
      const reason = !prepared.result.ok
        ? prepared.result.reason
        : "selector resolution failed without a reason";
      throw new Error(reason);
    }
    return prepared.bounds;
  }

  /**
   * Directional swipe centered on the screen. Convenience over
   * `swipeAt` — resolves screen dimensions from the driver and
   * computes endpoints. Swipe distance is 60% of the screen in
   * the swipe axis, chosen to match `ScrollController`'s
   * `maxScrollFraction` default.
   */
  async swipeDirection(
    direction: "up" | "down" | "left" | "right",
    opts: { durationMs?: number; fraction?: number; signal?: AbortSignal } = {},
  ): Promise<void> {
    const callOpts: CallOptions = { signal: opts.signal };
    const screen: Size = await this.driver.screenSize(callOpts);
    const fraction = opts.fraction ?? 0.6;
    const durationMs = opts.durationMs ?? 200;
    const cx = screen.width / 2;
    const cy = screen.height / 2;
    const dx = direction === "left" ? -1 : direction === "right" ? 1 : 0;
    const dy = direction === "up" ? -1 : direction === "down" ? 1 : 0;
    const amountX = (screen.width * fraction) / 2;
    const amountY = (screen.height * fraction) / 2;
    const from: Point = {
      x: cx - (dx * amountX) / 2,
      y: cy - (dy * amountY) / 2,
    };
    const to: Point = {
      x: cx + (dx * amountX) / 2,
      y: cy + (dy * amountY) / 2,
    };
    await this.driver.swipe(from, to, durationMs, callOpts);
  }

  // ── Keyboard + input primitives ──────────────────────────────

  async pressKey(key: KeyCode, opts?: CallOptions): Promise<ActionResult> {
    const result = await this.driver.pressKey(key, opts);
    return result.ok
      ? okResult({ detail: result.reason })
      : failResult(result.reason ?? `pressKey(${key}) returned ok:false`);
  }

  async typeText(text: string, opts?: CallOptions): Promise<void> {
    await this.driver.inputText(text, opts);
  }

  async eraseText(count: number, opts?: CallOptions): Promise<void> {
    if (!this.driver.capabilities.canEraseText) {
      throw new Error("driver does not support eraseText — use pressKey('delete') N times");
    }
    await this.driver.eraseText(count, opts);
  }

  // ── App lifecycle ────────────────────────────────────────────

  async launchApp(appId: string, args?: LaunchArgs, opts?: CallOptions): Promise<void> {
    await this.driver.launchApp(appId, args, opts);
    this.maybeKeyboardOpen = false;
  }

  async stopApp(appId: string, opts?: CallOptions): Promise<void> {
    await this.driver.stopApp(appId, opts);
    this.maybeKeyboardOpen = false;
  }

  async killApp(appId: string, opts?: CallOptions): Promise<void> {
    await this.driver.killApp(appId, opts);
    this.maybeKeyboardOpen = false;
  }

  /** Enumerate installed apps on the current device. */
  async listApps(
    opts?: CallOptions,
  ): Promise<readonly import("../driver/driver.port.js").InstalledApp[]> {
    return this.driver.listApps(opts);
  }

  /** Foreground app info (bundleId + optional activity). */
  async currentForeground(
    opts?: CallOptions,
  ): Promise<import("../driver/driver.port.js").ForegroundInfo> {
    return this.driver.currentForeground(opts);
  }

  /** Install the app artifact at `source` onto the current device. */
  async installApp(source: string, opts?: CallOptions): Promise<void> {
    await this.driver.installApp(source, opts);
  }

  /** Uninstall `appId` from the current device. */
  async uninstallApp(appId: string, opts?: CallOptions): Promise<void> {
    await this.driver.uninstallApp(appId, opts);
  }

  /**
   * Reset `appId` to a clean data state. See the platform notes on
   * `Driver.clearAppData`:
   *
   *   - Android clears in place and ignores `opts.source`.
   *   - iOS uninstalls then reinstalls from `opts.source`, and
   *     throws when it is absent.
   */
  async clearAppData(appId: string, opts?: ClearAppDataOptions): Promise<void> {
    await this.driver.clearAppData(appId, opts);
  }

  /** True when `appId` is currently installed on the device. */
  async isAppInstalled(appId: string, opts?: CallOptions): Promise<boolean> {
    return this.driver.isAppInstalled(appId, opts);
  }

  /** Device info (platform, version, model, udid, kind). */
  async deviceInfo(
    opts?: CallOptions,
  ): Promise<import("../driver/driver.port.js").DeviceInfo> {
    return this.driver.deviceInfo(opts);
  }

  // ── Media ────────────────────────────────────────────────────

  async screenshot(opts?: CallOptions): Promise<Uint8Array> {
    return this.driver.screenshot(opts);
  }

  // ── Idle detection ───────────────────────────────────────────

  /**
   * Block until the UI reaches an idle state or the deadline
   * expires. Uses the driver's native `waitForIdle` when
   * available; otherwise falls back to a host-side tree-diff
   * polling loop driven by the Clock.
   */
  async waitForIdle(timeoutMs: number, opts?: CallOptions): Promise<boolean> {
    if (this.driver.capabilities.canWaitForIdle) {
      return this.driver.waitForIdle(timeoutMs, opts);
    }
    return this.waitForIdleHostSide(timeoutMs, opts);
  }

  private async waitForIdleHostSide(
    timeoutMs: number,
    opts?: CallOptions,
  ): Promise<boolean> {
    const pollMs = 200;
    const deadline = this.clock.now() + timeoutMs;
    let previous = JSON.stringify(await this.driver.hierarchy(opts));
    while (this.clock.now() < deadline) {
      if (opts?.signal?.aborted) {
        throw opts.signal.reason ?? new DOMException("Aborted", "AbortError");
      }
      await this.clock.sleep(pollMs);
      const current = JSON.stringify(await this.driver.hierarchy(opts));
      if (current === previous) return true;
      previous = current;
    }
    return false;
  }

  /**
   * Dismiss the on-screen keyboard (if any). Clears the internal
   * `maybeKeyboardOpen` hint regardless of whether the driver
   * actually reported a keyboard — matches the invariant "after
   * hideKeyboard completes, subsequent taps don't need to worry
   * about keyboard obscurement".
   */
  async hideKeyboard(opts?: CallOptions): Promise<ActionResult> {
    if (!this.driver.capabilities.canHideKeyboard) {
      return failResult("driver does not support hideKeyboard");
    }
    const result = await this.driver.hideKeyboard(opts);
    this.maybeKeyboardOpen = false;
    return okResult({ detail: `hideKeyboard: ${result.reason ?? (result.ok ? "dispatched" : "no-op")}` });
  }

  // ── Internal: selector preparation pipeline ──────────────────

  /**
   * Core pipeline that every selector-based action shares.
   * Returns either a prepared coordinate + metadata (on success)
   * or a ready-to-return ActionResult (on failure). Splitting
   * this out of the individual action methods keeps tap /
   * longPress / inputText logic trivial.
   */
  private async prepareSelectorForAction(
    selector: Selector,
    opts?: CallOptions & { scrollToFind?: boolean },
  ): Promise<
    | {
        ok: true;
        point: Point;
        bounds: Bounds;
        cursor: TreeCursor;
        resolvedBy: string | undefined;
      }
    | { ok: false; result: ActionResult }
  > {
    const filter = compileSelector(selector);

    // Scroll into view (includes scroll-search for virtualized lists
    // and positional inset-aware centering). Skipped when the caller
    // sets scrollToFind=false — useful when the element is already
    // known to be on screen and the hierarchy round-trips of the
    // scroll controller would add unnecessary latency.
    let cursor: TreeCursor;
    if (opts?.scrollToFind !== false) {
      try {
        cursor = await this.scroll.ensureVisible(filter, opts);
      } catch (err) {
        if (err instanceof ScrollUnreachableError) {
          return {
            ok: false,
            result: failResult(
              `could not scroll element into view: ${err.message}`,
            ),
          };
        }
        throw err;
      }
    } else {
      const match = (await this.finder.find(filter, opts))[0];
      if (!match) {
        return {
          ok: false,
          result: failResult("element not found (scroll disabled via scrollToFind=false)"),
        };
      }
      cursor = match;
    }

    // Obscurement check against the SAME tree the cursor points
    // into. We walk the cursor's parent chain up to the root and
    // pass that `TreeNode` to `detectObscurement` — NOT a fresh
    // `driver.hierarchy()` call.
    //
    // Why not fetch a fresh hierarchy here: `detectObscurement`
    // uses reference identity (`topmost === target` +
    // `containsNode(reference walk)`) for the ancestor
    // disambiguation path. On real drivers that rebuild the
    // TreeNode graph from JSON per call, two successive
    // `hierarchy()` calls produce referentially-distinct node
    // instances even for identical screen state. Passing a fresh
    // root + the cursor's stale node would make every reference
    // check fail, collapsing the ancestor path into dead code and
    // falling through to the generic-container suppression
    // (which only covers role=container/other with empty
    // id/label). Any interior leaf would then get flagged
    // "obscured by itself".
    //
    // By reusing the cursor's own tree we keep reference identity
    // valid, detect real obscurers correctly, AND save one
    // hierarchy RPC per selector action.
    const tree = rootNodeOf(cursor);
    const ob = detectObscurement(tree, cursor.node);
    if (ob.obscured) {
      return {
        ok: false,
        result: failResult(
          `element is visually obscured by [role=${ob.obscurer.role} id="${ob.obscurer.id}" label="${ob.obscurer.label}"]. ` +
            `Dismiss the obscuring element, or call tap on the obscurer directly.`,
          { obscurer: ob.obscurer },
        ),
      };
    }

    // Compute tap center from bounds.
    const bounds = parseBounds(getAttr(cursor.node, AttrKeys.Bounds));
    if (!bounds) {
      return {
        ok: false,
        result: failResult(
          "element resolved but has no bounds attribute; cannot compute tap coordinate",
        ),
      };
    }
    const point = boundsCenter(bounds);

    // Determine which priority field actually resolved the match.
    // Priority broadening doesn't report this today — we reverse-
    // engineer it by matching the cursor's attributes against the
    // selector's provided fields in the same order compileSelector
    // uses. Not perfect (a selector matching `id` AND `text` would
    // report `id` even if we internally tried text), but matches
    // the broadening policy.
    const resolvedBy = this.guessResolvedBy(selector, cursor.node);

    this.logger.debug("selector prepared", {
      resolvedBy,
      point,
      bounds,
    });

    return { ok: true, point, bounds, cursor, resolvedBy };
  }

  private guessResolvedBy(selector: Selector, node: TreeNode): string | undefined {
    const attrs = node.attributes;
    if (selector.id !== undefined && matches(attrs[AttrKeys.Id], selector.id)) return "id";
    if (selector.label !== undefined && matches(attrs[AttrKeys.Label], selector.label)) return "label";
    if (selector.text !== undefined && matches(attrs[AttrKeys.Text], selector.text)) return "text";
    if (selector.value !== undefined && matches(attrs[AttrKeys.Value], selector.value)) return "value";
    if (selector.hint !== undefined && matches(attrs[AttrKeys.Hint], selector.hint)) return "hint";
    return undefined;
  }
}

function matches(value: string | undefined, pattern: string | RegExp): boolean {
  if (value === undefined) return false;
  if (typeof pattern === "string") return value === pattern;
  return pattern.test(value);
}

function pointStr(p: Point): string {
  return `(${Math.round(p.x)},${Math.round(p.y)})`;
}

// Keyboard-gate budget for `tap` — how long to wait for the driver's
// `hideKeyboard` dispatch to be observed in the hierarchy.
const KEYBOARD_DISMISS_TIMEOUT_MS = 1000;
const KEYBOARD_DISMISS_POLL_MS = 50;
