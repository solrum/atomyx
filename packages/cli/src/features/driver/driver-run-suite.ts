import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { Orchestra } from "@atomyx/driver/orchestra";
import { SystemClock, ConsoleLogger } from "@atomyx/core/infra";
import type { Driver } from "@atomyx/driver/driver";
import { SuiteRunner, createCapture } from "@atomyx/script";
import type { ScenarioResult, ScriptResult, SuiteEntry, SuiteResult } from "@atomyx/script";
import type { DriverFactory } from "./driver.contract.js";
import type { ConfigApi, LoadedConfig, ResolvedEnvironment } from "../config/index.js";
import type { SuiteDiscovery, SuiteSelector } from "../suite/index.js";
import type { ReportInput, ReportOptions, ReportScreenshot, Reporter } from "../report/index.js";
import { suiteEntryScope } from "../report/index.js";
import {
  autoInstallIfMissing,
  buildExternalEnv,
  buildReportMetadata,
  collectScenarioScreenshots,
  collectScriptScreenshots,
  launchModeToNoReset,
  loadResolvedEnvironment,
  parseCaptureFlag,
  resolveCliPreconditionsFlag,
  resolvePreconditionsOverride,
  resolveReportOptions,
  validateClearDataRequiresArtifact,
} from "./driver-run-script.js";

