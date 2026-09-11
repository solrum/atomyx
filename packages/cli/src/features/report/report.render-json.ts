import type {
  ScenarioResult,
  ScenarioScriptResult,
  ScriptResult,
  SuiteEntryResult,
  SuiteResult,
} from "@atomyx/script";
import type { ReportInput, ReportMetadata } from "./report.contract.js";
import {
  ROOT_SCRIPT_SCOPE,
  scenarioChildScope,
  suiteEntryScope,
  type ScreenshotsByScope,
} from "./report.screenshot-index.js";

const REPORT_VERSION = 1;

export interface ReportJsonScreenshotRef {
  readonly label: string;
  readonly file: string;
}

export interface ReportJsonStepResult {
  readonly stepIndex: number;
  readonly command: string;
  readonly ok: boolean;
  readonly detail?: string;
  readonly durationMs: number;
}

export interface ReportJsonScriptResult {
  readonly scriptName: string;
  readonly ok: boolean;
  readonly steps: readonly ReportJsonStepResult[];
  readonly totalSteps: number;
  readonly passedSteps: number;
  readonly failedAtStep?: number;
  readonly durationMs: number;
  readonly screenshots: readonly ReportJsonScreenshotRef[];
}

export interface ReportJsonScenarioChild {
  readonly scriptIndex: number;
  readonly scriptPath: string;
  readonly status: ScenarioScriptResult["status"];
  readonly error?: string;
  readonly durationMs: number;
  readonly result?: ReportJsonScriptResult;
}

export interface ReportJsonScenarioResult {
  readonly scenarioName: string;
  readonly ok: boolean;
  readonly totalScripts: number;
  readonly passedScripts: number;
  readonly durationMs: number;
  readonly scripts: readonly ReportJsonScenarioChild[];
}

export interface ReportJsonSuiteEntry {
  readonly path: string;
  readonly kind: SuiteEntryResult["kind"];
  readonly status: SuiteEntryResult["status"];
  readonly error?: string;
  readonly durationMs: number;
  readonly result?: ReportJsonScriptResult | ReportJsonScenarioResult;
}

export interface ReportJsonSuiteResult {
  readonly suiteName?: string;
  readonly ok: boolean;
  readonly total: number;
  readonly passed: number;
  readonly failed: number;
  readonly durationMs: number;
  readonly entries: readonly ReportJsonSuiteEntry[];
}

export interface ReportJson {
  readonly reportVersion: typeof REPORT_VERSION;
  readonly kind: ReportInput["kind"];
  readonly metadata: ReportMetadata;
  readonly result: ReportJsonScriptResult | ReportJsonScenarioResult | ReportJsonSuiteResult;
}

/**
 * Renders a versioned, machine-readable report for a run: the full
 * result tree plus the metadata, with every screenshot replaced by a
 * reference to its file under the report bundle's own `screenshots`
 * directory. Downstream tools and agents read `reportVersion` to
 * know which shape to expect; a future breaking change to this shape
 * increments it.
 *
 * `byScope` is the run's screenshot index, grouped by owning scope
 * (see `buildScreenshotIndex`). The caller computes it once per run
 * and passes it here, so the html and json renderers always resolve
 * the same screenshots for the same scope.
 */
export function renderJson(input: ReportInput, byScope: ScreenshotsByScope): ReportJson {
  switch (input.kind) {
    case "script":
      return {
        reportVersion: REPORT_VERSION,
        kind: "script",
        metadata: input.metadata,
        result: toJsonScript(input.result, byScope, ROOT_SCRIPT_SCOPE),
      };
    case "scenario":
      return {
        reportVersion: REPORT_VERSION,
        kind: "scenario",
        metadata: input.metadata,
        result: toJsonScenario(input.result, byScope, ROOT_SCRIPT_SCOPE),
      };
    case "suite":
      return {
        reportVersion: REPORT_VERSION,
        kind: "suite",
        metadata: input.metadata,
        result: toJsonSuite(input.result, byScope),
      };
  }
}

function toJsonScreenshots(
  byScope: ScreenshotsByScope,
  scope: string,
): readonly ReportJsonScreenshotRef[] {
  return (byScope.get(scope) ?? []).map((ref) => ({ label: ref.label, file: ref.file }));
}

function toJsonScript(
  result: ScriptResult,
  byScope: ScreenshotsByScope,
  scope: string,
): ReportJsonScriptResult {
  return {
    scriptName: result.scriptName,
    ok: result.ok,
    steps: result.steps.map((step) => ({
      stepIndex: step.stepIndex,
      command: step.command,
      ok: step.ok,
      detail: step.detail,
      durationMs: step.durationMs,
    })),
    totalSteps: result.totalSteps,
    passedSteps: result.passedSteps,
    failedAtStep: result.failedAtStep,
    durationMs: result.durationMs,
    screenshots: toJsonScreenshots(byScope, scope),
  };
}

function toJsonScenario(
  result: ScenarioResult,
  byScope: ScreenshotsByScope,
  parentScope: string,
): ReportJsonScenarioResult {
  return {
    scenarioName: result.scenarioName,
    ok: result.ok,
    totalScripts: result.totalScripts,
    passedScripts: result.passedScripts,
    durationMs: result.durationMs,
    scripts: result.scripts.map((child) => ({
      scriptIndex: child.scriptIndex,
      scriptPath: child.scriptPath,
      status: child.status,
      error: child.error,
      durationMs: child.durationMs,
      result: child.result
        ? toJsonScript(
            child.result,
            byScope,
            scenarioChildScope(parentScope, child.scriptIndex, child.scriptPath),
          )
        : undefined,
    })),
  };
}

function toJsonSuite(result: SuiteResult, byScope: ScreenshotsByScope): ReportJsonSuiteResult {
  return {
    suiteName: result.suiteName,
    ok: result.ok,
    total: result.total,
    passed: result.passed,
    failed: result.failed,
    durationMs: result.durationMs,
    entries: result.entries.map((entry, entryIndex) => {
      const scope = suiteEntryScope(entryIndex, entry.path);
      return {
        path: entry.path,
        kind: entry.kind,
        status: entry.status,
        error: entry.error,
        durationMs: entry.durationMs,
        result: entry.result
          ? entry.kind === "scenario"
            ? toJsonScenario(entry.result as ScenarioResult, byScope, scope)
            : toJsonScript(entry.result as ScriptResult, byScope, scope)
          : undefined,
      };
    }),
  };
}
