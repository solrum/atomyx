import { dirname } from "node:path";
import type { Orchestra } from "@atomyx/driver/orchestra";
import type { AnyCommandDefinition } from "@atomyx/driver/script";
import type { Clock, Logger } from "@atomyx/core/infra";
import type { NetworkCapture } from "@atomyx/shared/script";
import { ScriptRunner } from "./script-runner.js";
import type { ScriptResult } from "./script-runner.js";
import { ScenarioRunner } from "./scenario-runner.js";
import type { ScenarioResult, LoadScript } from "./scenario-runner.js";
import { parseScript } from "../parser/yaml-parser.js";
import { parseScenario, isScenarioYaml } from "../parser/scenario-parser.js";

export type SuiteEntryKind = "script" | "scenario";

/** One resolved test file. The runner decides script vs scenario from `content`. */
export interface SuiteEntry {
  readonly path: string;
  readonly content: string;
}

export interface SuiteRunnerDeps {
  readonly orchestra: Orchestra;
  readonly clock: Clock;
  readonly logger: Logger;
  readonly networkCapture?: NetworkCapture;
  readonly commands?: readonly AnyCommandDefinition[];
  /**
   * Builds a `loadScript` callback for one scenario entry, scoped to
   * that entry's own directory. Called once per scenario entry with
   * `dirname(entry.path)`, so a scenario's `scripts:` list resolves
   * relative to the scenario file itself, the same rule `atomyx run`
   * uses for a standalone scenario. Only required when at least one
   * entry in a given `run()` call is a scenario; a suite made up of
   * script entries alone never needs it. Kept as an injected factory,
   * rather than reading the filesystem here, so `SuiteRunner` stays
   * free of I/O.
   */
  readonly createLoadScript?: (scenarioBaseDir: string) => LoadScript;
  /**
   * Variables supplied by the host process, forwarded to every entry
   * the same way `ScenarioRunnerDeps.externalEnv` forwards them to
   * every child script.
   */
  readonly externalEnv?: Readonly<Record<string, string>>;
  readonly signal?: AbortSignal;
  readonly launchNoReset?: boolean;
  readonly clearDataOnFresh?: boolean;
  readonly appArtifact?: string;
}

export interface SuiteRunOptions {
  /** Carried through unchanged onto `SuiteResult.suiteName`. */
  readonly suiteName?: string;
  /**
   * Resolves the precondition override for one entry, given that
   * entry's own scenario-level `preconditions` field (`undefined`
   * for a plain script entry, since only a scenario carries that
   * field). The host folds this against whatever higher-precedence
   * sources it applies, for example the CLI's `--preconditions`
   * flag and the project config's `preconditions` default, the
   * same way `atomyx run` folds them for a standalone scenario. Kept
   * as an injected callback, instead of a flat override on
   * `SuiteRunnerDeps`, because the fold result differs per entry.
   * Omit to leave every precondition's own `policy` in effect for
   * every entry.
   */
  readonly resolvePreconditions?: (
    flowLevel: "skip" | "force" | undefined,
  ) => "skip" | "force" | undefined;
}

export interface SuiteEntryResult {
  readonly path: string;
  readonly kind: SuiteEntryKind;
  readonly status: "passed" | "failed";
  readonly result?: ScriptResult | ScenarioResult;
  readonly error?: string;
  readonly durationMs: number;
}

export interface SuiteResult {
  readonly suiteName?: string;
  readonly ok: boolean;
  readonly entries: readonly SuiteEntryResult[];
  readonly total: number;
  readonly passed: number;
  readonly failed: number;
  readonly durationMs: number;
}