export async function runSuite(
  factory: DriverFactory,
  config: ConfigApi,
  discovery: SuiteDiscovery,
  reporter: Reporter,
  flags: Readonly<Record<string, string | boolean | string[]>>,
  positional: string | undefined,
): Promise<void> {
  let resolvedEnvironment: ResolvedEnvironment | undefined;
  let loadedConfig: LoadedConfig | null = null;
  try {
    const loadResult = await loadResolvedEnvironment(config, flags);
    resolvedEnvironment = loadResult.resolvedEnvironment;
    loadedConfig = loadResult.loaded;
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  let cliPreconditionsFlag: "skip" | "force" | undefined;
  try {
    cliPreconditionsFlag = resolveCliPreconditionsFlag(flags);
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  let selector: SuiteSelector;
  try {
    selector = resolveSuiteSelector(positional, flags, loadedConfig);
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  let reportOptions: ReportOptions | undefined;
  try {
    reportOptions = resolveReportOptions(flags, loadedConfig?.config.report);
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  let externalEnv: Record<string, string>;
  try {
    externalEnv = buildExternalEnv(flags, resolvedEnvironment);
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  const testRoots = loadedConfig?.config.testRoots;
  let resolvedFlows;
  try {
    resolvedFlows = await discovery.resolve(selector, {
      cwd: process.cwd(),
      testRoots,
    });
  } catch (err) {
    process.stderr.write(`error: ${(err as Error).message}\n`);
    process.exit(2);
  }

  if (resolvedFlows.length === 0) {
    process.stderr.write(
      "error: no flows matched the selector. Nothing to run.\n",
    );
    process.exit(2);
  }

  const entries: SuiteEntry[] = resolvedFlows.map((flow) => ({
    path: flow.path,
    content: readFileSync(flow.path, "utf-8"),
  }));

  const launchNoReset = launchModeToNoReset(loadedConfig?.config.launch?.mode);
  const platformFlag = resolvedEnvironment?.platform ?? "android";
  const deviceId = resolvedEnvironment?.deviceId;
  const proxyFlag = resolvedEnvironment?.proxy;

  const driver: Driver = factory.forPlatform(platformFlag, deviceId);
  const clock = new SystemClock();
  const logger = new ConsoleLogger();

  const captureConfig = parseCaptureFlag(proxyFlag);
  const networkCapture = createCapture(captureConfig);

  const clearDataOnFresh = loadedConfig?.config.launch?.clearData === true;
  const appArtifact = resolvedEnvironment?.artifact;

  const clearDataError = validateClearDataRequiresArtifact(clearDataOnFresh, appArtifact);
  if (clearDataError) {
    process.stderr.write(`error: ${clearDataError}\n`);
    process.exit(2);
  }

  const resolvePreconditions = (
    flowLevel: "skip" | "force" | undefined,
  ): "skip" | "force" | undefined =>
    resolvePreconditionsOverride(
      cliPreconditionsFlag,
      flowLevel,
      loadedConfig?.config.preconditions,
    );

  const runStartedAt = new Date();

  try {
    await driver.connect();
    await networkCapture.start();

    const orchestra = new Orchestra({ driver, clock, logger });

    if (resolvedEnvironment?.appId) {
      await autoInstallIfMissing(orchestra, resolvedEnvironment.appId, appArtifact);
    }

    const runner = new SuiteRunner({
      orchestra,
      clock,
      logger,
      networkCapture,
      createLoadScript,
      externalEnv,
      launchNoReset,
      clearDataOnFresh,
      appArtifact,
    });

    const result = await runner.run(entries, {
      suiteName: positional,
      resolvePreconditions,
    });
    printSuiteResult(result);

    if (reportOptions) {
      const reportInput: ReportInput = {
        kind: "suite",
        metadata: buildReportMetadata({
          runStartedAt,
          finishedAt: new Date(),
          durationMs: result.durationMs,
          label: result.suiteName ?? "suite",
          command: "suite",
          resolvedEnvironment,
          platform: platformFlag,
          deviceId,
        }),
        result,
        screenshots: collectSuiteScreenshots(result),
      };
      const bundle = await reporter.generate(reportInput, reportOptions);
      process.stderr.write(`Report: ${bundle.bundleDir}\n`);
    }

    await networkCapture.stop();
    await driver.disconnect();
    process.exit(result.ok ? 0 : 1);
  } catch (err) {
    await networkCapture.stop().catch(() => {});
    await driver.disconnect().catch(() => {});
    throw err;
  }
}

/**
 * Builds the `SuiteSelector` from a named config suite, or from
 * ad-hoc `--tag` or `--glob` flags. Throws when neither is given, when
 * both are given (the two sources are alternatives, not additive),
 * or when a named suite is not declared in the loaded config.
 */
function resolveSuiteSelector(
  positional: string | undefined,
  flags: Readonly<Record<string, string | boolean | string[]>>,
  loadedConfig: LoadedConfig | null,
): SuiteSelector {
  const tagFlags = toStringArray(flags["--tag"]);
  const globFlags = toStringArray(flags["--glob"]);
  const hasAdhocSelector = tagFlags.length > 0 || globFlags.length > 0;

  if (positional !== undefined) {
    if (hasAdhocSelector) {
      throw new Error(
        "A named suite and ad-hoc --tag or --glob flags cannot be combined. " +
          "Use a named suite, or use --tag or --glob alone.",
      );
    }
    const suites = loadedConfig?.config.suites ?? {};
    const entry = suites[positional];
    if (!entry) {
      const available = Object.keys(suites);
      throw new Error(
        `Suite "${positional}" is not defined in the project config. ` +
          `Available suites: ${available.length > 0 ? available.join(", ") : "(none)"}.`,
      );
    }
    return { tags: entry.tags, globs: entry.globs };
  }

  if (!hasAdhocSelector) {
    throw new Error(
      "The suite command requires either a suite name declared in the " +
        "project config, or at least one --tag or --glob flag.",
    );
  }

  return {
    tags: tagFlags.length > 0 ? tagFlags : undefined,
    globs: globFlags.length > 0 ? globFlags : undefined,
  };
}

function toStringArray(value: string | boolean | string[] | undefined): string[] {
  if (Array.isArray(value)) return value;
  if (typeof value === "string") return [value];
  return [];
}

/**
 * Flattens every entry's screenshots out of a suite result. Each
 * entry's scope carries its position in the suite's entry list, so
 * two entries that run the same file still get distinct scopes; a
 * scenario entry's child screenshots nest inside that entry's own
 * scope through `collectScenarioScreenshots`, so they stay distinct
 * from every other entry's scope too.
 */
function collectSuiteScreenshots(result: SuiteResult): ReportScreenshot[] {
  const screenshots: ReportScreenshot[] = [];
  result.entries.forEach((entry, entryIndex) => {
    if (!entry.result) return;
    const scope = suiteEntryScope(entryIndex, entry.path);
    if (entry.kind === "scenario") {
      screenshots.push(...collectScenarioScreenshots(entry.result as ScenarioResult, scope));
    } else {
      screenshots.push(...collectScriptScreenshots(entry.result as ScriptResult, scope));
    }
  });
  return screenshots;
}

/**
 * Builds a `loadScript` callback bound to one scenario entry's own
 * directory, mirroring how `atomyx run` resolves a standalone
 * scenario's child `scripts:` paths relative to the scenario file.
 */
function createLoadScript(scenarioBaseDir: string): (path: string) => string {
  return (relativePath: string): string => {
    const candidate = resolve(scenarioBaseDir, relativePath);
    if (!existsSync(candidate)) {
      throw new Error(
        `Could not resolve scenario script "${relativePath}" relative to "${scenarioBaseDir}".`,
      );
    }
    return readFileSync(candidate, "utf-8");
  };
}

function printSuiteResult(result: SuiteResult): void {
  const out = process.stdout.write.bind(process.stdout);
  const label = result.suiteName ? ` "${result.suiteName}"` : "";
  out(`\n${result.ok ? "PASS" : "FAIL"}: suite${label}\n`);
  out(`  ${result.passed} of ${result.total} flows passed (${result.durationMs}ms)\n\n`);

  for (const entry of result.entries) {
    const status = entry.status === "passed" ? "PASS" : "FAIL";
    out(`  ${status} [${entry.kind}] ${entry.path}, ${entry.durationMs}ms\n`);
    if (entry.error) out(`    ${entry.error}\n`);
  }
  out("\n");
}