/**
 * Runs an ordered set of independent script or scenario entries
 * against one shared `Orchestra` and, when configured, one shared
 * `NetworkCapture` session. Every entry gets its own `ScriptRunner`
 * or `ScenarioRunner` instance, so variables and precondition dedup
 * state never leak between entries. Each entry is responsible for
 * its own `launchApp` and preconditions, since the suite never
 * launches, resets, or reconnects the device itself.
 *
 * `deps.networkCapture` is reused across entries (there is one proxy
 * session for the whole suite run, not one per entry), so it is
 * reset via its optional `NetworkCapture.reset()` before each entry
 * starts. An adapter that implements `reset()` therefore gives every
 * entry an empty capture buffer, while an adapter that omits it
 * keeps accumulating requests across entries.
 *
 * A scenario entry's child scripts resolve relative to that entry's
 * own file, not to any shared base directory: `deps.createLoadScript`
 * is called once per scenario entry with that entry's directory, the
 * same rule `atomyx run` uses for a standalone scenario.
 *
 * Unlike `ScenarioRunner` (fail-fast across its scripts), a failing
 * entry here, whether a failed run, a thrown parse error, or any
 * other exception, does not stop the suite. Every entry runs and is
 * recorded, so a full regression sweep reports every failure in one
 * pass instead of stopping at the first one.
 */
export class SuiteRunner {
  constructor(private readonly deps: SuiteRunnerDeps) {}

  async run(
    entries: readonly SuiteEntry[],
    options?: SuiteRunOptions,
  ): Promise<SuiteResult> {
    const startedAt = this.deps.clock.now();
    const results: SuiteEntryResult[] = [];

    for (const entry of entries) {
      this.deps.signal?.throwIfAborted();
      results.push(await this.runEntry(entry, options));
    }

    const passed = results.filter((e) => e.status === "passed").length;
    const durationMs = this.deps.clock.now() - startedAt;

    return {
      suiteName: options?.suiteName,
      ok: results.every((e) => e.status === "passed"),
      entries: results,
      total: results.length,
      passed,
      failed: results.length - passed,
      durationMs,
    };
  }

  private async runEntry(
    entry: SuiteEntry,
    options: SuiteRunOptions | undefined,
  ): Promise<SuiteEntryResult> {
    const entryStart = this.deps.clock.now();
    const kind: SuiteEntryKind = isScenarioYaml(entry.content)
      ? "scenario"
      : "script";

    this.deps.networkCapture?.reset?.();

    try {
      const result =
        kind === "scenario"
          ? await this.runScenarioEntry(entry, options)
          : await this.runScriptEntry(entry, options);
      return {
        path: entry.path,
        kind,
        status: result.ok ? "passed" : "failed",
        result,
        durationMs: this.deps.clock.now() - entryStart,
      };
    } catch (err) {
      return {
        path: entry.path,
        kind,
        status: "failed",
        error: err instanceof Error ? err.message : String(err),
        durationMs: this.deps.clock.now() - entryStart,
      };
    }
  }

  private async runScriptEntry(
    entry: SuiteEntry,
    options: SuiteRunOptions | undefined,
  ): Promise<ScriptResult> {
    const script = parseScript(entry.content, this.deps.externalEnv);
    const runner = new ScriptRunner({
      orchestra: this.deps.orchestra,
      clock: this.deps.clock,
      logger: this.deps.logger,
      networkCapture: this.deps.networkCapture,
      commands: this.deps.commands,
      signal: this.deps.signal,
      launchNoReset: this.deps.launchNoReset,
      clearDataOnFresh: this.deps.clearDataOnFresh,
      appArtifact: this.deps.appArtifact,
      preconditionsOverride: options?.resolvePreconditions?.(undefined),
    });
    return runner.run(script);
  }

  private async runScenarioEntry(
    entry: SuiteEntry,
    options: SuiteRunOptions | undefined,
  ): Promise<ScenarioResult> {
    if (!this.deps.createLoadScript) {
      throw new Error(
        `entry "${entry.path}" is a scenario, but no createLoadScript was configured to resolve its child scripts`,
      );
    }
    const scenario = parseScenario(entry.content);
    const loadScript = this.deps.createLoadScript(dirname(entry.path));
    const runner = new ScenarioRunner({
      orchestra: this.deps.orchestra,
      clock: this.deps.clock,
      logger: this.deps.logger,
      networkCapture: this.deps.networkCapture,
      commands: this.deps.commands,
      loadScript,
      externalEnv: this.deps.externalEnv,
      signal: this.deps.signal,
      launchNoReset: this.deps.launchNoReset,
      clearDataOnFresh: this.deps.clearDataOnFresh,
      appArtifact: this.deps.appArtifact,
      preconditionsOverride: options?.resolvePreconditions?.(
        scenario.preconditions,
      ),
    });
    return runner.run(scenario);
  }
}
